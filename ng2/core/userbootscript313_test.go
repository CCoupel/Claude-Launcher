package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// v7.1.1 LOT-1 (#313, #314, #317) — le script COMPLET du bootstrap (UserBootstrapScript) exécuté sous `sh` dans un arbre temporaire, avec de faux outils
// en tête du PATH (chown : trace sans effet, les lignes du dossier des marqueurs écartées ; setpriv : exécute la suite ; sleep : met fin au pid1 final ; tmux/git/curl/gh/apt-get : présents, sans
// effet ; find : lent sur demande). « /space » devient <tmp>/space, « /var/lib/claude-launcher » <tmp>/mark, « /var/log/cl-gh-install.log » <tmp>/gh.log.
// Contrat : user-backends.md §5 bis (Stockage : I1, #313 marqueur d'un autre uid, #314 contrôle borné). Tests `critical` : #313 (jamais de chown -R).

type bs313 struct {
	root, space, mark string
	chownLog          string
}

type bs313Res struct {
	root     string
	out      string // sortie standard + erreur
	err      error
	elapsed  time.Duration
	chownLog string
}

func (r bs313Res) exit1() bool {
	var ee *exec.ExitError
	return errors.As(r.err, &ee) && ee.ExitCode() == 1
}

// markDir : dossier des marqueurs du conteneur (hors volume) de cette exécution.
func (r bs313Res) markDir() string { return filepath.Join(r.root, "mark") }

// bs313Run : exécute le bootstrap pour uid:gid. setup(root) prépare le stockage ; slowFind : le faux « find » dort 30 s.
func bs313Run(t *testing.T, u, g int, slowFind bool, extraEnv []string, setup func(b bs313)) bs313Res {
	t.Helper()
	return bsRun(t, bsOpts{U: u, G: g, SlowFind: slowFind, Env: extraEnv, Setup: setup})
}

// bsOpts : options de bsRun (LOT-2 : outils requis, sudo, journal). Fake : nom d'outil → corps du faux (« - » : outil absent). Les outils requis
// (tmux git curl gh sudo) et visudo sont présents par défaut ; PATH = faux outils + un dossier de liens vers les seuls utilitaires de base
// (jamais le vrai apt-get / sudo / gh de la machine).
type bsOpts struct {
	U, G     int
	SlowFind bool
	Env      []string
	Setup    func(b bs313)
	Fake     map[string]string
}

// bsSysUtils : utilitaires de base liés dans le PATH isolé.
var bsSysUtils = []string{"sh", "cat", "rm", "mkdir", "stat", "find", "timeout", "date", "head", "tail", "dirname", "basename", "tr", "env", "id", "chmod",
	"grep", "sed", "awk", "ln", "mv", "cp", "tee", "touch", "wc", "sort", "uniq", "cut", "readlink", "mktemp", "printf", "echo", "expr", "ls", "dd", "install",
	"truncate", "xargs", "od", "true", "false", "test", "[", "getent", "sync", "cksum"}

func bsRun(t *testing.T, o bsOpts) bs313Res {
	t.Helper()
	unixOnly(t)
	root := t.TempDir()
	b := bs313{root: root, space: filepath.Join(root, "space"), mark: filepath.Join(root, "mark"), chownLog: filepath.Join(root, "chown.log")}
	etc := filepath.Join(root, "etc")
	for _, d := range []string{b.space, filepath.Join(b.space, ".claude"), filepath.Join(etc, "sudoers.d")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	bin, sys := filepath.Join(root, "bin"), filepath.Join(root, "sys")
	_ = os.MkdirAll(bin, 0o755)
	_ = os.MkdirAll(sys, 0o755)
	realSleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("sleep introuvable")
	}
	for _, n := range bsSysUtils {
		if p, e := exec.LookPath(n); e == nil {
			_ = os.Symlink(p, filepath.Join(sys, n))
		}
	}
	fake := func(name, body string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	fake("chown", `echo "chown $*" >> "`+b.chownLog+`"; exit 0`)
	fake("setpriv", `echo "setpriv $*" >> "`+filepath.Join(root, "setpriv.log")+`"; while [ "${1#--}" != "$1" ]; do shift; done; exec "$@"`)
	fake("sleep", `kill -TERM $PPID 2>/dev/null; exit 0`) // fin du pid1 final (trap TERM)
	fake("visudo", `echo "visudo $*" >> "`+filepath.Join(root, "visudo.log")+`"; exit 0`)
	for _, n := range []string{"tmux", "git", "curl", "gh", "apt-get"} {
		fake(n, "exit 0")
	}
	fake("sudo", bsFakeSudo(root, o.U)) // #333 : refuse comme PAM un uid sans ligne shadow
	if o.SlowFind {
		fake("find", `exec `+realSleep+` 30`)
	}
	for n, body := range o.Fake {
		if body == "-" {
			_ = os.Remove(filepath.Join(bin, n))
			continue
		}
		fake(n, body)
	}
	if o.Setup != nil {
		o.Setup(b)
	}
	s := UserBootstrapScript(o.U, o.G)
	for _, r := range [][2]string{{"/var/lib/claude-launcher", b.mark}, {"/var/log/cl-install.log", filepath.Join(root, "install.log")},
		{"/var/log/cl-gh-install.log", filepath.Join(root, "gh.log")}, {"/etc/", etc + "/"}, {"/space", b.space}} {
		s = strings.ReplaceAll(s, r[0], r[1])
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(sys, "sh"), "-c", s)
	cmd.Dir = b.space
	cmd.Env = append([]string{"PATH=" + bin + string(os.PathListSeparator) + sys, "HOME=" + root}, o.Env...)
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	start := time.Now()
	err = cmd.Run()
	cl, _ := os.ReadFile(b.chownLog)
	// le dossier des marqueurs du conteneur (hors volume, créé par le bootstrap root) est donné à l'uid du traitement : sans rapport avec le stockage ;
	// les fichiers de /etc (passwd, group, sudoers) sont traités par les tests du modèle sudo (#330)
	var kept []string
	for _, l := range strings.Split(string(cl), "\n") {
		if l != "" && !strings.Contains(l, b.mark) && !strings.Contains(l, etc) {
			kept = append(kept, l)
		}
	}
	return bs313Res{root: root, out: buf.String(), err: err, elapsed: time.Since(start), chownLog: strings.Join(kept, "\n")}
}

func putFile(t *testing.T, p, content string) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func notRoot(t *testing.T) int {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("le test suppose un uid non root")
	}
	return os.Getuid()
}

// ── #317 : marqueur de début sur la sortie d'erreur, première ligne ────────────────────────────────────────────────────

func TestBootstrapRunPrintsBootMarkerFirst317(t *testing.T) {
	me := notRoot(t)
	r := bs313Run(t, me, me, false, nil, nil)
	first := strings.SplitN(strings.TrimLeft(r.out, "\n"), "\n", 2)[0]
	if !strings.HasPrefix(first, "cl-boot ") {
		t.Errorf("première ligne du journal = %q (attendu « cl-boot <horodatage> »)\n%s", first, r.out)
	}
}

// ── #313 (critical) : trois cas du marqueur .cl-owner ──────────────────────────────────────────────────────────────────

const refusOwner313 = "run_as: {uid: 3000, gid: 3000}"

// Cas 1 — sans marqueur, stockage d'un autre uid : refus I1 nommé (remède run_as), aucun chown.
func TestBootstrapNoMarkerForeignStorageRefused313(t *testing.T) {
	me := notRoot(t)
	r := bs313Run(t, me+1, me+1, false, nil, func(b bs313) { putFile(t, filepath.Join(b.space, "PROJETS", "c", "p", "f.txt"), "x") })
	if !r.exit1() || !strings.Contains(r.out, "run_as: {uid: "+strconv.Itoa(me)+", gid: ") {
		t.Errorf("refus I1 attendu (exit 1, run_as nommé) : err=%v\n%s", r.err, r.out)
	}
	if r.chownLog != "" {
		t.Errorf("chown lancé malgré le refus :\n%s", r.chownLog)
	}
}

// Cas 2 — marqueur à nous : démarrage, jamais de chown récursif.
func TestBootstrapOwnMarkerStartsWithoutRecursiveChown313(t *testing.T) {
	me := notRoot(t)
	r := bs313Run(t, me, me, false, nil, func(b bs313) {
		putFile(t, filepath.Join(b.space, ".claude", ".cl-owner"), strconv.Itoa(me)+":"+strconv.Itoa(me))
		putFile(t, filepath.Join(b.space, "PROJETS", "c", "p", "f.txt"), "x")
	})
	if r.err != nil {
		t.Fatalf("démarrage refusé alors que le marqueur est à nous : %v\n%s", r.err, r.out)
	}
	if strings.Contains(r.chownLog, "-R") {
		t.Errorf("chown récursif sur un stockage déjà géré :\n%s", r.chownLog)
	}
	if _, e := os.Stat(filepath.Join(r.markDir(), "ready")); e != nil {
		t.Errorf("marqueur ready absent (dossier hors volume) : %v\n%s", e, r.out)
	}
}

// Cas 3 (BREAKING P3) — marqueur 3000:3000, traitement 2000:2000 : refus avec le remède run_as, AUCUN chown, jamais -R.
func TestBootstrapOtherUIDMarkerRefusedNeverChownR313(t *testing.T) {
	notRoot(t)
	r := bs313Run(t, 2000, 2000, false, nil, func(b bs313) {
		putFile(t, filepath.Join(b.space, ".claude", ".cl-owner"), "3000:3000")
		putFile(t, filepath.Join(b.space, "PROJETS", "c", "p", "f.txt"), "x")
	})
	if !r.exit1() {
		t.Fatalf("refus attendu (exit 1) : err=%v\n%s", r.err, r.out)
	}
	if !strings.Contains(r.out, refusOwner313) {
		t.Errorf("remède « %s » absent du refus :\n%s", refusOwner313, r.out)
	}
	if !strings.Contains(r.out, "chown -R 2000:2000") {
		t.Errorf("remède manuel (chown -R 2000:2000 …) absent du refus :\n%s", r.out)
	}
	if strings.Contains(r.chownLog, "-R") {
		t.Errorf("chown -R lancé sur un stockage géré pour un autre uid :\n%s", r.chownLog)
	}
	if r.chownLog != "" {
		t.Errorf("aucun chown attendu avant le refus, obtenu :\n%s", r.chownLog)
	}
	if _, e := os.Stat(filepath.Join(r.markDir(), "ready")); e == nil {
		t.Error("ready posé malgré le refus")
	}
}

// Marqueur mal formé = absent : contrôle I1 complet (un stockage d'un autre uid est refusé, sans chown).
func TestBootstrapMalformedMarkerTreatedAsAbsent313(t *testing.T) {
	me := notRoot(t)
	for name, content := range map[string]string{"texte": "n'importe quoi", "un seul champ": "2000", "non numérique": "a:b", "vide": ""} {
		t.Run(name, func(t *testing.T) {
			r := bs313Run(t, me+1, me+1, false, nil, func(b bs313) {
				putFile(t, filepath.Join(b.space, ".claude", ".cl-owner"), content)
				putFile(t, filepath.Join(b.space, "PROJETS", "c", "p", "f.txt"), "x")
			})
			if !r.exit1() || !strings.Contains(r.out, "Le stockage") {
				t.Errorf("refus I1 attendu : err=%v\n%s", r.err, r.out)
			}
			if strings.Contains(r.chownLog, "-R") {
				t.Errorf("chown -R :\n%s", r.chownLog)
			}
		})
	}
}

// Stockage vide, sans marqueur : premier démarrage, la prise de propriété reste permise (non concerné par I1).
func TestBootstrapEmptyStorageFirstStartMayChown313(t *testing.T) {
	me := notRoot(t)
	r := bs313Run(t, me+1, me+1, false, nil, nil)
	if r.err != nil {
		t.Fatalf("stockage vide refusé : %v\n%s", r.err, r.out)
	}
	if !strings.Contains(r.chownLog, "-R") {
		t.Logf("pas de chown -R sur un stockage vide (toléré si la racine est déjà à l'uid) : %q", r.chownLog)
	}
}

// ── #314 : contrôle borné, dépassement nommé, ready dans le délai ──────────────────────────────────────────────────────

// Faux « find » lent (30 s), CL_FOREIGN_TIMEOUT=1 : ready posé dans le délai, aucun chown -R, dépassement nommé, .cl-owner posé (racine à l'uid).
func TestBootstrapSlowFindBoundedReadyPosted314(t *testing.T) {
	me := notRoot(t)
	r := bs313Run(t, me, me, true, []string{"CL_FOREIGN_TIMEOUT=1"}, func(b bs313) { putFile(t, filepath.Join(b.space, "PROJETS", "c", "p", "f.txt"), "x") })
	if r.err != nil {
		t.Fatalf("démarrage refusé : %v\n%s", r.err, r.out)
	}
	if r.elapsed > 15*time.Second {
		t.Errorf("bootstrap terminé après %v (le contrôle doit être borné par CL_FOREIGN_TIMEOUT)", r.elapsed)
	}
	if !strings.Contains(r.out, "vérification du stockage interrompue après") {
		t.Errorf("dépassement non nommé dans le journal :\n%s", r.out)
	}
	if strings.Contains(r.chownLog, "-R") {
		t.Errorf("chown -R lancé après le dépassement :\n%s", r.chownLog)
	}
	mark := filepath.Join(r.markDir(), "ready")
	if _, e := os.Stat(mark); e != nil {
		t.Errorf("ready absent : %v", e)
	}
}

func TestBootstrapSlowFindOwnerMarkerPlacedWhenRootIsOurs314(t *testing.T) {
	me := notRoot(t)
	root := ""
	r := bs313Run(t, me, me, true, []string{"CL_FOREIGN_TIMEOUT=1"}, func(b bs313) { root = b.space })
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.out)
	}
	b, e := os.ReadFile(filepath.Join(root, ".claude", ".cl-owner"))
	if e != nil || strings.TrimSpace(string(b)) != strconv.Itoa(me)+":"+strconv.Itoa(me) {
		t.Errorf("marqueur .cl-owner non posé (racine à l'uid du traitement) : %v %q", e, b)
	}
}

// Script : la borne est lisible dans le texte (find -quit, timeout CL_FOREIGN_TIMEOUT, défaut 60 s).
func TestBootstrapScriptBoundsOwnershipScan314(t *testing.T) {
	s := UserBootstrapScript(2000, 2000)
	for _, want := range []string{"-quit", "CL_FOREIGN_TIMEOUT:-60", "timeout"} {
		if !strings.Contains(s, want) {
			t.Errorf("« %s » absent du script (contrôle I1 non borné)", want)
		}
	}
}

// bsFakeSudo : faux `sudo` du harnais (#333). Comme PAM (common-account / pam_unix) il REFUSE le compte quand l'uid a une entrée passwd mais PAS de ligne dans /etc/shadow
// (« sudo: Account validation failure, is your account locked? », rc 1) — c'est ce qui manquait au harnais. Une image SANS /etc/shadow n'est pas contrôlée (PAM ne l'exige pas).
func bsFakeSudo(root string, uid int) string {
	etc := filepath.Join(root, "etc")
	return fmt.Sprintf(`E=%q
if [ -f "$E/shadow" ]; then
  N=$(awk -F: -v u=%d '$3==u {print $1; exit}' "$E/passwd" 2>/dev/null)
  if [ -n "$N" ] && ! awk -F: -v n="$N" '$1==n {f=1} END {exit !f}' "$E/shadow"; then
    echo "sudo: Account validation failure, is your account locked?" >&2; exit 1
  fi
fi
exit 0`, etc, uid)
}

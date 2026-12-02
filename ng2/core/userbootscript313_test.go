package core

import (
	"bytes"
	"context"
	"errors"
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
	unixOnly(t)
	root := t.TempDir()
	b := bs313{root: root, space: filepath.Join(root, "space"), mark: filepath.Join(root, "mark"), chownLog: filepath.Join(root, "chown.log")}
	for _, d := range []string{b.space, filepath.Join(b.space, ".claude")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(root, "bin")
	_ = os.MkdirAll(bin, 0o755)
	realSleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("sleep introuvable")
	}
	fake := func(name, body string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	fake("chown", `echo "chown $*" >> "`+b.chownLog+`"; exit 0`)
	fake("setpriv", `while [ "${1#--}" != "$1" ]; do shift; done; exec "$@"`)
	fake("sleep", `kill -TERM $PPID 2>/dev/null; exit 0`) // fin du pid1 final (trap TERM)
	for _, n := range []string{"tmux", "git", "curl", "gh", "apt-get", "apk", "dnf"} {
		fake(n, "exit 0")
	}
	if slowFind {
		fake("find", `exec `+realSleep+` 30`)
	}
	if setup != nil {
		setup(b)
	}
	s := UserBootstrapScript(u, g)
	s = strings.ReplaceAll(s, "/var/lib/claude-launcher", b.mark)
	s = strings.ReplaceAll(s, "/var/log/cl-gh-install.log", filepath.Join(root, "gh.log"))
	s = strings.ReplaceAll(s, "/space", b.space)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", s)
	cmd.Dir = b.space
	cmd.Env = append([]string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "HOME=" + root}, extraEnv...)
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	start := time.Now()
	err = cmd.Run()
	cl, _ := os.ReadFile(b.chownLog)
	// le dossier des marqueurs du conteneur (hors volume, créé par le bootstrap root) est donné à l'uid du traitement : sans rapport avec le stockage
	var kept []string
	for _, l := range strings.Split(string(cl), "\n") {
		if l != "" && !strings.Contains(l, b.mark) {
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

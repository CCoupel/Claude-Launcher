package core

import (
	"archive/tar"
	"bufio"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// GATE LOT-4 (#338, #340) — moteur : migration de l'env.yaml de la racine, démarrage « fichiers seulement » (docker/podman), ouverture d'un conteneur en
// mode fichiers (démarrage complet SANS question). Faux docker fidèle au chemin (fsDock338).

func (f fsDock338) events() string {
	b, _ := os.ReadFile(filepath.Join(f.dir, "events.log"))
	return string(b)
}

func (f fsDock338) calls() string {
	b, _ := os.ReadFile(filepath.Join(f.dir, "calls.log"))
	return string(b)
}

// #338 : un env.yaml présent seulement à la racine est déplacé dans .claude-launcher/ (contenu inchangé, donc approbation valable), ligne signalée.
func TestMigrateRootEnvMoved338(t *testing.T) {
	f := newFsDock338(t)
	f.put(t, "env.yaml", "packages: [vim]\n")
	var out bytes.Buffer
	f.e.migrateUserEnv("cat", "p", &out)
	if b, ok := f.read(".claude-launcher/env.yaml"); !ok || b != "packages: [vim]\n" {
		t.Errorf(".claude-launcher/env.yaml = %q (présent %v)", b, ok)
	}
	if _, ok := f.read("env.yaml"); ok {
		t.Error("env.yaml toujours à la racine")
	}
	if !strings.Contains(out.String(), "déplacé") {
		t.Errorf("déplacement non signalé : %q", out.String())
	}
	// idempotent : rien à déplacer, rien à dire
	out.Reset()
	f.e.migrateUserEnv("cat", "p", &out)
	if out.Len() != 0 {
		t.Errorf("second passage bavard : %q", out.String())
	}
}

// #338 : les deux existent → .claude-launcher/ fait foi, la racine est signalée et laissée intacte (aucun écrasement).
func TestMigrateBothExistDotDirWins338(t *testing.T) {
	f := newFsDock338(t)
	f.put(t, "env.yaml", "packages: [racine]\n")
	f.put(t, ".claude-launcher/env.yaml", "packages: [officiel]\n")
	var out bytes.Buffer
	f.e.migrateUserEnv("cat", "p", &out)
	if b, _ := f.read(".claude-launcher/env.yaml"); b != "packages: [officiel]\n" {
		t.Errorf("fichier officiel modifié : %q", b)
	}
	if b, _ := f.read("env.yaml"); b != "packages: [racine]\n" {
		t.Errorf("racine modifiée : %q", b)
	}
	if !strings.Contains(out.String(), "à la racine ignoré") || !strings.Contains(out.String(), ".claude-launcher/env.yaml fait foi") {
		t.Errorf("ligne « env.yaml à la racine ignoré : .claude-launcher/env.yaml fait foi » absente : %q", out.String())
	}
}

// #338 : env-template.yaml appartient au template : jamais déplacé.
func TestMigrateNeverMovesTemplate338(t *testing.T) {
	f := newFsDock338(t)
	f.put(t, "env-template.yaml", "setup: [x]\n")
	f.put(t, "env.yaml", "packages: [vim]\n")
	f.e.migrateUserEnv("cat", "p", io.Discard)
	if _, ok := f.read("env-template.yaml"); !ok {
		t.Error("env-template.yaml déplacé de la racine")
	}
	if _, ok := f.read(".claude-launcher/env-template.yaml"); ok {
		t.Error("env-template.yaml créé dans .claude-launcher/")
	}
}

// #340 docker/podman : le marqueur est déposé (archive vers /etc, un fichier root 0600 « cl-files-only »), PUIS le conteneur démarre ; aucune session ni outil.
func TestStartFilesOnlyDockerDropsMarkerThenStarts340(t *testing.T) {
	f := newFsDock338(t)
	old := userExecReadyWait
	userExecReadyWait = 5 * time.Second
	t.Cleanup(func() { userExecReadyWait = old })
	if err := f.e.StartUserFilesOnly("cat", "p"); err != nil {
		t.Fatalf("StartUserFilesOnly : %v", err)
	}
	ev := strings.Fields(f.events())
	if len(ev) < 2 || ev[0] != "cp-stdin" || ev[1] != "start" {
		t.Errorf("ordre attendu : dépôt du marqueur puis start, obtenu %v", ev)
	}
	b, _ := os.ReadFile(filepath.Join(f.dir, "cp.tar"))
	h, err := tar.NewReader(bytes.NewReader(b)).Next()
	if err != nil || h.Name != "cl-files-only" || h.Uid != 0 || h.Mode&0o077 != 0 {
		t.Errorf("archive du marqueur : %+v %v (attendu cl-files-only, root, 0600)", h, err)
	}
	if !strings.Contains(f.calls(), "cp - "+f.obj+":/etc") {
		t.Errorf("marqueur non déposé dans /etc du conteneur :\n%s", f.calls())
	}
	for _, bad := range []string{"tmux", "new-session", "create ", "rm "} {
		if strings.Contains(f.calls(), bad) {
			t.Errorf("« %s » appelé par le démarrage fichiers seulement :\n%s", bad, f.calls())
		}
	}
}

// #340 : UserFilesOnly lit la phase « files » (et seulement elle).
func TestUserFilesOnlyReadsPhase340(t *testing.T) {
	f := newFsDock338(t)
	if f.e.UserFilesOnly(f.obj) {
		t.Error("sans phase : pas de mode fichiers")
	}
	for ph, want := range map[string]bool{"files": true, "env": false, "ready": false, "tools": false} {
		_ = os.MkdirAll(filepath.Join(f.root, "space/.claude-launcher"), 0o755)
		_ = os.WriteFile(filepath.Join(f.root, "space/.claude-launcher/phase"), []byte(ph+"\n"), 0o644)
		if got := f.e.UserFilesOnly(f.obj); got != want {
			t.Errorf("phase %q : UserFilesOnly = %v, attendu %v", ph, got, want)
		}
	}
}

// #340 : leaveFilesMode (docker/podman) = restart simple, SANS question ni recréation ; le marqueur a déjà été consommé.
func TestLeaveFilesModeDockerRestartsWithoutQuestion340(t *testing.T) {
	f := newFsDock338(t)
	var out bytes.Buffer
	if err := f.e.leaveFilesMode(f.obj, &out); err != nil {
		t.Fatalf("leaveFilesMode : %v\n%s", err, out.String())
	}
	if !strings.Contains(f.events(), "restart") {
		t.Errorf("restart attendu :\n%s", f.calls())
	}
	if strings.Contains(out.String(), "[o/N]") || strings.Contains(f.calls(), "create ") {
		t.Errorf("question ou recréation : %q\n%s", out.String(), f.calls())
	}
}

// F1 : « fichiers seulement » sur un conteneur ARRÊTÉ de définition antérieure (cl.boot=4) : mis à niveau d'abord (recréation), SANS question, AVANT le marqueur et le start.
func TestStartFilesOnlyOutdatedUpgradedFirst340(t *testing.T) {
	u := upgDocker(t, "4", false)
	old := userFilesWait
	userFilesWait = time.Second
	t.Cleanup(func() { userFilesWait = old })
	oldx := userExecReadyWait
	userExecReadyWait = 3 * time.Second
	t.Cleanup(func() { userExecReadyWait = oldx })
	_ = u.e.StartUserFilesOnly("cat", "p") // le faux n'annonce jamais « files » : l'erreur de délai est attendue, l'ordre des appels est vérifié
	b, _ := os.ReadFile(filepath.Join(u.dir, "calls.log"))
	calls := string(b)
	ic := strings.Index(calls, "create ")
	is := strings.Index(calls, "\nstart ")
	if ic < 0 || !strings.Contains(calls, "--label=cl.boot=5") {
		t.Fatalf("recréation cl.boot=5 attendue avant le démarrage :\n%s", short328(calls))
	}
	if is >= 0 && is < ic {
		t.Errorf("start avant la mise à niveau :\n%s", short328(calls))
	}
}

// F1 : définition à jour : aucune recréation. F2 : délai tenu (le faux n'annonce jamais « files ») → erreur nommée, pas de « ready ».
func TestStartFilesOnlyCurrentNoRecreateTimeout340(t *testing.T) {
	u := upgDocker(t, userBootVersion, false)
	old := userFilesWait
	userFilesWait = time.Second
	t.Cleanup(func() { userFilesWait = old })
	oldx := userExecReadyWait
	userExecReadyWait = 3 * time.Second
	t.Cleanup(func() { userExecReadyWait = oldx })
	start := time.Now()
	err := u.e.StartUserFilesOnly("cat", "p")
	if err == nil {
		t.Error("aucune erreur alors que la phase files n'est jamais atteinte")
	} else if !strings.Contains(err.Error(), "fichiers seulement") && !strings.Contains(err.Error(), "journaux") {
		t.Errorf("erreur sans cause lisible : %v", err)
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("délai non tenu : %s", d)
	}
	b, _ := os.ReadFile(filepath.Join(u.dir, "calls.log"))
	if strings.Contains(string(b), "create ") {
		t.Errorf("recréation d'un conteneur à jour :\n%s", short328(string(b)))
	}
}

// ── F6-F8, écriture après migration ──

// filesOpen340 : conteneur « fichiers seulement » (phase files) ; hsfail : le contrôle de session (has-session) échoue (125) au lieu de répondre « absente ».
func filesOpen340(t *testing.T, hsfail bool) upg327 {
	t.Helper()
	u := upgDocker(t, userBootVersion, false)
	b, err := os.ReadFile(filepath.Join(u.dir, "docker"))
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), "    case \"$*\" in\n      *\"head -c\"*)", "    case \"$*\" in\n      *\"/phase\"*) echo files ;;\n      *\"echo PRESENT\"*) [ -f \"$D/hsfail\" ] && exit 125; if [ -f \"$D/session\" ]; then echo PRESENT; else echo ABSENT; fi ;;\n      *\"head -c\"*)", 1)
	s = strings.Replace(s, `*has-session*) [ -f "$D/session" ] || exit 1 ;;`, `*has-session*) [ -f "$D/hsfail" ] && exit 125; [ -f "$D/session" ] || exit 1 ;;`, 1)
	if s == string(b) {
		t.Fatal("faux docker : branches introuvables")
	}
	_ = os.WriteFile(filepath.Join(u.dir, "docker"), []byte(s), 0o755)
	if hsfail {
		_ = os.WriteFile(filepath.Join(u.dir, "hsfail"), nil, 0o644)
	}
	return u
}

// F7 : sortie du mode fichiers = redémarrage SANS question quand l'absence de session est CERTAINE (tmux répond « absente »).
func TestOpenFilesModeSessionAbsentRestartsNoQuestion340(t *testing.T) {
	u := filesOpen340(t, false)
	_, calls, out := u.open(t, "<none>")
	if !restarted328(calls) {
		t.Errorf("redémarrage attendu :\n%s", short328(calls))
	}
	if strings.Contains(out, "[o/N]") {
		t.Errorf("question posée alors que la session est certainement absente :\n%s", out)
	}
}

// F7 : le contrôle de session lui-même échoue (doute) → question [o/N], défaut « non » : « démarrage complet non effectué », aucun redémarrage ; « o » → redémarrage.
func TestOpenFilesModeSessionDoubtAsksDefaultNo340(t *testing.T) {
	for name, input := range map[string]string{"pas d'entrée": "<none>", "n": "n\n", "vide": "\n"} {
		t.Run(name, func(t *testing.T) {
			u := filesOpen340(t, true)
			var out bytes.Buffer
			cio := CtrOpenIO{Out: &out, Start: func() []byte { return []byte(UserStartCommand("cat", "p")) }, Size: func() (int, int) { return 100, 30 }}
			if input != "<none>" {
				cio.In = bufio.NewReader(strings.NewReader(input))
			}
			_, err := u.e.OpenUserProject(u.key, "cat", "p", cio)
			b, _ := os.ReadFile(filepath.Join(u.dir, "calls.log"))
			if err == nil || !strings.Contains(err.Error(), "démarrage complet non effectué") {
				t.Errorf("refus « démarrage complet non effectué » attendu : %v", err)
			}
			if restarted328(string(b)) {
				t.Errorf("redémarré sans accord :\n%s", short328(string(b)))
			}
			if input != "<none>" && !strings.Contains(out.String(), "[o/N]") {
				t.Errorf("question [o/N] absente :\n%s", out.String())
			}
		})
	}
	u := filesOpen340(t, true)
	_, calls, _ := u.open(t, "o\n")
	if !restarted328(calls) {
		t.Errorf("« o » : redémarrage attendu :\n%s", short328(calls))
	}
}

// F8 : un échec du moteur au démarrage fichiers seulement ne rend JAMAIS son texte (message fixe).
func TestStartFilesOnlyEngineFailureFixedMessage340(t *testing.T) {
	f := newFsDock338(t)
	b, _ := os.ReadFile(filepath.Join(f.dir, "docker"))
	s := strings.Replace(string(b), `  cp) cat > "$D/cp.tar";`, `  cp) echo "CANARY-ENGINE-TEXT token=abc123" >&2; exit 1; cat > "$D/cp.tar";`, 1)
	_ = os.WriteFile(filepath.Join(f.dir, "docker"), []byte(s), 0o755)
	err := f.e.StartUserFilesOnly("cat", "p")
	if err == nil {
		t.Fatal("échec du moteur sans erreur")
	}
	if strings.Contains(err.Error(), "CANARY") || strings.Contains(err.Error(), "abc123") {
		t.Errorf("texte du moteur dans le message : %v", err)
	}
}

// F6 : deux clics simultanés → UN seul marqueur déposé, le 2e rend ok quand le conteneur est en marche.
func TestStartFilesOnlyDoubleClickOneMarker340(t *testing.T) {
	f := newFsDock338(t)
	b, _ := os.ReadFile(filepath.Join(f.dir, "docker"))
	s := string(b)
	s = strings.Replace(s, `  start) echo start >> "$D/events.log" ;;`, `  start) sleep 0.4; : > "$D/running"; echo start >> "$D/events.log" ;;`, 1)
	s = strings.Replace(s, `*cl.boot*) echo "`+userBootVersion+`|false" ;;`, `*cl.boot*) if [ -f "$D/running" ]; then echo "`+userBootVersion+`|true"; else echo "`+userBootVersion+`|false"; fi ;;`, 1)
	if s == string(b) {
		t.Fatal("faux docker : branches introuvables")
	}
	_ = os.WriteFile(filepath.Join(f.dir, "docker"), []byte(s), 0o755)
	old := userFilesWait
	userFilesWait = 5 * time.Second
	t.Cleanup(func() { userFilesWait = old })
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { errs <- f.e.StartUserFilesOnly("cat", "p") }()
	}
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Errorf("clic %d : %v", i+1, err)
		}
	}
	if n := strings.Count(f.events(), "cp-stdin"); n != 1 {
		t.Errorf("%d marqueurs déposés (un seul attendu) :\n%s", n, f.events())
	}
	if n := strings.Count(f.events(), "start"); n != 1 {
		t.Errorf("%d start (un seul attendu)", n)
	}
}

// #338 (revue) : écrire l'env.yaml migre d'abord celui de la racine ; la racine est ABSENTE après l'écriture, le contenu est dans .claude-launcher/.
func TestWriteUserEnvMigratesRootFirst338(t *testing.T) {
	f := newFsDock338(t)
	f.put(t, "env.yaml", "packages: [ancien]\n")
	if err := f.e.WriteUserEnv("cat", "p", []byte("packages: [neuf]\n")); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.read("env.yaml"); ok {
		t.Error("env.yaml toujours à la racine après l'écriture")
	}
	if b, _ := f.read(".claude-launcher/env.yaml"); b != "packages: [neuf]\n" {
		t.Errorf(".claude-launcher/env.yaml = %q", b)
	}
}

// ── #337 : WaitUserExec (le conteneur démarré est attendu avant de relire l'état) ──

// Un conteneur lent (les exec échouent d'abord) est attendu : succès dès qu'un exec aboutit.
func TestWaitUserExecWaitsForSlowContainer337(t *testing.T) {
	f := newFsDock338(t)
	b, _ := os.ReadFile(filepath.Join(f.dir, "docker"))
	s := strings.Replace(string(b), "      *) exit 0 ;;", "      true) [ -f \"$D/execok\" ] || exit 1 ;;\n      *) exit 0 ;;", 1)
	if s == string(b) {
		t.Fatal("faux docker : branche exec introuvable")
	}
	_ = os.WriteFile(filepath.Join(f.dir, "docker"), []byte(s), 0o755)
	old := userExecReadyWait
	userExecReadyWait = 10 * time.Second
	t.Cleanup(func() { userExecReadyWait = old })
	go func() {
		time.Sleep(1500 * time.Millisecond)
		_ = os.WriteFile(filepath.Join(f.dir, "execok"), nil, 0o644)
	}()
	start := time.Now()
	if err := f.e.WaitUserExec("cat", "p"); err != nil {
		t.Fatalf("WaitUserExec : %v", err)
	}
	if d := time.Since(start); d < time.Second {
		t.Errorf("rendu après %s : le conteneur lent n'a pas été attendu", d)
	}
}

// Délai dépassé : erreur nommée (le conteneur ne répond pas), sans le texte du moteur.
func TestWaitUserExecTimeoutNamedError337(t *testing.T) {
	f := newFsDock338(t)
	b, _ := os.ReadFile(filepath.Join(f.dir, "docker"))
	s := strings.Replace(string(b), "      *) exit 0 ;;", "      true) echo CANARY-ENGINE >&2; exit 1 ;;\n      *) exit 0 ;;", 1)
	_ = os.WriteFile(filepath.Join(f.dir, "docker"), []byte(s), 0o755)
	old := userExecReadyWait
	userExecReadyWait = 1500 * time.Millisecond
	t.Cleanup(func() { userExecReadyWait = old })
	start := time.Now()
	err := f.e.WaitUserExec("cat", "p")
	if err == nil || !strings.Contains(err.Error(), "ne répond pas") || strings.Contains(err.Error(), "CANARY") {
		t.Errorf("erreur nommée sans texte du moteur attendue : %v", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("délai non tenu : %s", d)
	}
}

// F10 : docker/podman, conteneur de définition antérieure : le marqueur est déposé dans le conteneur RECRÉÉ avant son premier start (sinon il démarrerait en complet).
func TestStartFilesOnlyRecreateDropsMarkerBeforeStart340F10(t *testing.T) {
	u := upgDocker(t, "4", false)
	old, oldx := userFilesWait, userExecReadyWait
	userFilesWait, userExecReadyWait = time.Second, 2*time.Second
	t.Cleanup(func() { userFilesWait, userExecReadyWait = old, oldx })
	_ = u.e.StartUserFilesOnly("cat", "p") // délai attendu (le faux n'annonce pas files)
	b, _ := os.ReadFile(filepath.Join(u.dir, "calls.log"))
	c := string(b)
	ic := strings.Index(c, "\ncreate ")
	if ic < 0 {
		ic = strings.Index(c, "create ")
	}
	im := strings.Index(c[max(ic, 0):], "cp - ")
	is := strings.Index(c[max(ic, 0):], "\nstart ")
	if ic < 0 || im < 0 {
		t.Fatalf("recréation puis dépôt du marqueur attendus :\n%s", short328(c))
	}
	if is >= 0 && is < im {
		t.Errorf("start du conteneur recréé AVANT le dépôt du marqueur :\n%s", c)
	}
}

// F8 : l'échec du `start` du moteur ne rend jamais son texte.
func TestStartRawFailureFixedMessage340F8(t *testing.T) {
	f := newFsDock338(t)
	b, _ := os.ReadFile(filepath.Join(f.dir, "docker"))
	s := strings.Replace(string(b), `  start) echo start >> "$D/events.log" ;;`, `  start) echo "CANARY-START-TEXT tcp://10.9.9.9:2376" >&2; exit 1 ;;`, 1)
	if s == string(b) {
		t.Fatal("faux docker : branche start introuvable")
	}
	_ = os.WriteFile(filepath.Join(f.dir, "docker"), []byte(s), 0o755)
	err := f.e.StartUserProject("cat", "p")
	if err == nil {
		t.Fatal("échec du start sans erreur")
	}
	if strings.Contains(err.Error(), "CANARY") || strings.Contains(err.Error(), "10.9.9.9") {
		t.Errorf("texte du moteur dans le message : %v", err)
	}
}

// F10 rollback : le dépôt du marqueur dans le conteneur recréé échoue → le nouveau est supprimé SANS -v, l'ancien reprend son nom, jamais de start du nouveau, aucun marqueur déposé.
func TestStartFilesOnlyRecreateMarkerFailureRollsBack340F10(t *testing.T) {
	u := upgDocker(t, "4", false)
	b, _ := os.ReadFile(filepath.Join(u.dir, "docker"))
	s := strings.Replace(string(b), "  exec)\n", "  cp) echo \"CANARY-CP tcp://10.5.5.5:2376\" >&2; exit 1 ;;\n  exec)\n", 1)
	if s == string(b) {
		t.Fatal("faux docker : branche exec introuvable")
	}
	_ = os.WriteFile(filepath.Join(u.dir, "docker"), []byte(s), 0o755)
	old, oldx := userFilesWait, userExecReadyWait
	userFilesWait, userExecReadyWait = time.Second, time.Second
	t.Cleanup(func() { userFilesWait, userExecReadyWait = old, oldx })
	err := u.e.StartUserFilesOnly("cat", "p")
	if err == nil {
		t.Fatal("échec du dépôt du marqueur sans erreur")
	}
	if strings.Contains(err.Error(), "CANARY") || strings.Contains(err.Error(), "10.5.5.5") {
		t.Errorf("texte du moteur dans le message : %v", err)
	}
	cb, _ := os.ReadFile(filepath.Join(u.dir, "calls.log"))
	var lines []string
	for _, l := range strings.Split(string(cb), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	idx := func(prefix string, from int) int {
		for i := from; i < len(lines); i++ {
			if strings.HasPrefix(lines[i], prefix) {
				return i
			}
		}
		return -1
	}
	ic := idx("create ", 0)
	icp := idx("cp ", ic+1)
	irm := idx("rm -f ", icp+1)
	ire := idx("rename ", irm+1)
	if ic < 0 || icp < 0 || irm < 0 || ire < 0 {
		t.Fatalf("create → cp → rm -f → rename attendus :\n%s", short328(string(cb)))
	}
	if strings.Contains(lines[irm], " -v") {
		t.Errorf("suppression du nouveau conteneur avec -v : %s", lines[irm])
	}
	if !strings.HasSuffix(lines[ire], " "+u.obj) || strings.Contains(lines[ire], u.obj+" ") && strings.HasPrefix(lines[ire], "rename "+u.obj+" ") {
		t.Errorf("l'ancien n'est pas rétabli sous le nom du projet : %s", lines[ire])
	}
	if s := idx("start ", icp+1); s >= 0 && s < irm {
		t.Errorf("start du nouveau conteneur avant le rollback :\n%s", short328(string(cb)))
	}
	if _, serr := os.Stat(filepath.Join(u.dir, "files", "cl-files-only")); serr == nil {
		t.Error("marqueur orphelin")
	}
}

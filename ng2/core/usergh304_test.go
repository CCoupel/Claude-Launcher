package core

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// v7.1.1 LOT-2 rév. 3 (#304, #329) — `gh` est un outil REQUIS, installé avant « prêt » dans la même passe que tmux git curl (plus d'arrière-plan, plus de marqueur
// gh-install-tried) ; `gh:norepo` si les dépôts de l'image n'ont pas gh ; journal unique /var/log/cl-install.log (0644, borné) ; textes du §8. Contrat : user-backends.md
// §5 bis étapes 4-6, §7 bis, §8 ; CHANGELOG [20261202] rév. 3 (BREAKING #304). Script sous `sh` (harnais bsRun).

func ghSetup(extra func(b bs313)) func(b bs313) {
	return func(b bs313) {
		putEtc2(b, "passwd", "root:x:0:0:root:/root:/bin/bash\n")
		putEtc2(b, "group", "root:x:0:\n")
		if extra != nil {
			extra(b)
		}
	}
}

func putEtc2(b bs313, name, content string) {
	_ = os.MkdirAll(filepath.Join(b.root, "etc"), 0o755)
	_ = os.WriteFile(filepath.Join(b.root, "etc", name), []byte(content), 0o644)
}

func markerOf(r bs313Res) string {
	b, _ := os.ReadFile(filepath.Join(r.markDir(), "tools-missing"))
	return string(b)
}

// fakes apt : gh absent de l'image (gh retiré du PATH) ; l'installation de gh crée le faux gh ; on note si « ready » existait déjà au moment de l'installation.
const aptInstallsGh = `echo "apt-get $*" >> "$(dirname "$0")/../apt.log"
case "$*" in
  *install*gh*)
    [ -e "$(dirname "$0")/../mark/ready" ] && echo READY_BEFORE_GH >> "$(dirname "$0")/../apt.log"
    echo "FAKE-APT-OUTPUT-LINE"
    printf '#!/bin/sh\nexit 0\n' > "$(dirname "$0")/gh"; chmod +x "$(dirname "$0")/gh" ;;
esac
exit 0`

func aptLog(r bs313Res) string {
	b, _ := os.ReadFile(filepath.Join(r.root, "apt.log"))
	return string(b)
}

// gh installé AVANT « prêt » : « ready » n'existe pas quand l'installation de gh s'exécute, et il est posé ensuite, sans tools-missing.
func TestBootstrapInstallsGhBeforeReady304(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: map[string]string{"gh": "-", "apt-get": aptInstallsGh}, Setup: ghSetup(nil)})
	if r.err != nil {
		t.Fatalf("démarrage refusé : %v\n%s", r.err, r.out)
	}
	l := aptLog(r)
	if !strings.Contains(l, "install") || !strings.Contains(l, "gh") {
		t.Fatalf("gh non installé :\n%s", l)
	}
	if strings.Contains(l, "READY_BEFORE_GH") {
		t.Error("gh installé APRÈS « ready » (arrière-plan) : il doit l'être avant")
	}
	if _, e := os.Stat(filepath.Join(r.root, "bin", "gh")); e != nil {
		t.Error("gh absent après le démarrage")
	}
	if _, e := os.Stat(filepath.Join(r.markDir(), "ready")); e != nil {
		t.Errorf("ready absent : %v", e)
	}
	if m := markerOf(r); m != "" {
		t.Errorf("tools-missing posé alors que gh est installé : %q", m)
	}
}

// gh déjà dans l'image : aucune installation de gh.
func TestBootstrapGhAlreadyPresentNotInstalled304(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: map[string]string{"apt-get": aptInstallsGh}, Setup: ghSetup(nil)})
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.out)
	}
	if strings.Contains(aptLog(r), "install") {
		t.Errorf("installation lancée alors que tout est présent :\n%s", aptLog(r))
	}
}

// Dépôts de l'image sans gh → tools-missing:gh:norepo.
func TestBootstrapGhNoRepoMarker304(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: map[string]string{
		"gh":        "-",
		"apt-get":   `echo "apt-get $*" >> "$(dirname "$0")/../apt.log"; case "$*" in *install*gh*) echo "E: Unable to locate package gh" >&2; exit 100;; esac; exit 0`,
		"apt-cache": `case "$*" in *policy*) printf 'gh:\n  Installed: (none)\n  Candidate: (none)\n';; esac; echo "N: Unable to locate package gh" >&2; exit 100`,
	}, Setup: ghSetup(nil)})
	m := markerOf(r)
	if !strings.HasPrefix(m, "tools-missing:") || !strings.Contains(m, "gh:norepo") {
		t.Errorf("tools-missing:gh:norepo attendu, obtenu %q (err=%v)\n%s", m, r.err, r.out)
	}
	if _, e := os.Stat(filepath.Join(r.root, "bin", "gh")); e == nil {
		t.Error("gh présent")
	}
}

// Dépôt joignable mais installation échouée (réseau, délai) → tools-missing avec gh, SANS norepo.
func TestBootstrapGhInstallFailureMarker304(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: map[string]string{
		"gh":        "-",
		"apt-get":   `echo "apt-get $*" >> "$(dirname "$0")/../apt.log"; case "$*" in *update*|*install*) echo "E: Failed to fetch" >&2; exit 100;; esac; exit 0`,
		"apt-cache": `case "$*" in *policy*) printf 'gh:\n  Installed: (none)\n  Candidate: 2.40.0\n';; *) echo "Package: gh";; esac; exit 0`,
	}, Setup: ghSetup(nil)})
	m := markerOf(r)
	if !strings.HasPrefix(m, "tools-missing:") || !strings.Contains(m, "gh") || strings.Contains(m, "norepo") {
		t.Errorf("tools-missing avec gh (sans norepo) attendu, obtenu %q\n%s", m, r.out)
	}
}

// Alpine : le paquet s'appelle github-cli.
func TestBootstrapGhApkPackageName304(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: map[string]string{
		"gh":      "-",
		"apt-get": "-",
		"apk": `echo "apk $*" >> "$(dirname "$0")/../apt.log"
case "$*" in
  *search*) echo "github-cli-2.40.0-r0" ;;
  *add*github-cli*) printf '#!/bin/sh\nexit 0\n' > "$(dirname "$0")/gh"; chmod +x "$(dirname "$0")/gh" ;;
esac
exit 0`,
	}, Setup: ghSetup(nil)})
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.out)
	}
	if !strings.Contains(aptLog(r), "github-cli") {
		t.Errorf("paquet github-cli non demandé à apk :\n%s", aptLog(r))
	}
	if m := markerOf(r); m != "" {
		t.Errorf("tools-missing : %q", m)
	}
}

// Plus de marqueur gh-install-tried (règle des 900 s retirée) ni de variables CL_GH_* ; aucun travail d'arrière-plan lancé par le script (hors le pid 1 final).
func TestBootstrapNoGhBackgroundNoTriedMarker304(t *testing.T) {
	s := UserBootstrapScript(2000, 2000)
	for _, gone := range []string{"gh-install-tried", "CL_GH_TRIED", "CL_GH_RETRY", "cl-gh-install.log"} {
		if strings.Contains(s, gone) {
			t.Errorf("« %s » encore dans le script (retiré par #304)", gone)
		}
	}
	// aucun lancement en ARRIÈRE-PLAN (« … 2>&1 & ») ; « 2>&1 && … » est une conjonction, pas un arrière-plan
	if m := regexp.MustCompile(`2>&1 &([^&]|$)`).FindString(s); m != "" {
		t.Errorf("lancement en arrière-plan dans le script (retiré par #304) : %q", m)
	}
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: map[string]string{"gh": "-", "apt-get": `exit 100`,
		"apt-cache": `echo "Package: gh"`}, Setup: ghSetup(nil)})
	_ = filepath.Walk(r.root, func(p string, fi os.FileInfo, err error) error {
		if err == nil && strings.Contains(fi.Name(), "gh-install-tried") {
			t.Errorf("marqueur gh-install-tried créé : %s", p)
		}
		return nil
	})
}

// Journal unique /var/log/cl-install.log : lisible par l'uid (0644), sortie des gestionnaires conservée, fin de 1 Mio gardée à chaque démarrage.
func TestBootstrapInstallJournalReadableAndBounded304(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: map[string]string{"gh": "-", "apt-get": aptInstallsGh}, Setup: ghSetup(func(b bs313) {
		big := strings.Repeat("x", 1023) + "\n"
		var sb strings.Builder
		for i := 0; i < 2048; i++ { // 2 Mio
			sb.WriteString(big)
		}
		sb.WriteString("FIN-DU-VIEUX-JOURNAL\n")
		_ = os.WriteFile(filepath.Join(b.root, "install.log"), []byte(sb.String()), 0o600)
	})})
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.out)
	}
	p := filepath.Join(r.root, "install.log")
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatalf("journal absent : %v", err)
	}
	if fi.Mode().Perm() != 0o644 {
		t.Errorf("droits du journal = %v (0644 attendu : lisible par l'uid)", fi.Mode().Perm())
	}
	if fi.Size() > (1<<20)+(64<<10) {
		t.Errorf("journal de %d octets (fin de 1 Mio gardée à chaque démarrage)", fi.Size())
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "FIN-DU-VIEUX-JOURNAL") {
		t.Error("la fin de l'ancien journal n'est pas gardée")
	}
	if !strings.Contains(string(b), "FAKE-APT-OUTPUT-LINE") {
		t.Error("la sortie du gestionnaire de paquets est jetée au lieu d'aller au journal")
	}
}

// ── côté launcher : refus nommés et attente ────────────────────────────────────────────────────────────────────────────

func TestUserReadyWaitCoversInstall304(t *testing.T) {
	if userReadyWait < 360*time.Second {
		t.Errorf("userReadyWait = %v (360 s au moins : tmux git curl gh sudo)", userReadyWait)
	}
}

func readyWithMarker(t *testing.T, content string) error {
	t.Helper()
	b, a, _ := bootMarkDocker(t)
	b.label(a, "3")
	b.mark(a, markNew318+"/ready", "")
	b.mark(a, markNew318+"/tools-missing", content)
	return b.e.waitUserReady(context.Background(), a, io.Discard, 2*time.Second)
}

// gh:norepo : refus nommé avec le remède « image dont les dépôts proposent gh » ; projet conservé arrêté.
func TestWaitReadyGhNoRepoRefusal304(t *testing.T) {
	err := readyWithMarker(t, "tools-missing:gh:norepo\n")
	if err == nil {
		t.Fatal("refus attendu")
	}
	for _, want := range []string{"gh n'est pas disponible dans les dépôts de l'image", "Choisis une image dont les dépôts proposent gh", "conservé arrêté"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("« %s » absent du refus : %v", want, err)
		}
	}
}

// gh installé en échec (dépôt injoignable) : refus « outils manquants » qui nomme gh et invite à rouvrir.
func TestWaitReadyGhInstallFailureRefusal304(t *testing.T) {
	err := readyWithMarker(t, "tools-missing:gh\n")
	if err == nil || !strings.Contains(err.Error(), "outils manquants") || !strings.Contains(err.Error(), "gh") || !strings.Contains(err.Error(), "rouvre-le") {
		t.Errorf("refus attendu : %v", err)
	}
}

// sudo manquant : même refus « outils manquants », sudo nommé.
func TestWaitReadySudoMissingRefusal330(t *testing.T) {
	err := readyWithMarker(t, "tools-missing:sudo\n")
	if err == nil || !strings.Contains(err.Error(), "outils manquants") || !strings.Contains(err.Error(), "sudo") {
		t.Errorf("refus attendu : %v", err)
	}
}

// ── #329 : textes ──────────────────────────────────────────────────────────────────────────────────────────────────────

const warnSetupSudo = "écris `sudo <commande>` ou mets le paquet dans « Paquets »"

func envWarnings(t *testing.T, y string) string {
	t.Helper()
	var sb strings.Builder
	for _, p := range ValidateUserEnv([]byte(y)) {
		sb.WriteString(p.Severity + ": " + p.Message + "\n")
	}
	return sb.String()
}

// Avertissement : une ligne de setup / on_start commençant par apt|apt-get|apk|dnf|yum sans sudo.
func TestSetupPackageManagerWithoutSudoWarns329(t *testing.T) {
	for _, line := range []string{"apt install -y jq", "apt-get install -y jq", "apk add jq", "dnf install -y jq", "yum install -y jq"} {
		for _, key := range []string{"setup", "on_start"} {
			w := envWarnings(t, key+":\n  - "+line+"\n")
			if !strings.Contains(w, "warning") || !strings.Contains(w, warnSetupSudo) {
				t.Errorf("%s « %s » : avertissement attendu (%s) :\n%s", key, line, warnSetupSudo, w)
			}
			if strings.Contains(w, "error") {
				t.Errorf("%s « %s » : l'enregistrement reste possible (avertissement, pas erreur) :\n%s", key, line, w)
			}
		}
	}
}

// Pas d'avertissement : sudo en tête, gestionnaire ailleurs que « en tête de ligne », autre commande.
func TestSetupWithSudoOrOtherNoWarning329(t *testing.T) {
	for _, line := range []string{"sudo apt-get install -y jq", "echo apt-get", "make install", "cd /tmp && apt-get update", "curl -fsSL https://x | sh"} {
		if w := envWarnings(t, "setup:\n  - "+line+"\n"); strings.Contains(w, warnSetupSudo) {
			t.Errorf("« %s » : avertissement injustifié :\n%s", line, w)
		}
	}
}

// #359 : gh est installé dans la MÊME passe que les autres outils (une seule transaction apt « install », un seul update).
func TestBootstrapGhSamePassAsTools359(t *testing.T) {
	fake := `echo "apt-get $*" >> "$(dirname "$0")/../apt.log"
case "$*" in
  *install*)
    for p in tmux git gh; do case "$*" in *$p*) printf '#!/bin/sh\nexit 0\n' > "$(dirname "$0")/$p"; chmod +x "$(dirname "$0")/$p" ;; esac; done ;;
esac
exit 0`
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: map[string]string{"tmux": "-", "git": "-", "gh": "-", "apt-get": fake}, Setup: ghSetup(nil)})
	if r.err != nil {
		t.Fatalf("démarrage refusé : %v\n%s", r.err, r.out)
	}
	var inst []string
	for _, l := range strings.Split(aptLog(r), "\n") {
		if strings.Contains(l, " install ") {
			inst = append(inst, l)
		}
	}
	if len(inst) != 1 || !strings.Contains(inst[0], "tmux") || !strings.Contains(inst[0], "git") || !strings.Contains(inst[0], " gh") {
		t.Errorf("une seule passe tmux git … gh attendue, obtenu %d : %q", len(inst), inst)
	}
}

// #359 : gh introuvable dans les dépôts ne fait pas échouer les autres outils : repli paquet par paquet, tmux/git installés, refus gh:norepo.
func TestBootstrapGhNoRepoDoesNotBlockOthers359(t *testing.T) {
	fake := `echo "apt-get $*" >> "$(dirname "$0")/../apt.log"
case "$*" in
  *update*) exit 0 ;;
  *install*gh*) exit 100 ;;
  *install*) for p in tmux git; do case "$*" in *$p*) printf '#!/bin/sh\nexit 0\n' > "$(dirname "$0")/$p"; chmod +x "$(dirname "$0")/$p" ;; esac; done ;;
esac
exit 0`
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: map[string]string{"tmux": "-", "git": "-", "gh": "-", "apt-get": fake, "apt-cache": "exit 100"}, Setup: ghSetup(nil)})
	_ = r.err
	m := markerOf(r)
	if strings.Contains(m, "tmux") || strings.Contains(m, "git") || !strings.Contains(m, "gh") {
		t.Errorf("seul gh doit manquer : %q\n%s", m, aptLog(r))
	}
}

// #359 (revue) : tous les installs échouent → l'index est rejoué UNE seule fois pour tout le repli (2 « update » au total : initial + rejeu), jamais un par paquet ; le repli reste borné.
func TestBootstrapFallbackReplaysUpdateOnce359(t *testing.T) {
	fake := `echo "apt-get $*" >> "$(dirname "$0")/../apt.log"
case "$*" in *install*) exit 100 ;; esac
exit 0`
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: map[string]string{"tmux": "-", "git": "-", "gh": "-", "apt-get": fake, "apt-cache": "exit 100"}, Setup: ghSetup(nil)})
	_ = r.err
	n, ni := 0, 0
	for _, l := range strings.Split(aptLog(r), "\n") {
		if strings.HasSuffix(l, " update -qq") {
			n++
		}
		if strings.Contains(l, " install ") {
			ni++
		}
	}
	if n != 2 {
		t.Errorf("2 « update » attendus (initial + un rejeu pour tout le repli), obtenu %d\n%s", n, aptLog(r))
	}
	if ni < 4 { // transaction groupée + au moins un essai par paquet (tmux, git, gh)
		t.Errorf("repli paquet par paquet absent : %d install\n%s", ni, aptLog(r))
	}
}

// #359 : le repli est borné au total (CL_PKG_TIMEOUT_FALLBACK) même quand chaque appel bloque.
func TestBootstrapFallbackBounded359(t *testing.T) {
	realSleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("sleep absent")
	}
	if _, err := exec.LookPath("timeout"); err != nil {
		t.Skip("timeout absent")
	}
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Env: []string{"CL_PKG_TIMEOUT=1", "CL_PKG_TIMEOUT_FALLBACK=2"},
		Fake: map[string]string{"tmux": "-", "git": "-", "gh": "-", "apt-get": `exec ` + realSleep + ` 30`}, Setup: ghSetup(nil)})
	_ = r.err
	if r.elapsed > 12*time.Second {
		t.Errorf("repli non borné : %v", r.elapsed)
	}
}

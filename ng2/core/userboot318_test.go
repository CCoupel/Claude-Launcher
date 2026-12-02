package core

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// v7.1.1 LOT-1 (#318, P1, P5) — marqueurs du démarrage (`ready`, `tools-missing`, `gh-install-tried`) et des hooks (`setup-<empreinte>`,
// `hooks.lock`) LIÉS AU CONTENEUR : dossier /var/lib/claude-launcher/ hors volume, jamais communs aux projets d'un même volume docker. Label
// `cl.boot=2` : un conteneur d'avant la v7.1.1 (sans label) est lu à l'ancien chemin /space/.claude-launcher/. Contrat : user-backends.md §5 bis
// étapes 4-6 ; CHANGELOG [20261202]. Tests `critical`. Faux docker À ÉTAT : un dossier de fichiers par conteneur ; le faux répond à `test -f`/`cat`
// d'un chemin de marqueur, au label cl.boot (inspect/ps) et au verrou des hooks.

const (
	markNew318 = "/var/lib/claude-launcher"
	markOld318 = "/space/.claude-launcher"
)

type boot318 struct {
	dir string
	e   Engine
}

// bootMarkDocker : deux conteneurs de projets du MÊME volume (cat/a et cat/b).
func bootMarkDocker(t *testing.T) (b boot318, objA, objB string) {
	t.Helper()
	unixOnly(t)
	e := Engine{rcBackend(t)}
	objA, objB = e.ObjectName("cat", "a"), e.ObjectName("cat", "b")
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "names"), []byte(objA+"\n"+objB+"\n"), 0o644)
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
D="` + dir + `"
echo "$*" >> "$D/calls.log"
C=""
for a in "$@"; do if grep -qxF -- "$a" "$D/names" 2>/dev/null; then C="$a"; break; fi; done
# chemin de marqueur cité dans la commande (nouveau ou ancien dossier) : « dossier_nom » dans le dossier du conteneur
P=""
for a in "$@"; do case "$a" in ` + markNew318 + `/*|` + markOld318 + `/*) P="$a" ;; esac; done
f() { echo "$D/ctr/$C/$(echo "$1" | tr / _)"; }
case "$1" in
  ps) for c in $(cat "$D/names"); do l=""; [ -f "$D/ctr/$c/label" ] && l=" cl.boot=$(cat "$D/ctr/$c/label")"; echo "$c cl.launcher=ng2 cl.user=github-9$l"; done ;;
  inspect)
    case "$*" in
      *cl.boot*) [ -f "$D/ctr/$C/label" ] && cat "$D/ctr/$C/label" || echo "" ;;
      *) echo github-9 ;;
    esac ;;
  logs) : ;;
  exec)
    case "$*" in
      *hooks.lock*) case "$*" in *mkdir*) echo OK ;; esac ;;
      *"echo setup-ran"*) echo "RUN $C" >> "$D/runs.log" ;;
      *'$2'*) q=""; for a in "$@"; do q="$a"; done; : > "$(f "$q")" ;;
      *"test -f"*) [ -n "$P" ] && [ -f "$(f "$P")" ] || exit 1 ;;
      *"cat "*) [ -n "$P" ] && [ -f "$(f "$P")" ] && cat "$(f "$P")" || exit 1 ;;
      *) : ;;
    esac ;;
  *) : ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, o := range []string{objA, objB} {
		_ = os.MkdirAll(filepath.Join(dir, "ctr", o), 0o755)
	}
	return boot318{dir: dir, e: e}, objA, objB
}

// mark : pose un marqueur (contenu éventuel) dans le conteneur obj, au chemin du conteneur p.
func (b boot318) mark(obj, p, content string) {
	_ = os.WriteFile(filepath.Join(b.dir, "ctr", obj, strings.ReplaceAll(p, "/", "_")), []byte(content), 0o644)
}

func (b boot318) has(obj, p string) bool {
	_, err := os.Stat(filepath.Join(b.dir, "ctr", obj, strings.ReplaceAll(p, "/", "_")))
	return err == nil
}

func (b boot318) label(obj, v string) {
	_ = os.WriteFile(filepath.Join(b.dir, "ctr", obj, "label"), []byte(v), 0o644)
}

func (b boot318) ready(t *testing.T, obj string) error {
	t.Helper()
	return b.e.waitUserReady(context.Background(), obj, io.Discard, 2*time.Second)
}

// (critical) `ready` de l'un n'est pas celui de l'autre : le projet sans `ready` propre n'est PAS prêt.
func TestReadyMarkerIsPerContainer318(t *testing.T) {
	b, a, c := bootMarkDocker(t)
	b.label(a, "2")
	b.label(c, "2")
	b.mark(a, markNew318+"/ready", "")
	if err := b.ready(t, a); err != nil {
		t.Errorf("projet a (ready posé dans son conteneur) : %v", err)
	}
	if err := b.ready(t, c); err == nil || !strings.Contains(err.Error(), "pas prêt") {
		t.Errorf("projet b : prêt alors que SEUL a a posé son marqueur (marqueur partagé) : %v", err)
	}
}

// (critical) l'ancien marqueur partagé du volume (/space/.claude-launcher/ready) ne rend pas prêt un conteneur de la v7.1.1.
func TestReadyOldSharedPathIgnoredWithLabel318(t *testing.T) {
	b, a, _ := bootMarkDocker(t)
	b.label(a, "2")
	b.mark(a, markOld318+"/ready", "") // laissé dans le volume par un autre projet
	if err := b.ready(t, a); err == nil {
		t.Error("prêt sur le seul marqueur de l'ancien dossier partagé alors que le conteneur porte cl.boot=2")
	}
}

// Conteneur d'avant la v7.1.1 (sans label cl.boot=2) : l'ancien chemin reste lu (aucune attente de 300 s à la montée de version).
func TestReadyLegacyContainerReadsOldPath318(t *testing.T) {
	b, a, _ := bootMarkDocker(t)
	b.mark(a, markOld318+"/ready", "")
	if err := b.ready(t, a); err != nil {
		t.Errorf("conteneur sans label : ancien chemin non lu : %v", err)
	}
}

// (critical) `tools-missing` de l'un est sans effet sur l'autre.
func TestToolsMissingMarkerIsPerContainer318(t *testing.T) {
	b, a, c := bootMarkDocker(t)
	for _, o := range []string{a, c} {
		b.label(o, "2")
		b.mark(o, markNew318+"/ready", "")
	}
	b.mark(a, markNew318+"/tools-missing", "tools-missing: tmux git\n")
	if err := b.ready(t, a); err == nil || !strings.Contains(err.Error(), "outils manquants") {
		t.Errorf("projet a : outils manquants attendus : %v", err)
	}
	if err := b.ready(t, c); err != nil {
		t.Errorf("projet b refusé « outils manquants » à cause du marqueur de a : %v", err)
	}
	// l'arrêt n'a visé que le conteneur de a
	calls, _ := os.ReadFile(filepath.Join(b.dir, "calls.log"))
	for _, l := range strings.Split(string(calls), "\n") {
		if strings.HasPrefix(l, "stop ") && strings.Contains(l, c) {
			t.Errorf("le conteneur de b a été arrêté : %s", l)
		}
	}
}

// P5 : marqueurs des hooks (`setup-<empreinte>`, `hooks.lock`) dans le même dossier hors volume ; un `setup` est rejoué une fois PAR CONTENEUR.
func TestHooksMarkerDirIsContainerScoped318(t *testing.T) {
	if userSetupMarkerDir != markNew318 {
		t.Fatalf("userSetupMarkerDir = %q, attendu %q (hors volume, P5)", userSetupMarkerDir, markNew318)
	}
	b, a, c := bootMarkDocker(t)
	env := EnvSpec{Setup: []string{"echo setup-ran"}}
	for _, o := range []string{a, c} {
		b.label(o, "2")
		b.e.userHooks(o, "/space/PROJETS/cat/x", env, false, io.Discard)
	}
	runs, _ := os.ReadFile(filepath.Join(b.dir, "runs.log"))
	got := strings.Fields(strings.ReplaceAll(string(runs), "RUN", ""))
	if len(got) != 2 || got[0] == got[1] {
		t.Errorf("setup rejoué une fois par conteneur attendu (a puis b), obtenu %q", strings.TrimSpace(string(runs)))
	}
	// second passage dans le même conteneur : marqueur propre → pas rejoué
	b.e.userHooks(a, "/space/PROJETS/cat/x", env, false, io.Discard)
	runs2, _ := os.ReadFile(filepath.Join(b.dir, "runs.log"))
	if string(runs2) != string(runs) {
		t.Errorf("setup rejoué dans un conteneur qui a déjà son marqueur : %q", string(runs2))
	}
	calls, _ := os.ReadFile(filepath.Join(b.dir, "calls.log"))
	if strings.Contains(string(calls), markOld318+"/hooks.lock") || strings.Contains(string(calls), markOld318+"/setup-") {
		t.Errorf("marqueurs des hooks encore écrits dans le volume partagé :\n%s", calls)
	}
}

// Script du bootstrap : plus aucun marqueur du démarrage dans le volume ; dossier hors volume ; écriture sous l'uid du traitement.
func TestBootstrapScriptMarkersOutsideVolume318(t *testing.T) {
	s := UserBootstrapScript(2000, 2000)
	if !strings.Contains(s, markNew318) {
		t.Errorf("dossier %s absent du script", markNew318)
	}
	for _, old := range []string{markOld318 + "/ready", markOld318 + "/tools-missing", markOld318 + "/gh-install-tried"} {
		if strings.Contains(s, old) {
			t.Errorf("marqueur du volume partagé encore référencé : %s", old)
		}
	}
	if strings.Contains(UserToolsGh, markOld318+"/gh-install-tried") {
		t.Error("marqueur gh-install-tried encore dans le volume partagé")
	}
	if !strings.Contains(s, "/var/log/cl-gh-install.log") {
		t.Error("journal gh à son vrai chemin /var/log/cl-gh-install.log absent")
	}
}

// Label cl.boot=2 posé à la création : docker/podman (argument) et k8s (étiquette du StatefulSet).
func TestBootLabelSetAtCreation318(t *testing.T) {
	bd := e2Docker(t, "docker")
	args, err := Engine{bd}.runArgs("cl-x", e2Proj, EnvSpec{Image: UserDefaultImage()})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(args, "\x00"), "--label=cl.boot=2\x00") {
		t.Errorf("--label=cl.boot=2 absent des arguments docker create :\n%v", args[:min(len(args), 20)])
	}
	bk := e2K8s(t)
	m, err := e2Manifest(t, bk, UserDefaultImage())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(m)
	if !strings.Contains(string(raw), `"cl.boot":"2"`) {
		t.Error(`étiquette "cl.boot":"2" absente du StatefulSet`)
	}
}

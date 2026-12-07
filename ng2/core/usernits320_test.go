package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// v7.1.1 LOT-3 (#320) — nits de la revue LOT-5. Nit 2 (repli root : `tools-missing` périmé retiré) : couvert par TestBootstrapAllToolsPresentNoMissingMarker330 et userboot318 ;
// nit 5 (commentaire tmux source-file) : un commentaire n'est pas testable (vérifié en revue) ; nit 6 : testdata/cause_arret309.js (ui/desktop) ; nits 7-8 : tests existants corrigés
// (userproject_gone_dev_test.go, usertools_bounded_dev_test.go, config_struct_test.go : plus de reste d'ébauche ni de seuil de durée).

// nit 1 : `aptupd` rend le VRAI statut de la mise à jour d'index (avant : toujours 0) — un `apt-get update` en échec n'est pas suivi d'un `install` (inutile et lent), l'index n'est
// tenté qu'une fois par phase, et les outils manquants sont nommés.
func TestAptUpdateFailureSkipsInstall320(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: map[string]string{"tmux": "-", "git": "-", "curl": "-", "gh": "-",
		"apt-get": `echo "apt-get $*" >> "$(dirname "$0")/../pm.log"; case "$*" in *update*) echo "E: Failed to fetch" >&2; exit 100;; esac; exit 0`},
		Setup: ghSetup(nil)})
	if r.err != nil {
		t.Fatalf("démarrage refusé (le launcher décide) : %v\n%s", r.err, r.out)
	}
	l := pmLog(r)
	if !strings.Contains(l, "update") {
		t.Fatalf("index non tenté :\n%s", l)
	}
	for _, line := range strings.Split(l, "\n") {
		if strings.Contains(line, " install ") {
			t.Errorf("install lancé après un update en échec : %q\n%s", line, l)
		}
	}
	m := markerOf(r)
	for _, c := range []string{"tmux", "git", "curl", "gh"} {
		if !strings.Contains(m, c) {
			t.Errorf("%s non nommé manquant : %q", c, m)
		}
	}
}

// nit 1 (suite) : update réussi → l'index n'est chargé qu'une fois pour les outils ET gh.
func TestAptUpdateSharedOnSuccess320(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: withFake(noTools, map[string]string{"apt-get": mkTools("apt-get")}), Setup: ghSetup(nil)})
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.out)
	}
	if n := strings.Count(pmLog(r), " update "); n != 1 {
		t.Errorf("%d update (1 attendu)\n%s", n, pmLog(r))
	}
}

// nit 3 : `pods "x" not found` (k8s) = conteneur disparu ; un « not found » sans pods, ou une erreur d'outil, non.
func TestIsContainerGonePodsNotFound320(t *testing.T) {
	for _, m := range []string{`Error from server (NotFound): pods "cl-ab-cat-p-0" not found`, `pods "x" not found`} {
		if !isContainerGone(m) {
			t.Errorf("%q non reconnu comme conteneur disparu", m)
		}
	}
	for _, m := range []string{"git: command not found", `configmaps "x" not found`, "file not found", "fatal: pathspec 'pods' did not match"} {
		if isContainerGone(m) {
			t.Errorf("%q pris à tort pour un conteneur disparu", m)
		}
	}
}

// nit 4 : « conteneur disparu » ne se juge que sur stderr et l'erreur d'exec — une commande qui a TOURNÉ, échoué et écrit « no such container » sur sa SORTIE STANDARD n'est jamais rejouée.
func TestRunInCtxNoReplayOnStdoutText320(t *testing.T) {
	r, _, e := ptools(t)
	oldF, oldG := goneRetryFor, goneRetryGap
	goneRetryFor, goneRetryGap = 3*time.Second, 10*time.Millisecond
	defer func() { goneRetryFor, goneRetryGap = oldF, oldG }()
	count := filepath.Join(r.dir, "n")
	script := "#!/bin/sh\n[ \"$1\" = \"-H\" ] && shift 2\ncase \"$1\" in exec) n=$(cat " + count + " 2>/dev/null || echo 0); n=$((n+1)); echo $n > " + count +
		"; echo \"no such container\"; exit 1 ;; inspect) echo true ;; *) : ;; esac\n"
	_ = os.WriteFile(filepath.Join(r.dir, "docker"), []byte(script), 0o755)
	err := e.runInCtx(t.Context(), 5*time.Second, "cl-x", "true")
	b, _ := os.ReadFile(count)
	if err == nil {
		t.Fatal("erreur attendue (la commande a échoué)")
	}
	if strings.TrimSpace(string(b)) != "1" {
		t.Errorf("commande rejouée %s fois (1 seule exécution attendue : le texte sur stdout n'est pas une disparition du conteneur)", strings.TrimSpace(string(b)))
	}
	// et le vrai cas (stderr) reste repris, borné : couvert par TestSafeWriteRetriesContainerGone / TestRunInCtx…
}

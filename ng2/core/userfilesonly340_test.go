package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// GATE LOT-4 (#340) — démarrage « fichiers seulement » du script (contrat §5 bis « Paramétrage de l'environnement du projet ») : étapes 0 à 3 (gardes du
// stockage, abandon des privilèges), phase « files », JAMAIS « ready », ni outils, ni gh, ni sudo, ni session, ni paquets, ni setup ; pid 1 sous l'uid.
// Signal : docker/podman, marqueur root /etc/cl-files-only (lu puis RETIRÉ avant toute autre action) ; k8s, CL_START_MODE=files.

func spy340() map[string]string {
	f := map[string]string{}
	for _, n := range []string{"apt-get", "apt-cache", "sudo", "tmux", "gh", "curl", "git"} {
		f[n] = `echo "` + n + ` $*" >> {ORDER}; exit 0`
	}
	return f
}

func filesRun340(t *testing.T, marker bool, extra []string, pkgs string, setup []string) (bs313Res, string) {
	t.Helper()
	r := run328{pkgs: pkgs, setup: setup, extra: extra, fakes: spy340(), onRoot: func(b bs313) {
		if marker {
			_ = os.MkdirAll(filepath.Join(b.root, "etc"), 0o755)
			_ = os.WriteFile(filepath.Join(b.root, "etc", "cl-files-only"), nil, 0o600)
		}
	}}.do(t)
	ph, _ := os.ReadFile(filepath.Join(r.markDir(), "phase"))
	return r, strings.TrimSpace(string(ph))
}

func assertFilesOnly340(t *testing.T, what string, r bs313Res, phase string) {
	t.Helper()
	if r.err != nil {
		t.Errorf("%s : le script a échoué : %v\n%s", what, r.err, r.out)
	}
	if phase != "files" {
		t.Errorf("%s : phase = %q, attendu « files »", what, phase)
	}
	if ready328(r) {
		t.Errorf("%s : « ready » posé (un démarrage fichiers seulement n'est jamais prêt)", what)
	}
	if got := orderLog328(r); len(got) != 0 {
		t.Errorf("%s : outils appelés (ni outils, ni gh, ni sudo, ni session) : %v", what, got)
	}
	if _, err := os.Stat(filepath.Join(r.root, "final.env")); err != nil {
		t.Errorf("%s : pid 1 (sleep sous l'uid) jamais atteint", what)
	}
}

// docker/podman : marqueur /etc/cl-files-only → mode fichiers, marqueur consommé (retiré), même avec paquets et setup déclarés.
func TestFilesOnlyMarkerMode340(t *testing.T) {
	r, ph := filesRun340(t, true, nil, "jq tree", []string{"echo setup > {ROOT}/setup-ran"})
	assertFilesOnly340(t, "marqueur", r, ph)
	if _, err := os.Stat(filepath.Join(r.root, "etc", "cl-files-only")); err == nil {
		t.Error("marqueur /etc/cl-files-only non retiré : le prochain démarrage resterait en mode fichiers")
	}
	if _, err := os.Stat(filepath.Join(r.root, "setup-ran")); err == nil {
		t.Error("setup exécuté en mode fichiers")
	}
	if strings.Contains(logs328(r), "paquets du projet") {
		t.Error("phase paquets jouée en mode fichiers")
	}
}

// k8s : CL_START_MODE=files (sans marqueur) → même mode ; toute autre valeur est ignorée (démarrage complet).
func TestFilesOnlyStartModeVar340(t *testing.T) {
	r, ph := filesRun340(t, false, []string{"CL_START_MODE=files"}, "", nil)
	assertFilesOnly340(t, "CL_START_MODE=files", r, ph)
	for _, v := range []string{"full", "FILES", "files ", "1", ""} {
		r, _ := filesRun340(t, false, []string{"CL_START_MODE=" + v}, "", nil)
		if !ready328(r) {
			t.Errorf("CL_START_MODE=%q : démarrage complet attendu (prêt) : %v\n%s", v, r.err, r.out)
		}
	}
}

// Sans marqueur ni variable : démarrage complet inchangé (non-régression).
func TestFilesOnlyAbsentFullStart340(t *testing.T) {
	r, ph := filesRun340(t, false, nil, "", nil)
	if !ready328(r) || ph == "files" {
		t.Errorf("démarrage complet attendu : ready=%v phase=%q err=%v", ready328(r), ph, r.err)
	}
}

// Le mode fichiers ne contourne JAMAIS les gardes du stockage (étapes 2-3) : stockage d'un autre uid → refus nommé, pas de phase « files ».
func TestFilesOnlyKeepsStorageGuards340(t *testing.T) {
	r := run328{extra: []string{"CL_START_MODE=files"}, fakes: spy340(), onRoot: func(b bs313) {
		_ = os.MkdirAll(filepath.Join(b.space, ".claude"), 0o755)
		_ = os.WriteFile(filepath.Join(b.space, ".claude", ".cl-owner"), []byte("4242:4242"), 0o644)
	}}.do(t)
	if r.err == nil {
		t.Errorf("stockage géré pour un autre uid accepté en mode fichiers :\n%s", r.out)
	}
	if ph, _ := os.ReadFile(filepath.Join(r.markDir(), "phase")); strings.TrimSpace(string(ph)) == "files" {
		t.Error("phase « files » posée malgré le refus du stockage")
	}
}

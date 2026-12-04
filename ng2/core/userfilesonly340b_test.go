package core

import (
	"archive/tar"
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

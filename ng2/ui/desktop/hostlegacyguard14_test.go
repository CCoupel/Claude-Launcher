package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

// Déplacer / supprimer un projet du poste : un ANCIEN conteneur v7 path-based en marche sur le dossier est refusé (nommément) ; arrêté : autorisé et nettoyé ;
// docker absent ou illisible : aucun conteneur à garder, autorisé (jamais de refus à tort).
func TestGardeAncienConteneurV7DeplacerSupprimer14(t *testing.T) {
	u, dir := hostStation14(t)
	id := core.UserProjectID("host", "INFRA", "alpha")
	if err := os.WriteFile(core.BackendsPath(), []byte("backends:\n  loc: {type: docker}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	blockers := func() (move, del string) {
		move = u.hostMoveEnv(id).Running(dir)
		if tg, _, _, _, ok := u.hostDeleteTarget(id, "host", "INFRA", "alpha", dir); ok && tg.Blocker != nil {
			del = tg.Blocker()
		}
		return
	}
	if runtime.GOOS == "windows" {
		t.Setenv("PATH", t.TempDir()) // aucun docker : moteur illisible
		if m, d := blockers(); m != "" || d != "" {
			t.Fatalf("docker absent : move=%q delete=%q", m, d)
		}
		return
	}
	tools := t.TempDir()
	log := filepath.Join(tools, "calls.log")
	script := "#!/bin/sh\necho \"$*\" >> " + log + "\ncase \"$1\" in\n" +
		"ps) echo abc ;;\n" +
		"inspect) echo \"/" + core.CtrName(dir) + "|$(cat " + tools + "/state)|" + dir + "\" ;;\n" +
		"*) : ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(tools, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	removed := func() bool { b, _ := os.ReadFile(log); return strings.Contains(string(b), "rm -f "+core.CtrName(dir)) }
	_ = os.WriteFile(filepath.Join(tools, "state"), []byte("running"), 0o644)
	m, d := blockers()
	if !strings.Contains(m, "ancien conteneur v7 en cours d'exécution") || !strings.Contains(d, "ancien conteneur v7 en cours d'exécution") || removed() {
		t.Fatalf("en marche : move=%q delete=%q supprimé=%v", m, d, removed())
	}
	_ = os.WriteFile(filepath.Join(tools, "state"), []byte("exited"), 0o644)
	if m, d = blockers(); m != "" || d != "" || !removed() {
		t.Fatalf("arrêté : move=%q delete=%q supprimé=%v (attendu autorisé, objet nettoyé)", m, d, removed())
	}
	t.Setenv("PATH", t.TempDir()) // docker absent : rien à garder
	if m, d = blockers(); m != "" || d != "" {
		t.Fatalf("docker absent : move=%q delete=%q", m, d)
	}
}

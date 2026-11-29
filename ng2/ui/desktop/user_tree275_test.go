package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// #275 (retour GATE) : l'arbre d'un utilisateur n'a aucun niveau « backend » ; celui de l'admin est inchangé — app.js RÉEL exécuté par node.
func TestClientArbreUtilisateurSansNiveauBackend275(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "user_tree.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

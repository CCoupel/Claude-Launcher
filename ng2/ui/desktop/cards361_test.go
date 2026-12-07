package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// #361 : les cartes du projet sélectionné suivent l'arbre (projet supprimé, état changé) — app.js RÉEL sous node.
func TestCartesSuiventArbre361(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "cards_sync361.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("cartes : %v\n%s", err, out)
	}
}

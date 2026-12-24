package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// #446 : carte Milestone (arbre milestones → lots → états → issues) — fonctions réelles de app.js sous node.
func TestClientCarteMilestoneArbre446(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "milestones446_tree.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

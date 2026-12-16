package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// #404 : fin du glisser d'un séparateur sur pointerup, pointercancel et blur — app.js RÉEL sous node.
func TestSplitDragFin404(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "split_drag404.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// #404 : Ctrl/⌘+clic sur Teamleaders est ignoré (E1) — app.js RÉEL sous node.
func TestSplitLeadersCtrlClic404(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "split_leaders404.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

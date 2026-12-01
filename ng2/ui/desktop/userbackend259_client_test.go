package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// LOT-5 (#259), R4 : alerte de 5 min non masquable et ligne d'un projet de backend injoignable / forbidden / degraded / en pause (app.js réel sous node).
// Vert depuis R3 (7c0a544).
func TestClientBackendEtat259(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "backend_state259.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

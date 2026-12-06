package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// #351 : le client classe les réponses de /api/call avant de lire le corps (jamais « Unexpected token '<' ») — app.js RÉEL sous node.
func TestTransportReponsesNonJSON351(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "transport351.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("transport : %v\n%s", err, out)
	}
}

// #351 (M2 A) : étapes de la création suivie dans la boîte « Nouveau projet ».
func TestCreationSuivie351(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "new_job351.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("création suivie : %v\n%s", err, out)
	}
}

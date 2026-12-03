package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// #328 (LOT-4) : format unique des paquets et délais du démarrage — le settings.js RÉEL est exécuté par node.
func TestClientPaquetsEtDelais328(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "packages_timeouts328.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

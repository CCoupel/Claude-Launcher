package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// #351 : transport.call du app.js RÉEL exécuté par node (source-only) — réponses non JSON classées avant json(), messages exacts du contrat
// desktop-dispatch.md « Réponses de /api/call et erreurs de transport ».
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

package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// #448 (review LOT-3, M1 et M2) : bandeau d'étapes du ⟳ conservé quand une étape finit en err (onRefresh et refreshProject de app.js RÉELS sous node).
func TestClientBandeauRefresh448(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "refresh448_band.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

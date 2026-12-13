package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// #246 (M3 B) : compteurs de limites, « + Nouveau projet » grisé, refus en une ligne — app.js RÉEL sous node.
func TestClientLimitesCompteurs246(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "limits_view246.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

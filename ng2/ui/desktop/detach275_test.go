package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// #275 cycle 2 : un onglet fermé / détaché reste masqué tant que le serveur le liste (pas de vue « ⏳ » ressuscitée par un instantané), est rétabli si le serveur
// refuse, et Ouvrir lève le masquage avant l'appel serveur. Test de COMPORTEMENT sur app.js RÉEL (node, minuteries strictes), plus de motif textuel fragile.
func TestClosedTabStaysHiddenUntilServerDrops275(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "detach_behavior.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

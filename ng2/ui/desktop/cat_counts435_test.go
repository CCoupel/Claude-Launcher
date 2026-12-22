package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// #435 (v8.2.4) : compteur « Nom (ouverts/total) » après le nom de chaque catégorie de la carte des projets — renderTree et catCounts de app.js RÉELS sous node.
func TestClientCompteurCategorie435(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "cat_counts435.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

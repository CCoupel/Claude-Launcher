package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// #344 : zone « Supprimer le projet » de l'onglet Projet — le settings.js RÉEL est exécuté par node (source-only, sans backend).
func TestZoneSupprimerProjet344(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "pj_delete344.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("zone Supprimer : %v\n%s", err, out)
	}
}

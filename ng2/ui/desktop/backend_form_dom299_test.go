package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// #299 : le DOM de la fiche d'un backend (stBackendForm) ne change pas, pour l'utilisateur comme pour l'admin, par type de backend
// (référence testdata/backend_form_dom299.golden.json ; GOLDEN=1 node testdata/backend_form_dom299.js frontend/settings.js la régénère).
func TestFicheBackendDOMInchange299(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "backend_form_dom299.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

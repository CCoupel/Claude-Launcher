package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// #275 (GATE LOT-3.2) : non-régression de l'impasse « enregistrer d'abord / déposer le kubeconfig d'abord » — le settings.js RÉEL est exécuté par node.
func TestClientBackendK8sUtilisateur275(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "user_k8s_draft.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

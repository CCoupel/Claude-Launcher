package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// #351 : classement des réponses de /api/call (contrat desktop-dispatch.md « erreurs de transport ») — app.js RÉEL sous node : messages exacts,
// sessionLost / relecture de l'arbre, jamais « Unexpected token » (spécification, complète transport351.js du développeur).
func TestTransportClassementContrat351(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "transport_classe351.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("transport : %v\n%s", err, out)
	}
}

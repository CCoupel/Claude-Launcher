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

// #287 (M4 A) : boîte « Connexion claude » du projet — settings.js RÉEL sous node, réponses de la forme du contrat.
func TestClientJetonClaudeProjet287(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "pjclaude287.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// #260 (P9) : sélection par client (navigateur) — app.js RÉEL sous node.
func TestClientSelectionParNavigateur260(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "selection_client260.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// #387 : case « Réseaux privés autorisés » par compte dans la page Comptes — settings.js RÉEL sous node.
func TestClientComptesReseauxPrives387(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "acc_private387.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// QA hotfix #387 : « Éditer en YAML » indisponible sans exception, suppressions sans confirm() natif — settings.js RÉEL sous node.
func TestClientYamlEtConfirmationsIntegrees387(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "yaml_confirm_hotfix.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

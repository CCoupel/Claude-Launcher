package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// #451 (décision CDP, option A) : la page « Défauts » porte « Modèle et effort par défaut » du compte, sur le même document que Launcher — settings.js RÉEL sous node.
func TestClientDefautsModeleEffort451(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "claude_defaults451.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// #451 : la cellule « modèle · effort » cliquable de la carte Team porte un chevron visible sans survol (découvrabilité), sans toucher à la grille.
func TestTeamCellChevron451(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("frontend", "style.css"))
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	if !strings.Contains(css, ".team .m.hot::after") || !strings.Contains(css, "▾") {
		t.Error("style.css : chevron ▾ de la cellule modèle · effort cliquable absent")
	}
}

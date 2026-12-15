package desktop

// Tests de spécification #404 (v8.2.0, LOT-3) — écran fractionné des onglets de projets : fonctions pures splitToggle / splitRects / splitPrune d'app.js,
// simulées sous node (testdata/split404.js, contrat en tête du script), comme tabs189_test.go. Maquette M1 v2 : 2 projets côte à côte, 3 = 2 + 1, 4 = 2 × 2,
// minimums 420 px par colonne et 8 lignes par vue, 4 projets au plus, Teamleaders jamais dans un groupe. Écrits avant l'implémentation (TDD).

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestSplitPures404(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "split404.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("écran fractionné : %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "OK split404") {
		t.Errorf("fin de simulation absente :\n%s", out)
	}
}

// Contrôles de présence (aide F1, infobulle, message de refus, zone par vue) : le comportement est joué par la procédure Chrome / fenêtre native.
func TestSplitFrontal404(t *testing.T) {
	app := asset(t, "app.js")
	if !strings.Contains(app, "4 projets au plus") {
		t.Error("message de refus « écran fractionné : 4 projets au plus » absent d'app.js")
	}
	if !regexp.MustCompile(`(?i)ctrl\s*\+\s*clic`).MatchString(app) {
		t.Error("« Ctrl+clic » absent d'app.js (aide F1 et infobulle de l'onglet : Ctrl+clic = écran fractionné)")
	}
	if !strings.Contains(app, "⧉") {
		t.Error("bouton « ⧉ Séparer » du groupe absent d'app.js")
	}
	if !regexp.MustCompile(`(?i)fenêtre trop petite pour`).MatchString(app) {
		t.Error("message « fenêtre trop petite pour N projets » absent d'app.js")
	}
	css := asset(t, "style.css")
	if !strings.Contains(css, "#views") {
		t.Error("zone commune #views absente de style.css (la vue seule ne doit pas régresser)")
	}
}

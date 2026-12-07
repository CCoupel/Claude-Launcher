package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// #358 : l'ouverture des réglages et le retour sur la page « projet » relisent projectSettings (pas de cache) ; jamais avec un brouillon.
func TestProjetRelitALEntree358(t *testing.T) {
	st := asset(t, "settings.js")
	for _, k := range []string{"if (stIsPj(k)) pjRefreshOnEnter();", "async function pjRefreshOnEnter()", "p.saving || pjDirty()", "ST.pj = null; ST.docs = {}"} {
		if !strings.Contains(st, k) {
			t.Errorf("%q absent", k)
		}
	}
}

// #343 (maquette M1 A) : onglet « 📁 Projet » — espace, rail à 3 pages, ancres pjf-*, Backend préféré retiré, « Éditer en YAML » dans la boîte.
func TestOngletProjet343(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "pj_tab343.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("onglet Projet : %v\n%s", err, out)
	}
}

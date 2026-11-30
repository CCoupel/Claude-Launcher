//go:build lot285

package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// LOT-3.3 cycle 2 C4 (#281), réécrit cycle 3 C9 (#285) : BALISE `lot285` à retirer par dev-frontend à la livraison de C8 (rail par espace, Pools ouvert).
// LOT-3.3 cycle 2, C4 (#281) : le rail et les pages de l'espace utilisateur suivent la règle « configuration de l'admin filtrée » (§7 bis).
// ROUGE ATTENDU tant que C3 n'est pas livré ; balise `lot281c2` à retirer avec celles de userconf281_test.go. user_k8s275_test.go et
// testdata/user_github.js (fichiers de dev) ne sont PAS remplacés : l'équipe frontend les adapte (la page Launcher n'y est plus « boîte GitHub seule »).
func TestClientConfigFiltreeUtilisateur281(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "user_conf_filter281.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

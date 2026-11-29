package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// #275 (retour GATE) : l'arbre d'un utilisateur n'a aucun niveau « backend » ; celui de l'admin est inchangé — app.js RÉEL exécuté par node.
func TestClientArbreUtilisateurSansNiveauBackend275(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "user_tree.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// #275 : aucun substitut — l'utilisateur réutilise `newProject`, `renderCards` et `stPageProjet`, jamais une version réduite.
func TestAucunSubstitutUtilisateur275(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("frontend", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	sets, err := os.ReadFile(filepath.Join("frontend", "settings.js"))
	if err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"function newUserProject", "function renderUserCard", "function pjUserTail"} {
		if strings.Contains(string(b)+string(sets), sub) {
			t.Errorf("%s : substitut d'un composant de l'admin (réutiliser newProject, renderCards, stPageProjet)", sub)
		}
	}
}

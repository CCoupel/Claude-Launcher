package desktop

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// LOT-1.3 (#298) — mode serveur : aucune lecture directe de la racine des projets par les fichiers d'instance d'identité. Carte, équipe et arbre passent par
// l'interface fichiers (Engine.Files()). Garde de non-régression sur le source (go/parser) : appels interdits dans les fichiers user*.go et spaces.go.
func TestNoRoot298AucuneLectureDirecteDeLaRacineEnModeServeur(t *testing.T) {
	forbidden := map[string]bool{"core.ScanTree": true, "core.ReadTeammates": true, "core.ReadState": true, "core.ReadGitInfo": true, "core.GitInfoOf": true}
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		n := e.Name()
		if strings.HasSuffix(n, "_test.go") || !strings.HasSuffix(n, ".go") || !(strings.HasPrefix(n, "user") || n == "spaces.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), n, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(x ast.Node) bool {
			if c, ok := x.(*ast.CallExpr); ok {
				if s, ok := c.Fun.(*ast.SelectorExpr); ok {
					if id, ok := s.X.(*ast.Ident); ok && forbidden[id.Name+"."+s.Sel.Name] {
						t.Errorf("%s : %s.%s : lecture directe de la racine en mode serveur (passer par Engine.Files())", n, id.Name, s.Sel.Name)
					}
				}
			}
			return true
		})
	}
}

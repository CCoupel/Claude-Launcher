package desktop

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"testing"
)

// LOT-1.2 (#297) — parité admin = utilisateur (contrat v8 §1.3, §11) : UNE implémentation des méthodes de projet, derrière l'instance de l'identité.
// L'App (coque) ne garde que fenêtre, hub, serveur web et méthodes `server` ; aucune branche admin dans la gestion de projet.

// parity297ProjectMethods : méthodes de gestion de projet et de backend, communes à toutes les identités (contrat §11).
var parity297ProjectMethods = []string{"projectSettings", "projectApply", "teamAgentSet", "projectPurge", "projectMoveInfo", "projectMoveResume", "projectMoveAbort",
	"envTrustInfo", "envTrustAnswer", "backendStates", "backendCompanionRecreate", "open", "close", "cardsFor"}

// parity297AppCases : étiquettes `case "<méthode>"` de (*App).dispatch (app.go), lues dans le source.
func parity297AppCases(t *testing.T) map[string]bool {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "app.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Name.Name != "dispatch" || fd.Recv == nil || fd.Body == nil {
			continue
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			if cc, ok := n.(*ast.CaseClause); ok {
				for _, e := range cc.List {
					if bl, ok := e.(*ast.BasicLit); ok && bl.Kind == token.STRING {
						if s, err := strconv.Unquote(bl.Value); err == nil {
							out[s] = true
						}
					}
				}
			}
			return true
		})
		return out
	}
	t.Fatal("(*App).dispatch introuvable dans app.go")
	return nil
}

func TestParite297AucuneImplementationAdminDesMethodesDeProjet(t *testing.T) {
	cases := parity297AppCases(t)
	for _, m := range parity297ProjectMethods {
		if cases[m] {
			t.Errorf("(*App).dispatch traite encore « %s » : la gestion de projet n'a qu'une implémentation, celle de l'instance de l'identité", m)
		}
	}
}

func TestParite297MethodesCommunesEtMethodesServeur(t *testing.T) {
	for _, m := range parity297ProjectMethods {
		if !userMethods[m] {
			t.Errorf("« %s » absente de la table commune des méthodes (userMethods) : elle doit valoir pour toute identité (§11)", m)
		}
	}
	for _, m := range []string{"userList", "execApply"} { // `server` : jamais dans la table commune ; execApply : retirée (§11)
		if userMethods[m] {
			t.Errorf("« %s » dans la table commune : méthode réservée à la capacité server (ou retirée)", m)
		}
	}
	if parity297AppCases(t)["execApply"] {
		t.Error("execApply est toujours traitée : elle est retirée en v8 (§11)")
	}
}

// Une instance par identité : l'admin reçoit les mêmes champs d'état que l'utilisateur (`space`), pas la réponse de l'App.
func TestParite297AdminRecoitLEspaceDeSonIdentite(t *testing.T) {
	s := sp255Server(t)
	for _, who := range []string{"alice", "ccoupel"} {
		r := sp255Result(t, sp255Call(t, s, who, "clientInfo", `{}`))
		if _, ok := r["space"]; !ok {
			t.Errorf("%s : clientInfo sans « space » (instance d'identité) : %v", who, r)
		}
	}
}

package desktop

import (
	"os"
	"testing"

	"claude-launcher-ng2/core"
)

// Garde de non-régression (la panne exacte — sonde en échec AVANT toute sonde réussie — n'est pas reproductible de façon déterministe avec le faux docker :
// la création elle-même lit les objets). Arbre qui clignote : un projet fraîchement créé reste dans l'arbre quand la lecture des objets du backend échoue juste après (il n'avait aucune
// trace : la ligne disparaissait, puis revenait à la sonde suivante). Sa trace est rangée dès la création.
func TestCreatedProjectSurvivesFailingProbe(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	sp, _ := core.NewIdentity("github-1111")
	if ts, _ := sp.LoadTraces(); len(ts) != 1 || ts[0].Project != "proj" {
		t.Fatalf("trace du projet créé absente : %v", ts)
	}
	if err := os.WriteFile(u.state+".psfail", nil, 0o644); err != nil { // la lecture des objets du backend échoue
		t.Fatal(err)
	}
	defer os.Remove(u.state + ".psfail")
	res := u.do(t, "alice", "init", map[string]any{})
	st, _ := res["state"].(map[string]any)
	rows, _ := st["rows"].([]any)
	found := false
	for _, r := range rows {
		if m, _ := r.(map[string]any); m["name"] == "proj" {
			found = true
		}
	}
	if !found {
		t.Errorf("le projet neuf disparaît de l'arbre quand la sonde échoue : %v", rows)
	}
}

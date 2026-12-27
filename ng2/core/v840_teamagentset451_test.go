package core

import "testing"

// #451 T15 (LOT-5, v8.4.0, décision P6) — contracts/desktop-dispatch.md « v8.4.0 — réglage modèle/effort des teammates
// en accès web » et auth.md §4 : teamAgentSet est de la classe « Projets et backends » (comme projectApply) ; il n'est
// plus dans access.deny, dans aucun mode, pour aucun rôle.
func TestTeamAgentSetClassProject451(t *testing.T) {
	t.Parallel()
	if c, ok := ClassOf("teamAgentSet"); !ok || c != ClassProject {
		t.Fatalf("ClassOf(teamAgentSet) = %v (connu : %v), attendu ClassProject", c, ok)
	}
	if c, _ := ClassOf("projectApply"); c != ClassProject {
		t.Fatalf("référence projectApply : %v", c)
	}
	admin, user := &Principal{Login: "a", Role: RoleAdmin}, &Principal{Login: "u", Role: RoleUser}
	for name, ai := range map[string]AccessInfo{
		"proxy admin": AccessFor(AccessProxy, admin), "proxy user": AccessFor(AccessProxy, user),
		"proxy sans identité": AccessFor(AccessProxy, nil), "none": AccessFor(AccessNone, nil),
	} {
		for _, d := range ai.Deny {
			if d == "teamAgentSet" {
				t.Errorf("%s : access.deny contient teamAgentSet : %v", name, ai.Deny)
			}
		}
	}
	// les autres méthodes du mode proxy restent refusées (périmètre de P6 : teamAgentSet seul)
	ai := AccessFor(AccessProxy, user)
	for _, m := range []string{"quit", "webUIOpen", "webUIRegen", "secretReveal"} {
		found := false
		for _, d := range ai.Deny {
			found = found || d == m
		}
		if !found {
			t.Errorf("%s n'est plus refusé en mode proxy", m)
		}
	}
}

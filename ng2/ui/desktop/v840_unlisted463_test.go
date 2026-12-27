package desktop

import (
	"testing"

	"claude-launcher-ng2/core"
)

// #463 (LOT-5 complément, v8.4.0) — limits.unlisted : les projets comptés « en marche » sans ligne `kind:"project"` dans
// rows. Invariant du contrat : limits.running = nombre de rows[] avec running:true + limits.unlisted. Un projet sans
// catégorie ne peut pas exister (identifiant backend/catégorie/nom) : le seul reste réel est un onglet ou un démarrage
// réservé d'un projet absent de la découverte. Test unitaire de userSpace (le harnais HTTP tourne en sous-processus).

func unlistedSpace463(disc ...core.UserProject) *userSpace {
	u := &userSpace{}
	u.proj.disc = map[string]*userDisc{"d": {projects: disc, loaded: true}}
	return u
}

func rowFor463(id string) userRow { return userRow{Row: Row{Kind: "project", Path: id}} }

func TestSetUnlistedCountsRunningWithoutRow463(t *testing.T) {
	a := core.UserProject{Backend: "d", Category: "cat", Project: "a", Running: true}
	u := unlistedSpace463(a)
	u.startRes = map[string]int{"d/cat/ghost1": 1, "d/cat/ghost2": 2, "d/cat/a": 1} // a est découvert (déjà compté une fois)
	rows := []userRow{rowFor463("d/cat/a")}
	l := &LimitsView{}
	u.setUnlisted(l, rows)
	if l.Unlisted != 2 {
		t.Fatalf("unlisted = %d, attendu 2 (ghost1, ghost2 : démarrage réservé sans ligne)", l.Unlisted)
	}
	// invariant : total en marche = lignes running + unlisted
	_, run := u.usageOf(false, false, true)
	if len(run) != 3 || len(run) != 1+l.Unlisted {
		t.Errorf("total = %d, 1 ligne running + unlisted %d", len(run), l.Unlisted)
	}
}

// Un projet réservé qui a sa ligne n'est pas « non listé » ; sans rien en marche hors arbre : 0 (champ omis du JSON).
func TestSetUnlistedZeroWhenAllListed463(t *testing.T) {
	a := core.UserProject{Backend: "d", Category: "cat", Project: "a", Running: true}
	u := unlistedSpace463(a)
	u.startRes = map[string]int{"d/cat/b": 1}
	l := &LimitsView{Unlisted: 7} // valeur périmée : doit être recalculée
	u.setUnlisted(l, []userRow{rowFor463("d/cat/a"), rowFor463("d/cat/b")})
	if l.Unlisted != 0 {
		t.Errorf("unlisted = %d, attendu 0 (tous les projets en marche ont une ligne)", l.Unlisted)
	}
	u.setUnlisted(nil, nil) // pas de limites : sans effet, sans panique
}

// Une ligne d'un autre type (catégorie, backend) ne « liste » pas un projet du même chemin.
func TestSetUnlistedOnlyProjectRowsCount463(t *testing.T) {
	u := unlistedSpace463()
	u.startRes = map[string]int{"d/cat/x": 1}
	l := &LimitsView{}
	u.setUnlisted(l, []userRow{{Row: Row{Kind: "category", Path: "d/cat/x"}}})
	if l.Unlisted != 1 {
		t.Errorf("unlisted = %d, attendu 1 : une ligne de catégorie ne liste pas le projet", l.Unlisted)
	}
}

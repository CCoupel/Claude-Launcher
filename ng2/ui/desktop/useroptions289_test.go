package desktop

import (
	"fmt"
	"testing"

	"claude-launcher-ng2/core"
)

// #289 : l'admin a la MÊME zone d'options de projet que toute identité (mêmes méthodes projectSettings / projectApply, de l'instance de SON identité).
func TestOptions289AdminMemesMethodesDeProjet(t *testing.T) {
	u := ut4Start(t)
	sp255Gh(t, map[string]int64{"alice": 1111, "ccoupel": 3333})
	u.twoBackends(t, "github-1111", "d")
	u.twoBackends(t, "github-3333", "d")
	for _, who := range []string{"alice", "ccoupel"} {
		if r := u.mk(t, who, "d", "cat", "proj"); r["ok"] == false || r["error"] != nil {
			t.Fatalf("create %s : %v", who, r)
		}
	}
	ref := u.do(t, "alice", "projectSettings", map[string]any{"path": "d/cat/proj"})
	got := u.do(t, "ccoupel", "projectSettings", map[string]any{"path": "d/cat/proj"})
	if ref["error"] != nil || got["error"] != nil {
		t.Fatalf("projectSettings : user %v / admin %v", ref["error"], got["error"])
	}
	if len(keys(got)) < 5 {
		t.Fatalf("réponse de l admin trop pauvre : %v", got)
	}
	if fmt.Sprint(keys(ref)) != fmt.Sprint(keys(got)) {
		t.Errorf("zone d'options de l'admin ≠ celle de l'utilisateur :\n user %v\n admin %v", keys(ref), keys(got))
	}
	for _, k := range []string{"podOptions", "resources", "backends", "images"} {
		if _, ok := ref[k]; ok {
			if _, ok2 := got[k]; !ok2 {
				t.Errorf("champ %q absent chez l'admin", k)
			}
		}
	}
	// écriture : même méthode, même effet sur le projet de SON identité
	ap := u.do(t, "ccoupel", "projectApply", map[string]any{"path": "d/cat/proj", "color": "5"})
	if ap["error"] != nil || ap["ok"] == false {
		t.Errorf("projectApply de l'admin : %v", ap)
	}
}

// v8 : space.administration vaut vrai pour l'identité qui a la capacité Administration (l'admin), faux pour les autres ; « admin » reste faux pour tous (pas d'instance « admin »).
func TestSpaceAdministrationExposee297(t *testing.T) {
	adm := &userSpace{sp: core.Identity{ID: "github-3", Caps: core.AdminCaps}}
	usr := &userSpace{sp: core.Identity{ID: "github-4"}}
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	if i := adm.info(); i["administration"] != true || i["admin"] != false {
		t.Errorf("admin : %v", i)
	}
	if i := usr.info(); i["administration"] != false || i["admin"] != false {
		t.Errorf("utilisateur : %v", i)
	}
}

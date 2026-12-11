package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"claude-launcher-ng2/core"
)

// #130/#131 sur l'instance du poste : la sélection rend la carte DU projet choisi (jamais celle d'un autre), tout de suite, et aucun évènement
// « cards » d'un projet quitté n'est émis après une sélection rapide alternée.
func TestSelectionServieParLInstance131(t *testing.T) {
	sandbox(t, "", "alpha")
	core.ResetStationForTest()
	t.Cleanup(core.ResetStationForTest)
	base := t.TempDir()
	t.Setenv("CL_ROOT_BASE", base)
	t.Setenv(core.IdentityVar, "local-admin")
	ids := []string{}
	for _, n := range []string{"alpha", "beta"} {
		if err := os.MkdirAll(filepath.Join(base, "local-admin", "PROJETS", "INFRA", n), 0o755); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, core.UserProjectID("host", "INFRA", n))
	}
	var r recorder
	a := newApp(t, r.emit)
	for i := 0; i < 3; i++ {
		for _, id := range ids {
			res, err := a.Dispatch("select", json.RawMessage(`{"path":`+strconv.Quote(id)+`}`))
			if err != nil {
				t.Fatal(err)
			}
			c, ok := res.(userCard)
			if !ok || c.Path != id || !c.Found || c.Backend != "host" {
				t.Fatalf("carte de %s : %#v", id, res)
			}
		}
	}
	for _, e := range r.all() {
		if e["_name"] == "cards" && e["path"] != ids[1] {
			t.Errorf("cartes d'un projet qui n'est plus sélectionné : %v", e["path"])
		}
	}
}

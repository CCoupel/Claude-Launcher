package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"claude-launcher-ng2/core"
)

// LOT-1.4b E1 — le backend LOCAL « host » du poste est découvert par l'instance de l'identité (adaptateur local, racine d'identité), jamais par un moteur.
func TestInstanceDuPosteDecouvreLeBackendHost(t *testing.T) {
	sandbox(t, "", "alpha")
	core.ResetStationForTest()
	t.Cleanup(core.ResetStationForTest)
	base := t.TempDir()
	t.Setenv("CL_ROOT_BASE", base)
	t.Setenv(core.IdentityVar, "local-admin")
	for _, d := range []string{"INFRA/alpha", "INFRA/beta", "AUTRE/gamma"} {
		if err := os.MkdirAll(filepath.Join(base, "local-admin", "PROJETS", filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var h spaceHub
	u := h.get(core.StationIdentity(), "")
	disc, _ := u.discover(true)
	d := disc["host"]
	if d == nil || d.err != nil || len(d.projects) != 3 {
		t.Fatalf("host : %+v", d)
	}
	got := map[string]bool{}
	for _, p := range d.projects {
		if p.Backend != "host" {
			t.Errorf("backend %q", p.Backend)
		}
		got[p.Category+"/"+p.Project] = true
	}
	for _, w := range []string{"INFRA/alpha", "INFRA/beta", "AUTRE/gamma"} {
		if !got[w] {
			t.Errorf("projet %s absent : %v", w, got)
		}
	}
}

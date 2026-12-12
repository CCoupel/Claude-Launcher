package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"claude-launcher-ng2/core"
)

// LOT-1.4b E2 — l'état de la fenêtre native = instance de l'identité du poste (rows des projets de l'hôte) + champs de la coque (sélection, racines, versions).
func TestEtatNatifVientDeLInstanceEtDeLaCoque(t *testing.T) {
	sandbox(t, "", "alpha")
	core.ResetStationForTest()
	t.Cleanup(core.ResetStationForTest)
	base := t.TempDir()
	t.Setenv("CL_ROOT_BASE", base)
	t.Setenv(core.IdentityVar, "local-admin")
	if err := os.MkdirAll(filepath.Join(base, "local-admin", "PROJETS", "INFRA", "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := newApp(t, (&recorder{}).emit)
	a.mu.Lock()
	a.sel = "host:INFRA/alpha"
	a.mu.Unlock()
	a.local.get(core.StationIdentity(), "").discover(true)
	s := a.uiState()
	if s.Selected != "host:INFRA/alpha" || s.Version == "" || s.OS == "" || len(s.Roots) == 0 {
		t.Errorf("champs de la coque absents : sel=%q version=%q os=%q roots=%v", s.Selected, s.Version, s.OS, s.Roots)
	}
	found := false
	for _, r := range s.Rows {
		found = found || (r.Kind == "project" && r.Name == "alpha")
	}
	if !found {
		t.Errorf("le projet de l'hôte n'est pas dans les rows de l'instance : %+v", s.Rows)
	}
}

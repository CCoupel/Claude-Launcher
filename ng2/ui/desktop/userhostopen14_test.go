package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// LOT-1.4b E3 — un projet du backend LOCAL « host » s'ouvre par l'instance de l'identité du poste : onglet unique (projTerm), session tmux locale dédiée (même nom que celui de la coque),
// démarrage tapé, puis détachement (la session continue).
func TestInstanceOuvreUnProjetDeLHote(t *testing.T) {
	sandbox(t, "", "alpha")
	fakeClaudeSession214(t)
	core.ResetStationForTest()
	t.Cleanup(core.ResetStationForTest)
	base := t.TempDir()
	t.Setenv("CL_ROOT_BASE", base)
	t.Setenv(core.IdentityVar, "local-admin")
	dir := filepath.Join(base, "local-admin", "PROJETS", "INFRA", "alpha")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var h spaceHub
	u := h.get(core.StationIdentity(), "")
	t.Cleanup(u.closeTerms)
	id := core.UserProjectID("host", "INFRA", "alpha")
	if res, err := u.openUserProject(id); err != nil || res.(map[string]any)["tab"] != id {
		t.Fatalf("open = %v %v", res, err)
	}
	until353(t, "onglet prêt", func() bool { tt := u.term(id); return tt != nil && tt.info().State == "ready" })
	sess := hostSession(dir)
	until353(t, "session tmux locale du projet", func() bool { return hostSessionAlive(deskSocket(), sess) })
	until353(t, "faux claude démarré dans la session", func() bool {
		out, _ := exec.Command("tmux", "-L", deskSocket(), "capture-pane", "-p", "-t", "="+sess+":").Output()
		return strings.Contains(string(out), "faux claude prêt")
	})
	if got := u.tabInfos(); len(got) != 1 || got[0].Path != id {
		t.Errorf("onglets = %+v", got)
	}
	// rouvrir = même onglet
	if res, _ := u.openUserProject(id); res.(map[string]any)["tab"] != id || len(u.tabInfos()) != 1 {
		t.Errorf("réouverture : %v %v", res, u.tabInfos())
	}
	if res, _ := u.detachUserTab(id); res != nil {
		_ = res
	}
	until353(t, "onglet retiré", func() bool { return u.term(id) == nil })
	if !hostSessionAlive(deskSocket(), sess) {
		t.Error("la session tmux doit survivre au détachement")
	}
	// projet inexistant : refus nommé
	if res, _ := u.openUserProject(core.UserProjectID("host", "INFRA", "absent")); res.(map[string]any)["ok"] != false {
		t.Errorf("projet absent accepté : %v", res)
	}
	_ = time.Second
}

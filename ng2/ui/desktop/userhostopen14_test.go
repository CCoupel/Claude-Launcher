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

// Garde : en mode serveur, `host` n'ouvre rien (même pour l'admin) ; un lien d'un projet vers l'extérieur de PROJETS est refusé en mode poste.
func TestHostRefuseEnModeServeurEtParLien(t *testing.T) {
	sandbox(t, "", "alpha")
	core.ResetStationForTest()
	t.Cleanup(core.ResetStationForTest)
	base := t.TempDir()
	t.Setenv("CL_ROOT_BASE", base)
	t.Setenv(core.IdentityVar, "local-admin")
	root := filepath.Join(base, "local-admin", "PROJETS", "Cat")
	other := filepath.Join(base, "github-5", "PROJETS", "Cat", "secret")
	for _, d := range []string{filepath.Join(root, "Proj"), other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(other, filepath.Join(root, "Lien")); err != nil {
		t.Skip("liens symboliques indisponibles")
	}
	var h spaceHub
	u := h.get(core.StationIdentity(), "")
	t.Cleanup(u.closeTerms)
	if res, _ := u.openUserProject("host/Cat/Lien"); res.(map[string]any)["ok"] != false {
		t.Errorf("lien vers une autre identité accepté : %v", res)
	}
	t.Setenv(core.InClusterVar, "1")
	if res, _ := u.openUserProject("host/Cat/Proj"); res.(map[string]any)["ok"] != false {
		t.Errorf("mode serveur : host/Cat/Proj accepté pour l'admin : %v", res)
	}
	if _, _, _, err := core.ParseUserProjectID("host/Cat/Proj"); err == nil {
		t.Error("mode serveur : la règle laxiste ne doit pas s'appliquer")
	}
}

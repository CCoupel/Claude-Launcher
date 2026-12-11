package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// config.conf modifié hors de l'interface : le surveillant de la fenêtre native relit la configuration et remet
// la team en page selon la nouvelle organisation, sans relance.
func TestNativeWatcherReappliesOnConfigChange(t *testing.T) {
	f := openFakeProject(t)
	win := "=" + hostSession(f.path) + ":"
	for i := 0; i < 3; i++ {
		f.tmux("split-window", "-d", "-t", win, "sh -c 'echo teammate; exec cat'")
	}
	ids := strings.Fields(f.tmux("list-panes", "-t", win, "-F", "#{pane_id}"))
	leader := ids[0]
	members := []core.TeamMember{{Name: "team-lead", Cwd: core.ClaudePath(f.path)}}
	for _, id := range ids[1:] {
		members = append(members, core.TeamMember{Name: "agent-" + id[1:], PaneID: id})
	}
	d := core.ClaudeDir() + "/teams/t1"
	_ = os.MkdirAll(d, 0o755)
	b, _ := json.Marshal(core.TeamConfig{Members: members})
	_ = os.WriteFile(d+"/config.json", b, 0o644)

	leaderRect := func() (x, w, cols float64, ok bool) {
		l := f.a.term(f.path).lastLayout()
		if l == nil {
			return
		}
		for _, p := range l.Panes {
			if p.ID == leader {
				return float64(p.X), float64(p.W), float64(l.Cols), true
			}
		}
		return
	}
	waitLeader := func(what string, pred func(x, w, cols float64) bool) {
		t.Helper()
		end := time.Now().Add(20 * time.Second)
		for time.Now().Before(end) {
			if x, w, cols, ok := leaderRect(); ok && cols > 0 && pred(x, w, cols) {
				return
			}
			time.Sleep(150 * time.Millisecond)
		}
		x, w, cols, _ := leaderRect()
		t.Fatalf("%s : leader x=%v w=%v sur %v colonnes", what, x, w, cols)
	}
	waitLeader("top", func(x, w, cols float64) bool { return w >= cols-1 }) // leader sur toute la largeur (ligne du haut)
	time.Sleep(1100 * time.Millisecond)
	if err := os.MkdirAll(filepath.Dir(core.ConfigPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(core.ConfigPath(), []byte("LAYOUT_MODE=left\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitLeader("left", func(x, w, cols float64) bool { return x == 0 && w > cols*0.3 && w < cols*0.6 })
}

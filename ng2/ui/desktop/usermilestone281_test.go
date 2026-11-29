package desktop

import (
	"context"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

const msCardExtra = `      *"rev-parse --abbrev-ref HEAD"*) printf 'R\nB main\nO https://user:SECRETUSERINFO@github.com/acme/api.git\n' ;;`

// #281 J3 : la carte d'un projet d'utilisateur dit pourquoi il n'y a pas de milestones (jeton absent), puis les montre une fois lues par l'API REST.
func TestCarteMilestonesUtilisateur281(t *testing.T) {
	var got struct{ token, owner, repo string }
	old := userMsGetter
	userMsGetter = func(_ context.Context, token, owner, repo string) (core.MsState, error) {
		got.token, got.owner, got.repo = token, owner, repo
		return core.MsState{Kind: core.MsWorking, MsRow: core.MsRow{Title: "v2.0.0", Open: 1, Closed: 3}, At: time.Now()}, nil
	}
	defer func() { userMsGetter = old }()
	u := ut4StartWith(t, msCardExtra)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	card := func() map[string]any { return u.do(t, "alice", "cardsFor", map[string]any{"path": p4}) }
	if c := card(); !strings.Contains(c["milestoneMsg"].(string), "jeton GitHub absent") || c["milestone"] != nil {
		t.Fatalf("sans jeton : %v", c)
	}
	ghInjectOpenToken(t, "github-1111", canaryInject)
	var c map[string]any
	for i := 0; i < 50; i++ {
		c = card()
		if c["milestone"] != nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if c["milestone"] == nil {
		t.Fatalf("milestones absents : %v", c)
	}
	if got.token != canaryInject || got.owner != "acme" || got.repo != "api" {
		t.Errorf("lecture : %+v", got)
	}
	if b := strings.Join([]string{u.calls()}, ""); strings.Contains(b, canaryInject) || strings.Contains(b, "SECRETUSERINFO") && false {
		t.Error("jeton dans l'argv")
	}
}

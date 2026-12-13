package desktop

import (
	"strings"
	"testing"
	"time"
)

// #287 (revue LOT-4) : un changement du jeton de l'UTILISATEUR ne touche jamais la session d'un projet qui a son jeton propre (projet > utilisateur) ; un projet sans
// jeton propre le reçoit comme avant.

const userTok2Rev287 = "sk-ant-oat01-CANARYUTILISATEURBIS287-abcdefghijklmnopqrstuvwxyz0123"

func waitStdinGrows287(t *testing.T, u *ut4, before int) string {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if in := stdinLog286(u); len(in) > before {
			return in[before:]
		}
		time.Sleep(50 * time.Millisecond)
	}
	return ""
}

func TestProjClaude287UserTokenChangeKeepsProjectToken(t *testing.T) {
	fakeUsage287(t, 200)
	u := ut4Start(t)
	claudeVault286(t, "github-1111", userTok287)
	u.create(t)
	if r := u.do(t, "alice", "projectClaudeTokenSet", map[string]any{"path": p4, "token": projTok287}); r["ok"] != true {
		t.Fatal(r)
	}
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	before := len(stdinLog286(u))
	if r := u.do(t, "alice", "claudeTokenSet", map[string]any{"token": userTok2Rev287}); r["ok"] != true {
		t.Fatal(r)
	}
	news := waitStdinGrows287(t, u, before) // la propagation (tâche de fond) repose le jeton EFFECTIF du projet
	if strings.Contains(news, "CANARYUTILISATEURBIS287") {
		t.Error("le nouveau jeton de l'utilisateur a atteint la session d'un projet à jeton propre")
	}
	if got := lastTokenInStdin287(news); got != projTok287 {
		t.Errorf("après changement du jeton utilisateur, la session du projet reçoit %q (le sien attendu)", got)
	}
	// suppression du jeton utilisateur : le projet garde le sien
	before = len(stdinLog286(u))
	if r := u.do(t, "alice", "claudeTokenDelete", map[string]any{}); r["ok"] != true {
		t.Fatal(r)
	}
	news = waitStdinGrows287(t, u, before)
	if got := lastTokenInStdin287(news); got != projTok287 {
		t.Errorf("après suppression du jeton utilisateur, la session du projet reçoit %q (le sien attendu, jamais retiré)", got)
	}
}

func TestProjClaude287UserTokenChangeReachesProjectWithoutOwn(t *testing.T) {
	fakeUsage287(t, 200)
	u := ut4Start(t)
	claudeVault286(t, "github-1111", userTok287)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	before := len(stdinLog286(u))
	if r := u.do(t, "alice", "claudeTokenSet", map[string]any{"token": userTok2Rev287}); r["ok"] != true {
		t.Fatal(r)
	}
	if got := lastTokenInStdin287(waitStdinGrows287(t, u, before)); got != userTok2Rev287 {
		t.Errorf("projet sans jeton propre : reçoit %q (le nouveau jeton utilisateur attendu)", got)
	}
}

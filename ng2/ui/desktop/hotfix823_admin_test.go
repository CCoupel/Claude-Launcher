package desktop

import (
	"testing"
)

// Hotfix v8.2.3 (test-writer) — décision 3 : « toute identité ». Une identité admin (CL_AUTH_ADMINS) ouvre ses projets d'utilisateur par le MÊME chemin
// (userOpenIO → claudeForOpenProject) : le réglage notoken doit y être respecté. Le test rejoue donc le scénario d'ouverture avec alice déclarée admin.
func TestHotfix823AdminIdentityRespectsNoToken(t *testing.T) {
	t.Setenv("CL_AUTH_ADMINS", "alice")
	fakeUsage287(t, 200)
	u := ut4Start(t)
	claudeVault286(t, "github-1111", userTok287)
	u.create(t)
	if r := noTokenSet823(t, u, "alice", p4, true); r["ok"] != true {
		t.Fatalf("projectClaudeNoTokenSet (admin) : %v", r)
	}
	clearStdin823(t, u)
	openReady823(t, u, p4)
	if got := lastTokenInStdin287(stdinLog286(u)); got != "" {
		t.Errorf("identité admin : CLAUDE_CODE_OAUTH_TOKEN transmis malgré notoken : %q", got)
	}
}

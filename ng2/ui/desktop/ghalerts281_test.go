package desktop

import (
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

func alertsOf(t *testing.T, u *ut4) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	if as, ok := usageState(t, u)["alerts"].([]any); ok {
		for _, a := range as {
			m := a.(map[string]any)
			out[m["kind"].(string)] = m
		}
	}
	return out
}

// #281 J6b : les notes d'ouverture (gh absent, jeton de la connexion absent) sont des alertes « github-… » du snapshot : orange, non cliquables.
func TestAlertesGithubGhAbsent281(t *testing.T) {
	u := ut4StartWith(t, `      *"command -v gh"*) exit 1 ;;`)
	ghInjectOpen(t, u, canaryInject)
	a := alertsOf(t, u)["github-gh"]
	if a == nil || a["color"] != "orange" || a["click"] != false || !strings.Contains(a["text"].(string), "gh") {
		t.Fatalf("alerte github-gh : %v", alertsOf(t, u))
	}
}

func TestAlertesGithubOAuthAbsent281(t *testing.T) {
	u := ut4Start(t)
	sp, _ := core.NewIdentity("github-1111")
	if err := sp.SaveSettings(core.UserSettings{GithubToken: core.GithubTokenOAuth}); err != nil {
		t.Fatal(err)
	}
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	if a := alertsOf(t, u)["github-oauth"]; a == nil || a["click"] != false {
		t.Fatalf("alerte github-oauth : %v", alertsOf(t, u))
	}
}

func TestAlerteEcheanceJetonConnexion281(t *testing.T) {
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	u := &userSpace{sp: core.Identity{ID: "github-7"}}
	if err := u.sp.SaveSettings(core.UserSettings{GithubToken: core.GithubTokenOAuth}); err != nil {
		t.Fatal(err)
	}
	u.ghOAuth.Offer("gho_OAUTHCANARY", time.Now().Add(-9*time.Hour))
	if as := u.githubAlerts(); len(as) != 0 {
		t.Fatalf("alerte sans preuve d'expiration : %+v", as)
	}
	u.ghOAuth.MarkExpired() // preuve (401 de GET /user)
	as := u.githubAlerts()
	if len(as) != 1 || as[0].Kind != "github-expire" || as[0].Color != "orange" || strings.Contains(as[0].Text, "OAUTHCANARY") {
		t.Fatalf("alertes : %+v", as)
	}
	u.ghOAuth.Offer("gho_OAUTHCANARY2", time.Now()) // nouvelle valeur : plus expiré
	if as := u.githubAlerts(); len(as) != 0 {
		t.Errorf("alerte sur un jeton neuf : %+v", as)
	}
}

// revue cycle 2 : une variable de session écartée (nom réservé) est dite — jamais en silence.
func TestAlerteVariablesEcartees281(t *testing.T) {
	u := ut4Start(t)
	sp, _ := core.NewIdentity("github-1111")
	if err := sp.SaveSettings(core.UserSettings{Conf: map[string]any{"EXTRA_ENVS": []any{"GH_HOST=x", "MON_OUTIL=1"}}}); err != nil { // écrit à la main : contourne la validation
		t.Fatal(err)
	}
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	a := alertsOf(t, u)["ctr-env"]
	if a == nil || !strings.Contains(a["text"].(string), "GH_HOST") || strings.Contains(a["text"].(string), "MON_OUTIL") {
		t.Fatalf("alerte des variables ignorées : %v", alertsOf(t, u))
	}
}

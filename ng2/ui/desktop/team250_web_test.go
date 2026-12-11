//go:build !windows

package desktop

// #250 : accès web local et distant (clientInfo, teamAgentSet en navigateur local). v8 : teamAgentSet est une méthode COMMUNE à toute identité (contrat §11) — plus de refus distant. Hors Windows : s'appuie sur web227, sess227,
// post227 et result227 (reveal227_test.go, //go:build !windows).

import (
	"testing"
)

func TestClientInfoNativeEtWebLocal250(t *testing.T) {
	a, _, _ := fix250(t)
	if res := native250(t, a, "clientInfo", map[string]any{}); res["remote"] != false {
		t.Errorf("clientInfo (fenêtre native) : %v, attendu {remote:false}", res)
	}
	srv, _ := web227(t, a, "", true)
	sess := sess227(t, srv, "")
	if sess == nil {
		t.Fatal("session web locale non obtenue")
	}
	resp, out := post227(t, srv, "", sess, "clientInfo", map[string]any{})
	if r := result227(out); resp.StatusCode != 200 || r["remote"] != false {
		t.Errorf("clientInfo (navigateur en boucle locale) : %d %s, attendu {remote:false}", resp.StatusCode, out)
	}
}

func TestClientInfoWebDistant250(t *testing.T) {
	a, _, _ := fix250(t)
	for name, c := range map[string]struct {
		public string
		strict bool
		host   string
	}{
		"adresse publique (ingress)": {"https://claude.example.org", true, "claude.example.org"},
		"hôte du réseau local":       {"", false, "192.168.1.50:8765"},
	} {
		srv, _ := web227(t, a, c.public, c.strict)
		sess := sess227(t, srv, c.host)
		if sess == nil {
			t.Fatalf("%s : session non obtenue", name)
		}
		resp, out := post227(t, srv, c.host, sess, "clientInfo", map[string]any{})
		if r := result227(out); resp.StatusCode != 200 || r["remote"] != true {
			t.Errorf("%s : clientInfo = %d %s, attendu {remote:true}", name, resp.StatusCode, out)
		}
	}
}

// ── teamAgentSet : fenêtre native et navigateur en boucle locale ──────────

func TestTeamAgentSetWebLocalAutorise250(t *testing.T) {
	a, _, proj := fix250(t)
	srv, _ := web227(t, a, "", true)
	sess := sess227(t, srv, "")
	if sess == nil {
		t.Fatal("session web locale non obtenue")
	}
	resp, out := post227(t, srv, "", sess, "teamAgentSet", set250(proj, "dev-backend", "model", "haiku"))
	if r := result227(out); resp.StatusCode != 200 || r["ok"] != true || r["model"] != "haiku" {
		t.Fatalf("teamAgentSet en boucle locale : %d %s", resp.StatusCode, out)
	}
	if got := read250(t, companion250(proj, "dev-backend")); got != "---\nmodel: haiku\n---\n" {
		t.Errorf("compagnon : %q", got)
	}
}

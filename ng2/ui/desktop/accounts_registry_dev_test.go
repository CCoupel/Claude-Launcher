package desktop

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"claude-launcher-ng2/core"
)

// Décision par requête du registre (accounts.md §4) et revokeIdentity (§2) — test du développeur LOT-1.1.
func TestAccountRegistryDecision(t *testing.T) {
	sandbox(t, "", "alpha")
	t.Cleanup(core.SetRegistryStatEveryForTest(0))
	var r recorder
	a := newApp(t, r.emit)
	pub, _ := core.ParsePublicURL("https://cl.example.org")
	auth, _ := core.ParseAuthConf("boss", "bob", "")
	reg := core.NewAccountRegistry(auth)
	w := &webBridge{app: a, subs: map[chan []byte]bool{}, strictHost: true, access: core.AccessProxy, public: &pub, auth: auth, accounts: reg, audit: core.NewAudit(t.TempDir())}
	reg.OnChange = w.revokeIdentity
	srv := httptest.NewServer(w.handler())
	defer srv.Close()
	get := func(user string) (int, string) {
		req, _ := http.NewRequest("GET", srv.URL+"/api/state", nil)
		req.Host = "cl.example.org"
		req.Header.Set("X-Forwarded-User", user)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode, resp.Header.Get("X-Launcher-Refusal")
	}
	uid, err := core.ResolveUID("carol")
	if err != nil {
		t.Fatal(err)
	}
	if c, h := get("carol"); c != 403 || h != "account-unknown" {
		t.Fatalf("inconnu : %d %q", c, h)
	}
	if _, err := reg.Request(uid, "carol", "salut", 0); err != nil {
		t.Fatal(err)
	}
	if c, h := get("carol"); c != 403 || h != "account-pending" {
		t.Fatalf("pending : %d %q", c, h)
	}
	if _, err := reg.DecideRequest("local-admin", uid, true, core.RoleUser, nil, ""); err != nil {
		t.Fatal(err)
	}
	if c, h := get("carol"); h != "" || c == 403 || c == 503 {
		t.Fatalf("actif : %d %q", c, h)
	}
	if _, err := reg.Revoke("local-admin", uid, "départ"); err != nil {
		t.Fatal(err)
	}
	if c, h := get("carol"); c != 403 || h != "account-revoked" {
		t.Fatalf("révoqué : %d %q", c, h)
	}
	if c, _ := get("bob"); c == 403 { // liste Helm : prioritaire, sans registre
		t.Fatal("bob (liste Helm) refusé")
	}
	// registre illisible : refus fermé pour les non listés, pas pour les listés
	if err := os.WriteFile(core.RegistryPath(), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, h := get("carol"); c != 503 || h != "registry" {
		t.Fatalf("illisible : %d %q", c, h)
	}
	if c, _ := get("bob"); c == 503 || c == 403 {
		t.Fatalf("listé bloqué par le registre : %d", c)
	}
}

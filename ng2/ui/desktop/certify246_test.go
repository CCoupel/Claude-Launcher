package desktop

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"claude-launcher-ng2/core"
)

// #246 / revue sécurité LOT-1 (test-writer) — identité certifiée par GET /user avec le jeton de connexion (X-Forwarded-Access-Token,
// CL_AUTH_PASS_ACCESS_TOKEN=1) : un login GitHub recyclé n'hérite pas du compte de l'ancien titulaire. Complète
// core/ghidcertify_dev_test.go (cœur) au niveau de la requête : 401 identité, jamais l'espace de l'ancien titulaire.

const (
	tokCarol  = "gho_carol0000000000000000000000000000"
	tokRecycl = "gho_recycl000000000000000000000000000"
	tokOther  = "gho_other00000000000000000000000000"
)

type cert246 struct {
	*s261web
	calls  atomic.Int32
	down   atomic.Bool
	carol  int64  // identifiant numérique du titulaire
	holder string // espace du titulaire
}

func newCert246(t *testing.T, passToken bool) *cert246 {
	t.Helper()
	if passToken {
		t.Setenv("CL_AUTH_PASS_ACCESS_TOKEN", "1")
	}
	s := newS261Web(t, "boss", "")
	c := &cert246{s261web: s}
	var id int64
	if _, err := fmt.Sscanf(strings.TrimPrefix(s.uid("carol"), "github-"), "%d", &id); err != nil {
		t.Fatal(err)
	}
	c.carol = id
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.calls.Add(1)
		if c.down.Load() {
			http.Error(w, "indisponible", http.StatusBadGateway)
			return
		}
		switch r.Header.Get("Authorization") {
		case "Bearer " + tokCarol:
			fmt.Fprintf(w, `{"id":%d,"login":"Carol"}`, c.carol)
		case "Bearer " + tokRecycl: // même login, autre compte (login recyclé)
			fmt.Fprintf(w, `{"id":%d,"login":"carol"}`, c.carol+1000)
		case "Bearer " + tokOther:
			fmt.Fprintf(w, `{"id":%d,"login":"mallory"}`, c.carol+2000)
		default:
			http.Error(w, "bad credentials", http.StatusUnauthorized)
		}
	}))
	t.Cleanup(api.Close)
	old := core.GithubUserURL
	core.GithubUserURL = api.URL
	t.Cleanup(func() { core.GithubUserURL = old })
	uid := s.uid("carol")
	c.holder = uid
	if _, err := s.reg.Request(uid, "carol", "", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.reg.DecideRequest("local-admin", uid, true, core.RoleUser, nil, ""); err != nil {
		t.Fatal(err)
	}
	return c
}

func (c *cert246) get(user, token string) *http.Response {
	r, _ := http.NewRequest("GET", c.srv.URL+"/api/state", nil)
	r.Host = c.host
	r.Header.Set("X-Forwarded-User", user)
	if token != "" {
		r.Header.Set("X-Forwarded-Access-Token", token)
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		c.t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

func (c *cert246) allowed(resp *http.Response) bool {
	return resp.StatusCode != 401 && resp.StatusCode != 403 && resp.StatusCode != 503 && resp.Header.Get("X-Launcher-Refusal") == ""
}

// Le titulaire (jeton certifié par GET /user, login insensible à la casse) entre.
func TestCertify246HolderAdmitted(t *testing.T) {
	c := newCert246(t, true)
	if resp := c.get("carol", tokCarol); !c.allowed(resp) {
		t.Errorf("titulaire refusé : %d %q", resp.StatusCode, resp.Header.Get("X-Launcher-Refusal"))
	}
	if c.calls.Load() == 0 {
		t.Error("GET /user jamais appelé : l'identité n'est pas certifiée")
	}
}

// Login recyclé : même nom, autre compte GitHub (jeton valide) → 401 identité ; l'espace de l'ancien titulaire n'est pas servi.
func TestCertify246RecycledLoginRefused(t *testing.T) {
	c := newCert246(t, true)
	if resp := c.get("carol", tokCarol); !c.allowed(resp) { // le titulaire est connu de l'index
		t.Fatalf("préparation : %d", resp.StatusCode)
	}
	resp := c.get("carol", tokRecycl)
	if resp.StatusCode != 401 {
		t.Errorf("login recyclé : %d, 401 (identité) attendu", resp.StatusCode)
	}
	// le registre n'est pas modifié : le titulaire reste actif (uid conservé : le login est désormais bloqué, ResolveUID le refuse)
	if v, _ := c.reg.Decide(c.holder, ""); v.State != core.AccountActive {
		t.Errorf("état du titulaire : %s", v.State)
	}
}

// Jeton d'un autre compte que le login annoncé : refusé (401), jamais admis sur la foi du seul en-tête de nom.
func TestCertify246TokenOfAnotherLoginRefused(t *testing.T) {
	c := newCert246(t, true)
	if resp := c.get("carol", tokOther); resp.StatusCode != 401 {
		t.Errorf("jeton d'un autre login : %d, 401 attendu", resp.StatusCode)
	}
}

// API GitHub indisponible : repli documenté sur la résolution par le nom (le titulaire n'est pas bloqué par une panne).
func TestCertify246APIDownFallsBackToName(t *testing.T) {
	c := newCert246(t, true)
	c.down.Store(true)
	if resp := c.get("carol", "gho_nouveau0000000000000000000000000000"); !c.allowed(resp) {
		t.Errorf("panne de GET /user : %d %q (repli sur le nom attendu)", resp.StatusCode, resp.Header.Get("X-Launcher-Refusal"))
	}
}

// Sans CL_AUTH_PASS_ACCESS_TOKEN, le jeton est ignoré : aucun appel à GET /user, résolution par le nom (comportement de 8.1.0.1).
func TestCertify246TokenIgnoredWithoutFlag(t *testing.T) {
	c := newCert246(t, false)
	if resp := c.get("carol", tokRecycl); !c.allowed(resp) {
		t.Errorf("sans le drapeau : %d", resp.StatusCode)
	}
	if c.calls.Load() != 0 {
		t.Errorf("%d appel(s) à GET /user sans le drapeau du chart", c.calls.Load())
	}
}

// Jeton de forme invalide ou multiple : jamais envoyé à GitHub, repli sur le nom.
func TestCertify246MalformedTokenNotSent(t *testing.T) {
	c := newCert246(t, true)
	for _, tok := range []string{"pas un jeton", "ghp_trop-court"} {
		if resp := c.get("carol", tok); !c.allowed(resp) {
			t.Errorf("jeton %q : %d", tok, resp.StatusCode)
		}
	}
	if c.calls.Load() != 0 {
		t.Errorf("%d appel(s) à GET /user avec un jeton invalide", c.calls.Load())
	}
}

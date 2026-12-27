package desktop

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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
	tokFlight = "gho_flight0000000000000000000000000000" // jeton propre au test singleflight (la mémoire de certification est globale au processus)
)

type cert246 struct {
	*s261web
	calls  atomic.Int32
	down   atomic.Bool
	quota  atomic.Int32 // statut de quota à renvoyer (403/429) ; 0 : aucun
	carol  int64        // identifiant numérique du titulaire
	holder string       // espace du titulaire
}

func newCert246(t *testing.T, passToken bool) *cert246 {
	t.Helper()
	core.ResetCertifyCacheForTest(t) // mémoire de certification globale : isolée par test (#452)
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
		if q := c.quota.Load(); q != 0 {
			http.Error(w, "rate limit exceeded", int(q))
			return
		}
		if c.down.Load() {
			http.Error(w, "indisponible", http.StatusBadGateway)
			return
		}
		switch r.Header.Get("Authorization") {
		case "Bearer " + tokCarol, "Bearer " + tokFlight:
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

// Revue LOT-2 (majeur) : un échec de GET /user n'ouvre JAMAIS l'espace d'un titulaire par la résolution du nom.
// Panne de l'API (5xx, quota) pour un login que l'index connaît → 503 fermé (jamais l'espace hérité).
func TestCertify246APIDownKnownLoginRefused503(t *testing.T) {
	c := newCert246(t, true)
	c.down.Store(true) // 502
	if resp := c.get("carol", "gho_nouveau0000000000000000000000000000"); resp.StatusCode != 503 {
		t.Errorf("panne + entrée d'index : %d, 503 attendu", resp.StatusCode)
	}
}

// Jeton refusé (401 : autorisation OAuth révoquée, déclenchable par l'attaquant) : refus 401 identité, jamais de repli, même avec une entrée d'index.
func TestCertify246TokenDeniedNoFallback(t *testing.T) {
	c := newCert246(t, true)
	if resp := c.get("carol", tokCarol); !c.allowed(resp) { // l'index connaît carol
		t.Fatalf("préparation : %d", resp.StatusCode)
	}
	if resp := c.get("carol", "gho_revoque00000000000000000000000000000"); resp.StatusCode != 401 {
		t.Errorf("jeton refusé : %d, 401 attendu", resp.StatusCode)
	}
}

// Panne de l'API pour un login que l'index ne connaît pas : rien à hériter, résolution par le nom (le compte inconnu reçoit son refus de registre,
// pas un 503/401 d'identité).
func TestCertify246APIDownUnknownLoginResolvesByName(t *testing.T) {
	c := newCert246(t, true)
	c.uid("zoe")
	if err := core.ForgetUserLogin("zoe"); err != nil { // connue de l'API de noms, absente de l'index
		t.Fatal(err)
	}
	c.down.Store(true)
	resp := c.get("zoe", "gho_nouveau0000000000000000000000000000")
	if resp.StatusCode == 401 || resp.StatusCode == 503 {
		t.Errorf("panne + login inconnu de l'index : %d (repli sur le nom attendu)", resp.StatusCode)
	}
}

// Un seul GET /user en vol pour un même jeton (singleflight).
func TestCertify246SingleFlightPerToken(t *testing.T) {
	c := newCert246(t, true)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); c.get("carol", tokFlight) }()
	}
	wg.Wait()
	if n := c.calls.Load(); n != 1 {
		t.Errorf("%d appels GET /user pour un jeton, 1 attendu", n)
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

// Quota de l'API (429, ou 403 « rate limit ») : panne, pas un refus du jeton — 503 pour un login connu, jamais 401 ni admission par le nom.
func TestCertify246QuotaIsOutageNotDenial(t *testing.T) {
	for _, st := range []int32{429, 403} {
		c := newCert246(t, true)
		c.quota.Store(st)
		if resp := c.get("carol", "gho_quota000000000000000000000000000000"); resp.StatusCode != 503 {
			t.Errorf("quota %d : %d, 503 attendu", st, resp.StatusCode)
		}
	}
}

package desktop

import (
	"net/http"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

// #278 (v8.1.0, test-writer) — page /access-request (contracts/accounts.md §4 et §6, auth.md §10, maquette M2 B) sur le vrai
// gestionnaire du mode proxy. Inscription ouverte = CL_AUTH_REGISTRATION=1 (posée avant la création du pont). Hypothèse : le
// plafond vient de CL_AUTH_MAX_PENDING et la coque ne lit pas d'autre réglage (voir handoff).

func newS278Open(t *testing.T, maxPending string) *s261web {
	t.Helper()
	t.Setenv("CL_AUTH_REGISTRATION", "1")
	if maxPending != "" {
		t.Setenv("CL_AUTH_MAX_PENDING", maxPending)
	}
	return newS261Web(t, "boss", "bob")
}

// ar : GET/POST /access-request avec les en-têtes d'un navigateur de même origine.
func (s *s261web) ar(method, user, body string, hdr map[string]string) (*http.Response, string) {
	s.t.Helper()
	r, _ := http.NewRequest(method, s.srv.URL+"/access-request", strings.NewReader(body))
	r.Host = s.host
	if user != "" {
		r.Header.Set("X-Forwarded-User", user)
	}
	r.Header.Set("Origin", "https://"+s.host)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	if method == "POST" {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range hdr {
		if v == "" {
			r.Header.Del(k)
		} else {
			r.Header.Set(k, v)
		}
	}
	resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(r)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, e := resp.Body.Read(buf)
		sb.Write(buf[:n])
		if e != nil {
			break
		}
	}
	return resp, sb.String()
}

func form(msg string) string {
	return "message=" + strings.NewReplacer("%", "%25", "&", "%26", "+", "%2B", " ", "+", "<", "%3C", ">", "%3E", "\"", "%22").Replace(msg)
}

// Inconnu : le formulaire (200) ; POST → entrée pending, 303 vers le GET, page « en attente ».
func TestAccessRequest278UnknownThenPending(t *testing.T) {
	s := newS278Open(t, "")
	resp, body := s.ar("GET", "max-durand", "", nil)
	if resp.StatusCode != 200 || !strings.Contains(body, "<form") || !strings.Contains(body, "max-durand") {
		t.Fatalf("formulaire : %d %.300s", resp.StatusCode, body)
	}
	resp, _ = s.ar("POST", "max-durand", form("Je rejoins l'équipe Atlas"), nil)
	if resp.StatusCode != 303 || !strings.HasSuffix(resp.Header.Get("Location"), "/access-request") {
		t.Fatalf("POST : %d Location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	uid := s.uid("max-durand")
	e, ok, _ := s.reg.Lookup(uid)
	if !ok || e.State != core.AccountPending || e.Message != "Je rejoins l'équipe Atlas" {
		t.Fatalf("entrée : %+v", e)
	}
	_, body = s.ar("GET", "max-durand", "", nil)
	if strings.Contains(body, "<form") || !strings.Contains(body, "Je rejoins l&#39;équipe Atlas") && !strings.Contains(body, "Je rejoins l'équipe Atlas") {
		t.Errorf("page en attente : %.400s", body)
	}
	// un second POST ne change rien (une demande par identité)
	s.ar("POST", "max-durand", form("autre message"), nil)
	if e, _, _ = s.reg.Lookup(uid); e.Message != "Je rejoins l'équipe Atlas" || len(e.History) != 1 {
		t.Errorf("second POST : %+v", e)
	}
}

// États d'accès refusés : page d'état, aucune nouvelle demande possible (pas de formulaire), motif affiché pour le refus.
func TestAccessRequest278States(t *testing.T) {
	s := newS278Open(t, "")
	uid := s.uid("max-durand")
	page := func() string { _, b := s.ar("GET", "max-durand", "", nil); return b }
	s.reg.Request(uid, "max-durand", "", 0)
	s.reg.DecideRequest("local-admin", uid, false, "", nil, "Launcher réservé à l'équipe infra")
	if b := page(); !strings.Contains(b, "refus") || !strings.Contains(b, "réservé à l") || strings.Contains(b, "<form") {
		t.Errorf("refusée : %.500s", b)
	}
	resp, _ := s.ar("POST", "max-durand", form("encore"), nil)
	if resp.StatusCode == 200 {
		t.Error("POST d'un refusé : page de succès")
	}
	if e, _, _ := s.reg.Lookup(uid); e.State != core.AccountRejected {
		t.Errorf("l'état d'un refusé a changé : %s", e.State)
	}
	s.reg.Forget("local-admin", uid)
	s.reg.Request(uid, "max-durand", "", 0)
	s.reg.DecideRequest("local-admin", uid, true, core.RoleUser, nil, "")
	s.reg.SetState("local-admin", uid, core.AccountSuspended, "")
	if b := page(); !strings.Contains(b, "suspendu") || strings.Contains(b, "<form") {
		t.Errorf("suspendu : %.500s", b)
	}
	s.reg.Revoke("local-admin", uid, "")
	if b := page(); !strings.Contains(b, "révoqu") || strings.Contains(b, "<form") {
		t.Errorf("révoqué : %.500s", b)
	}
}

// Compte actif, admin@local et comptes listés : la page renvoie vers « / » (303).
func TestAccessRequest278ActiveAndListedRedirect(t *testing.T) {
	s := newS278Open(t, "")
	uid := s.uid("max-durand")
	s.reg.Request(uid, "max-durand", "", 0)
	s.reg.DecideRequest("local-admin", uid, true, core.RoleUser, nil, "")
	for _, u := range []string{"max-durand", "bob", "boss"} {
		resp, _ := s.ar("GET", u, "", nil)
		if resp.StatusCode != 303 || strings.HasSuffix(resp.Header.Get("Location"), "/access-request") {
			t.Errorf("%s : %d Location=%q, redirection vers / attendue", u, resp.StatusCode, resp.Header.Get("Location"))
		}
	}
	resp, _ := s.ar("GET", core.LocalAdminLogin, "", nil)
	if resp.StatusCode == 200 {
		t.Error("admin@local : page de demande servie")
	}
}

// Inscription fermée : la page n'existe pas (404) ; refus sec account-<état> sur les autres routes.
func TestAccessRequest278ClosedRegistration(t *testing.T) {
	s := newS261Web(t, "boss", "") // CL_AUTH_REGISTRATION absente
	resp, _ := s.ar("GET", "max-durand", "", nil)
	if resp.StatusCode != 404 {
		t.Errorf("GET /access-request, inscription fermée : %d, 404 attendu", resp.StatusCode)
	}
	resp, _ = s.ar("POST", "max-durand", form("x"), nil)
	if resp.StatusCode != 404 {
		t.Errorf("POST, inscription fermée : %d", resp.StatusCode)
	}
	if _, ok, _ := s.reg.Lookup(s.uid("max-durand")); ok {
		t.Error("entrée créée inscription fermée")
	}
}

// Redirection des navigations, 403 pour l'API : inscription ouverte, compte sans accès.
func TestAccessRequest278NavigationRedirectsApiRefused(t *testing.T) {
	s := newS278Open(t, "")
	nav := func(path string, hdr map[string]string) *http.Response {
		r, _ := http.NewRequest("GET", s.srv.URL+path, nil)
		r.Host = s.host
		r.Header.Set("X-Forwarded-User", "max-durand")
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(r)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp
	}
	for _, p := range []string{"/", "/index.html", "/files/alpha/"} {
		resp := nav(p, map[string]string{"Sec-Fetch-Mode": "navigate", "Accept": "text/html"})
		if resp.StatusCode != 303 || !strings.HasSuffix(resp.Header.Get("Location"), "/access-request") {
			t.Errorf("navigation %s : %d %q", p, resp.StatusCode, resp.Header.Get("Location"))
		}
	}
	for _, p := range []string{"/api/events", "/api/state", "/files/alpha/x.txt"} {
		resp := nav(p, map[string]string{"Accept": "application/json"})
		if resp.StatusCode != 403 || resp.Header.Get("X-Launcher-Refusal") != "account-unknown" {
			t.Errorf("%s : %d %q, 403 account-unknown attendu", p, resp.StatusCode, resp.Header.Get("X-Launcher-Refusal"))
		}
	}
	// POST /api/call : jamais de redirection
	if resp, _ := s.req("POST", "/api/call", s.host, "max-durand", `{"method":"init","args":{}}`); resp.StatusCode != 403 {
		t.Errorf("POST /api/call : %d", resp.StatusCode)
	}
}

// Plafond maxPending : au plafond, rien n'est écrit, la page « demandes fermées » s'affiche ; une décision libère une place.
func TestAccessRequest278MaxPending(t *testing.T) {
	s := newS278Open(t, "2")
	s.pending("u1")
	s.pending("u2")
	resp, body := s.ar("POST", "max-durand", form("x"), nil)
	if resp.StatusCode == 303 && !strings.Contains(body, "ferm") {
		// redirection vers un GET qui doit afficher « fermées »
		_, body = s.ar("GET", "max-durand", "", nil)
	}
	if !strings.Contains(strings.ToLower(body), "ferm") {
		t.Errorf("page « demandes fermées » absente : %.400s", body)
	}
	if _, ok, _ := s.reg.Lookup(s.uid("max-durand")); ok {
		t.Error("entrée écrite au plafond")
	}
	found := false
	for _, l := range s.auditRows() {
		if l["method"] == "account.request" && l["ok"] == false && l["reason"] == "closed" {
			found = true
		}
	}
	if !found {
		t.Error("audit account.request ok:false reason:closed absent")
	}
	s.reg.DecideRequest("local-admin", s.uid("u1"), false, "", nil, "")
	s.ar("POST", "max-durand", form("x"), nil)
	if _, ok, _ := s.reg.Lookup(s.uid("max-durand")); !ok {
		t.Error("place libérée : demande refusée")
	}
}

// Texte brut : le message est échappé (HTML), jamais interprété ; 280 caractères au plus ; contrôles retirés.
func TestAccessRequest278MessageEscapedAndBounded(t *testing.T) {
	s := newS278Open(t, "")
	evil := `<script>alert(1)</script><img src=x onerror=alert(2)>` + strings.Repeat("é", 400)
	s.ar("POST", "max-durand", form(evil), nil)
	e, _, _ := s.reg.Lookup(s.uid("max-durand"))
	if n := len([]rune(e.Message)); n > 280 || n == 0 {
		t.Fatalf("message de %d caractères", n)
	}
	_, body := s.ar("GET", "max-durand", "", nil)
	if strings.Contains(body, "<script>alert") || strings.Contains(body, "<img src=x") {
		t.Errorf("message interprété comme HTML : %.600s", body)
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Errorf("message non échappé visiblement : %.600s", body)
	}
}

// Sécurité de la page : CSP stricte sans script inline, en-têtes, pas de donnée d'un autre compte.
func TestAccessRequest278Headers(t *testing.T) {
	s := newS278Open(t, "")
	other := s.uid("dave")
	s.reg.Request(other, "dave", "message-de-dave", 0)
	resp, body := s.ar("GET", "max-durand", "", nil)
	csp := resp.Header.Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self'", "style-src 'self'", "script-src 'self'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP %q sans %q", csp, want)
		}
	}
	if strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") {
		t.Errorf("CSP trop permissive : %q", csp)
	}
	low := strings.ToLower(body)
	if strings.Contains(low, "onclick=") || strings.Contains(low, "javascript:") {
		t.Error("gestionnaire inline dans la page")
	}
	for _, sc := range scriptTags(low) {
		if !strings.Contains(sc, "src=") {
			t.Errorf("script inline : %s", sc)
		}
	}
	for _, leak := range []string{"message-de-dave", "dave", "boss"} {
		if strings.Contains(body, leak) {
			t.Errorf("la page contient %q", leak)
		}
	}
	if resp.Header.Get("Cache-Control") == "" || !strings.Contains(resp.Header.Get("Cache-Control"), "no-store") {
		t.Errorf("Cache-Control = %q, no-store attendu", resp.Header.Get("Cache-Control"))
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("X-Content-Type-Options: nosniff absent")
	}
}

func scriptTags(html string) []string {
	var out []string
	for {
		i := strings.Index(html, "<script")
		if i < 0 {
			return out
		}
		j := strings.Index(html[i:], ">")
		if j < 0 {
			return out
		}
		out = append(out, html[i:i+j+1])
		html = html[i+j+1:]
	}
}

// POST : même origine exigée (Origin admise, Sec-Fetch-Site same-origin) ; sinon refusé et rien d'écrit.
func TestAccessRequest278PostSameOriginOnly(t *testing.T) {
	s := newS278Open(t, "")
	for name, h := range map[string]map[string]string{
		"origine étrangère": {"Origin": "https://evil.example"},
		"cross-site":        {"Sec-Fetch-Site": "cross-site"},
		"Content-Type JSON": {"Content-Type": "application/json"},
	} {
		resp, _ := s.ar("POST", "max-durand", form("x"), h)
		if resp.StatusCode == 303 || resp.StatusCode == 200 {
			t.Errorf("%s : %d accepté", name, resp.StatusCode)
		}
	}
	if _, ok, _ := s.reg.Lookup(s.uid("max-durand")); ok {
		t.Error("entrée écrite par une requête non conforme")
	}
}

// Limite de débit : 5 POST par heure et par login (6e = 429, page « trop de demandes ») ; un autre login n'est pas touché.
func TestAccessRequest278RateLimitPerLogin(t *testing.T) {
	s := newS278Open(t, "")
	var last *http.Response
	var body string
	for i := 0; i < 6; i++ {
		last, body = s.ar("POST", "max-durand", form("x"), nil)
		if i < 5 && last.StatusCode == 429 {
			t.Fatalf("429 dès le POST %d", i+1)
		}
	}
	if last.StatusCode != 429 {
		t.Fatalf("6e POST : %d, 429 attendu", last.StatusCode)
	}
	if strings.Contains(strings.ToLower(body), "<script") {
		t.Error("page 429 avec script")
	}
	if resp, _ := s.ar("POST", "autre-compte", form("x"), nil); resp.StatusCode == 429 {
		t.Error("la limite d'un login atteint un autre login")
	}
}

// Audit : account.request par le demandeur (role none), sans le message.
func TestAccessRequest278Audit(t *testing.T) {
	s := newS278Open(t, "")
	s.ar("POST", "max-durand", form("message-confidentiel"), nil)
	var n int
	for _, l := range s.auditRows() {
		if l["method"] == "account.request" {
			n++
			if l["user"] != "max-durand" || l["role"] != "none" || l["ok"] != true {
				t.Errorf("ligne account.request : %v", l)
			}
		}
		if strings.Contains(asJSON(l), "message-confidentiel") {
			t.Errorf("message dans le journal : %v", l)
		}
	}
	if n != 1 {
		t.Errorf("%d lignes account.request, 1 attendue", n)
	}
}

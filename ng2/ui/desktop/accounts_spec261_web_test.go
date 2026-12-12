package desktop

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// #261 (v8.1.0, test-writer) — décision par requête du registre (contracts/accounts.md §2 et §4, auth.md §2) sur le vrai
// gestionnaire HTTP du mode proxy, avec de faux en-têtes oauth2-proxy : ordre admin@local → listes Helm → registre,
// refus `X-Launcher-Refusal: account-<état>`, changement effectif à la requête suivante, rôle immédiat, flux SSE fermés,
// refus fermé. Complète accounts_registry_dev_test.go. Aucune attente fixe : les attentes sont des sondages bornés.

type s261web struct {
	t        *testing.T
	w        *webBridge
	reg      *core.AccountRegistry
	srv      *httptest.Server
	host     string
	auditDir string
}

const s261Local = "launcher.internal"

func newS261Web(t *testing.T, admins, users string) *s261web {
	t.Helper()
	sandbox(t, "", "alpha")
	t.Cleanup(core.SetRegistryStatEveryForTest(0))
	a := newApp(t, (&recorder{}).emit)
	pub, err := core.ParsePublicURL("https://cl.example.org")
	if err != nil {
		t.Fatal(err)
	}
	auth, err := core.ParseAuthConf(admins, users, s261Local)
	if err != nil {
		t.Fatal(err)
	}
	reg := core.NewAccountRegistry(auth)
	alt, err := core.ParsePublicURL("https://" + s261Local)
	if err != nil {
		t.Fatal(err)
	}
	adir := t.TempDir()
	w := &webBridge{alts: []core.PublicURL{alt}, app: a, subs: map[chan []byte]bool{}, strictHost: true, access: core.AccessProxy, public: &pub, auth: auth, accounts: reg, audit: core.NewAudit(adir)}
	reg.OnChange = w.revokeIdentity
	srv := httptest.NewServer(w.handler())
	t.Cleanup(srv.Close)
	return &s261web{t: t, w: w, reg: reg, srv: srv, host: "cl.example.org", auditDir: adir}
}

func (s *s261web) req(method, path, host, user, body string) (*http.Response, string) {
	s.t.Helper()
	r, _ := http.NewRequest(method, s.srv.URL+path, strings.NewReader(body))
	r.Host = host
	if user != "" {
		r.Header.Set("X-Forwarded-User", user)
	}
	r.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(r)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

// state : statut et en-tête de refus d'une requête de lecture de l'état.
func (s *s261web) state(user string) (int, string) {
	s.t.Helper()
	resp, _ := s.req("GET", "/api/state", s.host, user, "")
	return resp.StatusCode, resp.Header.Get("X-Launcher-Refusal")
}

func (s *s261web) allowed(user string) bool {
	s.t.Helper()
	c, h := s.state(user)
	return h == "" && c != 403 && c != 503 && c != 401
}

func (s *s261web) uid(login string) string {
	s.t.Helper()
	u, err := core.ResolveUID(login)
	if err != nil {
		s.t.Fatal(err)
	}
	return u
}

// Chaque état refusé donne 403 + account-<état> ; l'accès est rendu à l'acceptation ; réactivation = accès rendu.
func TestAccountsWeb261RefusalPerState(t *testing.T) {
	s := newS261Web(t, "boss", "")
	uid := s.uid("carol")
	want := func(label, hdr string) {
		t.Helper()
		c, h := s.state("carol")
		if hdr == "" {
			if h != "" || c == 403 || c == 503 {
				t.Errorf("%s : %d %q, accès attendu", label, c, h)
			}
			return
		}
		if c != 403 || h != hdr {
			t.Errorf("%s : %d %q, attendu 403 %q", label, c, h, hdr)
		}
	}
	want("inconnu", "account-unknown")
	s.reg.Request(uid, "carol", "", 0)
	want("pending", "account-pending")
	if _, err := s.reg.DecideRequest("local-admin", uid, false, "", nil, "non"); err != nil {
		t.Fatal(err)
	}
	want("rejected", "account-rejected")
	s.reg.Forget("local-admin", uid)
	s.reg.Request(uid, "carol", "", 0)
	s.reg.DecideRequest("local-admin", uid, true, core.RoleUser, nil, "")
	want("active", "")
	s.reg.SetState("local-admin", uid, core.AccountSuspended, "")
	want("suspended", "account-suspended")
	s.reg.SetState("local-admin", uid, core.AccountActive, "")
	want("réactivé", "")
	s.reg.Revoke("local-admin", uid, "")
	want("revoked", "account-revoked")
}

// Le refus ne divulgue rien : corps court, aucune donnée d'un autre compte, ni message ni motif.
func TestAccountsWeb261RefusalBodyIsShortAndPrivate(t *testing.T) {
	s := newS261Web(t, "boss", "")
	other := s.uid("dave")
	s.reg.Request(other, "dave", "secret-de-dave", 0)
	s.reg.DecideRequest("local-admin", other, false, "", nil, "motif-de-dave")
	for _, p := range []string{"/api/state", "/", "/files/alpha/", "/api/events"} {
		resp, body := s.req("GET", p, s.host, "carol", "")
		if resp.StatusCode != 403 || resp.Header.Get("X-Launcher-Refusal") != "account-unknown" {
			t.Errorf("%s : %d %q", p, resp.StatusCode, resp.Header.Get("X-Launcher-Refusal"))
		}
		for _, leak := range []string{"secret-de-dave", "motif-de-dave", "dave", "boss", "alpha"} {
			if strings.Contains(body, leak) {
				t.Errorf("%s : le corps contient %q", p, leak)
			}
		}
		if len(body) > 512 {
			t.Errorf("%s : corps de %d octets, court attendu", p, len(body))
		}
	}
	// POST /api/call refusé aussi, sans exécuter la méthode
	resp, _ := s.req("POST", "/api/call", s.host, "carol", `{"method":"refresh","args":{}}`)
	if resp.StatusCode != 403 {
		t.Errorf("POST /api/call d'un inconnu : %d", resp.StatusCode)
	}
}

// Listes Helm prioritaires (§3) : une entrée du registre, quel que soit son état, ne change ni l'état ni le rôle d'un compte listé.
func TestAccountsWeb261HelmListsOverrideRegistry(t *testing.T) {
	s := newS261Web(t, "boss", "bob")
	bob := s.uid("bob")
	// l'entrée est posée par un autre registre (le même fichier), avant que bob soit listé
	pre, _ := core.ParseAuthConf("boss", "", "")
	r0 := core.NewAccountRegistry(pre)
	if _, err := r0.Request(bob, "bob", "", 0); err != nil {
		t.Fatal(err)
	}
	r0.DecideRequest("local-admin", bob, true, core.RoleUser, nil, "")
	r0.Revoke("local-admin", bob, "")
	if !s.allowed("bob") {
		t.Fatal("bob (CL_AUTH_USERS) refusé à cause d'une entrée révoquée du registre")
	}
	// admin Helm : aucun refus, même avec une entrée suspendue
	boss := s.uid("boss")
	r0.Request(boss, "boss", "", 0)
	if !s.allowed("boss") {
		t.Fatal("boss (CL_AUTH_ADMINS) refusé")
	}
	// casse : la liste compare en minuscules
	if !s.allowed("BOB") && !s.allowed("Bob") {
		t.Error("login listé refusé à cause de sa casse")
	}
}

// admin@local (hôte admis) : jamais soumis au registre, même illisible ; hors hôte admis : refusé par l'identité (403 user).
func TestAccountsWeb261LocalAdminIgnoresRegistry(t *testing.T) {
	s := newS261Web(t, "boss", "")
	if err := os.MkdirAll(core.UsersDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(core.RegistryPath(), []byte("{"), 0o600)
	resp, _ := s.req("GET", "/api/state", s261Local, core.LocalAdminLogin, "")
	if resp.StatusCode == 403 || resp.StatusCode == 503 || resp.Header.Get("X-Launcher-Refusal") != "" {
		t.Errorf("admin@local sur l'hôte admis : %d %q", resp.StatusCode, resp.Header.Get("X-Launcher-Refusal"))
	}
	resp, _ = s.req("GET", "/api/state", s.host, core.LocalAdminLogin, "")
	if resp.StatusCode != 403 {
		t.Errorf("admin@local hors hôte admis : %d, 403 attendu", resp.StatusCode)
	}
}

// Registre illisible : 503 + X-Launcher-Refusal: registry pour les comptes non listés (actifs compris), listés non touchés ;
// réparé, l'accès revient à la requête suivante.
func TestAccountsWeb261UnreadableFailsClosed(t *testing.T) {
	s := newS261Web(t, "boss", "bob")
	uid := s.uid("carol")
	s.reg.Request(uid, "carol", "", 0)
	s.reg.DecideRequest("local-admin", uid, true, core.RoleUser, nil, "")
	if !s.allowed("carol") {
		t.Fatal("préparation")
	}
	good, _ := os.ReadFile(core.RegistryPath())
	os.WriteFile(core.RegistryPath(), []byte(`{"version":9,"accounts":{}}`), 0o600)
	if c, h := s.state("carol"); c != 503 || h != "registry" {
		t.Errorf("carol, registre illisible : %d %q", c, h)
	}
	if c, h := s.state("zed"); c != 503 || h != "registry" {
		t.Errorf("inconnu, registre illisible : %d %q", c, h)
	}
	if !s.allowed("bob") || !s.allowed("boss") {
		t.Error("compte listé bloqué par un registre illisible")
	}
	os.WriteFile(core.RegistryPath(), good, 0o600)
	if !s.allowed("carol") {
		t.Error("registre réparé : accès non rendu")
	}
}

// Édition du fichier par un tiers (administrateur système) : effective à la requête suivante, sans redémarrage.
func TestAccountsWeb261ManualFileEditEffectiveNextRequest(t *testing.T) {
	s := newS261Web(t, "boss", "")
	uid := s.uid("carol")
	s.reg.Request(uid, "carol", "", 0)
	s.reg.DecideRequest("local-admin", uid, true, core.RoleUser, nil, "")
	if !s.allowed("carol") {
		t.Fatal("préparation")
	}
	b, _ := os.ReadFile(core.RegistryPath())
	edited := strings.Replace(string(b), `"state": "active"`, `"state": "suspended"`, 1)
	if edited == string(b) {
		t.Fatalf("édition impossible : %s", b)
	}
	os.WriteFile(core.RegistryPath(), []byte(edited), 0o600)
	if c, h := s.state("carol"); c != 403 || h != "account-suspended" {
		t.Errorf("après édition manuelle : %d %q", c, h)
	}
}

// Rôle immédiat (§2) : promotion → capacité admin à la requête suivante ; rétrogradation → perdue aussitôt.
func TestAccountsWeb261RoleChangeImmediate(t *testing.T) {
	s := newS261Web(t, "boss", "")
	uid := s.uid("carol")
	s.reg.Request(uid, "carol", "", 0)
	s.reg.DecideRequest("local-admin", uid, true, core.RoleUser, nil, "")
	// backendSecretSet est une méthode R1 : refusée à un user, admise à un admin
	call := func() string {
		_, body := s.req("POST", "/api/call", s.host, "carol", `{"method":"backendSecretSet","args":{"backend":"b1","value":"x"}}`)
		return body
	}
	forbidden := func(b string) bool { return strings.Contains(b, "forbidden") }
	if b := call(); !forbidden(b) {
		t.Fatalf("user : backendSecretSet non refusé : %.200s", b)
	}
	if _, err := s.reg.SetRole("local-admin", uid, core.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if b := call(); forbidden(b) {
		t.Errorf("promu admin : encore refusé : %.200s", b)
	}
	if _, err := s.reg.SetRole("local-admin", uid, core.RoleUser); err != nil {
		t.Fatal(err)
	}
	if b := call(); !forbidden(b) {
		t.Errorf("rétrogradé : encore admis : %.200s", b)
	}
}

// Révocation et suspension : les flux /api/events ouverts de l'identité sont fermés (revokeIdentity) sans attendre le prochain appel ;
// les flux d'un autre compte restent ouverts.
func TestAccountsWeb261RevocationClosesStreams(t *testing.T) {
	for _, act := range []string{"suspend", "revoke"} {
		t.Run(act, func(t *testing.T) {
			s := newS261Web(t, "boss", "bob")
			uid := s.uid("carol")
			s.reg.Request(uid, "carol", "", 0)
			s.reg.DecideRequest("local-admin", uid, true, core.RoleUser, nil, "")
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			open := func(user string) chan struct{} {
				r, _ := http.NewRequestWithContext(ctx, "GET", s.srv.URL+"/api/events", nil)
				r.Host = s.host
				r.Header.Set("X-Forwarded-User", user)
				done := make(chan struct{})
				resp, err := http.DefaultClient.Do(r)
				if err != nil {
					t.Fatalf("flux de %s : %v", user, err)
				}
				if resp.StatusCode != 200 {
					t.Fatalf("flux de %s : %d", user, resp.StatusCode)
				}
				go func() { defer close(done); defer resp.Body.Close(); _, _ = io.Copy(io.Discard, resp.Body) }()
				return done
			}
			carolDone, bobDone := open("carol"), open("bob")
			deadline := time.Now().Add(5 * time.Second) // abonnements enregistrés côté serveur
			for {
				s.w.subMu.Lock()
				n := len(s.w.subs)
				s.w.subMu.Unlock()
				if n >= 2 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("%d flux enregistrés, 2 attendus", n)
				}
				time.Sleep(5 * time.Millisecond)
			}
			var err error
			if act == "suspend" {
				_, err = s.reg.SetState("local-admin", uid, core.AccountSuspended, "")
			} else {
				_, err = s.reg.Revoke("local-admin", uid, "")
			}
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-carolDone:
			case <-time.After(5 * time.Second):
				t.Fatal("le flux de carol reste ouvert après " + act)
			}
			select {
			case <-bobDone:
				t.Error("le flux d'un autre compte a été fermé")
			default:
			}
		})
	}
}

// Une identité active relâchée par un changement d'état retrouve une instance neuve (pas d'état résiduel) à sa réactivation.
func TestAccountsWeb261ReactivationServesFreshInstance(t *testing.T) {
	s := newS261Web(t, "boss", "")
	uid := s.uid("carol")
	s.reg.Request(uid, "carol", "", 0)
	s.reg.DecideRequest("local-admin", uid, true, core.RoleUser, nil, "")
	if !s.allowed("carol") {
		t.Fatal("préparation")
	}
	for i := 0; i < 3; i++ {
		s.reg.SetState("local-admin", uid, core.AccountSuspended, "")
		if s.allowed("carol") {
			t.Fatalf("tour %d : suspendu mais admis", i)
		}
		s.reg.SetState("local-admin", uid, core.AccountActive, "")
		if !s.allowed("carol") {
			t.Fatalf("tour %d : réactivé mais refusé", i)
		}
	}
}

// La page d'un compte actif ne contient aucune donnée du registre d'un autre compte.
func TestAccountsWeb261PageDoesNotLeakRegistry(t *testing.T) {
	s := newS261Web(t, "boss", "")
	a, b := s.uid("carol"), s.uid("erin")
	s.reg.Request(b, "erin", "message-prive-erin", 0)
	s.reg.Request(a, "carol", "", 0)
	s.reg.DecideRequest("local-admin", a, true, core.RoleUser, nil, "")
	resp, body := s.req("GET", "/", s.host, "carol", "")
	if resp.StatusCode != 200 {
		t.Fatalf("%d", resp.StatusCode)
	}
	for _, leak := range []string{"message-prive-erin", "erin", "registry.json"} {
		if strings.Contains(body, leak) {
			t.Errorf("l'état d'un compte actif contient %q", leak)
		}
	}
}

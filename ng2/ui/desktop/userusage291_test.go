package desktop

// LOT-5 volet jeton (#291, #290), tests T — consommation lue par les EN-TÊTES `anthropic-ratelimit-unified-*` d'une requête minimale POST /v1/messages avec le jeton
// `claude setup-token` (contracts/user-backends.md §4, §7 bis, plan-lot-5-jeton-claude.md). Spécification écrite avant le code (J1/J2). ROUGES ATTENDUS.
// BALISE `lot5` à retirer par dev-backend à la livraison de J2 ; ce même commit SUPPRIME les tests LOT-4 devenus faux (voir _work/handoff/test-writer-lot5-jeton.md :
// userusage286c_test.go, claudetoken286c_test.go, TestJetonClaudeVerifieEtEcrit286, TestConsommationParUtilisateur286, TestClaudeTokenSetup401Enregistre286, TestUserUsage286cBackoffBounded).
// Faux serveur d'API (httptest), jamais le réseau réel, jamais un vrai jeton. Hypothèse : core.SetClaudeUsageURLForTest(url) désigne le serveur d'API (le faux accepte
// POST sur n'importe quel chemin sauf /api/oauth/usage, que le jeton setup-token ne peut pas lire).

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

const (
	oat291 = "sk-ant-oat01-CANARYTOKEN291-abcdefghijklmnopqrstuvwxyz0123456789"
	api291 = "sk-ant-api03-CANARYAPIKEY291-abcdefghijklmnopqrstuvwxyz"
)

type req291 struct {
	Method, Path, Auth, Version, Beta string
	Body                              map[string]any
	Raw                               string
}

// api291 : faux point d'API. headers : en-têtes de limites rendus sur un 200 ; status : code ; retry : retry-after.
type fakeAPI291 struct {
	status  atomic.Int32
	retry   atomic.Value
	headers atomic.Value // map[string]string
	gate    chan struct{}
	mu      sync.Mutex
	reqs    []req291
	oauth   atomic.Int32 // appels à /api/oauth/usage (interdits pour un jeton setup-token)
}

func hdr291(u5, u7 float64, s5, s7 string) map[string]string {
	now := time.Now()
	return map[string]string{
		"anthropic-ratelimit-unified-5h-utilization": fmt.Sprint(u5), "anthropic-ratelimit-unified-5h-reset": fmt.Sprint(now.Add(2 * time.Hour).Unix()), "anthropic-ratelimit-unified-5h-status": s5,
		"anthropic-ratelimit-unified-7d-utilization": fmt.Sprint(u7), "anthropic-ratelimit-unified-7d-reset": fmt.Sprint(now.Add(48 * time.Hour).Unix()), "anthropic-ratelimit-unified-7d-status": s7,
		"anthropic-ratelimit-unified-representative-claim": "seven_day", "anthropic-ratelimit-unified-status": "allowed",
	}
}

func newAPI291(t *testing.T) *fakeAPI291 {
	t.Helper()
	a := &fakeAPI291{}
	a.status.Store(200)
	a.headers.Store(hdr291(0.42, 0.88, "allowed", "allowed"))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/oauth/usage" {
			a.oauth.Add(1)
			w.WriteHeader(401)
			return
		}
		b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
		var body map[string]any
		_ = json.Unmarshal(b, &body)
		a.mu.Lock()
		g := a.gate
		a.reqs = append(a.reqs, req291{r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("anthropic-version"), r.Header.Get("anthropic-beta"), body, string(b)})
		a.mu.Unlock()
		if g != nil {
			<-g
		}
		if c := int(a.status.Load()); c != 200 {
			if rt, _ := a.retry.Load().(string); rt != "" {
				w.Header().Set("Retry-After", rt)
			}
			w.WriteHeader(c)
			_, _ = w.Write([]byte(`{"error":{"message":"CANARYBODY291"}}`))
			return
		}
		if h, _ := a.headers.Load().(map[string]string); h != nil {
			for k, v := range h {
				w.Header().Set(k, v)
			}
		}
		_, _ = w.Write([]byte(`{"content":[{"text":"CANARYBODY291"}]}`))
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(core.SetClaudeUsageURLForTest(srv.URL))
	return a
}

func (a *fakeAPI291) hits() int { a.mu.Lock(); defer a.mu.Unlock(); return len(a.reqs) }
func (a *fakeAPI291) last() req291 {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.reqs) == 0 {
		return req291{}
	}
	return a.reqs[len(a.reqs)-1]
}

func space291(t *testing.T, tok string) *userSpace {
	t.Helper()
	unixOnly(t) // coffre 0600 : mode serveur utilisateur, pas sous Windows
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	t.Setenv("CL_CACHE_DIR", t.TempDir())
	sp, err := core.NewIdentity("github-291")
	if err != nil {
		t.Fatal(err)
	}
	if err := sp.Ensure(); err != nil {
		t.Fatal(err)
	}
	if tok != "" {
		claudeVault286(t, "github-291", tok)
	}
	u := &userSpace{sp: sp, login: "alice"}
	u.clients.Store(1) // un client web connecté (compte actif)
	return u
}

func rows291(s Snapshot) map[string]UsageRow {
	m := map[string]UsageRow{}
	for _, r := range s.Usage {
		m[r.Label] = r
	}
	return m
}

func wait291(t *testing.T, u *userSpace, ok func(Snapshot) bool) Snapshot {
	t.Helper()
	var s Snapshot
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		s = fill286(u)
		if ok(s) {
			return s
		}
	}
	t.Fatalf("état non atteint : %+v", s)
	return s
}

// Forme du jeton à la saisie : clé API refusée NOMMÉMENT, préfixe inconnu refusé, AUCUN appel réseau, rien d'écrit, valeur absente de la réponse.
func TestClaudeToken291FormRefusedByName(t *testing.T) {
	a := newAPI291(t)
	u := ub257Start(t)
	for tok, want := range map[string]string{api291: "clé API", "sk-ant-xyz-abc": "forme inattendue", "abc": "forme inattendue", "ghp_ABCDEFGHIJKLMNOP": "forme inattendue"} {
		raw, res, e := u.call(t, "alice", "claudeTokenSet", map[string]any{"token": tok})
		msg, refused := ub257Refusal(res, e)
		if !refused || !strings.Contains(strings.ToLower(msg), strings.ToLower(want)) || strings.Contains(raw, "CANARY") {
			t.Errorf("%.16s… : %q, attendu un refus « %s » sans la valeur", tok, msg, want)
		}
	}
	if a.hits() != 0 {
		t.Errorf("%d appel(s) réseau pour des formes invalides", a.hits())
	}
	sp, _ := core.NewIdentity("github-1111")
	if _, err := os.Stat(filepath.Join(sp.VaultDir(), "_claude")); err == nil {
		t.Error("coffre créé malgré les refus de forme")
	}
}

// Vérification à la saisie = UNE lecture : 200 + en-têtes exigés → enregistré et première consommation ; 200 sans en-têtes → refus nommé ; 401/403 → refus « refusé ou révoqué ».
func TestClaudeToken291VerifyIsAReading(t *testing.T) {
	a := newAPI291(t)
	u := ub257Start(t)
	sp, _ := core.NewIdentity("github-1111")
	file := filepath.Join(sp.VaultDir(), "_claude", "token")
	// 200 sans en-têtes de limites
	a.headers.Store(map[string]string{})
	raw, res, e := u.call(t, "alice", "claudeTokenSet", map[string]any{"token": oat291})
	msg, refused := ub257Refusal(res, e)
	if !refused || !strings.Contains(msg, "ne donne pas la consommation") {
		t.Errorf("200 sans en-têtes : %q, attendu « ce jeton authentifie claude mais ne donne pas la consommation »", msg)
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("jeton écrit après un 200 sans en-têtes")
	}
	// 401 et 403
	for _, code := range []int32{401, 403} {
		a.status.Store(code)
		raw, res, e = u.call(t, "alice", "claudeTokenSet", map[string]any{"token": oat291})
		msg, refused = ub257Refusal(res, e)
		if !refused || !strings.Contains(msg, "refusé ou révoqué") || strings.Contains(raw, "CANARY") {
			t.Errorf("HTTP %d : %q, attendu « jeton claude refusé ou révoqué : recrée-le avec `claude setup-token` »", code, msg)
		}
		if _, err := os.Stat(file); err == nil {
			t.Errorf("jeton écrit après un %d (LOT-4 l'enregistrait ; LOT-5 le refuse)", code)
		}
	}
	// 200 avec en-têtes : enregistré
	a.status.Store(200)
	a.headers.Store(hdr291(0.1, 0.2, "allowed", "allowed"))
	if _, res, e = u.call(t, "alice", "claudeTokenSet", map[string]any{"token": oat291}); e != "" || res == nil || res["ok"] == false {
		t.Fatalf("200 avec en-têtes refusé : %v %q", res, e)
	}
	if st, err := os.Stat(file); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("jeton non enregistré en 0600 : %v %v", st, err)
	}
	if a.oauth.Load() != 0 {
		t.Error("/api/oauth/usage appelé pour un jeton setup-token")
	}
}

// Forme de la requête de lecture : POST /v1/messages, Authorization (jamais dans l'URL), anthropic-version, anthropic-beta, corps fixe max_tokens 1, `system` du jeton OAuth,
// modèle non vide, aucune redirection suivie, corps de la réponse jamais journalisé ni exposé.
func TestUsage291RequestShape(t *testing.T) {
	defer userUsageEvery.set(10 * time.Millisecond)()
	a := newAPI291(t)
	u := space291(t, oat291)
	s := wait291(t, u, func(s Snapshot) bool { return len(s.Usage) > 0 })
	r := a.last()
	if r.Method != http.MethodPost || !strings.HasSuffix(r.Path, "/v1/messages") && r.Path != "/" {
		t.Errorf("requête = %s %s, attendu POST /v1/messages", r.Method, r.Path)
	}
	if r.Auth != "Bearer "+oat291 || r.Version != "2023-06-01" || !strings.Contains(r.Beta, "oauth-2025-04-20") {
		t.Errorf("en-têtes : auth=%q version=%q beta=%q", r.Auth, r.Version, r.Beta)
	}
	if strings.Contains(r.Path, "CANARYTOKEN291") {
		t.Error("jeton dans l'URL")
	}
	if n, _ := r.Body["max_tokens"].(float64); n != 1 {
		t.Errorf("max_tokens = %v, attendu 1 (coût minimal)", r.Body["max_tokens"])
	}
	if m, _ := r.Body["model"].(string); m == "" {
		t.Error("modèle absent du corps")
	}
	if sys := fmt.Sprint(r.Body["system"]); !strings.Contains(sys, "Claude Code") {
		t.Errorf("system = %q, attendu la phrase exigée pour un jeton OAuth", sys)
	}
	raw, _ := json.Marshal(s)
	if strings.Contains(string(raw), "CANARYBODY291") || strings.Contains(string(raw), "CANARYTOKEN291") {
		t.Errorf("corps de la réponse ou jeton dans l'état : %s", raw)
	}
	if a.oauth.Load() != 0 {
		t.Error("/api/oauth/usage appelé pour un utilisateur")
	}
}

// Redirection : jamais suivie (le jeton n'est pas présenté à un autre hôte).
func TestUsage291NoRedirect(t *testing.T) {
	defer userUsageEvery.set(10 * time.Millisecond)()
	var other atomic.Int32
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { other.Add(1) }))
	defer evil.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, evil.URL+"/v1/messages", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	defer core.SetClaudeUsageURLForTest(srv.URL)()
	u := space291(t, oat291)
	for i := 0; i < 20; i++ {
		fill286(u)
		time.Sleep(20 * time.Millisecond)
	}
	if other.Load() != 0 {
		t.Error("jeton présenté à l'hôte de redirection")
	}
}

// Correspondance des en-têtes : 5h-utilization 0.42 → « Session (5 h) » 42 % ; 7d 0.88 → « Semaine (7 j) » 88 % ; réinitialisations ; ton selon le statut.
func TestUsage291HeaderMapping(t *testing.T) {
	defer userUsageEvery.set(10 * time.Millisecond)()
	newAPI291(t)
	u := space291(t, oat291)
	s := wait291(t, u, func(s Snapshot) bool { return len(s.Usage) >= 2 })
	var sess, week *UsageRow
	for i := range s.Usage {
		l := s.Usage[i].Label
		switch {
		case strings.Contains(l, "5 h"):
			sess = &s.Usage[i]
		case strings.Contains(l, "7 j"):
			week = &s.Usage[i]
		}
	}
	if sess == nil || week == nil {
		t.Fatalf("lignes « Session (5 h) » et « Semaine (7 j) » attendues : %+v", s.Usage)
	}
	if sess.Pct != 42 || week.Pct != 88 {
		t.Errorf("pourcentages = %d / %d, attendu 42 / 88 (valeur × 100)", sess.Pct, week.Pct)
	}
	if sess.Reset == "" || week.Reset == "" || sess.Passed || week.Passed {
		t.Errorf("réinitialisations : %+v %+v", sess, week)
	}
	if week.Tone == "red" || sess.Tone == "red" {
		t.Errorf("statuts allowed : ton rouge (%s/%s)", sess.Tone, week.Tone)
	}
}

// Statuts : allowed_warning → ton orange (yellow à l'écran), SANS alerte (contrat §4 amendé) ; rejected → ton rouge + alerte rouge « limite claude atteinte jusqu'à … ».
func TestUsage291StatusToneAndAlerts(t *testing.T) {
	defer userUsageEvery.set(10 * time.Millisecond)()
	a := newAPI291(t)
	a.headers.Store(hdr291(0.30, 0.80, "allowed", "allowed_warning"))
	u := space291(t, oat291)
	s := wait291(t, u, func(s Snapshot) bool { return len(s.Usage) >= 2 })
	for _, r := range s.Usage {
		if strings.Contains(r.Label, "7 j") && r.Tone != "yellow" {
			t.Errorf("allowed_warning : ton %q, attendu yellow (orange)", r.Tone)
		}
	}
	for _, al := range u.githubAlerts() { // contrat §4 amendé : plus d'alerte de seuil — la barre orange et son infobulle suffisent
		if strings.Contains(al.Text, "seuil") || strings.HasPrefix(al.Kind, "claude-seuil") {
			t.Errorf("alerte de seuil d'avertissement supprimée du contrat, reçue : %+v", al)
		}
	}
	// rejected
	a.headers.Store(hdr291(0.99, 1.0, "allowed_warning", "rejected"))
	u2 := space291(t, oat291)
	s2 := wait291(t, u2, func(s Snapshot) bool { return len(s.Usage) >= 2 })
	for _, r := range s2.Usage {
		if strings.Contains(r.Label, "7 j") && r.Tone != "red" {
			t.Errorf("rejected : ton %q, attendu red", r.Tone)
		}
	}
	rej := false
	for _, al := range u2.githubAlerts() {
		if strings.Contains(al.Text, "limite claude atteinte") && strings.Contains(al.Text, "jusqu'à") {
			rej = al.Color == "red" && !al.Click
		}
	}
	if !rej {
		t.Errorf("alerte rouge « limite claude atteinte jusqu'à … » absente : %+v", u2.githubAlerts())
	}
}

// En-têtes absents ou illisibles : valeur précédente DATÉE et usageMsg nommé « consommation non lue (réponse sans limites) », jamais un zéro.
func TestUsage291MissingHeadersKeepsDatedValue(t *testing.T) {
	defer userUsageEvery.set(30 * time.Millisecond)()
	a := newAPI291(t)
	u := space291(t, oat291)
	wait291(t, u, func(s Snapshot) bool { return len(s.Usage) >= 2 })
	a.headers.Store(map[string]string{"anthropic-ratelimit-unified-5h-utilization": "pas-un-nombre"})
	s := wait291(t, u, func(s Snapshot) bool { return s.Stale != "" })
	if len(s.Usage) < 2 {
		t.Errorf("valeur précédente perdue : %+v", s.Usage)
	}
	for _, r := range s.Usage {
		if r.Pct == 0 && !strings.Contains(r.Label, "x") {
			t.Errorf("zéro affiché à la place de la valeur précédente : %+v", r)
		}
	}
}

// 401 : plus AUCUNE lecture jusqu'à un nouveau jeton ; « jeton claude refusé ou révoqué » dans login (rouge) ; nouveau jeton → lecture reprend.
func TestUsage291RefusedStopsReadingUntilNewToken(t *testing.T) {
	defer userUsageEvery.set(10 * time.Millisecond)()
	a := newAPI291(t)
	a.status.Store(401)
	u := space291(t, oat291)
	s := wait291(t, u, func(s Snapshot) bool { return s.LoginBad })
	if !strings.Contains(s.Login, "refusé ou révoqué") || !strings.Contains(s.Login, "claude setup-token") {
		t.Errorf("login = %q", s.Login)
	}
	n := a.hits()
	for i := 0; i < 30; i++ {
		fill286(u)
		time.Sleep(10 * time.Millisecond)
	}
	if a.hits() != n {
		t.Errorf("%d lecture(s) après un 401 (aucune attendue)", a.hits()-n)
	}
	a.status.Store(200)
	claudeVault286(t, "github-291", "sk-ant-oat01-NOUVEAU291-abcdefghijklmnopqrstuvwxyz")
	u.claudeUsageForget()
	wait291(t, u, func(s Snapshot) bool { return len(s.Usage) >= 2 && !s.LoginBad })
}

// 429 : l'attente est celle de retry-after (au plus 1 h) ; sinon le double de l'intervalle ; aucune lecture pendant l'attente. 5xx : valeur datée, nouvel essai à l'intervalle suivant.
func TestUsage291BackoffRetryAfterAnd5xx(t *testing.T) {
	defer userUsageEvery.set(10 * time.Millisecond)()
	a := newAPI291(t)
	a.status.Store(429)
	a.retry.Store("900")
	u := space291(t, oat291)
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		fill286(u)
		u.usageCache.mu.Lock()
		set := !u.usageCache.until.IsZero()
		u.usageCache.mu.Unlock()
		if set {
			break
		}
	}
	u.usageCache.mu.Lock()
	wait := time.Until(u.usageCache.until)
	u.usageCache.mu.Unlock()
	if wait < 14*time.Minute || wait > 16*time.Minute {
		t.Errorf("attente = %v, attendu ~15 min (retry-after 900)", wait)
	}
	n := a.hits()
	for i := 0; i < 20; i++ {
		fill286(u)
		time.Sleep(10 * time.Millisecond)
	}
	if a.hits() != n {
		t.Error("relecture pendant l'attente retry-after")
	}
	// 5xx : valeur datée, jamais « refusé »
	a2 := newAPI291(t)
	u2 := space291(t, oat291)
	wait291(t, u2, func(s Snapshot) bool { return len(s.Usage) >= 2 })
	a2.status.Store(503)
	s := wait291(t, u2, func(s Snapshot) bool { return s.Stale != "" })
	if s.LoginBad || strings.Contains(s.Login, "refusé") {
		t.Errorf("5xx pris pour un refus : %+v", s)
	}
}

// Une seule lecture en vol ; pas de lecture sans client web connecté (compte inactif) ; la dernière valeur reste affichée et datée.
func TestUsage291OneInFlightAndOnlyWhenActive(t *testing.T) {
	defer userUsageEvery.set(10 * time.Millisecond)()
	a := newAPI291(t)
	a.gate = make(chan struct{})
	u := space291(t, oat291)
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); fill286(u) }()
	}
	wg.Wait()
	time.Sleep(200 * time.Millisecond)
	for i := 0; i < 30; i++ {
		fill286(u)
	}
	if a.hits() != 1 {
		t.Errorf("%d lectures simultanées, attendu 1", a.hits())
	}
	close(a.gate)
	// compte inactif : aucun client connecté, dernière lecture récente → aucune lecture
	a2 := newAPI291(t)
	u2 := space291(t, oat291)
	wait291(t, u2, func(s Snapshot) bool { return len(s.Usage) >= 2 })
	n := a2.hits()
	u2.clients.Store(0)
	for i := 0; i < 30; i++ {
		fill286(u2)
		time.Sleep(15 * time.Millisecond)
	}
	if a2.hits() != n {
		t.Errorf("%d lecture(s) sans client connecté (compte inactif)", a2.hits()-n)
	}
}

// Cache PAR EMPREINTE du jeton, partagé par les instances du même compte : deux instances, une seule lecture ; un autre jeton = une autre lecture.
func TestUsage291CachePerTokenFingerprint(t *testing.T) {
	defer userUsageEvery.set(10 * time.Millisecond)()
	a := newAPI291(t)
	u1 := space291(t, oat291)
	u2 := &userSpace{sp: u1.sp, login: "alice"}
	u2.clients.Store(1)
	wait291(t, u1, func(s Snapshot) bool { return len(s.Usage) >= 2 })
	for i := 0; i < 20; i++ {
		fill286(u2)
		time.Sleep(10 * time.Millisecond)
	}
	s := fill286(u2)
	if len(s.Usage) < 2 {
		t.Errorf("la seconde instance n'a pas la valeur du cache : %+v", s.Usage)
	}
	if a.hits() != 1 {
		t.Errorf("%d lectures pour deux instances du même jeton, attendu 1", a.hits())
	}
}

// Cadence : USAGE_REFRESH_SEC de l'utilisateur ≥ 300 s (120 s du LOT-4 devenu refus) ; l'admin garde 60 s.
func TestUsage291RefreshFloorIs300ForUser(t *testing.T) {
	s := ed255Start(t)
	for _, v := range []any{60, 120, 299} {
		raw, errMsg, res := apply281(t, s, "alice", "config.conf", set281("USAGE_REFRESH_SEC", v))
		msg, refused := ed255Refusal(res, errMsg)
		if !refused || res["saved"] == true || !strings.Contains(msg+raw, "300") {
			t.Errorf("USAGE_REFRESH_SEC=%v : %s (refus nommé avec la borne 300 attendu)", v, raw)
		}
	}
	if raw, errMsg, res := apply281(t, s, "alice", "config.conf", set281("USAGE_REFRESH_SEC", 300)); errMsg != "" || res["saved"] != true {
		t.Errorf("300 refusé : %s", raw)
	}
	if core.MinUserUsageRefreshSec != 300 {
		t.Errorf("MinUserUsageRefreshSec = %d, attendu 300", core.MinUserUsageRefreshSec)
	}
	// l'admin garde 60 s
	if raw, errMsg, res := apply281(t, s, "ccoupel", "config.conf", set281("USAGE_REFRESH_SEC", 60)); errMsg != "" || res["saved"] != true {
		t.Errorf("admin : 60 s refusé : %s", raw)
	}
}

// Canari : le jeton et le corps de la réponse n'apparaissent dans AUCUN fichier de l'espace (hors coffre), ni dans l'état JSON, ni dans les messages d'erreur.
func TestUsage291CanaryNowhere(t *testing.T) {
	defer userUsageEvery.set(10 * time.Millisecond)()
	a := newAPI291(t)
	u := space291(t, oat291)
	s := wait291(t, u, func(s Snapshot) bool { return len(s.Usage) >= 2 })
	a.status.Store(500)
	time.Sleep(100 * time.Millisecond)
	s2 := fill286(u)
	for _, st := range []Snapshot{s, s2} {
		raw, _ := json.Marshal(st)
		if strings.Contains(string(raw), "CANARYTOKEN291") || strings.Contains(string(raw), "CANARYBODY291") {
			t.Errorf("canari dans l'état : %s", raw)
		}
	}
	tf := filepath.Join(u.sp.VaultDir(), "_claude")
	_ = filepath.Walk(u.sp.Dir(), func(p string, i os.FileInfo, err error) error {
		if err == nil && !i.IsDir() && !strings.HasPrefix(p, tf) {
			if b, _ := os.ReadFile(p); strings.Contains(string(b), "CANARYTOKEN291") || strings.Contains(string(b), "CANARYBODY291") {
				t.Errorf("canari écrit dans %s", p)
			}
		}
		return nil
	})
}

package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

func adminStart286(t *testing.T) *px172 {
	t.Helper()
	sp255Gh(t, map[string]int64{"alice": 1111, "ccoupel": 3333, "boss": 4444})
	px172Env(t)
	t.Setenv("CL_AUTH_ADMINS", "ccoupel,boss")
	t.Setenv("CL_AUTH_USERS", "alice")
	return px172Start(t, false)
}

func adminCall286(t *testing.T, s *px172, user, host, method string, args map[string]any) (string, map[string]any, int) {
	t.Helper()
	b, _ := json.Marshal(args)
	v, st := s.call(user, host, `{"method":"`+method+`","args":`+string(b)+`}`)
	raw, _ := json.Marshal(v)
	res, _ := v["result"].(map[string]any)
	return string(raw), res, st
}

// #286 D6 : l'admin est un utilisateur comme un autre — même boîte, même jeton, mais PAR COMPTE (admins/<compte>/vault/_claude), source dite (jeton, sinon identifiants
// du hub, sinon rien), jamais la valeur, plafond des vérifications, suppression.
func TestJetonClaudeDuCompteAdmin286(t *testing.T) {
	var code, hits atomic.Int32
	var seen atomic.Value
	code.Store(200)
	usageServer286(t, &code, &hits, &seen)
	s := adminStart286(t)
	status := func(user, host string) map[string]any {
		raw, res, _ := adminCall286(t, s, user, host, "claudeTokenStatus", nil)
		if res == nil || strings.Contains(raw, "CANARYCLAUDE286") {
			t.Fatalf("%s : état %s", user, raw)
		}
		return res
	}
	if r := status("ccoupel", px172Ext); r["source"] != "none" || r["set"] != false {
		t.Errorf("sans rien : %v", r)
	}
	raw, res, _ := adminCall286(t, s, "ccoupel", px172Ext, "claudeTokenSet", map[string]any{"token": claudeCanary286})
	if res["ok"] != true || strings.Contains(raw, "CANARYCLAUDE286") {
		t.Fatalf("collage : %s", raw)
	}
	f := filepath.Join(core.Ng2ConfigDir(), "admins", "github-3333", "vault", "_claude", "token")
	if st, err := os.Stat(f); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("coffre du compte : %v %v", st, err)
	}
	if r := status("ccoupel", px172Ext); r["source"] != "token" || r["set"] != true || r["sha256"] == nil {
		t.Errorf("après collage : %v", r)
	}
	// un autre compte admin, et le compte local : chacun son coffre
	if r := status("boss", px172Ext); r["source"] != "none" {
		t.Errorf("le jeton de ccoupel est visible de boss : %v", r)
	}
	if r := status("admin@local", px172Int); r["source"] != "none" {
		t.Errorf("le jeton de ccoupel est visible du compte local : %v", r)
	}
	// identifiants du hub : repli ; le jeton collé passe d'abord
	_ = os.MkdirAll(core.ClaudeDir(), 0o755)
	_ = os.WriteFile(filepath.Join(core.ClaudeDir(), ".credentials.json"), []byte(`{"claudeAiOauth":{"accessToken":"x"}}`), 0o600)
	if r := status("boss", px172Ext); r["source"] != "hub" || r["hub"] != true {
		t.Errorf("repli sur les identifiants du hub : %v", r)
	}
	if r := status("ccoupel", px172Ext); r["source"] != "token" || r["tokenSet"] != true || r["usageSource"] != "hub" || !strings.Contains(r["usageNote"].(string), "v7.2.0") {
		t.Errorf("le jeton collé passe avant le hub pour l'injection, mais la consommation lue reste celle du hub : %v", r)
	}
	if r := status("boss", px172Ext); r["usageSource"] != "hub" || r["usageNote"] != nil {
		t.Errorf("sans jeton collé : %v", r)
	}
	// un utilisateur n'écrit jamais un coffre d'admin ; la suppression rend la main au hub
	if _, res, _ := adminCall286(t, s, "ccoupel", px172Ext, "claudeTokenDelete", nil); res["ok"] != true {
		t.Errorf("suppression : %v", res)
	}
	if _, err := os.Stat(f); err == nil {
		t.Error("jeton toujours là après suppression")
	}
	if r := status("ccoupel", px172Ext); r["source"] != "hub" {
		t.Errorf("après suppression : %v", r)
	}
	// formes invalides refusées ; plafond de vérifications par compte (6/min), refus 429 sans appel
	if _, res, _ := adminCall286(t, s, "ccoupel", px172Ext, "claudeTokenSet", map[string]any{"token": "a b"}); res["ok"] == true {
		t.Error("forme invalide acceptée")
	}
	before := hits.Load()
	limited := false
	for i := 0; i < 10; i++ {
		_, res, st := adminCall286(t, s, "boss", px172Ext, "claudeTokenSet", map[string]any{"token": "tok" + strings.Repeat("a", i+1)})
		if st == 429 || res["code"] == "rate" {
			limited = true
			break
		}
	}
	if !limited || hits.Load()-before > 6 {
		t.Errorf("plafond des vérifications : limité=%v, appels %d", limited, hits.Load()-before)
	}
}

// Le jeton posé dans la session est celui du compte qui a OUVERT le projet (un autre admin qui s'y attache l'utilise : limite documentée) ; sans jeton, rien (les
// identifiants du hub servent) ; jamais celui d'un autre compte.
func TestJetonClaudeDuCompteQuiOuvre286(t *testing.T) {
	var code, hits atomic.Int32
	var seen atomic.Value
	code.Store(200)
	usageServer286(t, &code, &hits, &seen)
	s := adminStart286(t)
	if _, res, _ := adminCall286(t, s, "ccoupel", px172Ext, "claudeTokenSet", map[string]any{"token": claudeCanary286}); res["ok"] != true {
		t.Fatalf("collage : %v", res)
	}
	var r recorder
	a := newApp(t, r.emit)
	call := func(user string) webCall {
		return webCall{User: &core.Identity{Login: user, Role: core.RoleAdmin}}
	}
	for _, c := range []struct{ user, path, want string }{{"ccoupel", "/p/a", claudeCanary286}, {"boss", "/p/b", ""}} {
		a.noteOpener(call(c.user), json.RawMessage(`{"path":"`+c.path+`"}`))
		if got := a.adminTokenForOpen(c.path); got != c.want {
			t.Errorf("%s ouvre %s : jeton %q, attendu %q", c.user, c.path, got, c.want)
		}
	}
	if a.adminTokenForOpen("/p/inconnu") != "" {
		t.Error("jeton pour un projet sans ouvreur connu")
	}
}

// Deux comptes : A ouvre, B se rattache. L'ouvreur reste A ; la suppression du jeton de A retire la variable de la session, le collage de B ne touche pas la session de A.
func TestOuvreurDeLaSessionNeChangePasAuRattachement286(t *testing.T) {
	var code, hits atomic.Int32
	var seen atomic.Value
	code.Store(200)
	usageServer286(t, &code, &hits, &seen)
	s := adminStart286(t)
	var r recorder
	a := newApp(t, r.emit)
	var mu sync.Mutex
	var applied []string
	a.adminClaude.apply = func(e core.Engine, ctr, tok string) {
		mu.Lock()
		applied = append(applied, ctr+"="+tok)
		mu.Unlock()
	}
	who := func(user string) webCall { return webCall{User: &core.Identity{Login: user, Role: core.RoleAdmin}} }
	const path = "/p/shared"
	if _, res, _ := adminCall286(t, s, "ccoupel", px172Ext, "claudeTokenSet", map[string]any{"token": claudeCanary286}); res["ok"] != true {
		t.Fatalf("collage de A : %v", res)
	}
	a.noteOpener(who("ccoupel"), json.RawMessage(`{"path":"`+path+`"}`)) // A ouvre : onglet absent → A est le demandeur…
	if got := a.adminTokenForOpen(path); got != claudeCanary286 {        // … et l'ouvreur dès que l'onglet est créé (prepare)
		t.Fatalf("A n'est pas l'ouvreur : %q", got)
	}
	a.mu.Lock()
	a.terms = map[string]*projTerm{path: {a: a, path: path, state: "ready", ctr: "obj-shared"}}
	a.mu.Unlock()
	defer func() { // le faux onglet n'est pas un vrai terminal : retiré avant l'arrêt de l'App
		a.mu.Lock()
		a.terms = nil
		a.mu.Unlock()
	}()
	a.noteOpener(who("boss"), json.RawMessage(`{"path":"`+path+`"}`)) // B se rattache : onglet vivant → l'ouvreur reste A
	a.adminClaude.mu.Lock()
	op := a.adminClaude.openers[path]
	a.adminClaude.mu.Unlock()
	if op != "github-3333" {
		t.Fatalf("l'ouvreur a changé au rattachement : %q", op)
	}
	// B colle un jeton : la session de A est inchangée
	a.propagateAdminClaude("github-4444", core.AdminClaudeStore("github-4444"))
	time.Sleep(200 * time.Millisecond)
	mu.Lock()
	if len(applied) != 0 {
		t.Errorf("la session de A touchée par le jeton de B : %v", applied)
	}
	mu.Unlock()
	// A supprime son jeton : la variable est retirée de la session (jeton vide)
	if res, err := a.adminClaudeCall(who("ccoupel"), "claudeTokenDelete", nil); err != nil || res.(map[string]any)["ok"] != true {
		t.Fatalf("suppression : %v %v", res, err)
	}
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		mu.Lock()
		n := len(applied)
		mu.Unlock()
		if n > 0 {
			break
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(applied) != 1 || applied[0] != "obj-shared=" {
		t.Errorf("retrait de la session de A : %v", applied)
	}
}

// Audit sécurité D6, m1 : à la fermeture l'ouvreur est effacé ; un non-admin (users.enabled=false : l'App commune) ne reçoit JAMAIS le jeton du dernier admin.
func TestOuvreurEffaceALaFermetureEtPourUnNonAdmin286(t *testing.T) {
	var code, hits atomic.Int32
	var seen atomic.Value
	code.Store(200)
	usageServer286(t, &code, &hits, &seen)
	s := adminStart286(t)
	if _, res, _ := adminCall286(t, s, "ccoupel", px172Ext, "claudeTokenSet", map[string]any{"token": claudeCanary286}); res["ok"] != true {
		t.Fatalf("collage : %v", res)
	}
	var r recorder
	a := newApp(t, r.emit)
	admin := webCall{User: &core.Identity{Login: "ccoupel", Role: core.RoleAdmin}}
	user := webCall{User: &core.Identity{Login: "alice", Role: core.RoleUser}}
	const path = "/p/x"
	a.noteOpener(admin, json.RawMessage(`{"path":"`+path+`"}`))
	if a.adminTokenForOpen(path) != claudeCanary286 {
		t.Fatal("l'admin n'a pas son jeton")
	}
	ft := &projTerm{a: a, path: path, state: "ready"}
	a.mu.Lock()
	a.terms = map[string]*projTerm{path: ft}
	a.mu.Unlock()
	a.removeTab(path, ft) // fermeture : l'ouvreur est oublié
	a.adminClaude.mu.Lock()
	_, known := a.adminClaude.openers[path]
	a.adminClaude.mu.Unlock()
	if known {
		t.Error("ouvreur gardé après la fermeture")
	}
	a.noteOpener(admin, json.RawMessage(`{"path":"`+path+`"}`)) // demande de l'admin, puis un non-admin ouvre le même projet avant la création
	a.noteOpener(user, json.RawMessage(`{"path":"`+path+`"}`))
	if got := a.adminTokenForOpen(path); got != "" {
		t.Errorf("un non-admin reçoit le jeton de l'admin : %q", got)
	}
}

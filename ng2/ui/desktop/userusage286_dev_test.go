package desktop

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

func usageState(t *testing.T, u *ut4) map[string]any {
	t.Helper()
	return u.do(t, "alice", "init", map[string]any{})["state"].(map[string]any)
}

// usageServer286 : faux point de consommation ; code et corps réglables, jetons vus comptés (jamais la valeur écrite ailleurs que dans ce test).
func usageServer286(t *testing.T, code *atomic.Int32, hits *atomic.Int32, seen *atomic.Value) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		seen.Store(r.Header.Get("Authorization"))
		if c := int(code.Load()); c != 200 {
			if c == 429 {
				w.Header().Set("Retry-After", "600")
			}
			w.WriteHeader(c)
			return
		}
		_, _ = w.Write([]byte(`{"limits":[{"kind":"session","percent":42,"severity":"ok"}]}`))
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(core.SetClaudeUsageURLForTest(srv.URL))
}

// Consommation de l'UTILISATEUR (#286) : lue par le launcher avec le jeton du coffre, dans les champs existants, quel que soit le projet sélectionné ; aucun conteneur sollicité.
func TestConsommationParUtilisateur286(t *testing.T) {
	defer userUsageEvery.set(50 * time.Millisecond)()
	var code, hits atomic.Int32
	var seen atomic.Value
	code.Store(200)
	usageServer286(t, &code, &hits, &seen)
	u := ut4Start(t)
	claudeVault286(t, "github-1111", claudeCanary286)
	var st map[string]any
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if st = usageState(t, u); st["usage"] != nil && len(st["usage"].([]any)) > 0 {
			break
		}
	}
	if st["usage"] == nil || len(st["usage"].([]any)) == 0 {
		t.Fatalf("consommation de l'utilisateur absente, sans projet sélectionné : %v", st)
	}
	if got, _ := seen.Load().(string); got != "Bearer "+claudeCanary286 {
		t.Errorf("le point de consommation n'a pas reçu le jeton de l'utilisateur (en-tête Authorization) : %q", got)
	}
	if l, _ := st["login"].(string); l != "" {
		t.Errorf("login = %q avec un jeton valide", l)
	}
	if strings.Contains(u.calls(), "usage.json") || strings.Contains(u.calls(), ".credentials.json") {
		t.Errorf("relevé par backend encore lancé :\n%s", u.calls())
	}
	if raw := core.ScrubMessage(strings.Join([]string{u.calls()}, "")); strings.Contains(raw, "CANARYCLAUDE286") {
		t.Error("jeton claude dans l'argv")
	}
}

// 401 : « jeton claude refusé ou expiré » dans la ligne de connexion ; jeton absent : message nommé ; 429 : recul, derniers taux gardés.
func TestConsommationJetonRefuseAbsent286(t *testing.T) {
	defer userUsageEvery.set(50 * time.Millisecond)()
	var code, hits atomic.Int32
	var seen atomic.Value
	code.Store(401)
	usageServer286(t, &code, &hits, &seen)
	u := ut4Start(t)
	if st := usageState(t, u); !strings.Contains(st["usageMsg"].(string), "jeton claude absent") {
		t.Errorf("sans jeton : usageMsg = %v", st["usageMsg"])
	}
	if hits.Load() != 0 {
		t.Error("point de consommation appelé sans jeton")
	}
	claudeVault286(t, "github-1111", claudeCanary286)
	var st map[string]any
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if st = usageState(t, u); st["loginBad"] == true {
			break
		}
	}
	if l, _ := st["login"].(string); st["loginBad"] != true || !strings.Contains(l, "jeton claude refusé ou expiré") {
		t.Errorf("401 : login = %v (loginBad %v)", st["login"], st["loginBad"])
	}
}

// claudeTokenSet : vérifié par le point de consommation (200 : écrit ; 401 : rien d'écrit) ; jamais réaffiché ; l'état dit {set, sha256, since}.
func TestJetonClaudeVerifieEtEcrit286(t *testing.T) {
	var code, hits atomic.Int32
	var seen atomic.Value
	code.Store(401)
	usageServer286(t, &code, &hits, &seen)
	u := ub257Start(t)
	sp, _ := core.UserSpace("github-1111")
	tokenFile := filepath.Join(sp.VaultDir(), "_claude", "token")
	raw, res, e := u.call(t, "alice", "claudeTokenSet", map[string]any{"token": claudeCanary286})
	if e != "" || res["ok"] != true || res["usageReadable"] != false || !strings.Contains(fmt.Sprint(res["warning"]), "setup-token") || strings.Contains(raw, "CANARYCLAUDE286") {
		t.Errorf("401 (jeton setup-token) : enregistré, consommation non lisible attendue : %s", raw)
	}
	if _, err := os.Stat(tokenFile); err != nil {
		t.Fatal("jeton refusé à tort sur un 401 du point de consommation")
	}
	_, _, _ = u.call(t, "alice", "claudeTokenDelete", map[string]any{})
	code.Store(200)
	raw, res, e = u.call(t, "alice", "claudeTokenSet", map[string]any{"token": claudeCanary286})
	if e != "" || res["ok"] != true || strings.Contains(raw, "CANARYCLAUDE286") {
		t.Fatalf("200 : %v %q", res, e)
	}
	if got, _ := seen.Load().(string); got != "Bearer "+claudeCanary286 {
		t.Errorf("vérification sans le jeton en-tête : %q", got)
	}
	st, _ := os.Stat(tokenFile)
	if st == nil || st.Mode().Perm() != 0o600 {
		t.Errorf("fichier du jeton : %v", st)
	}
	raw, res, _ = u.call(t, "alice", "claudeTokenStatus", map[string]any{})
	if res["set"] != true || res["sha256"] == nil || res["since"] == nil || strings.Contains(raw, "CANARYCLAUDE286") {
		t.Errorf("état : %s", raw)
	}
}

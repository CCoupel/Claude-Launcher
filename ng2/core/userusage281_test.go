package core

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseBackendUsage281(t *testing.T) {
	out := "C1\nM 1796000000\n===J\n{\"limits\":[{\"kind\":\"session\",\"percent\":42,\"severity\":\"ok\"}]}"
	bu := ParseBackendUsage(out)
	if !bu.Connected || len(bu.Usage.Limits) != 1 || bu.Usage.ReadAt.IsZero() || bu.Usage.Err != "" {
		t.Fatalf("%+v", bu)
	}
	bu = ParseBackendUsage("C0\nE " + AuthErr + "\nN 1796000000\n===J\n")
	if bu.Connected || !bu.Usage.Expired || len(bu.Usage.Limits) != 0 {
		t.Fatalf("non connecté : %+v", bu)
	}
	if bu = ParseBackendUsage("C1\n===J\n"); !bu.Usage.Loading {
		t.Errorf("rien relevé : %+v", bu)
	}
}

func runUsageScript(t *testing.T, script string, args ...string) string {
	t.Helper()
	out, err := exec.Command("sh", append([]string{"-c", script, "sh"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("%v : %s", err, out)
	}
	return string(out)
}

// Le relevé fait dans le conteneur : jeton lu du conteneur, jamais en argv, usage.json écrit, 429 → recul, relevé récent → aucun appel.
func TestRelevéConsommationConteneur281(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl absent")
	}
	var calls, code atomic.Int32
	code.Store(200)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer CANARYCLAUDETOKEN" {
			w.WriteHeader(401)
			return
		}
		if c := int(code.Load()); c != 200 {
			w.WriteHeader(c)
			return
		}
		_, _ = w.Write([]byte(`{"limits":[{"kind":"session","percent":12,"severity":"ok"}]}`))
	}))
	defer srv.Close()
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, ".credentials.json"), []byte(`{"claudeAiOauth":{"accessToken":"CANARYCLAUDETOKEN","expiresAt":1}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	runUsageScript(t, userUsageFetchScript, d, srv.URL)
	cache := filepath.Join(d, "claude-launcher-cache")
	if b, err := os.ReadFile(filepath.Join(cache, "usage.json")); err != nil || !strings.Contains(string(b), `"limits"`) || calls.Load() != 1 {
		t.Fatalf("usage.json : %q %v (appels %d)", b, err, calls.Load())
	}
	if h, _ := filepath.Glob(filepath.Join(cache, ".usage.*")); len(h) != 0 {
		t.Errorf("fichiers temporaires laissés : %v", h)
	}
	runUsageScript(t, userUsageFetchScript, d, srv.URL) // frais : aucun appel
	if calls.Load() != 1 {
		t.Errorf("appel malgré un relevé récent (%d)", calls.Load())
	}
	out := runUsageScript(t, userUsageReadScript, d)
	if strings.Contains(out, "CANARYCLAUDETOKEN") || !strings.HasPrefix(out, "C1\n") {
		t.Fatalf("lecture : %q", out)
	}
	// 429 : usage.json périmé, recul
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(filepath.Join(cache, "usage.json"), old, old)
	code.Store(429)
	runUsageScript(t, userUsageFetchScript, d, srv.URL)
	if b, _ := os.ReadFile(filepath.Join(cache, "usage.json.err")); !strings.Contains(string(b), "trop d") {
		t.Errorf(".err : %q", b)
	}
	n := calls.Load()
	runUsageScript(t, userUsageFetchScript, d, srv.URL)
	if calls.Load() != n {
		t.Error("nouvel appel pendant le recul")
	}
	if st, _ := os.Stat(filepath.Join(cache, "usage.json.wait")); st == nil {
		t.Error(".wait absent")
	}
}

func TestLectureSansIdentifiants281(t *testing.T) {
	d := t.TempDir()
	out := runUsageScript(t, userUsageReadScript, d)
	if bu := ParseBackendUsage(out); bu.Connected {
		t.Errorf("connecté sans identifiants : %q", out)
	}
	_ = os.WriteFile(filepath.Join(d, ".credentials.json"), nil, 0o600) // vide : non connecté
	if bu := ParseBackendUsage(runUsageScript(t, userUsageReadScript, d)); bu.Connected {
		t.Error("fichier vide pris pour une connexion")
	}
}

package desktop

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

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
		w.Header().Set("anthropic-ratelimit-unified-5h-utilization", "0.42") // LOT-5 : la consommation est lue dans les en-têtes de limites
		w.Header().Set("anthropic-ratelimit-unified-5h-reset", "1767225600")
		w.Header().Set("anthropic-ratelimit-unified-5h-status", "allowed")
		_, _ = w.Write([]byte(`{"content":[]}`))
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(core.SetClaudeUsageURLForTest(srv.URL))
}

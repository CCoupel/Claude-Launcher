package desktop

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// Limite de session : l'alerte ROUGE « limite claude atteinte jusqu'à … » est présente quand la fenêtre est rejected, à 100 %, ou rejected au niveau GLOBAL (claim), en 200 comme en 429 ;
// un simple allowed_warning n'en produit aucune (contrat §4 amendé).
func TestLimitAlert291(t *testing.T) {
	reset := fmt.Sprint(time.Now().Add(2 * time.Hour).Unix())
	for name, c := range map[string]struct {
		code int
		h    map[string]string
		want bool
	}{
		"5h rejected à 100 % (200)": {200, map[string]string{"anthropic-ratelimit-unified-5h-utilization": "1.0", "anthropic-ratelimit-unified-5h-reset": reset, "anthropic-ratelimit-unified-5h-status": "rejected", "anthropic-ratelimit-unified-representative-claim": "five_hour"}, true},
		"5h à 100 % sans statut":    {200, map[string]string{"anthropic-ratelimit-unified-5h-utilization": "1.0", "anthropic-ratelimit-unified-5h-reset": reset}, true},
		"429 + en-têtes rejected":   {429, map[string]string{"anthropic-ratelimit-unified-5h-utilization": "1.0", "anthropic-ratelimit-unified-5h-reset": reset, "anthropic-ratelimit-unified-5h-status": "rejected"}, true},
		"429 statut global seul":    {429, map[string]string{"anthropic-ratelimit-unified-status": "rejected", "anthropic-ratelimit-unified-representative-claim": "five_hour", "anthropic-ratelimit-unified-reset": reset}, true},
		"allowed_warning":           {200, map[string]string{"anthropic-ratelimit-unified-5h-utilization": "0.80", "anthropic-ratelimit-unified-5h-reset": reset, "anthropic-ratelimit-unified-5h-status": "allowed_warning"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for k, v := range c.h {
					w.Header().Set(k, v)
				}
				w.WriteHeader(c.code)
			}))
			defer srv.Close()
			defer core.SetClaudeUsageURLForTest(srv.URL)()
			defer userUsageEvery.set(10 * time.Millisecond)()
			u := space291(t, oat291)
			var got []Alert
			deadline := time.Now().Add(10 * time.Second)
			for time.Now().Before(deadline) {
				fill286(u)
				time.Sleep(60 * time.Millisecond)
				u.usageCache.mu.Lock()
				have := u.usageCache.have
				u.usageCache.mu.Unlock()
				if have {
					break
				}
			}
			for _, al := range u.githubAlerts() {
				if strings.HasPrefix(al.Kind, "claude-") {
					got = append(got, al)
				}
			}
			if !c.want {
				if len(got) != 0 {
					t.Errorf("alerte inattendue : %+v", got)
				}
				return
			}
			if len(got) == 0 || got[0].Color != "red" || !strings.Contains(got[0].Text, "limite claude atteinte jusqu'à") || got[0].Click {
				t.Errorf("alerte rouge « limite claude atteinte jusqu'à … » absente : %+v", got)
			}
		})
	}
}

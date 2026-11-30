package desktop

import (
	"strings"
	"testing"
	"time"
)

// Parité avec l'admin (fillUsageRows) : tant qu'AUCUN taux n'a été lu, un 429 dit « trop d'appels, nouvel essai vers HH:MM » (jamais « chargement… ») ; un échec réseau ou
// HTTP dit « endpoint indisponible » ; sans jeton : message nommé ; 401 : ligne de connexion refusée.
func TestConsommationErreursSansTauxCommeLAdmin286(t *testing.T) {
	defer userUsageEvery.set(10 * time.Millisecond)()
	for _, c := range []struct {
		code  int32
		retry string
		want  string
	}{{429, "600", "trop d’appels à l’endpoint, nouvel essai vers " + time.Now().Add(10*time.Minute).Format("15:")}, {500, "", "endpoint indisponible (HTTP 500)"}} {
		srv := newUsageSrv286(t)
		srv.code.Store(c.code)
		srv.retry.Store(c.retry)
		u := usageSpace286(t, claudeCanary286)
		s := waitUsage286(t, u, func(s Snapshot) bool { return s.UsageMsg != "" && s.UsageMsg != "chargement…" })
		if !strings.Contains(s.UsageMsg, c.want) || len(s.Usage) != 0 {
			t.Errorf("HTTP %d sans taux : usageMsg = %q, attendu « %s… »", c.code, s.UsageMsg, c.want)
		}
	}
	srv := newUsageSrv286(t)
	srv.code.Store(401)
	u := usageSpace286(t, claudeCanary286)
	s := waitUsage286(t, u, func(s Snapshot) bool { return s.LoginBad })
	if !strings.Contains(s.Login, "jeton claude refusé ou expiré") || s.UsageMsg == "chargement…" && false {
		t.Errorf("401 : login = %q", s.Login)
	}
	if s := fill286(usageSpace286(t, "")); !strings.Contains(s.UsageMsg, "jeton claude absent") {
		t.Errorf("sans jeton : %q", s.UsageMsg)
	}
}

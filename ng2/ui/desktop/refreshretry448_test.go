package desktop

import (
	"testing"
	"time"
)

// #448 : durée relative restante avant un nouveau ⟳ (champ `retryIn` de la ligne du projet) — décroît, puis s'annule une fois le délai écoulé.
func TestRecentRefreshRetryInRelatif448(t *testing.T) {
	u := &userSpace{}
	now := time.Now()
	u.markRefreshed("b/c/p", now)
	if n, _, ok := u.recentRefresh("b/c/p", now.Add(10*time.Second)); !ok || n != 20 {
		t.Errorf("à +10 s : retryIn=%d recent=%v, attendu 20 true", n, ok)
	}
	if n, _, ok := u.recentRefresh("b/c/p", now.Add(31*time.Second)); ok || n != 0 {
		t.Errorf("à +31 s : retryIn=%d recent=%v, attendu 0 false", n, ok)
	}
	if n, _, ok := u.recentRefresh("autre", now); ok || n != 0 {
		t.Errorf("projet jamais relu : retryIn=%d recent=%v", n, ok)
	}
}

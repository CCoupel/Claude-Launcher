package desktop

import (
	"testing"

	"claude-launcher-ng2/core"
)

// #388 (security delta 3) : un client authentifié ne forge pas d'évènement système au journal — /api/call {"method":"trace.error"} est journalisé « unknown » ;
// une méthode réelle (R1 ou non) garde son nom.
func TestAuditCallNeForgePasLesEvenementsSysteme388(t *testing.T) {
	s := ed255Start(t)
	for _, m := range []string{"trace.error", "backends.error", "backend.ok", "backend.unreachable", "backend.companion.recreate", "account.allowPrivate"} {
		ed255Do(t, s, "ccoupel", m, map[string]any{})
	}
	ed255Do(t, s, "ccoupel", "accountList", map[string]any{}) // R1 réelle
	n := map[string]int{}
	for _, l := range s.auditLines(t) {
		m, _ := l["method"].(string)
		n[m]++
	}
	for _, f := range []string{"trace.error", "backends.error", "backend.ok", "backend.unreachable", "backend.companion.recreate", "account.allowPrivate"} {
		if n[f] != 0 {
			t.Errorf("ligne forgée « %s » au journal (%d)", f, n[f])
		}
	}
	if n["unknown"] < 6 {
		t.Errorf("les 6 appels forgés devaient être « unknown » : %v", n)
	}
	if n["accountList"] == 0 {
		t.Errorf("accountList dégradée à tort : %v", n)
	}
	// aucune méthode classée n'est dégradée (R1 ou non), ni les noms d'évènements système ne passent
	for _, m := range core.ClassifiedMethods() {
		if got := auditClientMethod(m); got != m {
			t.Errorf("méthode classée %q dégradée en %q", m, got)
		}
	}
	for _, f := range []string{"backend.call", "project.recreate", "account.revoke", "user.vault.set", "vault.migrate", "events", "files"} {
		if got := auditClientMethod(f); got != "unknown" {
			t.Errorf("nom d'évènement système %q accepté d'un client : %q", f, got)
		}
	}
}

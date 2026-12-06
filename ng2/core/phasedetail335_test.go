package core

import (
	"strings"
	"testing"
)

// Revue T6 (majeur 17) : les commandes de setup affichées ne montrent aucun secret.
func TestPhaseDetailMasqueLesSecrets335(t *testing.T) {
	for _, c := range []struct{ in, secret string }{
		{"git clone https://bob:hunter2pw@example.com/a/b.git", "hunter2pw"},
		{"curl -H 'Authorization: Bearer abcdef123456SECRET' https://x", "abcdef123456SECRET"},
		{"export API_KEY=supersecretvalue99 && run", "supersecretvalue99"},
		{"echo ghp_abcdefghijklmnopqrstuvwxyz0123456789", "ghp_abcdefghijklmnopqrstuvwxyz0123456789"},
		{"deploy --password=pw12345xyz --token abc999tokenvalue", "pw12345xyz"},
	} {
		if got := phaseDetail(c.in); strings.Contains(got, c.secret) {
			t.Errorf("phaseDetail(%q) = %q : secret affiché", c.in, got)
		}
	}
	long := strings.Repeat("a", 50) + " API_KEY=" + strings.Repeat("S", 80)
	if got := phaseDetail(long); strings.Contains(got, "SSSS") {
		t.Errorf("secret coupé par la troncature : %q", got)
	}
}

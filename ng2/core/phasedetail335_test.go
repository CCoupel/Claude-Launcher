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

// QA 6.2 (mineur) : coupe à 60 caractères, une seule ellipse.
func TestPhaseDetailCoupeProprement335(t *testing.T) {
	for _, in := range []string{
		strings.Repeat("abcdefghi ", 12),
		strings.Repeat("a", 58) + " " + strings.Repeat("S", 50),
		"echo " + strings.Repeat("x", 54) + " API_KEY=" + strings.Repeat("S", 80),
		"# " + strings.Repeat("Z", 60) + " " + strings.Repeat("Y", 60),
	} {
		got := phaseDetail(in)
		if n := len([]rune(got)); n > 60 {
			t.Errorf("%q : %d caractères", got, n)
		}
		if strings.Contains(got, "……") { // deux masques distincts séparés par une espace restent permis
			t.Errorf("%q : ellipse doublée", got)
		}
		if len([]rune(in)) > 70 && len([]rune(got)) < 55 && !strings.Contains(got, "…") {
			t.Errorf("%q : coupe sans ellipse", got)
		}
	}
	if got := phaseDetail(strings.Repeat("abcdefghi ", 12)); len([]rune(got)) != 60 || !strings.HasSuffix(got, "…") {
		t.Errorf("coupe d'une commande longue : %q (%d)", got, len([]rune(got)))
	}
}

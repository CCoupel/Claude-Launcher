package core

import (
	"strings"
	"testing"
)

// Revue LOT-6 (majeur 34) : le message de newJob masque NOM=valeur, options secrètes, Bearer, jetons, identifiants d'URL ; contrôles et bidi retirés ; borne de 300 appliquée APRÈS le masquage.
func TestSafeJobMessageMasqueLesSecrets(t *testing.T) {
	for _, c := range []struct{ in, secret string }{
		{"export API_KEY=hunter2 échoué", "hunter2"},
		{"PASSWORD=s3cretpw failed", "s3cretpw"},
		{"run --token abc999tokenvalue", "abc999tokenvalue"},
		{"run --password=pw12345xyz", "pw12345xyz"},
		{"curl -H 'Authorization: Bearer abcdef123456SECRET' x", "abcdef123456SECRET"},
		{"git ghp_abcdefghijklmnopqrstuvwxyz0123456789", "ghp_abcdefghijklmnopqrstuvwxyz0123456789"},
		{"clone https://bob:hunter2pw@example.com/r.git", "hunter2pw"},
	} {
		if got := SafeJobMessage(c.in); strings.Contains(got, c.secret) {
			t.Errorf("SafeJobMessage(%q) = %q : secret affiché", c.in, got)
		}
	}
	got := SafeJobMessage("a\x1b[31mb\u0085c‮d⁦e " + strings.Repeat("x", 100) + " API_KEY=" + strings.Repeat("S", 400))
	for _, r := range got {
		if r < 0x20 || (r >= 0x80 && r <= 0x9f) || r == 0x202e || r == 0x2066 {
			t.Fatalf("caractère interdit U+%04X : %q", r, got)
		}
	}
	if strings.Contains(got, "SSSS") || len([]rune(got)) > 301 {
		t.Errorf("secret ou longueur : %q", got)
	}
	if got := SafeJobMessage("échec : le dépôt est inaccessible"); got != "échec : le dépôt est inaccessible" {
		t.Errorf("texte ordinaire altéré : %q", got)
	}
}

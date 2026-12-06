package desktop

import (
	"strings"
	"testing"
)

// Audit sécurité LOT-6 (moyen) : le message de newJob, admin comme utilisateur, ne porte ni contrôle C0/C1, ni bidi, ni secret, ni plus de 300 caractères.
func TestNewJobMsgAssaini(t *testing.T) {
	bad := "échec\x1b[31m rouge\u0085 ‮ inversé ⁦x ghp_abcdefghijklmnopqrstuvwxyz0123456789 https://bob:hunter2pw@example.com/r.git " + strings.Repeat("z", 600)
	j := NewJob{State: "failed", Msg: bad}.frozen()
	for _, r := range j.Msg {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) || r == 0x202e || r == 0x2066 {
			t.Fatalf("caractère interdit U+%04X dans %q", r, j.Msg)
		}
	}
	for _, s := range []string{"ghp_abcdefghijklmnopqrstuvwxyz0123456789", "hunter2pw"} {
		if strings.Contains(j.Msg, s) {
			t.Errorf("secret %q dans %q", s, j.Msg)
		}
	}
	if n := len([]rune(j.Msg)); n > 301 {
		t.Errorf("message de %d caractères", n)
	}
	if !strings.HasPrefix(j.Msg, "échec") {
		t.Errorf("début perdu : %q", j.Msg)
	}
}

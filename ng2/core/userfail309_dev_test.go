package core

import (
	"strings"
	"testing"
	"time"
)

// #309 : la cause est filtrée, assainie, bornée à 300 caractères, de nature connue ; elle survit à l'aller-retour JSON ; une nature inconnue ou un message à balise est refusé.
func TestProjectFailShapeAndRoundTrip309(t *testing.T) {
	long := "outils manquants : " + strings.Repeat("é", 500)
	f := NewProjectFail(long+" <b>x</b>\n", time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC))
	if n := len([]rune(f.Msg)); n > 300 || strings.ContainsAny(f.Msg, "<>\n") {
		t.Fatalf("message non borné ou non assaini (%d) : %q", n, f.Msg)
	}
	if f.Kind != FailTools {
		t.Errorf("nature %q, attendu tools", f.Kind)
	}
	m := ProjectMeta{Team: []string{}, Seen: time.Now().UTC(), Fail: &f}
	b, err := m.JSON()
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseProjectState(b)
	if err != nil || back.Fail == nil || back.Fail.Kind != FailTools || back.Fail.Msg != f.Msg {
		t.Fatalf("aller-retour : %+v %v", back.Fail, err)
	}
	for _, raw := range []string{
		`{"branch":"","dirty":false,"ahead":0,"behind":0,"head":"","tpl":"","team":[],"seen":"2026-12-02T10:00:00Z","fail":{"kind":"zzz","msg":"x","at":"2026-12-02T10:00:00Z"}}`,
		`{"branch":"","dirty":false,"ahead":0,"behind":0,"head":"","tpl":"","team":[],"seen":"2026-12-02T10:00:00Z","fail":{"kind":"other","msg":"<script>","at":"2026-12-02T10:00:00Z"}}`,
	} {
		if _, err := ParseProjectState([]byte(raw)); err == nil {
			t.Errorf("accepté à tort : %s", raw)
		}
	}
}

func TestFailKindOf309(t *testing.T) {
	for msg, want := range map[string]string{
		"outils manquants (gh)": FailTools, "sudo inutilisable dans l'image : x": FailTools,
		"stockage refusé : /space": FailStorage, "abandon des privilèges refusé": FailPrivs,
		"le conteneur n'est pas prêt (démarrage trop long)": FailTimeout, "autre chose": FailOther,
	} {
		if got := FailKindOf(msg); got != want {
			t.Errorf("%q : %s, attendu %s", msg, got, want)
		}
	}
}

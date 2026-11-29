package core

import "testing"

// Réglages d'affichage d'un projet utilisateur : un ancien state.json (sans ces clés) reste lisible ; les bornes sont tenues.
func TestEtatProjetReglagesAffichage275(t *testing.T) {
	old := `{"branch":"main","dirty":false,"ahead":0,"behind":0,"head":"abc","tpl":"","team":[],"seen":"2026-11-01T10:00:00Z"}`
	m, err := ParseProjectState([]byte(old))
	if err != nil || m.Color != "" || m.Layout != "" || m.HideIdle != "" {
		t.Fatalf("ancien état : %v %+v", err, m)
	}
	ok := `{"branch":"main","team":[],"seen":"2026-11-01T10:00:00Z","color":"200","layout":"left","hideIdle":"auto"}`
	if m, err := ParseProjectState([]byte(ok)); err != nil || m.Color != "200" || m.Layout != "left" || m.HideIdle != "auto" {
		t.Fatalf("état avec réglages : %v %+v", err, m)
	}
	for _, bad := range []string{`"color":"256"`, `"color":"-1"`, `"color":"007"`, `"color":"x"`, `"layout":"diag"`, `"hideIdle":"oui"`} {
		if _, err := ParseProjectState([]byte(`{"team":[],"seen":"2026-11-01T10:00:00Z",` + bad + `}`)); err == nil {
			t.Errorf("réglage hors bornes accepté : %s", bad)
		}
	}
}

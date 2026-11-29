package core

import (
	"encoding/json"
	"strings"
	"testing"
)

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

// La commande de démarrage porte les hooks d'attente (JSON valide, mêmes commandes que l'admin) et la variable CL_ATTENTION_DIR du projet.
func TestCommandeDemarrageAttention275(t *testing.T) {
	c := UserStartCommand("cat", "proj")
	if !strings.Contains(c, "CL_ATTENTION_DIR='/space/PROJETS/cat/proj/.claude-launcher/attention'") || !strings.Contains(c, "claude --settings ") {
		t.Fatalf("commande : %s", c)
	}
	var s struct {
		Hooks map[string][]struct {
			Matcher string
			Hooks   []struct{ Type, Command string }
		}
	}
	if err := json.Unmarshal([]byte(UserAttentionHooksSettings()), &s); err != nil || len(s.Hooks["PreToolUse"]) != 1 || s.Hooks["PreToolUse"][0].Matcher != "AskUserQuestion" ||
		!strings.Contains(s.Hooks["PreToolUse"][0].Hooks[0].Command, attentionHookMark) || len(s.Hooks) != 6 {
		t.Fatalf("hooks : %v %+v", err, s)
	}
}

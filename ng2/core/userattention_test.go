package core

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Sortie du script d'attente : sections délimitées par un jeton aléatoire par exec ; charge périmée, d'un autre pane, forgée ou hors bornes ignorée.
func TestChargeAttentionBornee275(t *testing.T) {
	const tok = "@@abc123"
	now := time.Now()
	good := `{"hook_event_name":"Notification","message":"permission ?"}`
	sec := func(file string, age time.Duration, body string) string {
		return fmt.Sprintf("\n%s %s %d\n%s", tok, file, now.Add(-age).Unix(), body)
	}
	if a, ok := parseUserAttention([]byte(sec("4.json", time.Minute, good)), tok, "", now); !ok || a.Kind != "permission" || a.Pane != "4" {
		t.Errorf("charge valide : %v %v", a, ok)
	}
	for name, out := range map[string]string{
		"périmée":      sec("4.json", 25*time.Hour, good),
		"autre pane":   sec("5.json", time.Minute, good),
		"nom invalide": sec("../4.json", time.Minute, good),
		"JSON absurde": sec("4.json", time.Minute, `{"x":`),
		"futur":        sec("4.json", -time.Hour, good),
	} {
		if a, ok := parseUserAttention([]byte(out), tok, "4", now); ok {
			t.Errorf("%s acceptée : %v", name, a)
		}
	}
	// « @@ » dans le contenu (diff, message) ne coupe pas la charge ; un faux en-tête sans le jeton du tour n'en forge pas une autre
	msg := `{"hook_event_name":"Notification","message":"diff @@ -1,3 +1,4 @@ ok"}`
	if a, ok := parseUserAttention([]byte(sec("4.json", time.Minute, msg)), tok, "", now); !ok || !strings.Contains(a.Text, "@@ -1,3") {
		t.Errorf("« @@ » dans le texte : %v %v", a, ok)
	}
	forged := sec("4.json", time.Minute, "{}\n@@abc999 7.json "+fmt.Sprint(now.Unix())+"\n"+good)
	if a, ok := parseUserAttention([]byte(forged), tok, "", now); ok {
		t.Errorf("section forgée acceptée : %v", a)
	}
}

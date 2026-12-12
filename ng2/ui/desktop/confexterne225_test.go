package desktop

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// #225 → v8 (#299) : l'édition EXTÉRIEURE de la conf de l'utilisateur (config.json › conf) est relue à l'ouverture suivante —
// la copie en mémoire périmée ne sert pas. Reprend l'invariant de TestOuvertureApresEditionExternePorteLaNouvelleValeur225
// (config.conf global de la coque, ignoré de l'instance §7 bis) sur la conf PROPRE à l'utilisateur.
func TestOuvertureRelitLaConfEditeeExterieurement225(t *testing.T) {
	u := ut4Start(t)
	if r := u.do(t, "alice", "configApply", map[string]any{"kind": "config.conf", "changes": changes281("CLAUDE_OPTIONS", "--opt-avant")}); r["saved"] != true {
		t.Fatalf("configApply : %v", r)
	}
	u.create(t)
	// édition extérieure (éditeur de texte) : même fichier, nouvelle valeur, date postérieure
	sp, err := core.NewIdentity("github-1111")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(sp.SettingsPath())
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if json.Unmarshal(b, &doc) != nil {
		t.Fatalf("config.json illisible : %s", b)
	}
	conf, _ := doc["conf"].(map[string]any)
	conf["CLAUDE_OPTIONS"] = "--opt-apres"
	nb, _ := json.Marshal(doc)
	if err := os.WriteFile(sp.SettingsPath(), nb, 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(10 * time.Second)
	_ = os.Chtimes(sp.SettingsPath(), future, future)
	// create a déjà ouvert le projet (avec l'ancienne conf) : on ferme l'onglet pour que « open » relance une VRAIE ouverture
	u.do(t, "alice", "close", map[string]any{"path": p4})
	u.do(t, "alice", "closeConfirm", map[string]any{"path": p4})
	until353(t, "onglet fermé", func() bool {
		tabs, _ := u.do(t, "alice", "init", map[string]any{})["state"].(map[string]any)["tabs"].([]any)
		for _, tb := range tabs {
			if m, _ := tb.(map[string]any); m["path"] == p4 {
				return false
			}
		}
		return true
	})
	mark := len(u.calls())
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	calls := u.calls()[mark:]
	if !strings.Contains(calls, "claude --opt-apres --settings") || strings.Contains(calls, "--opt-avant") {
		t.Errorf("la conf éditée à l'extérieur n'est pas celle de l'ouverture :\n%s", calls)
	}
}

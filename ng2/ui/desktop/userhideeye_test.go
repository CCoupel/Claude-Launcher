package desktop

import (
	"testing"
	"time"
)

// Carte Team d'un projet d'utilisateur : l'œil du masquage des teammates (#188, #209) a besoin de `teamHead.hideIdle` (mode, activé, délai, global) comme la carte
// de l'admin (readTeamHead) ; l'état est celui du PROJET de l'utilisateur (projectApply hideIdle), jamais celui de l'admin.
func TestCarteTeamPorteLOeilDuMasquage(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	hide := func() map[string]any {
		t.Helper()
		c := u.do(t, "alice", "cardsFor", map[string]any{"path": p4})
		th, _ := c["teamHead"].(map[string]any)
		hi, _ := th["hideIdle"].(map[string]any)
		return hi
	}
	hi := hide()
	if hi == nil || hi["mode"] != "default" || hi["global"] == nil {
		t.Fatalf("carte sans teamHead.hideIdle (pas d'œil) : %v", hi)
	}
	if r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "hideIdle": "auto"}); r["ok"] != true {
		t.Fatalf("projectApply hideIdle : %v", r)
	}
	if hi := hide(); hi["mode"] != "auto" {
		t.Errorf("l'état de l'œil ne suit pas projectApply : %v", hi)
	}
}

package desktop

import (
	"testing"
	"time"
)

// #275 (cycle 2, points 2 et 3) : la carte du projet SÉLECTIONNÉ est renvoyée sans que l'interface la redemande (comme refreshCards de l'admin), et la
// fermeture est visible tout de suite : onglet retiré, projet « arrêté » dans le dernier état poussé, jamais un état plus ancien qui l'écraserait.
func TestCarteTenueAJourEtFermetureRapide275(t *testing.T) {
	old := userCardEvery
	userCardEvery = 200 * time.Millisecond
	defer func() { userCardEvery = old }()
	u := ut4Start(t)
	u.create(t)
	ev, cancel := u.stream(t, "alice")
	defer cancel()
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	u.do(t, "alice", "select", map[string]any{"path": p4})
	if len(ev.wait("cards", 5*time.Second)) == 0 {
		t.Fatal("aucune carte renvoyée au projet sélectionné")
	}
	n0 := len(ev.named("cards"))
	u.do(t, "alice", "close", map[string]any{"path": p4})
	start := time.Now()
	u.do(t, "alice", "closeConfirm", map[string]any{"path": p4})
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		cs := ev.named("cards")
		if len(cs) > n0 {
			if d, _ := cs[len(cs)-1]["data"].(map[string]any); d != nil && d["stopped"] == true {
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	cs := ev.named("cards")
	if d, _ := cs[len(cs)-1]["data"].(map[string]any); d == nil || d["stopped"] != true {
		t.Fatalf("carte non mise à jour après la fermeture (%d cartes, %v)", len(cs), cs[len(cs)-1])
	}
	t.Logf("fermeture visible sur la carte après %v", time.Since(start))
	sts := ev.named("state")
	last, _ := sts[len(sts)-1]["data"].(map[string]any)
	for _, tb := range last["tabs"].([]any) {
		if tb.(map[string]any)["path"] == p4 {
			t.Fatalf("dernier état poussé : onglet encore présent : %v", tb)
		}
	}
}

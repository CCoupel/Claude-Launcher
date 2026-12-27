package desktop

import (
	"encoding/json"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// #455 (LOT-4, v8.4.0) — cards.team[].forced : "" | "visible" ; pinned conservé (même valeur).
// Écrit depuis contracts/desktop-dispatch.md « v8.4.0 — visibilité forcée ».

func TestTeamRowForcedJSON455(t *testing.T) {
	rows := teamRows([]core.TeamLine{
		{Name: "dev-a", Started: true, Pinned: true, Forced: true},
		{Name: "dev-b", Started: true},
		{Name: "dev-c", Started: true, Hidden: true},
	})
	want := []struct {
		forced string
		pinned bool
	}{{"visible", true}, {"", false}, {"", false}}
	for i, w := range want {
		b, _ := json.Marshal(rows[i])
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		f, ok := m["forced"]
		if !ok {
			t.Fatalf("ligne %d : champ forced absent du JSON : %s", i, b)
		}
		if f != w.forced {
			t.Errorf("ligne %d : forced = %v, attendu %q (%s)", i, f, w.forced, b)
		}
		if m["pinned"] != w.pinned {
			t.Errorf("ligne %d : pinned = %v, attendu %v (rétrocompatible)", i, m["pinned"], w.pinned)
		}
	}
}

// Projet fermé : aucune ligne forcée.
func TestTeamRowForcedNeutral455(t *testing.T) {
	b, _ := json.Marshal(TeamRow{Name: "qa"})
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	if f, ok := m["forced"]; !ok || f != "" {
		t.Errorf("forced du JSON neutre = %v (%v) : %s", f, ok, b)
	}
}

// teamToggle (tmux réel) : double-clic sur un inactif visible → forcé visible (le pane reste), second →
// retour à l'état normal ; jamais « caché à la main » ; refus conservés (actif, leader).
func TestTeamToggleForcedCycle455(t *testing.T) {
	a, _, ps0, mates, tm := h188Project(t, "")
	pt := h188Term(a, ps0)
	leader := pt.lastLayout().Leader
	actif, calme := mates[0], mates[1]
	toggle := func(pane string) map[string]any {
		t.Helper()
		raw, _ := json.Marshal(map[string]string{"path": ps0, "pane": pane})
		res, err := a.Dispatch("teamToggle", raw)
		if err != nil {
			t.Fatal(err)
		}
		return res.(map[string]any)
	}
	selRaw, _ := json.Marshal(map[string]string{"path": ps0})
	if _, err := a.Dispatch("select", selRaw); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(15 * time.Second); ; time.Sleep(50 * time.Millisecond) { // condition : team lue, recensement fait
		pt.mu.Lock()
		ready := pt.team != nil && len(pt.vis) >= 3
		pt.mu.Unlock()
		if ready {
			break
		}
		if time.Now().After(end) {
			t.Fatal("team non lue par le watcher")
		}
	}
	row := func() TeamRow {
		t.Helper()
		for _, tr := range h188Team(t, a, ps0) {
			if tr.Pane == calme {
				return tr
			}
		}
		t.Fatal("ligne du teammate calme absente")
		return TeamRow{}
	}
	for _, p := range []string{actif, leader} {
		if res := toggle(p); res["ok"] != false || res["msg"] == "" {
			t.Fatalf("bascule permise sur %s : %v", p, res)
		}
	}
	if r := row(); r.Forced != "" || r.Hidden {
		t.Fatalf("état initial : %+v", r)
	}
	if res := toggle(calme); res["ok"] != true {
		t.Fatalf("normal → forcé visible : %v", res)
	}
	if r := row(); r.Forced != "visible" || r.Hidden || !r.Pinned {
		t.Fatalf("après le 1er double-clic : %+v (attendu forcé visible, non caché)", r)
	}
	if v := tm("show-options", "-wqv", "-t", leader, "@cl_panevis"); v != calme+":s" {
		t.Fatalf("@cl_panevis = %q, attendu %q (jamais « h »)", v, calme+":s")
	}
	if res := toggle(calme); res["ok"] != true {
		t.Fatalf("forcé visible → normal : %v", res)
	}
	if r := row(); r.Forced != "" || r.Pinned {
		t.Fatalf("après le 2e double-clic : %+v (attendu état normal)", r)
	}
	if v := tm("show-options", "-wqv", "-t", leader, "@cl_panevis"); v != "" {
		t.Fatalf("@cl_panevis = %q, attendu vide", v)
	}
}

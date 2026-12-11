//go:build !windows

package desktop

// #153 / #299 : organisation d'un projet du poste (top | left) portée par l'INSTANCE de l'identité : le bouton de bascule (projectApply layout)
// remet le projet ouvert en page tout de suite (pas au prochain tour du surveillant), « Comme le réglage global » = layout "" ; valeur inconnue refusée.

import (
	"strings"
	"testing"
	"time"
)

// l153LeaderW : largeur du leader (%), 0 : inconnue.
func l153LeaderW(a *App, id string) float64 {
	l := h188Term(a, id).lastLayout()
	if l == nil || l.Cols == 0 || len(l.Panes) == 0 {
		return 0
	}
	lead := l.Panes[0]
	for _, p := range l.Panes {
		if p.ID < lead.ID {
			lead = p
		}
	}
	return float64(lead.W) * 100 / float64(l.Cols)
}

func l153Wait(t *testing.T, a *App, id, what string, within time.Duration, pred func(w float64) bool) time.Duration {
	t.Helper()
	t0 := time.Now()
	for time.Since(t0) < within {
		if w := l153LeaderW(a, id); w > 0 && pred(w) {
			return time.Since(t0)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%s : leader à %.0f %% après %v", what, l153LeaderW(a, id), within)
	return 0
}

func TestLayoutBasculeImmediateSurLInstance153(t *testing.T) {
	a, _, id, _, _ := h188Project(t, "")
	l153Wait(t, a, id, "top initial", 20*time.Second, func(w float64) bool { return w > 90 })
	res := dispatchJSON(t, a, "projectApply", map[string]any{"path": id, "layout": "left"})
	if res["ok"] != true {
		t.Fatalf("projectApply left : %v", res)
	}
	if d := l153Wait(t, a, id, "bascule vers left", 3*time.Second, func(w float64) bool { return w > 30 && w < 60 }); d > time.Second {
		t.Errorf("bascule vers left après %v, attendu moins d'une seconde", d)
	}
	if res = dispatchJSON(t, a, "projectApply", map[string]any{"path": id, "layout": ""}); res["ok"] != true {
		t.Fatalf("projectApply \"\" : %v", res)
	}
	if d := l153Wait(t, a, id, "retour au défaut (top)", 3*time.Second, func(w float64) bool { return w > 90 }); d > time.Second {
		t.Errorf("retour après %v, attendu moins d'une seconde", d)
	}
}

func TestLayoutReglagesEtRefusInconnu153(t *testing.T) {
	a, _, id, _, _ := h188Project(t, "")
	s := dispatchJSON(t, a, "projectSettings", map[string]any{"path": id})
	if s["layout"] != "top" || s["layoutAuto"] != true {
		t.Errorf("défaut : layout=%v layoutAuto=%v, attendu top / true", s["layout"], s["layoutAuto"])
	}
	if ls, _ := s["layouts"].([]any); len(ls) != 2 {
		t.Errorf("layouts = %v, attendu top et left", s["layouts"])
	}
	if r := dispatchJSON(t, a, "projectApply", map[string]any{"path": id, "layout": "left"}); r["ok"] != true {
		t.Fatalf("projectApply left : %v", r)
	}
	if s = dispatchJSON(t, a, "projectSettings", map[string]any{"path": id}); s["layout"] != "left" || s["layoutAuto"] != false {
		t.Errorf("exception : layout=%v layoutAuto=%v, attendu left / false", s["layout"], s["layoutAuto"])
	}
	r := dispatchJSON(t, a, "projectApply", map[string]any{"path": id, "layout": "diagonal", "color": "99"})
	if r["ok"] != false || !strings.Contains(strings.ToLower(r["msg"].(string)), "organisation") {
		t.Errorf("organisation inconnue = %v, attendu un refus nommé", r)
	}
}

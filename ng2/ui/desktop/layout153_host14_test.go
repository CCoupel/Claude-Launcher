//go:build !windows

package desktop

// #153 / #299 : organisation d'un projet du poste (top | left) portée par l'INSTANCE de l'identité : le bouton de bascule (projectApply layout)
// remet le projet ouvert en page tout de suite (pas au prochain tour du surveillant), « Comme le réglage global » = layout "" ; valeur inconnue refusée.

import (
	"encoding/json"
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

// Bascule avant la persistance (partage lent) : la mise en page précède l'écriture ; projectSettings pendant l'écriture montre déjà la nouvelle organisation ;
// la réponse n'arrive qu'après l'écriture. (#153 — équivalent de TestLayoutAppliedBeforeConfigIsWritten, sur l'instance.)
func TestLayoutAvantLaPersistanceEcritureLente153(t *testing.T) {
	a, _, id, _, _ := h188Project(t, "")
	l153Wait(t, a, id, "top initial", 20*time.Second, func(w float64) bool { return w > 90 })
	persistDelay.Store(int64(1500 * time.Millisecond))
	defer persistDelay.Store(0)
	t0 := time.Now()
	replied := make(chan map[string]any, 1)
	go func() {
		b, _ := json.Marshal(map[string]any{"path": id, "layout": "left"})
		res, _ := a.Dispatch("projectApply", b)
		m, _ := res.(map[string]any)
		replied <- m
	}()
	l153Wait(t, a, id, "left", 2*time.Second, func(w float64) bool { return w > 30 && w < 60 })
	if d := time.Since(t0); d > time.Second {
		t.Errorf("mise en page après %v, attendu moins d'une seconde malgré l'écriture retardée", d)
	}
	if s := dispatchJSON(t, a, "projectSettings", map[string]any{"path": id}); s["layout"] != "left" || s["layoutAuto"] != false {
		t.Errorf("projectSettings pendant l'écriture : layout=%v auto=%v, attendu left explicite", s["layout"], s["layoutAuto"])
	}
	select {
	case r := <-replied:
		if r["ok"] != true {
			t.Errorf("réponse après l'écriture : %v", r)
		}
		if time.Since(t0) < time.Second {
			t.Errorf("réponse rendue avant la fin de l'écriture (%v)", time.Since(t0))
		}
	case <-time.After(8 * time.Second):
		t.Fatal("projectApply ne répond pas après l'écriture")
	}
}

// Clics rapides : le DERNIER gagne — l'organisation finale (mise en page ET réglage enregistré) est celle du dernier clic, même sous écriture lente.
func TestLayoutClicsRapidesLeDernierGagne153(t *testing.T) {
	a, _, id, _, _ := h188Project(t, "")
	l153Wait(t, a, id, "top initial", 20*time.Second, func(w float64) bool { return w > 90 })
	persistDelay.Store(int64(300 * time.Millisecond))
	defer persistDelay.Store(0)
	seq := []string{"left", "top", "left", "top", "left"}
	done := make(chan struct{}, len(seq))
	for _, l := range seq {
		l := l
		go func() {
			b, _ := json.Marshal(map[string]any{"path": id, "layout": l})
			_, _ = a.Dispatch("projectApply", b)
			done <- struct{}{}
		}()
		time.Sleep(40 * time.Millisecond) // clics espacés : l'ordre d'émission est celui de la séquence
	}
	for range seq {
		select {
		case <-done:
		case <-time.After(15 * time.Second):
			t.Fatal("un projectApply ne répond pas")
		}
	}
	want := seq[len(seq)-1]
	l153Wait(t, a, id, "dernier clic (left)", 5*time.Second, func(w float64) bool { return w > 30 && w < 60 })
	if s := dispatchJSON(t, a, "projectSettings", map[string]any{"path": id}); s["layout"] != want {
		t.Errorf("réglage final = %v, attendu %s (le dernier clic gagne)", s["layout"], want)
	}
	time.Sleep(1500 * time.Millisecond) // aucune bascule tardive ne défait le dernier clic
	if w := l153LeaderW(a, id); w < 30 || w > 60 {
		t.Errorf("mise en page finale : leader à %.0f %%, attendu left", w)
	}
}

// Tour lent du surveillant (projet sur un partage réseau : plusieurs secondes par tour) : la bascule remet quand même le projet en page tout de suite, UNE fois,
// et le tour suivant ne la défait pas. (#153 — équivalent de TestToggleDuringSlowTickLaysOutOnceAndKeepsNewOrganisation.)
func TestLayoutToursLentsDuSurveillant153(t *testing.T) {
	a, _, id, _, _ := h188Project(t, "")
	l153Wait(t, a, id, "top initial", 20*time.Second, func(w float64) bool { return w > 90 })
	tickSlow.Store(int64(2 * time.Second))
	defer tickSlow.Store(0)
	if r := dispatchJSON(t, a, "projectApply", map[string]any{"path": id, "layout": "left"}); r["ok"] != true {
		t.Fatalf("projectApply left : %v", r)
	}
	if d := l153Wait(t, a, id, "bascule malgré le tour lent", 3*time.Second, func(w float64) bool { return w > 30 && w < 60 }); d > time.Second {
		t.Errorf("bascule après %v, attendu moins d'une seconde malgré un tour du surveillant de 2 s", d)
	}
	time.Sleep(5 * time.Second) // plus de deux tours lents : l'organisation reste celle demandée
	if w := l153LeaderW(a, id); w < 30 || w > 60 {
		t.Errorf("après les tours lents : leader à %.0f %%, attendu left", w)
	}
}

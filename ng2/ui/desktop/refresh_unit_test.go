package desktop

import (
	"testing"
)

func TestRefreshProjectOnlyOnceAtATime(t *testing.T) {
	ps := sandbox(t, "", "alpha")
	var r recorder
	a := newApp(t, r.emit)
	a.refreshing.Store(ps[0], true) // un rafraîchissement est en cours
	res, err := a.Dispatch("refreshProject", rawPath(ps[0]))
	if err != nil {
		t.Fatal(err)
	}
	if m := res.(map[string]any); m["ok"] != false || m["msg"] == "" {
		t.Errorf("second rafraîchissement : %v", m)
	}
	if !a.Snapshot().rowOf(ps[0]).Refreshing {
		t.Error("ligne sans refreshing pendant l'opération")
	}
}

func TestForceCloseNothingToForce(t *testing.T) {
	ps := sandbox(t, "", "alpha")
	var r recorder
	a := newApp(t, r.emit)
	res, err := a.Dispatch("forceClose", rawPath(ps[0]))
	if err != nil {
		t.Fatal(err)
	}
	if m := res.(map[string]any); m["msg"] == "" || m["question"] != nil {
		t.Errorf("projet fermé : %v", m)
	}
	res, _ = a.Dispatch("forceCloseConfirm", rawPath(ps[0])) // sans question en attente
	if m := res.(map[string]any); m["ok"] != false {
		t.Errorf("confirmation sans objet : %v", m)
	}
}

func (s Snapshot) rowOf(path string) Row {
	for _, r := range s.Rows {
		if r.Path == path {
			return r
		}
	}
	return Row{}
}

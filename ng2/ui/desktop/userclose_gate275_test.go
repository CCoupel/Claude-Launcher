package desktop

import (
	"encoding/json"
	"testing"
	"time"
)

// GATE LOT-3.2 point 3 : après « Fermer », l'onglet disparaît de l'état poussé à l'interface (et y reste absent), la session est terminée.
func TestGate275FermerRetireLOngletEtGardeLeRetire(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	st, cancel := u.stream(t, "alice")
	defer cancel()
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	if r := stopProject(func(m string, a map[string]any) map[string]any { return u.do(t, "alice", m, a) }, p4); r["ok"] != true {
		t.Fatalf("close : %v", r)
	}
	for i := 0; i < 20; i++ {
		if s := u.tabState(t, "alice", p4); s != "" {
			t.Fatalf("onglet encore présent après Fermer (état %q, i=%d)", s, i)
		}
		time.Sleep(150 * time.Millisecond)
	}
	// dernier état POUSSÉ (ce que voit le navigateur)
	evs := st.named("state")
	if len(evs) == 0 {
		t.Fatal("aucun état poussé")
	}
	last, _ := json.Marshal(evs[len(evs)-1])
	var m struct {
		Data struct{ Tabs []struct{ Path string } }
	}
	_ = json.Unmarshal(last, &m)
	for _, tb := range m.Data.Tabs {
		if tb.Path == p4 {
			t.Fatalf("le dernier état poussé contient encore l'onglet : %s", last)
		}
	}
}

func TestGate275PressePapiersUtilisateurRepliNavigateur(t *testing.T) {
	u := ut4Start(t)
	for _, m := range []string{"clipboardRead", "clipboardWrite"} {
		_, res, e := u.call(t, "alice", m, map[string]any{"text": "x"})
		if e != "" || res["unavailable"] != true {
			t.Errorf("%s : %v err=%q (attendu : unavailable, comme l'admin en navigateur)", m, res, e)
		}
	}
}

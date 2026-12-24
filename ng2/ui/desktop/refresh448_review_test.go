package desktop

import (
	"sync"
	"testing"
	"time"
)

// #448 — non-régression des correctifs de la review LOT-3 (cycle 2) : M3 (aucun évènement après done:true, étape err à l'échéance jamais redevenue ok, sous -race) et markRefreshed
// (un ⟳ qui n'a rien pu lire ne verrouille pas 30 s). M1/M2 (bandeau côté interface) : testdata/refresh448_band.js, refresh448_band_test.go.

type evLog448 struct {
	mu  sync.Mutex
	evs []RefreshEvent
}

func (l *evLog448) add(name string, data any) {
	if name != "refresh" {
		return
	}
	l.mu.Lock()
	l.evs = append(l.evs, data.(RefreshEvent))
	l.mu.Unlock()
}
func (l *evLog448) all() []RefreshEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]RefreshEvent(nil), l.evs...)
}

func trackWithLog448() (*refreshTrack, *evLog448) {
	l := &evLog448{}
	u := &userSpace{emit: l.add}
	return u.newRefreshTrack("d/cat/proj"), l
}

func stepOf448(ev RefreshEvent, id string) RefreshStep {
	for _, s := range ev.Steps {
		if s.ID == id {
			return s
		}
	}
	return RefreshStep{}
}

// M3 : après finish() (délai dépassé), une lecture tardive qui aboutit (ok) ou échoue (err) ou démarre (run) n'émet RIEN et ne change aucune étape : le dernier évènement reste done:true,
// l'étape non terminée à l'échéance reste err « non relu : délai dépassé ».
func TestRefresh448AucunEvenementApresDone(t *testing.T) {
	tr, l := trackWithLog448()
	tr.run("start")
	tr.ok("start", "")
	tr.run("resume") // la lecture de resume ne finit pas à l'échéance
	tr.finish("")
	n := len(l.all())
	last := l.all()[n-1]
	if !last.Done {
		t.Fatalf("dernier évènement sans done:true : %+v", last)
	}
	if s := stepOf448(last, "resume"); s.State != "err" || s.Msg == "" {
		t.Fatalf("étape resume à l'échéance = %+v, attendu err « non relu : délai dépassé »", s)
	}
	tr.ok("resume", "")         // la lecture tardive aboutit
	tr.err("claude", "tardive") // une autre échoue
	tr.run("display")           // une autre démarre
	tr.ok("github", "sans objet")
	if after := l.all(); len(after) != n {
		t.Fatalf("%d évènement(s) émis après done:true : %+v", len(after)-n, after[n:])
	}
	if s := stepOf448(tr.snapshot448(), "resume"); s.State != "err" {
		t.Errorf("l'étape resume est redevenue %q après l'échéance (jamais ok sur une lecture tardive)", s.State)
	}
	if got := tr.finish("autre cause"); got != 0 {
		t.Errorf("second finish() = %d, attendu 0 (déjà terminé)", got)
	}
	if len(l.all()) != n {
		t.Error("second finish() a émis un évènement")
	}
}

// snapshot448 : l'état courant des étapes (sous le verrou), pour les tests.
func (t *refreshTrack) snapshot448() RefreshEvent {
	t.mu.Lock()
	defer t.mu.Unlock()
	return RefreshEvent{Path: t.id, Steps: append([]RefreshStep(nil), t.st...)}
}

// M3, sous -race : des goroutines de lecture tardives (ok/err/run en boucle) pendant et après finish() ; exactement UN évènement done:true, et c'est le dernier.
func TestRefresh448FinishConcurrentUnSeulDoneDernier(t *testing.T) {
	tr, l := trackWithLog448()
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for i, id := range []string{"github", "resume", "claude", "display"} {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				switch i % 3 {
				case 0:
					tr.run(id)
				case 1:
					tr.ok(id, "")
				default:
					tr.err(id, "x")
				}
			}
		}(i, id)
	}
	time.Sleep(20 * time.Millisecond)
	tr.finish("")
	n := len(l.all())
	time.Sleep(50 * time.Millisecond) // les goroutines tardives continuent
	close(stop)
	wg.Wait()
	evs := l.all()
	if len(evs) != n {
		t.Fatalf("%d évènement(s) après done:true", len(evs)-n)
	}
	dones := 0
	for i, ev := range evs {
		if ev.Done {
			dones++
			if i != len(evs)-1 {
				t.Errorf("done:true à l'indice %d sur %d : il doit être le dernier", i, len(evs))
			}
		}
	}
	if dones != 1 {
		t.Errorf("%d évènement(s) done:true, attendu 1", dones)
	}
}

// markRefreshed : un ⟳ qui n'a rien pu lire (projet introuvable) ne pose pas le délai de 30 s — la correction côté backend est relue tout de suite.
func TestRefresh448ProjetIntrouvableNeVerrouillePas(t *testing.T) {
	u := ready448(t)
	for i := 0; i < 2; i++ {
		r := refresh448(t, u, "d/cat/fantome")
		if r["ok"] != false || r["code"] == "recent" {
			t.Fatalf("⟳ n°%d d'un projet introuvable : %v, attendu un refus nommé (jamais « recent »)", i+1, r)
		}
	}
	if row := u.rowOf(t, "alice", p4); row["refreshedAt"] != nil && row["refreshedAt"] != float64(0) {
		t.Errorf("refreshedAt posé sans aucun ⟳ réussi : %v", row["refreshedAt"])
	}
}

// markRefreshed : backend injoignable (aucune lecture n'a abouti) → pas de verrou de 30 s ; une fois le backend revenu, le ⟳ suivant relit sans attendre.
func TestRefresh448BackendInjoignableNeVerrouillePas(t *testing.T) {
	u := ready448(t)
	u.psDown14(t, true)
	refresh448(t, u, p4)
	u.psDown14(t, false)
	r := refresh448(t, u, p4)
	if r["code"] == "recent" {
		t.Fatalf("⟳ refusé « recent » après un ⟳ qui n'a rien pu lire (backend injoignable) : %v", r)
	}
	if r["ok"] != true {
		t.Errorf("⟳ après retour du backend : %v, attendu ok", r)
	}
}

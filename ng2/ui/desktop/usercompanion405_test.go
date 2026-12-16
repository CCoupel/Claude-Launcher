package desktop

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// #405 — regroupement des déclenchements : une seule passe par série d'écritures, une passe à la fois par identité.
func TestCompanionRequestCoalescee405(t *testing.T) {
	s := newCompanionSup(&spaceHub{}, func() []knownIdentity { return nil })
	k := knownIdentity{sp: core.Identity{ID: "github-405"}}
	st := &companionRun{}
	s.state[k.sp.ID] = st
	// simule une passe en cours : les demandes rejouent à sa fin, sans parallélisme
	st.running = true
	s.request(context.Background(), k, true)
	s.request(context.Background(), k, false)
	if !st.again || !st.reset {
		t.Fatalf("again=%v reset=%v : la passe en cours doit être rejouée avec la remise à zéro", st.again, st.reset)
	}
}

func TestCompanionKickRegroupe405(t *testing.T) {
	defer companionKickDelay.Set(companionKickDelay.Set(30 * time.Millisecond))
	var n atomic.Int32
	s := newCompanionSup(&spaceHub{}, func() []knownIdentity { n.Add(1); return nil })
	for i := 0; i < 5; i++ {
		s.kick("github-405")
	}
	s.mu.Lock()
	got := len(s.timer)
	s.mu.Unlock()
	if got != 1 {
		t.Fatalf("%d minuteur(s) pour 5 déclenchements, 1 attendu", got)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		got = len(s.timer)
		s.mu.Unlock()
		if got == 0 && n.Load() >= 1 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("la passe déclenchée n'a pas eu lieu")
}

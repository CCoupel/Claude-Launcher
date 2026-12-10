package core

import (
	"os"
	"testing"
	"time"
)

// Champs d'état pour l'interface (since, retryAt) : contracts/user-backends.md §11.
func TestCompanionStateSinceStableEtRetryIn(t *testing.T) {
	e := ccEngine(t)
	e.forgetCompanion()
	t.Cleanup(e.forgetCompanion)
	if err := e.EnsureCompanion(ccCtx(t)); err != nil {
		t.Fatal(err)
	}
	st := e.CompanionStatus()
	if st.Kind != "running" || st.Since == "" {
		t.Fatalf("état running avec since attendu : %+v", st)
	}
	if _, err := time.Parse(time.RFC3339, st.Since); err != nil {
		t.Fatalf("since n'est pas RFC3339 : %q", st.Since)
	}
	if st2 := e.RefreshCompanionState(ccCtx(t)); st2.Since != st.Since {
		t.Errorf("même état relu : since conservé attendu, %q → %q", st.Since, st2.Since)
	}
	c := e.supervisor()
	c.set(CompanionState{Kind: "error", ErrKind: "tools", Missing: []string{"git"}, GitMissing: true})
	c.mu.Lock()
	c.nextRetry = time.Now().Add(4 * time.Minute)
	c.mu.Unlock()
	got := e.CompanionStatus()
	if got.Kind != "error" || got.Since == "" {
		t.Errorf("état error avec since attendu : %+v", got)
	}
	at, err := time.Parse(time.RFC3339, got.RetryAt)
	if err != nil || time.Until(at) < 230*time.Second || time.Until(at) > 241*time.Second {
		t.Errorf("retryAt ≈ dans 4 min attendu : %q (%v)", got.RetryAt, err)
	}
}

func TestPoolRefusedSinceConserveEtLeve(t *testing.T) {
	e := ccPool(t)
	t.Cleanup(func() {
		poolRefusals.Lock()
		delete(poolRefusals.m, e.B.uid+"|"+e.B.Name)
		delete(poolRefusals.at, e.B.uid+"|"+e.B.Name)
		poolRefusals.Unlock()
	})
	if r := e.RefreshPoolShared(ccCtx(t)); r.Kind != "refused" {
		t.Fatalf("refus attendu : %+v", r)
	}
	t1 := e.PoolRefusedSince()
	if t1.IsZero() {
		t.Fatal("since du refus attendu")
	}
	e.RefreshPoolShared(ccCtx(t))
	if !e.PoolRefusedSince().Equal(t1) {
		t.Error("refus répété : since conservé attendu")
	}
	ccTouch(t, os.Getenv("FAKE_CC"), "shared")
	if r := e.RefreshPoolShared(ccCtx(t)); !r.OK() || !e.PoolRefusedSince().IsZero() {
		t.Errorf("refus levé attendu : %+v", r)
	}
}

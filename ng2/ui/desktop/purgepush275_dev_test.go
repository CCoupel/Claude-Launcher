package desktop

import (
	"sync/atomic"
	"testing"

	"claude-launcher-ng2/core"
)

// Purger : l'état est renvoyé TOUT DE SUITE (la ligne disparaît sans attendre le sondage), sans lecture du backend ; sans découverte en cache (personne ne regarde l'arbre), rien n'est poussé.
func TestPurgePushesStateAtOnce275(t *testing.T) {
	u := space291(t, "")
	var pushed atomic.Int32
	u.emit = func(name string, _ any) {
		if name == "state" {
			pushed.Add(1)
		}
	}
	if err := u.sp.RecordTrace(core.Trace{Backend: "d", Kind: "docker", Object: "cl-p", Project: "p", Category: "cat"}); err != nil {
		t.Fatal(err)
	}
	// découverte froide : pas de poussée (ni de lecture du backend)
	if r, _ := u.projectPurge(userProjArgs{Backend: "d", Path: "d/cat/p"}); r.(map[string]any)["ok"] != true {
		t.Fatalf("purge : %v", r)
	}
	if pushed.Load() != 0 {
		t.Errorf("%d état(s) poussé(s) sans découverte en cache", pushed.Load())
	}
	// découverte chaude : poussée immédiate
	_ = u.sp.RecordTrace(core.Trace{Backend: "d", Kind: "docker", Object: "cl-q", Project: "q", Category: "cat"})
	u.proj.mu.Lock()
	u.proj.disc = map[string]*userDisc{}
	u.proj.mu.Unlock()
	if r, _ := u.projectPurge(userProjArgs{Backend: "d", Path: "d/cat/q"}); r.(map[string]any)["ok"] != true {
		t.Fatalf("purge : %v", r)
	}
	if pushed.Load() != 1 {
		t.Errorf("%d état(s) poussé(s) après la purge (1 attendu, immédiat)", pushed.Load())
	}
	if ts, _ := u.sp.LoadTraces(); len(ts) != 0 {
		t.Errorf("traces restantes : %+v", ts)
	}
}

//go:build !windows

package desktop

import (
	"sync"
	"testing"
	"time"
)

// DATA RACE (QA) : prepareHost écrivait t.host / t.sock / t.sess pendant que Snapshot (canForce) et le rafraîchissement les
// lisaient sans le verrou du terminal. Ouverture d'un projet sur l'hôte avec des Snapshot et des canForce en boucle (go test
// -race : échoue sur l'ancien code).
func TestOuvertureHoteEtSnapshotSansCourse(t *testing.T) {
	base214(t)
	id := id214("TEST", "alpha")
	fakeClaudeSession214(t)
	var r recorder
	a := newApp(t, r.emit)
	t.Cleanup(func() { a.Stop() })
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				_ = a.uiState()
				if t := h188Term(a, id); t != nil {
					_ = t.info()
					_, _ = t.hostTarget()
				}
			}
		}()
	}
	if res := dispatchJSON(t, a, "open", map[string]any{"path": id}); res["ok"] == false {
		t.Fatalf("open : %v", res)
	}
	r.wait(t, 20*time.Second, "ready", isTerm(id, "status", func(e map[string]any) bool { return e["state"] == "ready" }))
	time.Sleep(200 * time.Millisecond) // quelques Snapshot de plus sur le terminal ouvert
	close(stop)
	wg.Wait()
}

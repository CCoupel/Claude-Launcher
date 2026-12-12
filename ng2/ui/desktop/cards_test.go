package desktop

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// Durées (t.Log) des cartes au clic : avant (#120 : tout calculé avant
// l'envoi) et après (cache d'abord). CL_PERF_ROOT : projets sur un disque
// réseau (ex. /share/MFS/ROOT/CLAUDE_PROJETS) pour des mesures représentatives.
func TestCardsTiming(t *testing.T) {
	root := ""
	if r := os.Getenv("CL_PERF_ROOT"); r != "" {
		root = filepath.Join(r, ".cl-e2e-cards-"+strconv.Itoa(os.Getpid()))
		t.Cleanup(func() { os.RemoveAll(root) })
	}
	base := base214(t)
	_ = os.MkdirAll(filepath.Join(base, "TEST", "beta"), 0o755)
	ps := []string{filepath.Join(base, "TEST", "alpha"), filepath.Join(base, "TEST", "beta")}
	for i := 0; i < 300; i++ { // un projet un peu fourni
		_ = os.WriteFile(filepath.Join(ps[0], "f"+strconv.Itoa(i)+".txt"), []byte("x"), 0o644)
	}
	var r recorder
	a := newApp(t, r.emit)
	t0 := time.Now()
	_ = a.local.get(core.StationIdentity(), "").cardFor(id214("TEST", "alpha")) // avant : tout calculé avant l'envoi (état, team)
	before := time.Since(t0)
	writeStateForTest(t, core.ComputeState(ps[1])) // état préparé en tâche de fond
	t0 = time.Now()
	c := a.local.get(core.StationIdentity(), "").cardFor(id214("TEST", "beta"))
	after := time.Since(t0)
	t.Logf("cartes au clic : avant %s (sans cache, tout calculé) ; après %s (depuis le cache, %v à compléter)",
		before.Round(time.Millisecond), after.Round(time.Millisecond), c.Pending)
	if after > 300*time.Millisecond {
		t.Errorf("cartes depuis le cache en %s (objectif 300 ms)", after)
	}
}

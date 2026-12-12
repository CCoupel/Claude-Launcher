package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// #220 (LOT-1 v6.7.0) — bascule d'organisation bornée quand le partage de config.conf ne répond plus.
// Contrat : contracts/desktop-dispatch.md § « v6.7.0 » (Écriture bornée de config.conf). Le partage mort est simulé par
// core.ShareWriteHook (point d'injection déterministe : un canal, aucune pause fixe), un hook bloquant tient lieu
// d'appel système qui ne revient pas.

// deadShare : installe un partage « mort » pour config.conf jusqu'à release(). entered / left comptent les écritures
// entrées dans le hook / sorties du hook.
type deadShare struct {
	gate          chan struct{}
	entered, left atomic.Int64
	once          atomic.Bool
}

func installDeadShare(t *testing.T) *deadShare {
	t.Helper()
	d := &deadShare{gate: make(chan struct{})}
	old := core.ShareWriteHook
	core.ShareWriteHook = func(path string) {
		if !strings.HasSuffix(filepath.ToSlash(path), "config.conf") {
			return
		}
		d.entered.Add(1)
		<-d.gate
		d.left.Add(1)
	}
	t.Cleanup(func() {
		d.release()
		waitUntil(t, "écriture abandonnée terminée", 5*time.Second, func() bool { return d.left.Load() == d.entered.Load() })
		core.ShareWriteHook = old
	})
	return d
}

func (d *deadShare) release() {
	if d.once.CompareAndSwap(false, true) {
		close(d.gate)
	}
}

// shareFixture : app + projet alpha, SHARE_WRITE_TIMEOUT=2 (borne minimale : le test dure ~2 s).
func shareFixture(t *testing.T) (a *App, path string) {
	t.Helper()
	ps := sandbox(t, "", "alpha")
	var r recorder
	a = newApp(t, r.emit)
	if err := os.WriteFile(core.ConfigPath(), []byte("SHARE_WRITE_TIMEOUT=2\nLAYOUT_MODE=top\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.configReload(core.ConfConf)
	return a, ps[0]
}

func applyLayout(t *testing.T, a *App, path, layout string) (map[string]any, time.Duration) {
	t.Helper()
	t0 := time.Now()
	res := l153Call(t, a, "projectApply", map[string]any{"path": path, "layout": layout})
	return res, time.Since(t0)
}

func noLockFiles(t *testing.T) {
	t.Helper()
	var found []string
	_ = filepath.Walk(filepath.Dir(core.ConfigPath()), func(p string, st os.FileInfo, err error) error {
		if err == nil && st != nil && !st.IsDir() && strings.HasSuffix(p, ".lock") {
			found = append(found, p)
		}
		return nil
	})
	if len(found) > 0 {
		t.Errorf("verrou fantôme laissé : %v", found)
	}
}

// Œil de masquage et couleur passent par la même attente bornée.
func TestShareDeadBoundsColorAndHide220(t *testing.T) {
	a, path := shareFixture(t)
	installDeadShare(t)
	for _, args := range []map[string]any{
		{"path": path, "color": "22"},
		{"path": path, "hideIdle": "none"},
	} {
		raw, _ := json.Marshal(args)
		t0 := time.Now()
		res, err := a.Dispatch("projectApply", raw)
		if err != nil {
			t.Fatalf("%v : %v", args, err)
		}
		if took := time.Since(t0); took > 5*time.Second {
			t.Errorf("%v : %v, attendu ≤ SHARE_WRITE_TIMEOUT + marge (5 s)", args, took)
		}
		if m, _ := res.(map[string]any); m["ok"] != false {
			t.Errorf("%v : %v, attendu une erreur de délai", args, res)
		}
	}
}

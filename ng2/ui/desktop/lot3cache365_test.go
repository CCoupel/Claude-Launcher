package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"claude-launcher-ng2/core"
)

// LOT-3 (#365) I2 : les caches écrits par le poste (arborescence, état git) ne sont lisibles que par leur propriétaire (0600) — ils citent des chemins de projets.
func TestCachesDuPosteEn0600365(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("modes POSIX")
	}
	dir := t.TempDir()
	t.Setenv("CL_CACHE_DIR", dir)
	saveTree([]string{"/r"}, []core.Node{{Name: "p", Path: "/r/p", Project: true}})
	writeJSON(gitCachePath(), map[string]gitEntry{"/r/p": {}})
	for _, f := range []string{"desktop-tree.json", "desktop-git.json"} {
		fi, err := os.Stat(filepath.Join(dir, f))
		if err != nil {
			t.Fatalf("%s non écrit : %v", f, err)
		}
		if m := fi.Mode().Perm(); m&0o077 != 0 {
			t.Errorf("%s : mode %o (lisible par d'autres : 0600 attendu)", f, m)
		}
	}
	// réécriture par-dessus un ancien fichier 0644 : le mode est resserré
	old := filepath.Join(dir, "desktop-tree.json")
	_ = os.Chmod(old, 0o644)
	saveTree([]string{"/r"}, []core.Node{{Name: "q", Path: "/r/q", Project: true}})
	if fi, _ := os.Stat(old); fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("réécriture : mode %o conservé à 0644", fi.Mode().Perm())
	}
	if _, ok := cachedTree([]string{"/r"}); !ok {
		t.Error("le cache écrit doit rester relisible par son propriétaire")
	}
}

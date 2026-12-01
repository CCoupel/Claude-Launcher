package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Revue cycle 3 : une installation de gh qui a échoué n'est pas rejouée à CHAQUE démarrage du conteneur (hors ligne : pas de apt-get update à chaque fois) — marqueur de
// 24 h ; au-delà, ou une fois gh présent, plus de tentative.
func TestBootstrapGhEchecNonRejoueAChaqueDemarrage285(t *testing.T) {
	dir, _ := toolsBin281(t, "tmux", "git", "curl")
	fakePM281(t, dir, "apt-get", `case "$*" in *install*) exit 100 ;; esac`)
	if calls := runTools281(t, dir); !strings.Contains(calls, "install -y -qq gh") {
		t.Fatalf("première tentative absente :\n%s", calls)
	}
	marker := filepath.Join(dir, "state", "gh-tried")
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("marqueur d'échec absent : %v", err)
	}
	_ = os.Remove(filepath.Join(dir, "calls.log"))
	if calls := runTools281(t, dir); calls != "" {
		t.Errorf("tentative rejouée au démarrage suivant :\n%s", calls)
	}
	old := time.Now().Add(-25 * time.Hour)
	_ = os.Chtimes(marker, old, old)
	if calls := runTools281(t, dir); !strings.Contains(calls, "install -y -qq gh") {
		t.Errorf("marqueur périmé (24 h) : nouvelle tentative attendue :\n%s", calls)
	}
}

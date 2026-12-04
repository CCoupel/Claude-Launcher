package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #354 : deux ouvreurs (deux launchers) — la session tmux est créée par l'autre entre notre contrôle et notre « new-session » (« duplicate session ») : l'ouverture réussit, se rattache à la session existante et ne retape pas la commande de démarrage dedans.
func TestOpenUserProjectDuplicateSessionAttaches354(t *testing.T) {
	dir, e := lotFake281(t)
	p := filepath.Join(dir, "docker")
	b, _ := os.ReadFile(p)
	s := strings.Replace(string(b), `*new-session*) : > "`+dir+`/session" ;;`, `*new-session*) : > "`+dir+`/session"; echo "duplicate session: cl" >&2; exit 1 ;;`, 1)
	if s == string(b) {
		t.Fatal("faux docker non adaptable")
	}
	_ = os.WriteFile(p, []byte(s), 0o755)
	if _, err := lotOpen281(t, e, ""); err != nil {
		t.Fatalf("ouverture refusée sur « duplicate session » : %v", err)
	}
	if calls := lotRead281(dir, "calls.log"); strings.Contains(calls, "send-keys") {
		t.Errorf("commande de démarrage retapée dans la session de l'autre ouvreur :\n%s", calls)
	}
}

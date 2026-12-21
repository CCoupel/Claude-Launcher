package core

import (
	"os"
	"path/filepath"
	"testing"
)

// Hotfix v8.2.3 (test-writer) — réglage par projet « claudeNoToken » : marqueur `notoken` (0600, contenu non spécifié : seule sa présence compte) dans le coffre du projet,
// vault/_claude/projects/<pid>/notoken. Il doit suivre le projet (déplacement, renommage) et disparaître avec lui (suppression, purge),
// sans jamais toucher au jeton de l'utilisateur ni à un autre projet. Rouges tant que ClaudeProjectMove/Delete ne couvrent pas le marqueur.

func notoken823(t *testing.T, sp Identity, backend, cat, name string) string {
	t.Helper()
	d := filepath.Join(sp.VaultDir(), "_claude", "projects", ProjectClaudeID(backend, cat, name))
	if err := os.MkdirAll(d, 0o700); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(d, "notoken")
	if err := os.WriteFile(f, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

func hasMarker823(sp Identity, backend, cat, name string) bool {
	_, err := os.Lstat(filepath.Join(sp.VaultDir(), "_claude", "projects", ProjectClaudeID(backend, cat, name), "notoken"))
	return err == nil
}

// (e) déplacement : le marqueur suit le projet (sans jeton propre), l'ancien identifiant n'en porte plus, un autre projet garde le sien.
func TestHotfix823MarkerFollowsMove(t *testing.T) {
	sp := claudeSpace286(t)
	notoken823(t, sp, "d", "cat", "proj")
	notoken823(t, sp, "d", "cat", "autre")
	if err := sp.ClaudeProjectMove("d", "cat", "proj", "d", "cat2", "neuf"); err != nil {
		t.Fatalf("déplacement : %v", err)
	}
	if !hasMarker823(sp, "d", "cat2", "neuf") {
		t.Error("le marqueur notoken n'a pas suivi le projet déplacé : claude recevrait de nouveau le jeton")
	}
	if hasMarker823(sp, "d", "cat", "proj") {
		t.Error("l'ancien identifiant porte encore le marqueur")
	}
	if !hasMarker823(sp, "d", "cat", "autre") {
		t.Error("le marqueur d'un autre projet a été touché")
	}
}

// (e) déplacement avec jeton propre ET marqueur (état hérité ou course) : les deux suivent, le marqueur reste 0600.
func TestHotfix823MarkerMoveKeepsMode(t *testing.T) {
	sp := claudeSpace286(t)
	notoken823(t, sp, "d", "a", "b")
	if err := sp.ClaudeProjectMove("d", "a", "b", "d", "a", "c"); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(sp.VaultDir(), "_claude", "projects", ProjectClaudeID("d", "a", "c"), "notoken")
	st, err := os.Stat(f)
	if err != nil {
		t.Fatalf("marqueur absent après renommage : %v", err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("marqueur : droits %v (0600 attendus)", st.Mode().Perm())
	}
}

// (e) suppression du projet : le marqueur disparaît (idempotent), jamais celui d'un autre projet ni le jeton de l'utilisateur.
func TestHotfix823MarkerRemovedWithProject(t *testing.T) {
	f := &fakeClaudeUsage286{status: 200}
	f.serve(t)
	sp := claudeSpace286(t)
	projSet287(t, sp.ClaudeStore(), claudeTok286)
	notoken823(t, sp, "d", "cat", "proj")
	notoken823(t, sp, "d", "cat", "autre")
	for i := 0; i < 2; i++ {
		if err := sp.ClaudeProjectDelete("d", "cat", "proj", SecretWrite{Source: "test"}); err != nil {
			t.Fatalf("suppression %d : %v", i, err)
		}
	}
	if hasMarker823(sp, "d", "cat", "proj") {
		t.Error("marqueur resté après la suppression du projet (un projet recréé du même nom hériterait du réglage)")
	}
	if !hasMarker823(sp, "d", "cat", "autre") {
		t.Error("le marqueur d'un autre projet a été supprimé")
	}
	if got, _ := sp.ReadClaudeToken(); got != claudeTok286 {
		t.Error("le jeton de l'utilisateur a été touché")
	}
}

// (f) exclusion mutuelle côté coffre : poser un jeton propre au projet retire le marqueur.
func TestHotfix823SettingTokenRemovesMarker(t *testing.T) {
	f := &fakeClaudeUsage286{status: 200}
	f.serve(t)
	sp := claudeSpace286(t)
	notoken823(t, sp, "d", "cat", "proj")
	projSet287(t, sp.ClaudeProjectStore("d", "cat", "proj"), claudeProjTok287)
	if hasMarker823(sp, "d", "cat", "proj") {
		t.Error("jeton propre posé alors que notoken subsiste : les deux réglages se contredisent")
	}
	if got, _ := sp.ClaudeProjectStore("d", "cat", "proj").ReadClaudeToken(); got != claudeProjTok287 {
		t.Errorf("le jeton propre n'a pas été enregistré : %q", got)
	}
}

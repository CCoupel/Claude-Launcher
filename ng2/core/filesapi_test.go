package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Deux adaptateurs, une interface (contrat v8 §5.4).
var (
	_ ProjectFiles = companionFiles{}
	_ ProjectFiles = localFiles{}
)

// Compagnon : les gardes de chemin sont celles de l'interface (rel invalide refusé AVANT tout appel au moteur) ; /files et le déplacement ne sont pas encore branchés (lot 2) : refus nommé.
func TestFiles381CompagnonGardesEtOperationsDuLot2(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	ctx := context.Background()
	for _, rel := range []string{"../x", "/etc/passwd", "a/../b", ""} {
		if _, err := e.Files().Read(ctx, "cat", "p", rel); err == nil {
			t.Errorf("Read(%q) accepté", rel)
		}
	}
	for _, c := range [][2]string{{"..", "p"}, {"cat", ".."}, {"cat/x", "p"}, {"", ""}} {
		if err := e.Files().RemoveDir(ctx, c[0], c[1]); err == nil {
			t.Errorf("RemoveDir(%q,%q) accepté", c[0], c[1])
		}
	}
	if _, _, err := e.Files().Open(ctx, "cat", "p", "a", 0, -1); !errors.Is(err, ErrFilesNotWired) {
		t.Errorf("Open : %v", err)
	}
	if err := e.Files().Move(ctx, "cat", "p", "c2", "p"); !errors.Is(err, ErrFilesNotWired) {
		t.Errorf("Move : %v", err)
	}
	for _, l := range ccCalls(t, d, "") { // aucun appel de lecture pour un chemin refusé
		if strings.Contains(l, " exec ") && strings.Contains(l, "passwd") {
			t.Errorf("chemin refusé transmis au moteur : %q", l)
		}
	}
}

// Local : même interface — un projet absent se lit « absent », la suppression d'un projet absent est sans effet, une écriture ne crée jamais le dossier du projet,
// et la clé de verrou est celle de l'identité (deux racines, deux verrous).
func TestFiles381LocalAbsentEtVerrou(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "PROJETS", "cat"), 0o755)
	l := NewLocalFiles(root)
	ctx := context.Background()
	if _, err := l.Read(ctx, "cat", "nope", "env.yaml"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("projet absent : %v", err)
	}
	if err := l.RemoveDir(ctx, "cat", "nope"); err != nil {
		t.Errorf("RemoveDir projet absent : %v", err)
	}
	if err := l.Write(ctx, "cat", "nope", "env.yaml", []byte("x"), ""); err == nil {
		t.Error("écriture dans un projet absent acceptée")
	}
	if _, err := os.Stat(filepath.Join(root, "PROJETS", "cat", "nope")); err == nil {
		t.Error("le dossier du projet a été créé par une écriture")
	}
	if l.LockKey("cat", "p") == NewLocalFiles(t.TempDir()).LockKey("cat", "p") {
		t.Error("deux identités partagent un verrou")
	}
	if err := l.DeleteReady(ctx); err != nil {
		if be, ok := err.(DeleteBlocked); !ok || be.Kind != "git" {
			t.Errorf("DeleteReady : %v", err)
		}
	}
}

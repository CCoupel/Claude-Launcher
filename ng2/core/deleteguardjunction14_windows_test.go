//go:build windows

package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Jonction (point d'analyse, ModeIrregular en Go) : catégorie ou projet = jonction → RemoveAll refuse sans dépendre de la garde amont ; la cible reste intacte.
func TestSuppressionRefuseUneJonction14(t *testing.T) {
	root := t.TempDir()
	out := t.TempDir()
	_ = os.MkdirAll(filepath.Join(out, "alpha"), 0o755)
	_ = os.WriteFile(filepath.Join(out, "alpha", "secret"), []byte("x"), 0o600)
	cat := filepath.Join(root, "TEST")
	if b, err := exec.Command("cmd", "/c", "mklink", "/J", cat, out).CombinedOutput(); err != nil {
		t.Skipf("jonction indisponible : %v %s", err, b)
	}
	if err := (LocalDeleteFS{}).RemoveAll(context.Background(), filepath.Join(cat, "alpha")); err == nil {
		t.Error("catégorie-jonction : RemoveAll accepté")
	}
	proj := filepath.Join(root, "CAT2", "alpha")
	_ = os.MkdirAll(filepath.Dir(proj), 0o755)
	if b, err := exec.Command("cmd", "/c", "mklink", "/J", proj, filepath.Join(out, "alpha")).CombinedOutput(); err != nil {
		t.Skipf("jonction indisponible : %v %s", err, b)
	}
	if err := (LocalDeleteFS{}).RemoveAll(context.Background(), proj); err == nil {
		t.Error("projet-jonction : RemoveAll accepté")
	}
	if _, err := os.Stat(filepath.Join(out, "alpha", "secret")); err != nil {
		t.Errorf("la cible de la jonction a été touchée : %v", err)
	}
}

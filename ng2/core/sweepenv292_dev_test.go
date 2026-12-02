package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSweepEnvFilesOnlyOurs292(t *testing.T) {
	unixOnly(t)
	d := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", d)
	mk := func(name string, perm os.FileMode) string {
		p := filepath.Join(d, name)
		_ = os.WriteFile(p, []byte("x"), perm)
		_ = os.Chmod(p, perm)
		return p
	}
	ours := mk(".cl-env.AAA", 0o600)
	loose := mk(".cl-env.BBB", 0o644) // droits inattendus : pas à nous
	other := mk("autre", 0o600)
	SweepEnvFiles(0)
	if _, err := os.Stat(ours); err == nil {
		t.Error("fichier orphelin 0600 non supprimé")
	}
	if _, err := os.Stat(loose); err != nil {
		t.Error("fichier aux droits inattendus supprimé")
	}
	if _, err := os.Stat(other); err != nil {
		t.Error("fichier étranger supprimé")
	}
}

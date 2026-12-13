package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// #279 revue LOT-3 : marqueur « coffre chiffré » posé/retiré par la migration ; --decrypt refusé tant qu'une preuve de vie récente existe.
func TestMigrateVaultMarkerLifecycle(t *testing.T) {
	m := newMV(t)
	marker := filepath.Join(m.vault("github-1"), ".encrypted")
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("marqueur présent avant tout chiffrement")
	}
	if code, _, e := run(t, "vault", "--encrypt"); code != 0 {
		t.Fatal(code, e)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Errorf("marqueur absent après chiffrement complet : %v", err)
	}
	if code, _, e := run(t, "vault", "--decrypt"); code != 0 {
		t.Fatal(code, e)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("marqueur resté après --decrypt")
	}
}

func TestMigrateVaultDecryptRefusedWhileAlive(t *testing.T) {
	m := newMV(t)
	if code, _, e := run(t, "vault", "--encrypt"); code != 0 {
		t.Fatal(code, e)
	}
	enc := m.snapshot("github-1")
	alive := filepath.Join(m.config, "instance.alive")
	if err := os.WriteFile(alive, []byte("hub 2026-12-13T00:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errw := run(t, "vault", "--decrypt")
	if code != 2 || errw == "" {
		t.Errorf("launcher vivant : code %d stderr %q (2 attendu)", code, errw)
	}
	for rel, b := range enc {
		if !bytes.Equal(b, m.get("github-1", rel)) {
			t.Errorf("%s modifié malgré le refus", rel)
		}
	}
	old := time.Now().Add(-10 * time.Minute) // preuve périmée : le launcher est parti
	if err := os.Chtimes(alive, old, old); err != nil {
		t.Fatal(err)
	}
	if code, _, e := run(t, "vault", "--decrypt"); code != 0 {
		t.Errorf("preuve périmée : code %d %q", code, e)
	}
}

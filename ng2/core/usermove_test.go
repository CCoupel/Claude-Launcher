package core

import (
	"os"
	"path/filepath"
	"testing"
)

// LOT-1.3 (#381) : l'étape « dir » du déplacement passe par le compagnon, est idempotente (reprise après arrêt) et réversible ; le journal est celui de l'identité.
func TestUserMoveEtapeDirParLeCompagnonIdempotente(t *testing.T) {
	f := cf13Start(t)
	sp, err := NewIdentity(ccUID)
	if err != nil {
		t.Fatal(err)
	}
	ent := &MoveEntry{ID: "m1", From: "cat/proj", To: "autre/renomme", Backend: f.e.B.Name, Done: []string{}, State: "running"}
	if err := sp.saveMove(ent); err != nil {
		t.Fatal(err)
	}
	if p := sp.PendingMoveOf(f.e.B.Name, "cat", "proj"); p == nil || p.Step != userMoveDir || p.ID != "m1" {
		t.Fatalf("entrée du journal non retrouvée : %+v", p)
	}
	if p := sp.PendingMoveOf(f.e.B.Name, "autre", "renomme"); p == nil {
		t.Error("l'entrée doit aussi être retrouvée par sa destination")
	}
	dst := filepath.Join(f.d, "space", ccUID, "PROJETS", "autre", "renomme")
	for i := 0; i < 2; i++ { // 2e passage : déjà à destination (reprise) — aucune erreur
		if err := sp.moveStep(f.ctx, f.e, ent, userMoveDir, false); err != nil {
			t.Fatalf("étape dir (passage %d) : %v", i+1, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dst, "env.yaml")); err != nil {
		t.Errorf("projet absent de la destination : %v", err)
	}
	if _, err := os.Stat(f.proj); err == nil {
		t.Error("la source existe encore")
	}
	if err := sp.moveStep(f.ctx, f.e, ent, userMoveDir, true); err != nil { // retour
		t.Fatalf("retour : %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.proj, "env.yaml")); err != nil {
		t.Errorf("projet non remis à sa place : %v", err)
	}
	if err := sp.dropMove("m1"); err != nil {
		t.Fatal(err)
	}
	if sp.PendingMoveOf(f.e.B.Name, "cat", "proj") != nil {
		t.Error("entrée encore au journal")
	}
}

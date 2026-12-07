package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Fermer / Forcer pendant « démarrage du conteneur en cours » : l'ouverture s'arrête (ctx annulé) en quelques secondes et LIBÈRE le verrou du projet — la relance n'attend pas l'ancienne ouverture ni ne reprend son état.
func TestOpenUserProjectCancelledReleasesSlot353(t *testing.T) {
	dir, e := lotFake281(t)
	p := filepath.Join(dir, "docker")
	b, _ := os.ReadFile(p)
	// le démarrage ne se termine jamais : ni « ready », ni phase, ni refus lisible
	_ = os.WriteFile(p, []byte(strings.Replace(string(b), "      *\"command -v gh\"*)", "      *\"test -f\"*) exit 1 ;;\n      *\"command -v gh\"*)", 1)), 0o755)
	sp, _ := UserSpace("github-9")
	key, _ := sp.ApprovalKey()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := e.OpenUserProject(key, "cat", "p", CtrOpenIO{Ctx: ctx, Start: func() []byte { return []byte("x") }})
		done <- err
	}()
	time.Sleep(1500 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("ouverture terminée sans erreur malgré l'annulation")
		}
		if !errors.Is(err, context.Canceled) {
			t.Errorf("annulation attendue, erreur = %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("l'ouverture annulée continue d'attendre le démarrage (verrou du projet gardé)")
	}
	rel, err := e.holdFilesSlot(context.Background(), "cat", "p")
	if err != nil {
		t.Fatalf("verrou du projet non libéré après l'annulation : %v", err)
	}
	rel()
}

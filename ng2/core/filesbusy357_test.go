package core

import (
	"context"
	"errors"
	"testing"
	"time"
)

// #357 : un verrou de projet gardé (ouverture lente ou fantôme) ne fait ni attendre indéfiniment ni compter indéfiniment les lectures : après le plafond, ErrFilesBusy ET le compteur de l'identité est rendu (jamais « trop d'actions »).
func TestFilesActionWaitingForHeldSlotIsBoundedAndCountedBack357(t *testing.T) {
	e, _ := kubeFake340(t, `case "$*" in *"get statefulset"*) printf 'x|0|0' ;; esac`)
	defer SetFilesActionTimersForTest(300*time.Millisecond, 300*time.Millisecond)()
	rel, err := e.holdFilesSlot(context.Background(), "cat", "p357")
	if err != nil {
		t.Fatal(err)
	}
	defer rel()
	for i := 0; i < 4; i++ { // plus d'essais que le plafond par identité : chacun doit rendre ErrFilesBusy, jamais ErrFilesTooMany
		start := time.Now()
		err := e.WithFilesAction(context.Background(), "cat", "p357", FilesRead, func(context.Context) error { return nil })
		if !errors.Is(err, ErrFilesBusy) {
			t.Fatalf("essai %d : %v, attendu ErrFilesBusy", i, err)
		}
		if time.Since(start) > 3*time.Second {
			t.Fatalf("essai %d : attente non bornée (%v)", i, time.Since(start))
		}
	}
}

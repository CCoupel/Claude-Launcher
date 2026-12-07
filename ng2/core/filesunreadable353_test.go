package core

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// F17 : état du conteneur illisible (get statefulset en échec) → refus ErrFilesStateUnreadable AVANT tout dépôt/patch/scale ; rien n'est démarré ni fermé (aucun patch, scale, delete).
func TestFilesActionStateUnreadableRefusesBeforeAnything353(t *testing.T) {
	e, log := kubeFake340(t, `case "$*" in *"get statefulset"*) exit 1 ;; *) : ;; esac`)
	defer SetFilesActionTimersForTest(2*time.Second, 300*time.Millisecond)()
	ran := false
	err := e.WithFilesAction(context.Background(), "cat", "p", FilesRead, func(context.Context) error { ran = true; return nil })
	if !errors.Is(err, ErrFilesStateUnreadable) {
		t.Fatalf("erreur = %v, attendu ErrFilesStateUnreadable", err)
	}
	if ran {
		t.Error("l'action a tourné malgré l'état illisible")
	}
	b, _ := os.ReadFile(log)
	for _, bad := range []string{" patch ", " scale ", " delete "} {
		if strings.Contains(string(b), bad) {
			t.Errorf("appel modifiant le cluster malgré le refus (%s) :\n%s", bad, b)
		}
	}
}

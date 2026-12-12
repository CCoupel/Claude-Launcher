package core

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// v7.1.1 LOT-1 (#319) — l'attente de « prêt » est annulable : annuler la création pendant l'attente rend la main en moins de 2 s (boucle ET execs
// interrompus), sans objet orphelin (règle #302 : l'abandon par l'utilisateur supprime ce que l'appel a créé). Contrat : user-backends.md §5 bis étape 5.
// Signature attendue : e.waitUserReady(ctx, obj, out, wait) (le contexte en premier).

// bootNeverReadyDocker : faux docker dont le conteneur n'est jamais prêt ; execSlow : chaque exec dure 30 s (processus propre, tué par l'annulation).
func bootNeverReadyDocker(t *testing.T, execSlow bool) (e Engine, calls func() string) {
	t.Helper()
	unixOnly(t)
	e = Engine{rcBackend(t)}
	dir := t.TempDir()
	slow := ":"
	if execSlow {
		slow = "exec sleep 30"
	}
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
echo "$*" >> "` + dir + `/calls.log"
` + compReadyDocker + `case "$1" in
  ps) : ;;
  create) echo newid ;;
  inspect) case "$*" in *cl.user*) echo github-9 ;; *) echo true ;; esac ;;
  exec) ` + slow + `; exit 1 ;;
  *) : ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return e, func() string { b, _ := os.ReadFile(filepath.Join(dir, "calls.log")); return string(b) }
}

func ready319Bound(t *testing.T) {
	t.Helper()
	old := userReadyWait
	userReadyWait = 20 * time.Second // borne le test si l'annulation n'est pas honorée ; l'annulation doit rendre la main bien avant
	t.Cleanup(func() { userReadyWait = old })
}

// Contexte annulé pendant la boucle d'attente : retour < 2 s, erreur d'annulation, plus aucune commande ensuite.
func TestWaitUserReadyCancelledReturnsFast319(t *testing.T) {
	e, calls := bootNeverReadyDocker(t, false)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	start := time.Now()
	err := e.waitUserReady(ctx, "cl-x", io.Discard, 300*time.Second)
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("retour après %v (< 2 s attendu)", d)
	}
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Errorf("erreur d'annulation attendue : %v", err)
	}
	n := strings.Count(calls(), "\n")
	time.Sleep(1500 * time.Millisecond)
	if m := strings.Count(calls(), "\n"); m != n {
		t.Errorf("%d commandes lancées après l'annulation", m-n)
	}
}

// Contexte déjà annulé : aucune attente.
func TestWaitUserReadyAlreadyCancelled319(t *testing.T) {
	e, _ := bootNeverReadyDocker(t, false)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if err := e.waitUserReady(ctx, "cl-x", io.Discard, 300*time.Second); err == nil {
		t.Error("contexte annulé : erreur attendue")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("retour après %v", d)
	}
}

// Les execs en cours sont tués par l'annulation (un exec de 30 s ne retient pas la création).
func TestWaitUserReadyCancelKillsRunningExec319(t *testing.T) {
	e, _ := bootNeverReadyDocker(t, true)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	start := time.Now()
	err := e.waitUserReady(ctx, "cl-x", io.Discard, 300*time.Second)
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("exec en cours non interrompu : retour après %v (< 2 s attendu)", d)
	}
	if err == nil {
		t.Error("erreur d'annulation attendue")
	}
}

// Création annulée pendant l'attente : < 2 s après l'annulation, erreur « annulée », l'objet créé est supprimé (aucun orphelin).
func TestCreateCancelledDuringWaitLeavesNoObject319(t *testing.T) {
	ready319Bound(t)
	e, calls := bootNeverReadyDocker(t, false)
	sp, _ := NewIdentity("github-9")
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(700*time.Millisecond, cancel)
	start := time.Now()
	err := sp.CreateProjectFull(ctx, e, "cat", "annule", CreateOpts{Source: "empty"})
	if d := time.Since(start); d > 700*time.Millisecond+2*time.Second {
		t.Errorf("création annulée rendue après %v (< 2 s après l'annulation attendu)", d)
	}
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Errorf("erreur d'annulation attendue : %v", err)
	}
	c := calls()
	created, removed := false, false
	for _, l := range strings.Split(c, "\n") {
		if strings.HasPrefix(l, "create ") {
			created = true
		}
		if strings.HasPrefix(l, "rm ") && strings.Contains(l, "cl-") {
			removed = true
		}
	}
	if !created {
		t.Fatalf("aucun objet créé : le test ne prouve rien\n%s", c)
	}
	if !removed {
		t.Errorf("objet créé non supprimé après annulation (orphelin) :\n%s", c)
	}
}

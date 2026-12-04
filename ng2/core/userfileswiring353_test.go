package core

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// #353 — câblage dans le moteur : Ouvrir et Fermer attendent l'action « fichiers » en cours ; au-delà du plafond ils rendent ErrFilesBusy sans rien toucher ; k8s : une CL_START_MODE restée est retirée AVANT tout scale 1.

// hold353 : simule une action « fichiers » en cours sur le projet (registre + verrou), sans moteur ; rend la libération.
func hold353(t *testing.T, obj string, started time.Time) (release func()) {
	t.Helper()
	isolate353(t)
	slot := filesSlot(obj)
	slot <- struct{}{}
	filesActions.Store(obj, &filesAction{op: FilesWrite, started: started, cancel: func() {}})
	var once sync.Once
	rel := func() {
		once.Do(func() { filesActions.Delete(obj); <-slot })
	}
	t.Cleanup(rel)
	return rel
}

func openAsync353(u upg327) (done chan error, out *bytes.Buffer) {
	out = &bytes.Buffer{}
	done = make(chan error, 1)
	go func() {
		cio := CtrOpenIO{Out: out, Start: func() []byte { return []byte(UserStartCommand("cat", "p")) }, Size: func() (int, int) { return 100, 30 }}
		_, err := u.e.OpenUserProject(u.key, "cat", "p", cio)
		done <- err
	}()
	return
}

func callsOf353(u upg327) string {
	b, _ := os.ReadFile(filepath.Join(u.dir, "calls.log"))
	return string(b)
}

// Ouvrir / F5 pendant une action : rien n'est démarré tant que l'action n'est pas finie ; ensuite le démarrage complet se fait SANS question.
func TestOpenWaitsForFilesActionThenStartsNoQuestion353(t *testing.T) {
	u := upgDocker(t, userBootVersion, false)
	defer SetFilesActionTimersForTest(120*time.Second, 5*time.Second)()
	release := hold353(t, u.e.ObjectName("cat", "p"), time.Now())
	done, out := openAsync353(u)
	time.Sleep(400 * time.Millisecond)
	if c := callsOf353(u); strings.Contains(c, "start cl-") || strings.Contains(c, "create ") || strings.Contains(c, "restart ") {
		t.Errorf("l'ouverture a démarré quelque chose PENDANT l'action :\n%s", short328(c))
	}
	select {
	case err := <-done:
		t.Fatalf("l'ouverture n'a pas attendu : %v", err)
	default:
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("ouverture : %v\n%s", err, out.String())
		}
	case <-time.After(20 * time.Second):
		t.Fatal("l'ouverture ne reprend pas après la fin de l'action")
	}
	if strings.Contains(out.String(), "[o/N]") {
		t.Errorf("question posée :\n%s", out.String())
	}
}

// Au-delà du plafond (120 s) : Ouvrir et Fermer rendent ErrFilesBusy (« Forcer la fermeture ») et ne touchent à rien.
func TestOpenAndStopBeyondCapBusyNoTouch353(t *testing.T) {
	u := upgDocker(t, userBootVersion, false)
	defer SetFilesActionTimersForTest(300*time.Millisecond, 5*time.Second)()
	hold353(t, u.e.ObjectName("cat", "p"), time.Now().Add(-time.Hour))
	before := callsOf353(u)
	done, _ := openAsync353(u)
	select {
	case err := <-done:
		if !errors.Is(err, ErrFilesBusy) {
			t.Errorf("Ouvrir : %v (attendu ErrFilesBusy)", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Ouvrir n'a pas rendu ErrFilesBusy")
	}
	if err := u.e.StopUserProject("cat", "p"); !errors.Is(err, ErrFilesBusy) {
		t.Errorf("Fermer : %v (attendu ErrFilesBusy)", err)
	}
	if c := callsOf353(u); strings.Contains(strings.TrimPrefix(c, before), "start cl-") || strings.Contains(strings.TrimPrefix(c, before), "stop cl-") {
		t.Errorf("Ouvrir/Fermer ont agi malgré l'action en cours :\n%s", short328(strings.TrimPrefix(c, before)))
	}
}

// Fermer pendant une action : attend sa fin (l'action referme elle-même), puis s'exécute.
func TestStopWaitsForFilesAction353(t *testing.T) {
	u := upgDocker(t, userBootVersion, false)
	defer SetFilesActionTimersForTest(120*time.Second, 5*time.Second)()
	release := hold353(t, u.e.ObjectName("cat", "p"), time.Now())
	done := make(chan error, 1)
	go func() { done <- u.e.StopUserProject("cat", "p") }()
	select {
	case err := <-done:
		t.Fatalf("Fermer n'a pas attendu : %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Fermer : %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Fermer ne reprend pas")
	}
}

// k8s : une CL_START_MODE restée dans le gabarit (action interrompue) est retirée AVANT tout démarrage complet (jamais de scale 1 avec la variable) ; docker : sans effet.
func TestK8sStaleFilesVarClearedBeforeScale353(t *testing.T) {
	e, log := kubeFake340(t, `case "$*" in
  *"get statefulset"*"{.name}"*) printf 'LANG\nCL_START_MODE\n' ;;
esac`)
	e.clearStaleFilesVar(e.ObjectName("cat", "p"))
	b, _ := os.ReadFile(log)
	c := string(b)
	if !strings.Contains(c, "patch statefulset") || !strings.Contains(c, "CL_START_MODE") {
		t.Fatalf("retrait de CL_START_MODE absent :\n%s", c)
	}
	if strings.Contains(c, "--replicas=1") {
		t.Errorf("scale 1 avant le retrait :\n%s", c)
	}
	// variable absente : aucun patch
	e2, log2 := kubeFake340(t, `case "$*" in *"get statefulset"*"{.name}"*) printf 'LANG\n' ;; esac`)
	e2.clearStaleFilesVar(e2.ObjectName("cat", "p"))
	if b2, _ := os.ReadFile(log2); strings.Contains(string(b2), "patch ") {
		t.Errorf("patch inutile :\n%s", b2)
	}
}

// #357 : l'annulation (onglet fermé, Fermer, Forcer) pendant l'ATTENTE du verrou du projet — tenu par une action ou une autre ouverture — fait rendre context.Canceled en moins de 2 s, sans prendre ni garder le verrou et sans rien démarrer.
// (Mutation holdFilesSlot(context.Background()) : l'ouverture attend le plafond de 120 s → ce test échoue.)
func TestOpenCancelledWhileWaitingForSlot353(t *testing.T) {
	u := upgDocker(t, userBootVersion, false)
	defer SetFilesActionTimersForTest(120*time.Second, 5*time.Second)()
	release := hold353(t, u.e.ObjectName("cat", "p"), time.Now()) // une action tient le verrou
	before := callsOf353(u)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		cio := CtrOpenIO{Ctx: ctx, Out: &bytes.Buffer{}, Start: func() []byte { return []byte(UserStartCommand("cat", "p")) }, Size: func() (int, int) { return 100, 30 }}
		_, err := u.e.OpenUserProject(u.key, "cat", "p", cio)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("l'ouverture ne devait pas aboutir tant que le verrou est tenu : %v", err)
	case <-time.After(300 * time.Millisecond): // en attente du verrou
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("annulation attendue : %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("l'ouverture annulée continue d'attendre le verrou du projet")
	}
	if c := strings.TrimPrefix(callsOf353(u), before); strings.Contains(c, "start cl-") || strings.Contains(c, "create ") {
		t.Errorf("rien ne devait être démarré :\n%s", short328(c))
	}
	release() // l'action rend le verrou : l'ouverture annulée ne l'a ni pris ni gardé
	rel, err := u.e.holdFilesSlot(context.Background(), "cat", "p")
	if err != nil {
		t.Fatalf("verrou non disponible après l'annulation : %v", err)
	}
	rel()
}

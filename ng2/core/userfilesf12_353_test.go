package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// #353 F12/F14 — une action « fichiers » ne démarre ni ne ferme JAMAIS un projet ouvert en démarrage complet ; Ouvrir et le ramasse-miettes partagent le verrou du projet ; le ramasse-miettes agit sur la machine du pool qui héberge le conteneur.

// holdOpen353 : simule Ouvrir en plein démarrage (verrou du projet pris comme le fait OpenUserProject) ; libération idempotente.
func holdOpen353(t *testing.T, f fsDock338) func() {
	t.Helper()
	rel, err := f.e.holdFilesSlot(context.Background(), "cat", "p")
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	return func() { once.Do(rel) }
}

// Conteneur en marche en démarrage complet (découverte périmée côté appelant) : refus ErrFilesProjectOpen AVANT tout — rien démarré, rien fermé, fn jamais jouée, registre vide.
func TestFilesActionRefusesOpenProject353F12(t *testing.T) {
	f := docker353(t)
	f.flag(t, "runfull")
	phase353(t, f, "ready")
	called := false
	err := f.e.WithFilesAction(context.Background(), "cat", "p", FilesWrite, func(context.Context) error { called = true; return nil })
	if !errors.Is(err, ErrFilesProjectOpen) || called {
		t.Fatalf("err=%v fn jouée=%v (attendu ErrFilesProjectOpen, fn non jouée)", err, called)
	}
	if f.count("start") != 0 || f.count("stop") != 0 {
		t.Errorf("rien ne devait être démarré ni FERMÉ (la session serait perdue) :\n%s", f.events())
	}
	if _, ok := f.e.FilesOpOfProject("cat", "p"); ok {
		t.Error("registre non vidé")
	}
	// la session ouverte n'est jamais touchée : aucun appel tmux de fermeture
	if strings.Contains(f.calls(), "kill-session") || strings.Contains(f.calls(), "kill-server") {
		t.Errorf("session tuée :\n%s", f.calls())
	}
}

// Le conteneur devient « complet » PENDANT l'action (ouvert par un autre launcher) : la fermeture ne le touche pas (jamais de stop d'une session) et n'est pas une erreur.
func TestFilesActionDoesNotCloseContainerOpenedMeanwhile353F12(t *testing.T) {
	f := docker353(t)
	err := f.e.WithFilesAction(context.Background(), "cat", "p", FilesRead, func(context.Context) error {
		f.flag(t, "runfull")
		phase353(t, f, "ready")
		return nil
	})
	if err != nil {
		t.Errorf("action : %v", err)
	}
	if f.count("stop") != 0 {
		t.Errorf("un conteneur devenu complet a été arrêté :\n%s", f.events())
	}
	if _, ok := f.e.FilesOpOfProject("cat", "p"); ok {
		t.Error("registre non vidé")
	}
}

// Contre-épreuve : démarrage MANQUÉ à mi-chemin — le conteneur est le nôtre, il est refermé quoi qu'il en soit.
func TestFilesActionStartFailureAlwaysClosesEvenWhenNotFilesMode353F12(t *testing.T) {
	f := docker353(t)
	f.flag(t, "failstart")
	phase353(t, f, "ready") // pas en mode files : la fermeture d'un démarrage manqué ne dépend pas de la phase
	_ = f.e.WithFilesAction(context.Background(), "cat", "p", FilesRead, func(context.Context) error { return nil })
	if f.count("stop") < 1 {
		t.Errorf("démarrage manqué non refermé :\n%s", f.events())
	}
}

// Ouvrir tient le verrou du projet pendant TOUT son démarrage : une action « fichiers » (WithFilesAction) lancée entre-temps attend, ne démarre rien ; elle part dès la fin de l'ouverture.
func TestFilesActionWaitsForOpenHoldingSlot353F12(t *testing.T) {
	f := docker353(t)
	release := holdOpen353(t, f) // = Ouvrir en plein démarrage
	done := make(chan error, 1)
	go func() {
		done <- f.e.WithFilesAction(context.Background(), "cat", "p", FilesRead, func(context.Context) error { return nil })
	}()
	t.Cleanup(func() {
		release()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
		}
	})
	select {
	case e := <-done:
		t.Fatalf("l'action s'est intercalée pendant l'ouverture : %v", e)
	case <-time.After(300 * time.Millisecond):
	}
	if f.count("start") != 0 {
		t.Errorf("démarrage pendant l'ouverture :\n%s", f.events())
	}
	release()
	if e := <-done; e != nil {
		t.Errorf("action après l'ouverture : %v", e)
	}
	if f.count("start") != 1 {
		t.Errorf("l'action aurait dû démarrer après l'ouverture :\n%s", f.events())
	}
}

// Ramasse-miettes concurrent d'Ouvrir : le verrou est pris SANS attente — pendant l'ouverture il passe son tour (ne ferme rien, même sur un conteneur en phase files) ; après, il reprend.
func TestFilesGCSkipsProjectBeingOpened353F12(t *testing.T) {
	f := docker353(t)
	phase353(t, f, "files")
	gcPS353(t, f, "running")
	release := holdOpen353(t, f)
	defer release()
	start := time.Now()
	got := f.e.CollectFilesMode()
	if time.Since(start) > 2*time.Second {
		t.Error("le ramasse-miettes a ATTENDU le verrou (il doit passer son tour)")
	}
	if len(got) != 0 || f.count("stop") != 0 {
		t.Errorf("fermeture pendant l'ouverture : %v\n%s", got, f.events())
	}
	release()
	if got := f.e.CollectFilesMode(); len(got) != 1 || f.count("stop") != 1 {
		t.Errorf("après l'ouverture le ramasse-miettes doit reprendre : %v\n%s", got, f.events())
	}
}

// F14 : sur un pool, le ramasse-miettes agit sur la machine où le conteneur est TROUVÉ (phase lue et stop exécuté là), jamais sur un moteur de pool non routé ni sur l'autre machine.
func TestFilesGCPoolRoutedToHostingMachine353F14(t *testing.T) {
	line := poolLine(uid285, "cat", "api", true)
	f := newPoolFake(t, "", map[string]string{pm1: "", pm2: line})
	script := `#!/bin/sh
host=""; prev=""
for a in "$@"; do [ "$prev" = "-H" ] && host="${a#tcp://}"; host="${host%%:*}"; prev="$a"; done
echo "$host $*" >> "` + f.dir + `/calls.log"
case "$*" in
  *" ps "*|*" ps") x="` + f.dir + `/ps.$host"; [ -f "$x" ] && cat "$x" || exit 1 ;;
  *"/phase"*) [ "$host" = "` + pm2 + `" ] && echo files || exit 1 ;;
  *" inspect "*) echo "` + uid285 + `" ;;
  *) : ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(f.dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	defer SetFilesActionTimersForTest(120*time.Second, 5*time.Second)()
	got := f.e.CollectFilesMode()
	if len(got) != 1 {
		t.Fatalf("orphelin du pool non refermé : %v\n%s", got, f.calls())
	}
	var stops []string
	for _, l := range strings.Split(f.calls(), "\n") {
		if strings.Contains(l, " stop ") {
			stops = append(stops, l)
		}
	}
	if len(stops) != 1 || !strings.HasPrefix(stops[0], pm2+" ") {
		t.Errorf("stop attendu sur %s seulement : %v", pm2, stops)
	}
	for _, l := range strings.Split(f.calls(), "\n") {
		if strings.HasPrefix(l, pm1+" ") && (strings.Contains(l, " stop ") || strings.Contains(l, "/phase")) {
			t.Errorf("appel sur la mauvaise machine : %s", l)
		}
	}
}

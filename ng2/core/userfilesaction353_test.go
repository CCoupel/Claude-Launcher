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

// #353 — état transitoire « fichiers » : une action = un cycle (démarrer en mode files, UNE lecture/écriture, refermer TOUJOURS). Faux docker (fsDock338 + start/stop journalisés,
// échecs injectables par fichier-drapeau) et faux kubectl (kubeFake340) : jamais de vrai moteur.

// isolate353 : l'état des actions « fichiers » est GLOBAL au paquet (registre, verrous par objet, compteurs par identité) et les tests partagent les mêmes noms d'objet : remis à zéro avant ET après chaque test,
// pour qu'un test en échec (verrou resté pris) ne bloque jamais les suivants.
func isolate353(t *testing.T) {
	t.Helper()
	reset := func() {
		for _, m := range []*sync.Map{&filesActions, &filesSlots, &filesIdents} {
			m.Range(func(k, _ any) bool { m.Delete(k); return true })
		}
	}
	reset()
	t.Cleanup(reset)
}

func docker353(t *testing.T) fsDock338 {
	t.Helper()
	isolate353(t)
	f := newFsDock338(t)
	b, err := os.ReadFile(filepath.Join(f.dir, "docker"))
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), `  start) echo start >> "$D/events.log" ;;`,
		`  start) [ -f "$D/failstart" ] && exit 1; [ -f "$D/up" ] && echo OVERLAP >> "$D/events.log"; : > "$D/up"; echo start >> "$D/events.log" ;;
  stop) echo stop >> "$D/events.log"; if [ -f "$D/failstop1" ]; then rm -f "$D/failstop1"; exit 1; fi; [ -f "$D/failstop" ] && exit 1; rm -f "$D/up" ;;`, 1)
	if s == string(b) {
		t.Fatal("faux docker : branche start introuvable")
	}
	// drapeau runfull : le conteneur est EN MARCHE en démarrage complet (inspect « true », phase non « files »)
	s2 := strings.Replace(s, `echo "`+userBootVersion+`|false"`, `if [ -f "$D/runfull" ]; then echo "`+userBootVersion+`|true"; else echo "`+userBootVersion+`|false"; fi`, 1)
	if s2 == s {
		t.Fatal("faux docker : branche inspect cl.boot introuvable")
	}
	s = s2
	if err := os.WriteFile(filepath.Join(f.dir, "docker"), []byte(s), 0o755); err != nil {
		t.Fatal(err)
	}
	restore := SetFilesActionTimersForTest(120*time.Second, 5*time.Second)
	od := filesCloseRetryDelay
	filesCloseRetryDelay = 10 * time.Millisecond
	t.Cleanup(func() { restore(); filesCloseRetryDelay = od })
	return f
}

func (f fsDock338) flag(t *testing.T, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, name), nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

// count : nombre de lignes du journal des événements égales à ev (« start », « stop », « OVERLAP »).
func (f fsDock338) count(ev string) int {
	n := 0
	for _, l := range strings.Split(f.events(), "\n") {
		if strings.TrimSpace(l) == ev {
			n++
		}
	}
	return n
}

func waitUntil353(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("délai dépassé : %s", what)
}

// notifier353 : relève, à chaque notification (début puis fin), l'action visible dans le registre (« read », « write » ou « »).
func notifier353(t *testing.T) func() []string {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	SetFilesOpNotifier(func(uid, obj string) {
		op, _ := FilesOpOf(obj)
		mu.Lock()
		seen = append(seen, string(op))
		mu.Unlock()
	})
	t.Cleanup(func() { SetFilesOpNotifier(func(string, string) {}) })
	return func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), seen...) }
}

func closed353(t *testing.T, f fsDock338) {
	t.Helper()
	if _, ok := f.e.FilesOpOfProject("cat", "p"); ok {
		t.Error("registre filesOp non vidé")
	}
	if f.count("stop") < 1 {
		t.Errorf("projet non refermé (aucun stop) :\n%s", f.events())
	}
}

// Cycle complet : démarrage (mode fichiers), fn dans le registre, fermeture ; filesOp posé puis retiré, arbre notifié au début ET à la fin.
func TestFilesActionFullCycle353(t *testing.T) {
	f := docker353(t)
	seen := notifier353(t)
	var during FilesOp
	var startsDuring int
	err := f.e.WithFilesAction(context.Background(), "cat", "p", FilesWrite, func(context.Context) error {
		during, _ = f.e.FilesOpOfProject("cat", "p")
		startsDuring = f.count("start")
		if f.count("stop") != 0 {
			t.Error("fermé avant la fin de l'action")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("action : %v", err)
	}
	if during != FilesWrite || startsDuring != 1 {
		t.Errorf("pendant l'action : filesOp=%q démarrages=%d (attendu write, 1)", during, startsDuring)
	}
	closed353(t, f)
	if f.count("stop") != 1 || f.count("start") != 1 {
		t.Errorf("un cycle = 1 start + 1 stop :\n%s", f.events())
	}
	if got := seen(); len(got) != 2 || got[0] != "write" || got[1] != "" {
		t.Errorf("notifications (début, fin) = %q, attendu [write \"\"] : la ligne ne redevient « fermée » qu'une fois refermé", got)
	}
}

// Échecs injectés : au démarrage, pendant l'action, par panique — le projet est TOUJOURS refermé, le registre vidé, l'erreur d'origine rendue, et l'action suivante passe (verrou rendu).
func TestFilesActionAlwaysClosesOnFailure353(t *testing.T) {
	boom := errors.New("échec d'action")
	t.Run("démarrage", func(t *testing.T) {
		f := docker353(t)
		f.flag(t, "failstart")
		seen := notifier353(t)
		err := f.e.WithFilesAction(context.Background(), "cat", "p", FilesRead, func(context.Context) error { t.Error("fn jouée malgré le démarrage raté"); return nil })
		if err == nil || strings.Contains(err.Error(), "fermeture") {
			t.Errorf("erreur de démarrage attendue : %v", err)
		}
		closed353(t, f)
		if got := seen(); len(got) != 2 || got[1] != "" {
			t.Errorf("notifications = %q", got)
		}
	})
	t.Run("pendant l'action", func(t *testing.T) {
		f := docker353(t)
		err := f.e.WithFilesAction(context.Background(), "cat", "p", FilesWrite, func(context.Context) error { return boom })
		if !errors.Is(err, boom) {
			t.Errorf("erreur de l'action perdue : %v", err)
		}
		closed353(t, f)
	})
	t.Run("panique", func(t *testing.T) {
		f := docker353(t)
		func() {
			defer func() { _ = recover() }()
			_ = f.e.WithFilesAction(context.Background(), "cat", "p", FilesWrite, func(context.Context) error { panic("boum") })
		}()
		closed353(t, f)
		if err := f.e.WithFilesAction(context.Background(), "cat", "p", FilesRead, func(context.Context) error { return nil }); err != nil {
			t.Errorf("action suivante refusée après une panique (verrou ou compteur non rendu) : %v", err)
		}
	})
	t.Run("fermeture : un échec puis succès", func(t *testing.T) {
		f := docker353(t)
		f.flag(t, "failstop1")
		if err := f.e.WithFilesAction(context.Background(), "cat", "p", FilesRead, func(context.Context) error { return nil }); err != nil {
			t.Errorf("nouvel essai de fermeture non fait : %v", err)
		}
		if f.count("stop") != 2 {
			t.Errorf("2 essais attendus :\n%s", f.events())
		}
		closed353(t, f)
	})
	t.Run("fermeture : deux échecs", func(t *testing.T) {
		f := docker353(t)
		f.flag(t, "failstop")
		err := f.e.WithFilesAction(context.Background(), "cat", "p", FilesRead, func(context.Context) error { return nil })
		if !errors.Is(err, ErrFilesCloseFailed) {
			t.Errorf("ErrFilesCloseFailed attendu : %v", err)
		}
		if err != nil && (strings.Contains(err.Error(), "docker") || strings.Contains(err.Error(), "exit status")) {
			t.Errorf("cause moteur dans le message : %v", err)
		}
		if f.count("stop") != 2 {
			t.Errorf("2 essais (pas plus) :\n%s", f.events())
		}
		if _, ok := f.e.FilesOpOfProject("cat", "p"); ok {
			t.Error("registre non vidé après une fermeture manquée")
		}
		// la fermeture manquée prime même si l'action a échoué
		err = f.e.WithFilesAction(context.Background(), "cat", "p", FilesRead, func(context.Context) error { return boom })
		if !errors.Is(err, ErrFilesCloseFailed) {
			t.Errorf("fermeture manquée masquée par l'erreur de l'action : %v", err)
		}
	})
}

// Client déconnecté pendant l'action : le contexte de fn est annulé, le projet est refermé quand même.
func TestFilesActionClientDisconnectCloses353(t *testing.T) {
	f := docker353(t)
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- f.e.WithFilesAction(ctx, "cat", "p", FilesRead, func(c context.Context) error {
			close(started)
			<-c.Done()
			return c.Err()
		})
	}()
	<-started
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("erreur = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("l'action ne rend pas la main après la déconnexion")
	}
	closed353(t, f)
}

// block353 : lance une action qui attend release ; rend started (fn en cours) et done (résultat).
func block353(f fsDock338, op FilesOp) (started <-chan struct{}, release func(), done <-chan error) {
	st, rl, dn := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	var once sync.Once
	go func() {
		dn <- f.e.WithFilesAction(context.Background(), "cat", "p", op, func(context.Context) error {
			once.Do(func() { close(st) })
			<-rl
			return nil
		})
	}()
	var rel sync.Once
	return st, func() { rel.Do(func() { close(rl) }) }, dn
}

// Deux actions rapprochées sur le même projet : sérialisées (deux cycles, jamais deux démarrages simultanés).
func TestFilesActionsSerialisedPerProject353(t *testing.T) {
	f := docker353(t)
	st1, rel1, d1 := block353(f, FilesWrite)
	<-st1
	d2 := make(chan error, 1)
	go func() {
		d2 <- f.e.WithFilesAction(context.Background(), "cat", "p", FilesRead, func(context.Context) error { return nil })
	}()
	time.Sleep(300 * time.Millisecond) // la 2e attend le verrou : aucun 2e démarrage
	if n := f.count("start"); n != 1 {
		t.Errorf("démarrages pendant la 1re action = %d, attendu 1 (la 2e doit attendre)", n)
	}
	select {
	case err := <-d2:
		t.Fatalf("la 2e action est passée pendant la 1re : %v", err)
	default:
	}
	rel1()
	if err := <-d1; err != nil {
		t.Errorf("1re action : %v", err)
	}
	if err := <-d2; err != nil {
		t.Errorf("2e action : %v", err)
	}
	var seq []string
	for _, l := range strings.Fields(f.events()) {
		if l == "start" || l == "stop" || l == "OVERLAP" {
			seq = append(seq, l)
		}
	}
	if got := strings.Join(seq, " "); got != "start stop start stop" {
		t.Errorf("séquence = %q, attendu « start stop start stop » (deux cycles, aucun chevauchement)", got)
	}
}

// 2 actions au plus par identité (celle qui attend le verrou compte) : la 3e est refusée, RIEN n'est démarré pour elle ; le compteur est rendu ensuite.
func TestFilesActionCapPerIdentity353(t *testing.T) {
	f := docker353(t)
	st1, rel1, d1 := block353(f, FilesWrite)
	<-st1
	d2 := make(chan error, 1)
	go func() {
		d2 <- f.e.WithFilesAction(context.Background(), "cat", "p", FilesRead, func(context.Context) error { return nil })
	}()
	time.Sleep(200 * time.Millisecond) // la 2e est bien comptée (en attente du verrou)
	called := false
	err := f.e.WithFilesAction(context.Background(), "cat", "p", FilesRead, func(context.Context) error { called = true; return nil })
	if !errors.Is(err, ErrFilesTooMany) || called {
		t.Errorf("3e action : err=%v fn jouée=%v (attendu ErrFilesTooMany)", err, called)
	}
	if n := f.count("start"); n != 1 {
		t.Errorf("la 3e action a démarré quelque chose : %d démarrages", n)
	}
	rel1()
	if e := <-d1; e != nil {
		t.Errorf("1re : %v", e)
	}
	if e := <-d2; e != nil {
		t.Errorf("2e : %v", e)
	}
	if e := f.e.WithFilesAction(context.Background(), "cat", "p", FilesRead, func(context.Context) error { return nil }); e != nil {
		t.Errorf("compteur non rendu : %v", e)
	}
}

// Ouvrir / F5 / Fermer pendant une écriture : WaitFilesAction attend la fin de l'action (projet refermé) puis rend la main ; sans action, aussitôt.
func TestFilesWaitActionWaitsForWriteEnd353(t *testing.T) {
	f := docker353(t)
	if err := f.e.WaitFilesAction(context.Background(), "cat", "p"); err != nil {
		t.Fatalf("sans action : %v", err)
	}
	st, rel, done := block353(f, FilesWrite)
	<-st
	w := make(chan error, 1)
	go func() { w <- f.e.WaitFilesAction(context.Background(), "cat", "p") }()
	select {
	case err := <-w:
		t.Fatalf("Ouvrir n'a pas attendu l'écriture : %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	rel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-w:
		if err != nil {
			t.Errorf("attente : %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Ouvrir ne reprend pas après la fin de l'écriture")
	}
	if _, ok := f.e.FilesOpOfProject("cat", "p"); ok {
		t.Error("action encore au registre quand Ouvrir reprend")
	}
	if f.count("stop") != 1 {
		t.Errorf("Ouvrir doit reprendre APRÈS la fermeture :\n%s", f.events())
	}
}

// Plafond (120 s, réduit en test) : Forcer n'agit qu'au-delà ; Ouvrir/Fermer rendent ErrFilesBusy ; Forcer annule l'action et arrête le conteneur.
func TestFilesForceBeyondCap353(t *testing.T) {
	f := docker353(t)
	restore := SetFilesActionTimersForTest(400*time.Millisecond, 5*time.Second)
	defer restore()
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- f.e.WithFilesAction(context.Background(), "cat", "p", FilesRead, func(c context.Context) error {
			close(started)
			<-c.Done()
			return c.Err()
		})
	}()
	<-started
	if forced, err := f.e.ForceFilesAction("cat", "p"); forced || err != nil {
		t.Errorf("Forcer avant le plafond : forced=%v err=%v (attendu rien)", forced, err)
	}
	if err := f.e.WaitFilesAction(context.Background(), "cat", "p"); !errors.Is(err, ErrFilesBusy) {
		t.Errorf("Ouvrir au-delà du plafond : %v (attendu ErrFilesBusy)", err)
	}
	forced, err := f.e.ForceFilesAction("cat", "p")
	if !forced || err != nil {
		t.Fatalf("Forcer au-delà du plafond : forced=%v err=%v", forced, err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("l'action n'est pas annulée par Forcer")
	}
	closed353(t, f)
	if forced, _ := f.e.ForceFilesAction("cat", "p"); forced {
		t.Error("Forcer sans action en cours")
	}
}

// ── ramasse-miettes ──

// phase353 : marqueur de phase du conteneur (lu par le faux exec sous /space/.claude-launcher/phase).
func phase353(t *testing.T, f fsDock338, ph string) {
	t.Helper()
	d := filepath.Join(f.root, "space", ".claude-launcher")
	_ = os.MkdirAll(d, 0o755)
	if err := os.WriteFile(filepath.Join(d, "phase"), []byte(ph), 0o644); err != nil {
		t.Fatal(err)
	}
}

// gcPS353 : le ps du faux docker au format de la découverte (nom|état|image|étiquettes).
func gcPS353(t *testing.T, f fsDock338, state string) {
	t.Helper()
	line := f.obj + "|" + state + "|img|cl.launcher=ng2,cl.user=" + f.e.B.uid + ",cl.category=cat,cl.project=p,cl.backend=" + f.e.B.Name + "\n"
	if err := os.WriteFile(filepath.Join(f.dir, "ps.out"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Au démarrage du launcher (registre vide) un conteneur resté en phase files est refermé ; en phase « ready », arrêté, ou avec une action en cours : jamais.
func TestFilesGCClosesOrphanFilesMode353(t *testing.T) {
	f := docker353(t)
	phase353(t, f, "files")
	gcPS353(t, f, "running")
	if got := f.e.CollectFilesMode(); len(got) != 1 || got[0] != f.obj || f.count("stop") != 1 {
		t.Errorf("orphelin non refermé : %v\n%s", got, f.events())
	}
	// projet en marche mais en démarrage complet : intact
	f2 := docker353(t)
	phase353(t, f2, "ready")
	gcPS353(t, f2, "running")
	if got := f2.e.CollectFilesMode(); len(got) != 0 || f2.count("stop") != 0 {
		t.Errorf("projet ouvert normalement refermé : %v\n%s", got, f2.events())
	}
	// conteneur arrêté : rien à faire
	f3 := docker353(t)
	phase353(t, f3, "files")
	gcPS353(t, f3, "exited")
	if got := f3.e.CollectFilesMode(); len(got) != 0 || f3.count("stop") != 0 {
		t.Errorf("conteneur arrêté « refermé » : %v", got)
	}
}

// Une action en cours est respectée par le ramasse-miettes (même conteneur en phase files).
func TestFilesGCRespectsRunningAction353(t *testing.T) {
	f := docker353(t)
	st, rel, done := block353(f, FilesRead)
	<-st
	phase353(t, f, "files")
	gcPS353(t, f, "running")
	if got := f.e.CollectFilesMode(); len(got) != 0 || f.count("stop") != 0 {
		t.Errorf("le ramasse-miettes a fermé un projet dont l'action est en cours : %v\n%s", got, f.events())
	}
	rel()
	<-done
}

// RunFilesGC : un passage immédiat au démarrage (sans attendre l'intervalle), arrêt par le contexte.
func TestRunFilesGCRunsAtStartAndStops353(t *testing.T) {
	f := docker353(t)
	phase353(t, f, "files")
	gcPS353(t, f, "running")
	ctx, cancel := context.WithCancel(context.Background())
	end := make(chan struct{})
	go func() { RunFilesGC(ctx, func() []Engine { return []Engine{f.e} }, time.Hour); close(end) }()
	waitUntil353(t, "ramasse-miettes au démarrage", func() bool { return f.count("stop") >= 1 })
	cancel()
	select {
	case <-end:
	case <-time.After(5 * time.Second):
		t.Fatal("RunFilesGC ne s'arrête pas avec le contexte")
	}
}

// ── k8s ──

// k8s : fermeture = UN SEUL patch (replicas 0 + retrait de CL_START_MODE), jamais de « scale --replicas=0 » ni de 2e patch ; « scale 1 » seulement DANS l'action, après la pose de la variable.
func TestK8sFilesActionSinglePatchClose353(t *testing.T) {
	isolate353(t)
	e, log := kubeFake340(t, `case "$*" in
  *"get statefulset"*) printf 'x|0|99' ;;
  *" exec "*) echo files ;;
esac`)
	defer SetFilesActionTimersForTest(120*time.Second, 5*time.Second)()
	od := filesCloseRetryDelay
	filesCloseRetryDelay = 10 * time.Millisecond
	defer func() { filesCloseRetryDelay = od }()
	err := e.WithFilesAction(context.Background(), "cat", "p", FilesWrite, func(context.Context) error { return nil })
	if err != nil {
		t.Fatalf("action k8s : %v", err)
	}
	b, _ := os.ReadFile(log)
	var patches []string
	scale1, scale0, set, lastScale1 := 0, 0, -1, -1
	for i, l := range strings.Split(string(b), "\n") {
		switch {
		case strings.Contains(l, "patch statefulset"):
			patches = append(patches, l)
			if set < 0 && strings.Contains(l, `"value":"files"`) {
				set = i
			}
		case strings.Contains(l, "--replicas=1"):
			scale1++
			lastScale1 = i
		case strings.Contains(l, "--replicas=0"):
			scale0++
		}
	}
	if len(patches) != 2 { // pose de CL_START_MODE=files (démarrage) + UNE fermeture
		t.Fatalf("patchs = %d, attendu 2 (pose + UNE fermeture) :\n%s", len(patches), b)
	}
	closing := patches[1]
	if !strings.Contains(closing, `"replicas":0`) || !strings.Contains(closing, `"$patch":"delete"`) || !strings.Contains(closing, "CL_START_MODE") {
		t.Errorf("la fermeture n'est pas un patch replicas 0 + retrait de CL_START_MODE : %s", closing)
	}
	if scale0 != 0 {
		t.Errorf("fermeture par « scale --replicas=0 » en plus du patch :\n%s", b)
	}
	if scale1 != 1 || set < 0 || set > lastScale1 {
		t.Errorf("« scale 1 » (%d) doit suivre la pose de CL_START_MODE et n'avoir lieu que dans l'action :\n%s", scale1, b)
	}
}

// k8s : démarrage raté → fermeture quand même (un patch replicas 0 + retrait), jamais de scale 1 avec CL_START_MODE laissé sans action.
func TestK8sFilesActionStartFailureStillCloses353(t *testing.T) {
	isolate353(t)
	e, log := kubeFake340(t, `case "$*" in
  *"get statefulset"*) printf 'x|0|99' ;;
  *"--replicas=1"*) echo "Forbidden https://10.1.2.3:6443" >&2; exit 1 ;;
esac`)
	defer SetFilesActionTimersForTest(120*time.Second, 2*time.Second)()
	od := filesCloseRetryDelay
	filesCloseRetryDelay = 10 * time.Millisecond
	defer func() { filesCloseRetryDelay = od }()
	err := e.WithFilesAction(context.Background(), "cat", "p", FilesRead, func(context.Context) error { t.Error("fn jouée"); return nil })
	if err == nil || strings.Contains(err.Error(), "10.1.2.3") {
		t.Errorf("erreur de démarrage attendue, sans adresse du cluster : %v", err)
	}
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), `"replicas":0`) || !strings.Contains(string(b), `"$patch":"delete"`) {
		t.Errorf("projet non refermé après l'échec (patch replicas 0 + retrait) :\n%s", b)
	}
	if _, ok := e.FilesOpOfProject("cat", "p"); ok {
		t.Error("registre non vidé")
	}
}

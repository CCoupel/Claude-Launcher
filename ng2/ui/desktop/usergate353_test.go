package desktop

import (
	"claude-launcher-ng2/core"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// #353 — projet FERMÉ : afficher les réglages = action de lecture (démarrer en mode fichiers, lire, refermer), Enregistrer = action d'écriture ; jamais de démarrage complet, jamais de bouton.

// dock353 : (la fermeture efface le marqueur capturé : le prochain démarrage complet du faux n'est plus en phase « files »)
// docker353 : filesOnlyDock328 + options injectables par fichier-drapeau dans le dossier des fichiers : holdstart (le démarrage ATTEND la disparition du fichier : synchronisation par événement, jamais par durée), failstart, failstop.
func dock353(t *testing.T) *ut4 {
	t.Helper()
	u := filesOnlyDock328(t)
	b, err := os.ReadFile(filepath.Join(u.dir, "docker"))
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), "  start) lock;", `  start) [ -f "$F/failstart" ] && exit 1; while [ -f "$F/holdstart" ]; do sleep 0.05; done; lock;`, 1)
	s = strings.Replace(s, "  stop) lock;", `  stop) [ -f "$F/failstop" ] && exit 1; rm -f "$F/cp.tar"; lock;`, 1)
	// drapeau staleps : la découverte (ps) annonce « exited » alors que le conteneur tourne — découverte périmée côté launcher
	s = strings.Replace(s, "*State*) cat \"$S\" ;;", `*State*) if [ -f "$F/staleps" ]; then sed 's/|running|/|exited|/' "$S"; elif [ -f "$F/staleup" ]; then sed 's/|exited|/|running|/' "$S"; else cat "$S"; fi ;;`, 1)
	// drapeau failinspect : l'état du conteneur (inspect cl.boot) est illisible
	s = strings.Replace(s, "  inspect) shift;", `  inspect) if [ -f "$F/failinspect" ]; then case "$*" in *cl.boot*) exit 1 ;; esac; fi; shift;`, 1)
	if s == string(b) || !strings.Contains(s, "staleps") || !strings.Contains(s, "failinspect") {
		t.Fatal("faux docker : branches start/stop/ps introuvables")
	}
	_ = os.WriteFile(filepath.Join(u.dir, "docker"), []byte(s), 0o755)
	return u
}

func flag353(t *testing.T, u *ut4, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(u.files, name), nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

// hold353 : le prochain « start » du faux docker reste bloqué ; rend la libération (idempotente, aussi appelée au Cleanup pour ne laisser aucun shell en attente).
func hold353(t *testing.T, u *ut4) (release func()) {
	t.Helper()
	flag353(t, u, "holdstart")
	rel := func() { _ = os.Remove(filepath.Join(u.files, "holdstart")) }
	t.Cleanup(rel)
	return rel
}

// until353 : attend une condition (événement observé, jamais une durée fixe) ; échec avec le message si elle n'arrive pas.
func until353(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("jamais observé : %s", what)
}

// action353 : lance projectSettings (lecture d'un projet fermé) en tâche de fond ; le Cleanup attend sa fin (aucune goroutine ne survit au test).
func action353(t *testing.T, u *ut4) <-chan map[string]any {
	t.Helper()
	done := make(chan map[string]any, 1)
	go func() { done <- u.do(t, "alice", "projectSettings", map[string]any{"path": p4}) }()
	t.Cleanup(func() {
		select {
		case <-done:
		case <-time.After(60 * time.Second):
		}
	})
	return done
}

func since353(u *ut4, from int) []string {
	l := strings.Split(u.calls(), "\n")
	if from > len(l) {
		from = len(l)
	}
	return l[from:]
}

func count353(lines []string, verb string) int {
	n := 0
	for _, l := range lines {
		if strings.HasPrefix(l, "ARGV: "+verb+" ") {
			n++
		}
	}
	return n
}

func stoppedProject353(t *testing.T) *ut4 { return stoppedProjectEnv353(t, true) }

// withEnv faux : aucun env.yaml écrit à la main (un fichier modifié hors interface rouvre l'écran d'approbation à l'ouverture, ce qui n'est pas l'objet du test).
func stoppedProjectEnv353(t *testing.T, withEnv bool) *ut4 {
	t.Helper()
	u := dock353(t)
	u.create(t)
	openReady328(t, u)
	stopped328(t, u)
	if !withEnv {
		return u
	}
	_ = os.WriteFile(filepath.Join(u.files, "env.yaml"), []byte("image: "+core.UserDefaultImage()+"\npackages: [tree]\n"), 0o644)
	return u
}

// Afficher les réglages d'un projet FERMÉ : lecture bloquante — le projet est démarré (marqueur fichiers, aucune session) puis REFERMÉ ; champs éditables, aucun bandeau « Démarre-le », aucune action proposée.
func TestGate353ProjetFermeLectureDemarreEtReferme(t *testing.T) {
	u := stoppedProject353(t)
	before := len(strings.Split(u.calls(), "\n")) - 1
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	if ps["error"] != nil {
		t.Fatalf("lecture : %v", ps["error"])
	}
	noLock328(t, "projet fermé", ps)
	if ps["ctrState"] != "stopped" || ps["envActions"] != nil {
		t.Errorf("ctrState=%v envActions=%v (attendu stopped, aucune action)", ps["ctrState"], ps["envActions"])
	}
	if !strings.Contains(fmt.Sprint(ps["env"]), "tree") {
		t.Errorf("env.yaml non lu (packages: [tree]) : %v", ps["env"])
	}
	c := since353(u, before)
	if count353(c, "start") != 1 || count353(c, "stop") != 1 {
		t.Errorf("une lecture = 1 démarrage + 1 fermeture :\n%s", short(strings.Join(c, "\n")))
	}
	for _, l := range c {
		if strings.Contains(l, "ARGV: restart ") || strings.Contains(l, "new-session") {
			t.Errorf("démarrage complet pendant une lecture : %s", l)
		}
	}
	if b, _ := os.ReadFile(u.state + ".events"); !strings.Contains(string(b), "cp-marker") {
		t.Error("marqueur du mode fichiers non déposé")
	}
	if strings.Contains(u.callsAfterStopRunning(), "|running|") {
		t.Error("conteneur resté en marche après la lecture")
	}
}

func (u *ut4) callsAfterStopRunning() string { b, _ := os.ReadFile(u.state); return string(b) }

// Enregistrer sur un projet FERMÉ : action d'écriture (démarrer, écrire, refermer) ; le fichier est écrit, aucune session.
func TestGate353ProjetFermeEcritureDemarreEtReferme(t *testing.T) {
	u := stoppedProject353(t)
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	before := len(strings.Split(u.calls(), "\n")) - 1
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps["envMtime"], "vim")})
	if r["ok"] != true || r["warning"] != nil {
		t.Fatalf("écriture : %v", r)
	}
	if !strings.Contains(envFile328(u), "vim") {
		t.Errorf("vim non écrit dans env.yaml : %s", envFile328(u))
	}
	c := since353(u, before)
	if count353(c, "start") != 1 || count353(c, "stop") != 1 {
		t.Errorf("une écriture = 1 démarrage + 1 fermeture :\n%s", short(strings.Join(c, "\n")))
	}
	for _, l := range c {
		if strings.Contains(l, "ARGV: restart ") || strings.Contains(l, "new-session") {
			t.Errorf("démarrage complet pendant une écriture : %s", l)
		}
	}
	if strings.Contains(u.callsAfterStopRunning(), "|running|") {
		t.Error("conteneur resté en marche après l'écriture")
	}
}

// Écrit mais fermeture ratée : ok:true avec un avertissement nommé (jamais le texte du moteur) — le fichier est bien écrit, l'échec n'est pas passé sous silence.
func TestGate353EcritureFermetureRateeAvertit(t *testing.T) {
	u := stoppedProject353(t)
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	flag353(t, u, "failstop")
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps["envMtime"], "vim")})
	w, _ := r["warning"].(string)
	if r["ok"] != true || w == "" {
		t.Fatalf("ok:true + warning attendus : %v", r)
	}
	if !strings.Contains(w, "Forcer") || strings.Contains(w, "exit status") || strings.Contains(w, "docker") {
		t.Errorf("avertissement : %q (attendu : Forcer la fermeture, sans texte du moteur)", w)
	}
	if !strings.Contains(envFile328(u), "vim") {
		t.Error("env.yaml non écrit")
	}
}

// Lecture : démarrage raté → erreur NOMMÉE (la page propose « Réessayer ») et le projet reste fermé ; aucune écriture.
func TestGate353LectureDemarrageRateErreurNommee(t *testing.T) {
	u := stoppedProject353(t)
	flag353(t, u, "failstart")
	before := len(strings.Split(u.calls(), "\n")) - 1
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	msg := fmt.Sprint(ps["error"])
	if ps["error"] == nil || !strings.Contains(msg, "démarrage impossible") || strings.Contains(msg, "exit status") {
		t.Errorf("erreur nommée attendue : %v", ps)
	}
	c := since353(u, before)
	if count353(c, "stop") < 1 {
		t.Errorf("projet non refermé après l'échec :\n%s", short(strings.Join(c, "\n")))
	}
	if strings.Contains(u.callsAfterStopRunning(), "|running|") {
		t.Error("conteneur resté en marche")
	}
}

// projectStart n'existe plus (pas de bouton « fichiers seulement » ni d'API) : refusé, rien n'est démarré.
func TestGate353ProjectStartRetire(t *testing.T) {
	u := stoppedProject353(t)
	before := len(strings.Split(u.calls(), "\n")) - 1
	for _, a := range []map[string]any{{"path": p4}, {"path": p4, "filesOnly": true}} {
		if r := u.do(t, "alice", "projectStart", a); r["ok"] == true {
			t.Errorf("projectStart accepté : %v", r)
		}
	}
	if count353(since353(u, before), "start") != 0 {
		t.Error("projectStart a démarré le projet")
	}
}

// La ligne de l'arbre : « ◐ lecture… » (filesOp=read, point ◐) PENDANT la lecture, puis retour à « fermé » (plus de filesOp, Stopped).
func TestGate353LigneArbreFilesOp(t *testing.T) {
	u := stoppedProject353(t)
	release := hold353(t, u)
	done := action353(t, u)
	var during map[string]any
	until353(t, "filesOp sur la ligne pendant la lecture", func() bool {
		during = rowOf353(t, u)
		return during != nil && during["filesOp"] != nil
	})
	dot, _ := during["dot"].(map[string]any)
	if during["filesOp"] != "read" || dot["icon"] != "◐" || !strings.Contains(fmt.Sprint(dot["text"]), "lecture") || during["stopped"] != true {
		t.Errorf("pendant : %v", during)
	}
	release()
	<-done
	after := rowOf353(t, u)
	if after == nil || after["filesOp"] != nil || after["stopped"] != true {
		t.Errorf("après : la ligne doit être « fermé » sans filesOp : %v", after)
	}
	if d, _ := after["dot"].(map[string]any); d != nil && d["icon"] == "◐" {
		t.Errorf("point ◐ resté : %v", d)
	}
}

func rowOf353(t *testing.T, u *ut4) map[string]any {
	t.Helper()
	st, _ := u.do(t, "alice", "init", map[string]any{})["state"].(map[string]any)
	rows, _ := st["rows"].([]any)
	for _, x := range rows {
		if m, ok := x.(map[string]any); ok && m["path"] == p4 {
			return m
		}
	}
	return nil
}

// Ouvrir pendant une lecture/écriture : l'ouverture attend la fin de l'action, puis démarre complètement SANS question.
func TestGate353OuvrirPendantActionAttendPuisDemarre(t *testing.T) {
	u := stoppedProjectEnv353(t, false)
	release := hold353(t, u)
	before := len(strings.Split(u.calls(), "\n")) - 1
	done := action353(t, u)
	until353(t, "démarrage de l'action en cours (start lancé, bloqué)", func() bool { return count353(since353(u, before), "start") == 1 })
	if r := u.do(t, "alice", "open", map[string]any{"path": p4}); r["tab"] == nil {
		t.Fatalf("open refusé pendant l'action : %v", r)
	}
	// l'ouverture est EN ATTENTE du verrou : tant que l'action tient le démarrage, aucun 2e start n'est possible (le faux est bloqué sur le 1er)
	if n := count353(since353(u, before), "start"); n != 1 {
		t.Errorf("démarrages pendant l'action = %d, attendu 1", n)
	}
	release()
	if s := u.waitTab(t, "alice", p4, "ready", 90*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	<-done
	all := since353(u, before)
	for _, l := range all {
		if strings.Contains(l, "[o/N]") {
			t.Errorf("question posée : %s", l)
		}
	}
	c := strings.Join(all, "\n")
	fs, ls, st := strings.Index(c, "ARGV: start "), strings.LastIndex(c, "ARGV: start "), strings.Index(c, "ARGV: stop ")
	if count353(all, "start") != 2 || st < 0 || !(fs < st && st < ls) {
		t.Errorf("attendu : démarrage de l'action, sa fermeture, PUIS le démarrage complet de l'ouverture :\n%s", short(c))
	}
	if strings.Contains(c, "ARGV: restart ") {
		t.Error("restart (ancienne conception)")
	}
}

// Ramasse-miettes branché sur le serveur web : un projet resté en mode « fichiers » (conteneur en marche, marqueur capturé, aucune action) est refermé par le serveur lui-même, sans action de l'utilisateur.
func TestGate353RamasseMiettesBrancheAuServeur(t *testing.T) {
	defer filesGCEnabled.Set(filesGCEnabled.Set(true)) // réactivé pour CE test seulement (désactivé par défaut dans TestMain)
	defer filesGCEvery.Set(filesGCEvery.Set(300 * time.Millisecond))
	u := dock353(t)
	u.create(t)
	openReady328(t, u)
	stopped328(t, u)
	before := len(strings.Split(u.calls(), "\n")) - 1
	// reste d'un mode fichiers : en marche, marqueur déposé (phase files), personne n'agit
	_ = os.WriteFile(filepath.Join(u.files, "cp.tar"), []byte("x"), 0o644)
	b, _ := os.ReadFile(u.state)
	_ = os.WriteFile(u.state, []byte(strings.ReplaceAll(string(b), "|exited|", "|running|")), 0o644)
	for end := time.Now().Add(8 * time.Second); time.Now().Before(end) && count353(since353(u, before), "stop") == 0; time.Sleep(100 * time.Millisecond) {
	}
	if count353(since353(u, before), "stop") == 0 {
		t.Errorf("le serveur n'a pas refermé le reste de mode fichiers :\n%s", short(strings.Join(since353(u, before), "\n")))
	}
}

// Canari source : le ramasse-miettes est lancé au démarrage du serveur web (et arrêté avec lui).
func TestGate353RamasseMiettesLanceParRunWeb(t *testing.T) {
	b, err := os.ReadFile("web.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "runFilesGC(") {
		t.Error("web.go ne lance plus le ramasse-miettes du mode fichiers")
	}
}

// F12 : découverte périmée (le conteneur tourne, ouvert, mais « arrêté » pour le launcher) — projectSettings et projectApply lisent/écrivent par le conteneur OUVERT : rien n'est démarré, RIEN n'est fermé (la session survit).
func TestGate353F12ProjetOuvertEntreTempsLectureEcritureDirecte(t *testing.T) {
	u := dock353(t)
	u.create(t)
	openReady328(t, u)
	_ = os.WriteFile(filepath.Join(u.files, "env.yaml"), []byte("image: "+core.UserDefaultImage()+"\npackages: [tree]\n"), 0o644)
	flag353(t, u, "staleps")
	before := len(strings.Split(u.calls(), "\n")) - 1
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	if ps["error"] != nil || ps["ctrState"] != "running" || !strings.Contains(fmt.Sprint(ps["env"]), "tree") {
		t.Fatalf("lecture directe attendue (ctrState running, env lu) : %v", ps)
	}
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps["envMtime"], "vim")})
	if r["ok"] != true || !strings.Contains(envFile328(u), "vim") {
		t.Errorf("écriture directe attendue : %v", r)
	}
	c := since353(u, before)
	if count353(c, "start") != 0 || count353(c, "stop") != 0 {
		t.Errorf("projet ouvert : démarré ou FERMÉ par une action fichiers :\n%s", short(strings.Join(c, "\n")))
	}
	if s := u.tabState(t, "alice", p4); s != "ready" {
		t.Errorf("la session ouverte n'est plus prête : %q", s)
	}
}

// Cache de lecture (closedEnv) : réutilisé tant qu'aucun enregistrement n'a eu lieu (pas de cycle à chaque réaffichage), invalidé par l'enregistrement.
func TestGate353CacheLectureInvalideParEnregistrement(t *testing.T) {
	u := stoppedProject353(t)
	starts := func() int { return count353(strings.Split(u.calls(), "\n"), "start") }
	read := func() map[string]any {
		r := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
		if r["error"] != nil {
			t.Fatalf("lecture : %v", r["error"])
		}
		return r
	}
	s0 := starts()
	ps := read()
	if starts() != s0+1 {
		t.Fatalf("1re lecture = 1 cycle : %d → %d", s0, starts())
	}
	read()
	if starts() != s0+2 {
		t.Errorf("2e lecture : relecture réelle attendue (#358) (%d démarrages)", starts()-s0)
	}
	if r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps["envMtime"], "vim")}); r["ok"] != true {
		t.Fatalf("écriture : %v", r)
	}
	s1 := starts()
	ps = read()
	if starts() != s1+1 || !strings.Contains(fmt.Sprint(ps["env"]), "vim") {
		t.Errorf("après l'enregistrement : nouvelle lecture attendue (cache invalidé) avec vim : %d démarrage(s), env=%v", starts()-s1, ps["env"])
	}
}

// Cache de lecture : invalidé par l'ouverture du projet (la session peut modifier env.yaml) — la lecture suivante d'un projet refermé refait un cycle.
func TestGate353CacheLectureInvalideParOuverture(t *testing.T) {
	u := stoppedProjectEnv353(t, false)
	starts := func() int { return count353(strings.Split(u.calls(), "\n"), "start") }
	read := func() {
		if r := u.do(t, "alice", "projectSettings", map[string]any{"path": p4}); r["error"] != nil {
			t.Fatalf("lecture : %v", r["error"])
		}
	}
	read()
	s0 := starts()
	read()
	if starts() != s0+1 { // #358 : plus de cache sur une lecture simple
		t.Fatalf("relecture réelle attendue : %d démarrage(s)", starts()-s0)
	}
	s0 = starts()
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 90*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	stopped328(t, u)
	s1 := starts()
	read()
	if starts() != s1+1 {
		t.Errorf("après ouverture + fermeture : nouvelle lecture attendue : %d démarrage(s)", starts()-s1)
	}
}

// F17 : état du conteneur illisible → refus AVANT tout (rien démarré ni fermé), message fixe dit tel quel (lecture comme écriture).
func TestGate353F17EtatIllisibleRefusSansRienDemarrer(t *testing.T) {
	u := stoppedProject353(t)
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4}) // lecture saine (cache) pour disposer du mtime
	flag353(t, u, "failinspect")
	before := len(strings.Split(u.calls(), "\n")) - 1
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps["envMtime"], "vim")})
	if r["ok"] == true || !strings.Contains(fmt.Sprint(r["msg"]), "état du projet illisible") {
		t.Errorf("écriture : refus « état du projet illisible » attendu : %v", r)
	}
	if strings.Contains(envFile328(u), "vim") {
		t.Error("env.yaml écrit malgré l'état illisible")
	}
	c := since353(u, before)
	if count353(c, "start") != 0 || count353(c, "stop") != 0 || strings.Contains(strings.Join(c, "\n"), "cp - ") {
		t.Errorf("démarré, fermé ou marqueur déposé malgré l'état illisible :\n%s", short(strings.Join(c, "\n")))
	}
}

// staleCache353 : amène le cache de découverte à annoncer « en marche » alors que le conteneur est ARRÊTÉ (découverte lancée pendant une action, finie après sa fermeture) ; rend faux si l'état périmé n'a pu être obtenu.
func staleCache353(t *testing.T, u *ut4) {
	t.Helper()
	flag353(t, u, "staleup")
	u.do(t, "alice", "refresh", map[string]any{}) // une seule relecture forcée de la découverte, pendant que le faux ment
	if r := rowOf353(t, u); r == nil || r["stopped"] == true {
		t.Fatalf("cache de découverte périmé non obtenu (prérequis du test) : %v", r)
	}
	_ = os.Remove(filepath.Join(u.files, "staleup")) // la vérité redevient « arrêté » ; le cache, lui, reste périmé jusqu'à sa prochaine relecture
}

// Découverte en cache « en marche » PÉRIMÉE alors que le conteneur est arrêté (course constatée en CI) : lecture et écriture relisent l'état réel et font leur cycle (1 démarrage + 1 fermeture), jamais une lecture directe.
func TestGate353DecouvertePerimeeEnMarcheMaisArrete(t *testing.T) {
	u := stoppedProject353(t)
	staleCache353(t, u)
	before := len(strings.Split(u.calls(), "\n")) - 1
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	if ps["error"] != nil || !strings.Contains(fmt.Sprint(ps["env"]), "tree") {
		t.Fatalf("lecture : contenu réel (packages: [tree]) attendu : %v", ps)
	}
	c := since353(u, before)
	if count353(c, "start") != 1 || count353(c, "stop") != 1 {
		t.Errorf("lecture : 1 démarrage + 1 fermeture attendus (pas de lecture directe d'un conteneur arrêté) :\n%s", short(strings.Join(c, "\n")))
	}
	staleCache353(t, u)
	before = len(strings.Split(u.calls(), "\n")) - 1
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps["envMtime"], "vim")})
	if r["ok"] != true || !strings.Contains(envFile328(u), "vim") {
		t.Fatalf("écriture : %v", r)
	}
	c = since353(u, before)
	if count353(c, "start") != 1 || count353(c, "stop") != 1 {
		t.Errorf("écriture : 1 démarrage + 1 fermeture attendus :\n%s", short(strings.Join(c, "\n")))
	}
}

// État illisible + cache périmé « en marche » : refus F17 (rien démarré, rien fermé, rien écrit) — jamais une lecture directe sur la foi du cache.
func TestGate353EtatIllisibleCachePerimeRefus(t *testing.T) {
	u := stoppedProject353(t)
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	staleCache353(t, u)
	flag353(t, u, "failinspect")
	before := len(strings.Split(u.calls(), "\n")) - 1
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps["envMtime"], "vim")})
	if r["ok"] == true || strings.Contains(envFile328(u), "vim") {
		t.Errorf("écriture acceptée malgré l'état illisible : %v", r)
	}
	if c := since353(u, before); count353(c, "start") != 0 || count353(c, "stop") != 0 {
		t.Errorf("démarré/fermé malgré l'état illisible :\n%s", short(strings.Join(c, "\n")))
	}
}

// #357 : onglet détaché PENDANT la préparation (démarrage du conteneur en cours) : l'ouverture est annulée sans bruit — aucun « context canceled » dans le journal ni dans le message d'état, aucun échec enregistré sur la ligne du projet — puis le verrou est libre (une nouvelle ouverture aboutit).
func TestGate353OngletDetacheDurantPreparationSansBandeauParasite(t *testing.T) {
	var logs strings.Builder
	var lmu sync.Mutex
	log.SetOutput(writerFunc353(func(p []byte) { lmu.Lock(); logs.Write(p); lmu.Unlock() }))
	defer log.SetOutput(os.Stderr)
	u := stoppedProjectEnv353(t, false)
	release := hold353(t, u)
	before := len(strings.Split(u.calls(), "\n")) - 1
	if r := u.do(t, "alice", "open", map[string]any{"path": p4}); r["tab"] == nil {
		t.Fatalf("open : %v", r)
	}
	until353(t, "démarrage de l'ouverture en cours (start bloqué)", func() bool { return count353(since353(u, before), "start") == 1 })
	u.do(t, "alice", "detach", map[string]any{"path": p4})
	release()
	until353(t, "onglet retiré", func() bool { return u.tabState(t, "alice", p4) == "" })
	time.Sleep(500 * time.Millisecond) // laisse la goroutine d'ouverture se terminer (négatif : rien ne doit apparaître)
	st, _ := u.do(t, "alice", "init", map[string]any{})["state"].(map[string]any)
	if m := fmt.Sprint(st["msg"]); strings.Contains(strings.ToLower(m), "cancel") {
		t.Errorf("bandeau parasite dans le message d'état : %q", m)
	}
	lmu.Lock()
	lg := logs.String()
	lmu.Unlock()
	if strings.Contains(lg, "context canceled") {
		t.Errorf("« context canceled » dans le journal du launcher :\n%s", lg)
	}
	if r := rowOf353(t, u); r != nil {
		if d, _ := r["dot"].(map[string]any); d != nil && (d["icon"] == "✕" || strings.Contains(strings.ToLower(fmt.Sprint(d["text"])), "cancel")) {
			t.Errorf("échec enregistré sur la ligne après un détachement : %v", d)
		}
	}
	// le verrou est libre : une nouvelle ouverture aboutit
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 90*time.Second); s != "ready" {
		t.Errorf("nouvelle ouverture : onglet %q", s)
	}
}

type writerFunc353 func([]byte)

func (w writerFunc353) Write(p []byte) (int, error) { w(p); return len(p), nil }

// #358 : env.yaml modifié à la main sur un projet FERMÉ — chaque ouverture des réglages (sans aperçu) relit le fichier ; le cache ne sert qu'aux aperçus de saisie (changes).
func TestGate358ReglagesRelisentEnvEditeAMainProjetFerme(t *testing.T) {
	u := stoppedProject353(t)
	read := func(extra map[string]any) map[string]any {
		a := map[string]any{"path": p4}
		for k, v := range extra {
			a[k] = v
		}
		r := u.do(t, "alice", "projectSettings", a)
		if r["error"] != nil {
			t.Fatalf("lecture : %v", r["error"])
		}
		return r
	}
	if ps := read(nil); !strings.Contains(fmt.Sprint(ps["env"]), "tree") {
		t.Fatalf("1re lecture : tree attendu : %v", ps["env"])
	}
	_ = os.WriteFile(filepath.Join(u.files, "env.yaml"), []byte("image: "+core.UserDefaultImage()+"\npackages: [htop]\n"), 0o644) // édition à la main, projet fermé
	ps := read(nil)
	if !strings.Contains(fmt.Sprint(ps["env"]), "htop") || strings.Contains(fmt.Sprint(ps["env"]), "tree") {
		t.Errorf("2e ouverture des réglages : htop attendu (relecture réelle), env=%v", ps["env"])
	}
	// l'aperçu de saisie (changes) reste servi par le cache : pas de cycle par frappe
	starts := func() int { return count353(strings.Split(u.calls(), "\n"), "start") }
	s0 := starts()
	read(map[string]any{"changes": pkgChange328("", "vim")["changes"]})
	if starts() != s0 {
		t.Errorf("aperçu : cache attendu, %d démarrage(s)", starts()-s0)
	}
}

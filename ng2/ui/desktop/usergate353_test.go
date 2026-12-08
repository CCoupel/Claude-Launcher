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

// LOT-2.2 (#372, contrat changé) — afficher les réglages d'un projet FERMÉ : lu par le compagnon, JAMAIS de démarrage ni de fermeture (avant : état transitoire « fichiers » = start + stop).
func TestGate353ProjetFermeLectureParLeCompagnon(t *testing.T) {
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
	assertNoLifecycle353(t, since353(u, before), "lecture")
	if strings.Contains(u.callsAfterStopRunning(), "cl-4f3724e9-cat-proj|running|") {
		t.Error("le projet est en marche après la lecture")
	}
}

// assertNoLifecycle353 : aucune commande de cycle de vie du PROJET (démarrer, arrêter, relancer, copier un marqueur, session) dans les appels.
func assertNoLifecycle353(t *testing.T, calls []string, what string) {
	t.Helper()
	for _, l := range calls {
		for _, bad := range []string{"ARGV: start ", "ARGV: stop ", "ARGV: restart ", "ARGV: cp ", "new-session", "CL_START_MODE", "cl-files-only"} {
			if strings.HasPrefix(l, "ARGV: ") && strings.Contains(l, bad) && !strings.Contains(l, "--files-") {
				t.Errorf("%s : cycle de vie du projet interdit : %s", what, l)
			}
		}
	}
}

func (u *ut4) callsAfterStopRunning() string { b, _ := os.ReadFile(u.state); return string(b) }

// LOT-2.2 — Enregistrer sur un projet FERMÉ : écrit par le compagnon (condensé attendu), sans démarrer ni fermer ; le fichier est écrit.
func TestGate353ProjetFermeEcritureParLeCompagnon(t *testing.T) {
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
	assertNoLifecycle353(t, since353(u, before), "écriture")
	if strings.Contains(u.callsAfterStopRunning(), "cl-4f3724e9-cat-proj|running|") {
		t.Error("le projet est en marche après l'écriture")
	}
}

// LOT-2.2 — plus de fermeture à rater : même si le moteur refuse un démarrage ou un arrêt de projet (failstart/failstop), lecture et écriture d'un projet fermé réussissent, sans avertissement, sans tenter ni l'un ni l'autre.
func TestGate353LectureEcritureIndependantesDuMoteurDeProjet(t *testing.T) {
	u := stoppedProject353(t)
	flag353(t, u, "failstart")
	flag353(t, u, "failstop")
	before := len(strings.Split(u.calls(), "\n")) - 1
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	if ps["error"] != nil || !strings.Contains(fmt.Sprint(ps["env"]), "tree") {
		t.Fatalf("lecture : %v", ps)
	}
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps["envMtime"], "vim")})
	if r["ok"] != true || r["warning"] != nil {
		t.Fatalf("écriture : ok:true sans avertissement attendu : %v", r)
	}
	if !strings.Contains(envFile328(u), "vim") {
		t.Error("env.yaml non écrit")
	}
	assertNoLifecycle353(t, since353(u, before), "lecture + écriture")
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

// LOT-2.2 — la ligne de l'arbre d'un projet fermé reste « fermé » (Stopped) avant et après la lecture : plus de filesOp ni de point ◐ « lecture… ».
func TestGate353LigneArbreSansFilesOp(t *testing.T) {
	u := stoppedProject353(t)
	if r := rowOf353(t, u); r == nil || r["filesOp"] != nil || r["stopped"] != true {
		t.Fatalf("avant : %v", r)
	}
	if ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4}); ps["error"] != nil {
		t.Fatalf("lecture : %v", ps["error"])
	}
	after := rowOf353(t, u)
	if after == nil || after["filesOp"] != nil || after["stopped"] != true {
		t.Errorf("après la lecture : la ligne doit rester « fermé » sans filesOp : %v", after)
	}
	if d, _ := after["dot"].(map[string]any); d != nil && d["icon"] == "◐" {
		t.Errorf("point ◐ présent : %v", d)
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

// LOT-2.2 — Ouvrir un projet fermé : démarrage complet, une seule fois, SANS question (plus d'action « fichiers » à attendre avant).
func TestGate353OuvrirProjetFermeDemarreUneFoisSansQuestion(t *testing.T) {
	u := stoppedProjectEnv353(t, false)
	before := len(strings.Split(u.calls(), "\n")) - 1
	if r := u.do(t, "alice", "open", map[string]any{"path": p4}); r["tab"] == nil {
		t.Fatalf("open : %v", r)
	}
	if s := u.waitTab(t, "alice", p4, "ready", 90*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	all := since353(u, before)
	for _, l := range all {
		if strings.Contains(l, "[o/N]") {
			t.Errorf("question posée : %s", l)
		}
	}
	if n := count353(all, "start"); n != 1 {
		t.Errorf("démarrages = %d, attendu 1 :\n%s", n, short(strings.Join(all, "\n")))
	}
	if strings.Contains(strings.Join(all, "\n"), "ARGV: restart ") {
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

// LOT-2.2 — plus de cache de lecture ni de cycle : chaque affichage relit le fichier (édition hors interface visible), l'enregistrement est visible à la lecture suivante, aucun démarrage.
func TestGate353ReglagesRelusSansCycle(t *testing.T) {
	u := stoppedProject353(t)
	before := len(strings.Split(u.calls(), "\n")) - 1
	read := func() map[string]any {
		r := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
		if r["error"] != nil {
			t.Fatalf("lecture : %v", r["error"])
		}
		return r
	}
	ps := read()
	_ = os.WriteFile(filepath.Join(u.files, "env.yaml"), []byte("image: "+core.UserDefaultImage()+"\npackages: [htop]\n"), 0o644)
	ps2 := read()
	if !strings.Contains(fmt.Sprint(ps2["env"]), "htop") {
		t.Errorf("édition hors interface non relue : %v", ps2["env"])
	}
	if r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps2["envMtime"], "vim")}); r["ok"] != true {
		t.Fatalf("écriture : %v", r)
	}
	if ps = read(); !strings.Contains(fmt.Sprint(ps["env"]), "vim") {
		t.Errorf("après l'enregistrement : vim attendu : %v", ps["env"])
	}
	assertNoLifecycle353(t, since353(u, before), "lectures et écriture")
}

// LOT-2.2 — l'état du CONTENEUR du projet n'intervient plus dans la lecture/écriture d'un projet fermé (c'est le compagnon qui lit et écrit) : même s'il est illisible (failinspect), la lecture et l'écriture réussissent, sans démarrer, fermer ni copier quoi que ce soit.
func TestGate353EtatConteneurIllisibleSansEffetSurLesFichiers(t *testing.T) {
	u := stoppedProject353(t)
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	flag353(t, u, "failinspect")
	before := len(strings.Split(u.calls(), "\n")) - 1
	ps = u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	if ps["error"] != nil || !strings.Contains(fmt.Sprint(ps["env"]), "tree") {
		t.Fatalf("lecture : %v", ps)
	}
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps["envMtime"], "vim")})
	if r["ok"] != true || !strings.Contains(envFile328(u), "vim") {
		t.Errorf("écriture par le compagnon attendue malgré l'état du conteneur illisible : %v", r)
	}
	assertNoLifecycle353(t, since353(u, before), "état illisible")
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

// LOT-2.2 — découverte en cache « en marche » PÉRIMÉE alors que le conteneur est arrêté : sans effet, lecture et écriture passent par le compagnon (plus de lecture directe ni de cycle selon le cache).
func TestGate353DecouvertePerimeeSansEffetSurLesFichiers(t *testing.T) {
	u := stoppedProject353(t)
	staleCache353(t, u)
	before := len(strings.Split(u.calls(), "\n")) - 1
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	if ps["error"] != nil || !strings.Contains(fmt.Sprint(ps["env"]), "tree") {
		t.Fatalf("lecture : contenu réel (packages: [tree]) attendu : %v", ps)
	}
	assertNoLifecycle353(t, since353(u, before), "lecture")
	staleCache353(t, u)
	before = len(strings.Split(u.calls(), "\n")) - 1
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps["envMtime"], "vim")})
	if r["ok"] != true || !strings.Contains(envFile328(u), "vim") {
		t.Fatalf("écriture : %v", r)
	}
	assertNoLifecycle353(t, since353(u, before), "écriture")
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

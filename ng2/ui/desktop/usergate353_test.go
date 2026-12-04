package desktop

import (
	"claude-launcher-ng2/core"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// #353 — projet FERMÉ : afficher les réglages = action de lecture (démarrer en mode fichiers, lire, refermer), Enregistrer = action d'écriture ; jamais de démarrage complet, jamais de bouton.

// dock353 : (la fermeture efface le marqueur capturé : le prochain démarrage complet du faux n'est plus en phase « files »)
// docker353 : filesOnlyDock328 + options injectables par fichier-drapeau dans le dossier des fichiers : slowstart (le démarrage dure 3 s), failstart, failstop.
func dock353(t *testing.T) *ut4 {
	t.Helper()
	u := filesOnlyDock328(t)
	b, err := os.ReadFile(filepath.Join(u.dir, "docker"))
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), "  start) lock;", `  start) [ -f "$F/failstart" ] && exit 1; [ -f "$F/slowstart" ] && sleep 3; lock;`, 1)
	s = strings.Replace(s, "  stop) lock;", `  stop) [ -f "$F/failstop" ] && exit 1; rm -f "$F/cp.tar"; lock;`, 1)
	if s == string(b) {
		t.Fatal("faux docker : branches start/stop introuvables")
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
	flag353(t, u, "slowstart")
	done := make(chan map[string]any, 1)
	go func() { done <- u.do(t, "alice", "projectSettings", map[string]any{"path": p4}) }()
	var during map[string]any
	for end := time.Now().Add(6 * time.Second); time.Now().Before(end) && during == nil; time.Sleep(150 * time.Millisecond) {
		if r := rowOf353(t, u); r != nil && r["filesOp"] != nil {
			during = r
		}
	}
	if during == nil {
		t.Fatal("filesOp jamais vu sur la ligne pendant la lecture")
	}
	dot, _ := during["dot"].(map[string]any)
	if during["filesOp"] != "read" || dot["icon"] != "◐" || !strings.Contains(fmt.Sprint(dot["text"]), "lecture") || during["stopped"] != true {
		t.Errorf("pendant : %v", during)
	}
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
	flag353(t, u, "slowstart")
	before := len(strings.Split(u.calls(), "\n")) - 1
	done := make(chan map[string]any, 1)
	go func() { done <- u.do(t, "alice", "projectSettings", map[string]any{"path": p4}) }()
	for end := time.Now().Add(6 * time.Second); time.Now().Before(end); time.Sleep(150 * time.Millisecond) {
		if r := rowOf353(t, u); r != nil && r["filesOp"] != nil {
			break
		}
	}
	if r := u.do(t, "alice", "open", map[string]any{"path": p4}); r["tab"] == nil {
		t.Fatalf("open refusé pendant l'action : %v", r)
	}
	if s := u.waitTab(t, "alice", p4, "ready", 60*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	<-done
	for _, l := range strings.Split(u.calls(), "\n") {
		if strings.Contains(l, "[o/N]") {
			t.Errorf("question posée : %s", l)
		}
	}
	c := strings.Join(since353(u, before), "\n")
	fs, ls := strings.Index(c, "ARGV: start "), strings.LastIndex(c, "ARGV: start ")
	st := strings.Index(c, "ARGV: stop ")
	if count353(since353(u, before), "start") != 2 || st < 0 || !(fs < st && st < ls) {
		t.Errorf("attendu : démarrage de l'action, sa fermeture, PUIS le démarrage complet de l'ouverture :\n%s", short(c))
	}
	if strings.Contains(c, "ARGV: restart ") {
		t.Error("restart (ancienne conception)")
	}
}

// Ramasse-miettes branché sur le serveur web : un projet resté en mode « fichiers » (conteneur en marche, marqueur capturé, aucune action) est refermé par le serveur lui-même, sans action de l'utilisateur.
func TestGate353RamasseMiettesBrancheAuServeur(t *testing.T) {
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

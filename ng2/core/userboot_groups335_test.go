package core

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// v7.1.1 LOT-6.2 (#335, maquette M1 retenue) — groupes Commun / Projet du démarrage d'un conteneur utilisateur.
// Contrat : user-backends.md §5 bis « Groupes Commun / Projet » et « Progression affichée », §7 bis.
//  - script de bootstrap : cl.boot 6, ordre outils → sudo → env → paquets communs → setup commun → paquets du projet → setup du projet → prêt,
//    marqueur de setup par groupe, CL_PKGS_COMMON / CL_SETUP_COMMON lus et retirés de l'environnement du pid1 ;
//  - affichage : titres « Commun » puis « Projet », une ligne par phase fermée par ✓ (vert) / ✗ (rouge) avec sa durée, plus de ligne
//    « démarrage du conteneur en cours », aucune autre séquence ANSI que SGR 0/1/2/31/32/33 et l'effacement de ligne ;
//  - conteneur cl.boot=5 encore en marche : phases affichées sans titre de groupe.

// Le script : version 6 et ordre des phases (lecture du texte du script, jamais exécuté ici).
func TestBootGroupsScriptOrdreEtMarqueurs335(t *testing.T) {
	if userBootVersion != "8" {
		t.Errorf("userBootVersion = %q, attendu \"7\" (une étape = un shell, #437)", userBootVersion)
	}
	s := UserBootstrapScript(1000, 1000)
	order := []string{"ph tools", "ph sudo", "ph env", "ph pkgs-common", `ph "setup-common $i/$n"`, "ph packages", `ph "setup $i/$n"`}
	last := -1
	for _, p := range order {
		i := strings.Index(s, p)
		if i < 0 {
			t.Errorf("phase %q absente du script", p)
			continue
		}
		if i < last {
			t.Errorf("phase %q avant la précédente (ordre outils → sudo → env → paquets communs → setup commun → paquets projet → setup projet)", p)
		}
		last = i
	}
	for _, v := range []string{"CL_PKGS_COMMON", "CL_SETUP_COMMON", "setup-common-"} {
		if !strings.Contains(s, v) {
			t.Errorf("%q absent du script (variables du groupe commun, marqueur setup-common-<empreinte>)", v)
		}
	}
	// retirées de l'environnement du pid1 comme CL_PKGS / CL_SETUP
	if i := strings.Index(s, "unset CL_PKGS "); i < 0 || !strings.Contains(s[i:i+200], "CL_PKGS_COMMON") || !strings.Contains(s[i:i+200], "CL_SETUP_COMMON") {
		t.Error("CL_PKGS_COMMON / CL_SETUP_COMMON non retirées de l'environnement du pid1 (ligne unset)")
	}
}

// fake335Logs : journal rendu par « logs » du prochain faux docker (refus du bootstrap).
var fake335Logs string

// fakeDocker335 : faux docker dont le conteneur annonce la suite de phases (une par lecture du marqueur « phase ») puis devient prêt.
// label = valeur de cl.boot du conteneur.
func fakeDocker335(t *testing.T, label string, phases []string, ready bool) (e Engine) {
	t.Helper()
	unixOnly(t)
	userEnvDelivered.Delete("cl-x") // isolation : aucun environnement livré par un autre test (#466)
	e = Engine{rcBackend(t)}
	dir := t.TempDir()
	if fake335Logs != "" {
		_ = os.WriteFile(filepath.Join(dir, "logs"), []byte(fake335Logs), 0o644)
		fake335Logs = ""
	}
	_ = os.WriteFile(filepath.Join(dir, "phases"), []byte(strings.Join(phases, "\n")+"\n"), 0o644)
	rd := "exit 1"
	if ready {
		rd = `[ "$(cat "` + dir + `/cnt" 2>/dev/null || echo 0)" -ge ` + strconv.Itoa(len(phases)) + ` ] && exit 0 || exit 1`
	}
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
D="` + dir + `"
case "$1" in
  inspect) case "$*" in *cl.boot*) echo ` + label + ` ;; *) echo true ;; esac ;;
  exec)
    case "$*" in
      *"test -f"*"/ready"*) ` + rd + ` ;;
      *"cat "*"/phase"*) n=$(cat "$D/cnt" 2>/dev/null || echo 0); n=$((n+1)); echo $n > "$D/cnt"; l=$(wc -l < "$D/phases"); [ $n -gt $l ] && n=$l; sed -n "${n}p" "$D/phases" ;;
      *"cat "*) exit 1 ;;
      *) : ;;
    esac ;;
  logs) [ -f "$D/logs" ] && cat "$D/logs" ;;
  ps) : ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return e
}

var ansi335 = regexp.MustCompile(`\x1b\[([0-9;]*)([A-Za-z])`)

// Seules SGR 0/1/2/31/32/33, l'effacement de ligne (K) et la remontée du curseur (ESC[<n>A, #466) sont permises.
func checkAnsi335(t *testing.T, out string) {
	t.Helper()
	for _, m := range ansi335.FindAllStringSubmatch(out, -1) {
		switch {
		case m[2] == "K" && (m[1] == "" || m[1] == "2" || m[1] == "0"):
		case m[2] == "A" && m[1] != "" && m[1] != "0": // remontée du curseur sur la zone redessinée (#466)
		case m[2] == "m" && (m[1] == "0" || m[1] == "1" || m[1] == "2" || m[1] == "31" || m[1] == "32" || m[1] == "33" || m[1] == ""):
		default:
			t.Errorf("séquence ANSI interdite %q dans l'affichage de progression", m[0])
		}
	}
}

// Démarrage complet : titres Commun puis Projet, chaque phase fermée par ✓, plus de « démarrage du conteneur en cours ».
func TestProgressGroupesCommunProjet335(t *testing.T) {
	phases := []string{"tools", "sudo", "pkgs-common", "setup-common 1/1", "packages", "setup 1/2"}
	e := fakeDocker335(t, "6", phases, true)
	var out bytes.Buffer
	if _, err := e.waitUserReadyEnv(context.Background(), "cl-x", &out, 60*time.Second, true); err != nil {
		t.Fatalf("attente : %v", err)
	}
	s := out.String()
	ic, ip := strings.Index(s, "Commun"), strings.Index(s, "Projet")
	if ic < 0 || ip < 0 || ic > ip {
		t.Fatalf("titres de groupe : Commun@%d Projet@%d, attendu Commun puis Projet\n%q", ic, ip, s)
	}
	if i := strings.Index(s, "paquets communs"); i < ic || i > ip {
		t.Errorf("« paquets communs » hors du groupe Commun : %d (Commun@%d, Projet@%d)", i, ic, ip)
	}
	if i := strings.Index(s, "setup commun 1/1"); i < ic || i > ip {
		t.Errorf("« setup commun 1/1 » hors du groupe Commun")
	}
	if i := strings.Index(s, "paquets du projet"); i < ip {
		t.Errorf("« paquets du projet » avant le titre Projet")
	}
	if i := strings.Index(s, "setup du projet 1/2"); i < ip {
		t.Errorf("« setup du projet 1/2 » avant le titre Projet")
	}
	if n := strings.Count(s, "\x1b[32m✓"); n < 5 {
		t.Errorf("%d phases fermées par ✓ vert, attendu ≥ 5 (outils, sudo, paquets communs, setup commun, paquets projet…)\n%q", n, s)
	}
	if regexp.MustCompile(`✓[^\r\n]*\d+ ?s`).FindString(s) == "" {
		t.Errorf("durée absente après ✓\n%q", s)
	}
	if strings.Contains(s, "démarrage du conteneur en cours") {
		t.Error("ligne « démarrage du conteneur en cours » encore émise (retirée par #335)")
	}
	if strings.Contains(s, "\r\033[K") == false {
		t.Error("ligne en cours non réécrite sur place (\\r + effacement de ligne)")
	}
	checkAnsi335(t, s)
}

// Échec (délai) pendant une phase : la ligne ouverte est fermée par ✗ rouge avant tout autre texte (le refus ne vient pas du launcher ici).
func TestProgressLigneOuverteFermeeParEchec335(t *testing.T) {
	e := fakeDocker335(t, "6", []string{"tools", "pkgs-common"}, false)
	var out bytes.Buffer
	_, err := e.waitUserReadyEnv(context.Background(), "cl-x", &out, 3*time.Second, true)
	if err == nil {
		t.Fatal("erreur de délai attendue (conteneur jamais prêt)")
	}
	s := out.String()
	if !strings.Contains(s, "\x1b[31m✗") {
		t.Errorf("phase en cours non fermée par ✗ rouge au délai\n%q", s)
	}
	if i := strings.LastIndex(s, "✗"); i >= 0 && strings.Contains(s[i:], "paquets communs") && !strings.Contains(s[:i], "paquets communs") {
		t.Error("le ✗ est écrit avant la ligne de la phase")
	}
	checkAnsi335(t, s)
}

// Conteneur cl.boot=5 (ancienne définition encore en marche) : phases packages / setup i/n affichées SANS titre de groupe.
func TestProgressAncienneDefinitionSansTitres335(t *testing.T) {
	e := fakeDocker335(t, "5", []string{"packages", "setup 1/1"}, true)
	var out bytes.Buffer
	if _, err := e.waitUserReadyEnv(context.Background(), "cl-x", &out, 60*time.Second, true); err != nil {
		t.Fatalf("attente : %v", err)
	}
	s := out.String()
	if strings.Contains(s, "Commun") || strings.Contains(s, "Projet") {
		t.Errorf("titre de groupe pour un conteneur cl.boot=5\n%q", s)
	}
	if !strings.Contains(s, "paquets") || !strings.Contains(s, "setup 1/1") {
		t.Errorf("phases packages / setup non affichées\n%q", s)
	}
	checkAnsi335(t, s)
}

// QA 6.2 sc.56 : deux attentes successives d'une même ouverture (jusqu'à la phase env, puis après le dépôt) — un seul titre par groupe, une seule ligne par phase.
func TestProgressUnSeulTitreParGroupeSurPlusieursAttentes335(t *testing.T) {
	e := fakeDocker335(t, "6", []string{"tools", "env", "env", "pkgs-common", "packages"}, true)
	ctx := withPhaseState(context.Background())
	var out bytes.Buffer
	at, err := e.waitUserReadyEnv(ctx, "cl-x", &out, 60*time.Second, true)
	if err != nil || !at {
		t.Fatalf("première attente : atEnv=%v err=%v", at, err)
	}
	if _, err := e.waitUserReadyEnv(ctx, "cl-x", &out, 60*time.Second, true); err != nil {
		t.Fatalf("seconde attente : %v", err)
	}
	s := out.String()
	for _, w := range []string{"Commun", "✓\x1b[0m transmission de l'environnement"} { // la phase : une ligne ouverte puis fermée
		if n := strings.Count(s, w); n != 1 {
			t.Errorf("%q affiché %d fois, attendu 1\n%q", w, n, s)
		}
	}
}

// QA 6.2 sc.58.1 : un setup en échec — la ligne de SA phase est ouverte puis fermée par ✗ (pas la phase précédente), avec la commande filtrée.
func TestProgressEchecDeSetupMarqueLaBonneLigne335(t *testing.T) {
	fake335Logs = bootMarker + "x\nsetup en échec : commande 1/1 (exit 1)\n"
	e := fakeDocker335(t, "6", []string{"packages", "setup 1/1"}, false)
	userEnvDelivered.Store("cl-x", envGroups{Project: EnvSpec{Packages: []string{"tree"}, Setup: StepsOf("false https://bob:pw12345@h/x")}})
	defer userEnvDelivered.Delete("cl-x")
	var out bytes.Buffer
	_, err := e.waitUserReadyEnv(context.Background(), "cl-x", &out, 30*time.Second, false)
	if err == nil || !strings.Contains(err.Error(), "setup en échec") {
		t.Fatalf("erreur = %v, attendu le refus « setup en échec »", err)
	}
	s := out.String()
	i := strings.LastIndex(s, "\x1b[31m✗\x1b[0m setup du projet")
	if i < 0 {
		t.Fatalf("aucun ✗ rouge sur la phase « setup du projet »\n%q", s)
	}
	line := s[i:]
	if j := strings.Index(line, "\r\n"); j >= 0 {
		if !strings.Contains(line[:j], "setup du projet") || regexp.MustCompile(`\d+ s`).FindString(line[:j]) == "" {
			t.Errorf("✗ de la phase : texte ou durée absents : %q", line[:j])
		}
	}
	k := strings.LastIndex(s, "\x1b[31m✗\x1b[0m 1/1 false") // l'étape en échec est la ligne marquée ✗, commande filtrée
	if k < 0 {
		t.Errorf("l'étape 1/1 n'est pas marquée ✗\n%q", s)
	} else if strings.Contains(s[k:], "pw12345") {
		t.Errorf("secret affiché : %q", s[k:])
	}
	if strings.Contains(s, "pw12345") {
		t.Errorf("secret affiché dans la progression")
	}
	if !strings.Contains(s, "\x1b[32m✓\x1b[0m paquets du projet") {
		t.Errorf("la phase précédente doit être fermée par ✓\n%q", s)
	}
}

// Revue LOT-6 mineur 30 (#361) : conteneur qui redémarre en boucle — une phase déjà dite qui revient ne laisse pas la ligne précédente ouverte pour y recevoir le ✗ du refus.
func TestProgressBoucleSansEchecSurLaMauvaiseLigne361(t *testing.T) {
	fake335Logs = bootMarker + "x\nsetup en échec : commande 1/1 (exit 1)\n"
	e := fakeDocker335(t, "6", []string{"packages", "setup 1/1", "packages"}, false)
	userEnvDelivered.Store("cl-x", envGroups{Project: EnvSpec{Packages: []string{"tree"}, Setup: StepsOf("make")}})
	defer userEnvDelivered.Delete("cl-x")
	var out bytes.Buffer
	if _, err := e.waitUserReadyEnv(context.Background(), "cl-x", &out, 30*time.Second, true); err == nil {
		t.Fatal("refus attendu")
	}
	s := out.String()
	if strings.Contains(s, "\x1b[31m✗\x1b[0m paquets du projet") {
		t.Errorf("✗ sur la phase des paquets, déjà terminée : %q", s)
	}
	if !strings.Contains(s, "\x1b[31m✗\x1b[0m setup du projet") {
		t.Errorf("la phase qui échoue (setup) doit porter le ✗\n%q", s)
	}
}

// R2 (QA 6.2) : jamais deux « … » de suite en fin de ligne.
func TestPhaseInfoUneSeuleEllipse361(t *testing.T) {
	g := envGroups{Project: EnvSpec{Packages: []string{strings.Repeat("p", 80)}, Setup: StepsOf("echo " + strings.Repeat("x", 90))}}
	for _, ph := range []string{"packages", "setup 1/1"} {
		_, txt := phaseInfo(ph, false, g, true)
		if strings.Contains(txt, "……") {
			t.Errorf("%s : %q", ph, txt)
		}
	}
}

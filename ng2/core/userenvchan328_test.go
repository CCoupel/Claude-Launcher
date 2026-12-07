package core

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// v7.1.1 LOT-4 (#328), canal de transport `<marqueurs>/env` (relecture des écarts, N1) : le launcher dépose l'environnement du projet par un exec sous l'uid ;
// le script (phase `env`) l'attend SANS délai, le lit SANS l'exécuter (noms de la liste fermée), retire le fichier d'un démarrage précédent AVANT d'annoncer la phase.
// Le déclencheur est DISABLE_AUTOUPDATER=1 (posé par le launcher dans tout conteneur d'utilisateur) : le lien est figé ici — retirer la variable du conteneur
// ferait sauter paquets et setup sans aucune erreur.

type envChan328 struct {
	autoUpdater bool   // DISABLE_AUTOUPDATER=1 dans l'environnement du script (comme dans un conteneur du launcher)
	stale       string // fichier env laissé par un démarrage précédent (avant la phase)
	deposit     string // contenu déposé par le launcher une fois la phase `env` annoncée ; "-" : rien (le script attend)
	noDeposit   bool
	timeout     time.Duration
}

func (c envChan328) do(t *testing.T) bs313Res {
	t.Helper()
	extra := []string{"X="}
	if c.autoUpdater {
		extra[0] = "DISABLE_AUTOUPDATER=1"
	}
	return bsRun(t, bsOpts{U: 1000, G: 1000, Env: extra, Setup: func(b bs313) {
		rep := func(s string) string {
			return strings.NewReplacer("{ROOT}", b.root, "{MARK}", b.mark, "{ORDER}", filepath.Join(b.root, "order.log")).Replace(s)
		}
		write := func(name, body string) {
			if err := os.WriteFile(filepath.Join(b.root, "bin", name), []byte("#!/bin/sh\n"+rep(body)+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		write("apt-get", `echo "apt-get $*" >> {ROOT}/pm.log; exit 0`)
		write("dpkg", "exit 1")
		realSleep, _ := exec.LookPath("sleep")
		// avant « prêt » : un vrai sommeil court (boucle d'attente de la phase env) ; après : fin du pid1 final
		write("sleep", `if [ -f {MARK}/ready ]; then env | grep '^CL_' > {ROOT}/final.env; kill -TERM $PPID 2>/dev/null; exit 0; fi; exec `+realSleep+` 0.1`)
		_ = os.MkdirAll(b.mark, 0o755)
		if c.stale != "" {
			_ = os.WriteFile(filepath.Join(b.mark, "env"), []byte(rep(c.stale)), 0o600)
		}
		if c.noDeposit {
			return
		}
		go func() { // le launcher : attend la phase `env`, dépose (remplacement atomique, droits 0600)
			limit := time.Now().Add(15 * time.Second)
			for time.Now().Before(limit) {
				if p, err := os.ReadFile(filepath.Join(b.mark, "phase")); err == nil && strings.TrimSpace(string(p)) == "env" {
					tmp := filepath.Join(b.mark, "env.new")
					_ = os.WriteFile(tmp, []byte(rep(c.deposit)), 0o600)
					_ = os.Rename(tmp, filepath.Join(b.mark, "env"))
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
		}()
	}})
}

func b64328(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// N1 : avec DISABLE_AUTOUPDATER=1 et sans CL_PKGS dans l'environnement, le script annonce la phase `env`, attend le dépôt, puis installe et joue le setup du fichier.
func TestEnvChannel328AutoUpdaterTriggersWait(t *testing.T) {
	setup := "echo from-file >> {ORDER}\n"
	r := envChan328{autoUpdater: true, deposit: "CL_PKGS=jq\nCL_SETUP=" + b64328(setup) + "\nCL_ENV_FP=0123456789abcdef\n"}.do(t)
	if !ready328(r) {
		t.Fatalf("pas prêt : %v\n%s", r.err, logs328(r))
	}
	names, _ := installed328(t, r)
	eq328(t, "paquets du fichier déposé", names, "jq")
	// CL_SETUP contient le placeholder {ORDER} non remplacé : la ligne écrit dans un chemin littéral — on vérifie seulement que le marqueur de setup existe
	if m, _ := filepath.Glob(filepath.Join(r.markDir(), "setup-*")); len(m) != 1 {
		t.Errorf("setup du fichier non joué : marqueurs %v\n%s", m, logs328(r))
	}
	if b, _ := os.ReadFile(filepath.Join(r.markDir(), "env-fp")); strings.TrimSpace(string(b)) != "0123456789abcdef" {
		t.Errorf("env-fp = %q, attendu l'empreinte déposée (CL_ENV_FP)", b)
	}
	if _, err := os.Stat(filepath.Join(r.markDir(), "env")); err == nil {
		t.Error("le fichier env est resté après la lecture")
	}
}

// N1 (négatif) : SANS DISABLE_AUTOUPDATER=1 le script n'attend rien — paquets et setup seraient sautés sans erreur : c'est pourquoi le launcher DOIT poser la variable
// (TestEnvChannel328LauncherSetsAutoUpdater).
func TestEnvChannel328WithoutAutoUpdaterNoWait(t *testing.T) {
	r := envChan328{autoUpdater: false, noDeposit: true}.do(t)
	if !ready328(r) {
		t.Fatalf("pas prêt sans variable : %v\n%s", r.err, logs328(r))
	}
	if names, _ := installed328(t, r); len(names) != 0 {
		t.Errorf("paquets installés sans environnement : %v", names)
	}
	if p, _ := os.ReadFile(filepath.Join(r.markDir(), "phase")); strings.TrimSpace(string(p)) == "env" {
		t.Error("phase env annoncée sans DISABLE_AUTOUPDATER=1")
	}
}

// N1 (lien) : le launcher pose DISABLE_AUTOUPDATER=1 dans le conteneur d'utilisateur — manifeste k8s ET `docker create`. Si l'une des deux le perd, ce test échoue.
func TestEnvChannel328LauncherSetsAutoUpdater(t *testing.T) {
	e := k8sEngine281(t)
	e.B.PVC = "projets"
	e.B.Volume = "vol328"
	m, err := e.userManifest("/space/PROJETS/toto/test", EnvSpec{Image: "debian:12"})
	if err != nil || !strings.Contains(strings.ReplaceAll(string(m), " ", ""), `"name":"DISABLE_AUTOUPDATER","value":"1"`) {
		t.Errorf("manifeste k8s sans DISABLE_AUTOUPDATER=1 (%v)", err)
	}
	args, err := e.userRunArgs("cl-test328", "/space/PROJETS/toto/test", EnvSpec{Image: "debian:12"})
	if err != nil {
		t.Fatal(err)
	}
	ok := false
	for i, a := range args {
		if (a == "-e" || a == "--env") && i+1 < len(args) && args[i+1] == "DISABLE_AUTOUPDATER=1" {
			ok = true
		}
		if a == "--env=DISABLE_AUTOUPDATER=1" {
			ok = true
		}
	}
	if !ok {
		t.Errorf("docker create sans DISABLE_AUTOUPDATER=1 : %v", args)
	}
	// le script, lui, ne déclenche l'attente que sur cette variable
	if !strings.Contains(UserBootstrapScript(1000, 1000), `"$DISABLE_AUTOUPDATER" = 1`) {
		t.Error("le script ne teste plus DISABLE_AUTOUPDATER : l'attente de l'environnement est déconnectée de la marque du launcher")
	}
}

// Le fichier d'un démarrage précédent est retiré AVANT l'annonce de la phase : un fichier périmé n'est jamais consommé à la place du frais.
func TestEnvChannel328StaleFileNeverConsumed(t *testing.T) {
	r := envChan328{autoUpdater: true, stale: "CL_PKGS=stalepkg\n", deposit: "CL_PKGS=freshpkg\n"}.do(t)
	if !ready328(r) {
		t.Fatalf("pas prêt : %v\n%s", r.err, logs328(r))
	}
	names, _ := installed328(t, r)
	eq328(t, "paquets", names, "freshpkg")
}

// Lecture SANS exécution : une valeur qui ressemble à du shell n'est jamais exécutée ; un nom hors liste fermée est ignoré ; un mot invalide n'atteint pas le gestionnaire.
func TestEnvChannel328FileIsNeverExecuted(t *testing.T) {
	r := envChan328{autoUpdater: true, deposit: "CL_PKGS=ok $(touch {ROOT}/pwned1) `touch {ROOT}/pwned2` ;touch {ROOT}/pwned3\nPATH=/evil\nCL_EVIL=1\nLD_PRELOAD=/evil.so\n$(touch {ROOT}/pwned4)\nCL_SETUP=$(touch {ROOT}/pwned5)\n"}.do(t)
	for _, n := range []string{"pwned1", "pwned2", "pwned3", "pwned4", "pwned5"} {
		if _, err := os.Stat(filepath.Join(r.root, n)); err == nil {
			t.Errorf("%s : le contenu du fichier env a été exécuté", n)
		}
	}
	names, lines := installed328(t, r)
	for _, l := range lines {
		for _, bad := range []string{"touch", "pwned", "evil", "$(", "`"} {
			if strings.Contains(l, bad) {
				t.Errorf("mot dangereux passé au gestionnaire (%q) : %s", bad, l)
			}
		}
	}
	for _, n := range names {
		if n != "ok" {
			t.Errorf("paquet inattendu %q", n)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(r.root, "final.env")); strings.Contains(string(b), "CL_EVIL") {
		t.Errorf("variable hors liste fermée importée : %s", b)
	}
	// CL_SETUP invalide (hors base64) : refus nommé, pas de prêt
	if ready328(r) {
		t.Error("prêt posé avec un CL_SETUP invalide")
	}
	if l := logs328(r); !strings.Contains(l, "setup en échec") {
		t.Errorf("refus nommé d'un CL_SETUP invalide absent :\n%s", l)
	}
}

// Dépôt (script exécuté par le launcher sous l'uid) : stdin → <marqueurs>/env, droits 0600, remplacement atomique (aucun .new résiduel), dossier créé au besoin.
func TestEnvChannel328DepositScript(t *testing.T) {
	unixOnly(t)
	dir := filepath.Join(t.TempDir(), "mark")
	run := func(content string) {
		c := exec.Command("sh", "-c", userEnvDeposit, "sh", dir)
		c.Stdin = strings.NewReader(content)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("dépôt : %v\n%s", err, out)
		}
	}
	run("CL_PKGS=a\n")
	run("CL_PKGS=b\n")
	st, err := os.Stat(filepath.Join(dir, "env"))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("droits du fichier env = %v, attendu 0600", st.Mode().Perm())
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "env")); string(b) != "CL_PKGS=b\n" {
		t.Errorf("contenu = %q, attendu le dernier dépôt (remplacement)", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "env.new")); err == nil {
		t.Error("env.new résiduel")
	}
}

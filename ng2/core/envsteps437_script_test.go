package core

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// #437 (v8.2.4) — une étape = un shell (contracts/env-steps.md §4, §5.1, §6, règles ES1 à ES6, ES9). Le script de démarrage COMPLET d'un conteneur d'utilisateur
// (UserBootstrapScript) est exécuté dans le harnais bsRun (userbootscript313_test.go) avec CL_SETUP / CL_SETUP_COMMON au format des jetons du §5.1 :
// une suite de jetons séparés par une espace, un jeton par étape = <base64 du libellé>:<base64 du texte>. Écrits depuis le contrat, avant le code : rouges tant que
// le script lit encore ligne par ligne. Observables : fichiers écrits par les étapes, phase, journal /var/log/cl-install.log, marqueurs du dossier des marqueurs, « ready ».

type st437 struct{ label, text string }

func tok437(steps ...st437) string {
	var out []string
	for _, s := range steps {
		out = append(out, base64.StdEncoding.EncodeToString([]byte(s.label))+":"+base64.StdEncoding.EncodeToString([]byte(s.text)))
	}
	return strings.Join(out, " ")
}

// run437 : exécute le script avec ces étapes (projet) ; noBash : « bash » absent du PATH (repli sh -e).
type run437 struct {
	common, project []st437
	noBash          bool
	tsc, ts         string // CL_TIMEOUT_SETUP_COMMAND / CL_TIMEOUT_SETUP (secondes)
	rawSetup        string // CL_SETUP brut (remplace project)
	onRoot          func(b bs313)
}

func (c run437) rep(b bs313, s string) string {
	return strings.NewReplacer("{ROOT}", b.root, "{MARK}", b.mark, "{SPACE}", b.space).Replace(s)
}

func (c run437) do(t *testing.T) bs313Res {
	t.Helper()
	envs := []string{"X=", "X=", "X=", "X=", "X="}
	fakes := map[string]string{}
	if !c.noBash {
		bash, err := exec.LookPath("bash")
		if err != nil {
			t.Skip("bash absent de la machine de test")
		}
		fakes["bash"] = `exec ` + bash + ` "$@"`
	}
	return bsRun(t, bsOpts{U: 1000, G: 1000, Env: envs, Fake: fakes, Setup: func(b bs313) {
		put := func(n, body string) {
			_ = os.WriteFile(filepath.Join(b.root, "bin", n), []byte("#!/bin/sh\n"+body+"\n"), 0o755)
		}
		put("sleep", `kill -TERM $PPID 2>/dev/null; exit 0`)
		if c.onRoot != nil {
			c.onRoot(b)
		}
		rep := func(ss []st437) []st437 {
			var o []st437
			for _, s := range ss {
				o = append(o, st437{c.rep(b, s.label), c.rep(b, s.text)})
			}
			return o
		}
		envs[0], envs[1] = "CL_SETUP="+tok437(rep(c.project)...), "CL_SETUP_COMMON="+tok437(rep(c.common)...)
		if c.rawSetup != "" {
			envs[0] = "CL_SETUP=" + c.rawSetup
		}
		tsc, ts := c.tsc, c.ts
		if tsc == "" {
			tsc = "60"
		}
		if ts == "" {
			ts = "300"
		}
		envs[2], envs[3], envs[4] = "CL_TIMEOUT_SETUP_COMMAND="+tsc, "CL_TIMEOUT_SETUP="+ts, "CL_ENV_FP=0123456789abcdef"
	}})
}

func rd437(t *testing.T, p string) string {
	t.Helper()
	b, _ := os.ReadFile(p)
	return strings.TrimRight(string(b), "\n")
}

// ES1 : une chaîne de plusieurs lignes partage ses variables et garde son if/then/fi multi-lignes ; une étape objet partage variable et cd.
func TestES1UneEtapeUnShell437(t *testing.T) {
	r := run437{project: []st437{
		{"Chaîne multi-lignes", "V=1.23.4\nA=$(uname -s | tr A-Z a-z)\nif [ -n \"$V\" ]; then\n  echo \"$V-$A\" > {ROOT}/s1.out\nelse\n  echo KO > {ROOT}/s1.out\nfi"},
		{"Objet", "V=2\ncd /tmp\necho \"$V:$(pwd)\" > {ROOT}/s2.out"},
	}}.do(t)
	if !ready328(r) {
		t.Fatalf("ready absent : %v\n%s", r.err, logs328(r))
	}
	if got := rd437(t, filepath.Join(r.root, "s1.out")); !strings.HasPrefix(got, "1.23.4-") {
		t.Errorf("étape multi-lignes : variable perdue ou if/fi coupé : %q", got)
	}
	if got := rd437(t, filepath.Join(r.root, "s2.out")); got != "2:/tmp" {
		t.Errorf("étape objet : variable et cd dans le même shell attendus : %q", got)
	}
}

// ES2 : chaque étape démarre dans le dossier du projet ; ni cd ni variable ne débordent sur l'étape suivante.
func TestES2DossierEtIsolationDesEtapes437(t *testing.T) {
	r := run437{project: []st437{
		{"cd", "cd /tmp\nLEAK=1"},
		{"suite", "pwd > {ROOT}/pwd2.out\necho \"[${LEAK:-vide}]\" > {ROOT}/leak.out"},
	}}.do(t)
	if !ready328(r) {
		t.Fatalf("ready absent : %v\n%s", r.err, logs328(r))
	}
	if got, want := rd437(t, filepath.Join(r.root, "pwd2.out")), filepath.Join(r.root, "space"); got != want {
		t.Errorf("l'étape suivante démarre dans %q, attendu le dossier du projet %q", got, want)
	}
	if got := rd437(t, filepath.Join(r.root, "leak.out")); got != "[vide]" {
		t.Errorf("une variable a débordé sur l'étape suivante : %s", got)
	}
}

// ES3 : une commande en échec au milieu d'une étape arrête l'étape ET la suite ; message nommé, code, ready non posé, projet conservé arrêté.
func TestES3EchecAuMilieuDUneEtape437(t *testing.T) {
	r := run437{project: []st437{
		{"Première", "echo ok > {ROOT}/a.out"},
		{"Installation de Go", "echo avant > {ROOT}/b1.out\ntest -f /nonexistent437\necho apres > {ROOT}/b2.out"},
		{"Troisième", "echo jamais > {ROOT}/c.out"},
	}}.do(t)
	if ready328(r) {
		t.Error("ready posé malgré une étape en échec")
	}
	if !r.exit1() {
		t.Errorf("sortie 1 attendue : %v", r.err)
	}
	for _, f := range []string{"b2.out", "c.out"} {
		if _, err := os.Stat(filepath.Join(r.root, f)); err == nil {
			t.Errorf("%s écrit : la commande suivante ou l'étape suivante a été jouée après l'échec", f)
		}
	}
	if _, err := os.Stat(filepath.Join(r.root, "b1.out")); err != nil {
		t.Error("la commande avant l'échec n'a pas été jouée")
	}
	l := logs328(r)
	for _, w := range []string{"setup en échec : Installation de Go", "test -f /nonexistent437", "(code 1)", "/var/log/cl-install.log", "arrêté"} {
		if !strings.Contains(l, strings.ReplaceAll(w, "/var/log/cl-install.log", "cl-install.log")) {
			t.Errorf("message d'échec sans %q :\n%s", w, l)
		}
	}
	if !strings.Contains(r.out, "setup en échec : Installation de Go — test -f /nonexistent437 (code 1)") {
		t.Errorf("format attendu « setup en échec : <nom> — <commande> (code N) » :\n%s", r.out)
	}
	if _, err := os.Stat(filepath.Join(r.markDir(), "setup-")); err == nil {
		t.Error("marqueur de setup posé malgré l'échec")
	}
}

// ES4 : sans bash dans le PATH, repli sur sh -e ; étapes POSIX réussies ; l'échec nomme l'étape et le code (la commande n'est pas connue sous sh, P4).
func TestES4RepliShSansBash437(t *testing.T) {
	r := run437{noBash: true, project: []st437{{"POSIX", "V=3\nif [ \"$V\" = 3 ]; then echo ok > {ROOT}/p.out; fi"}}}.do(t)
	if !ready328(r) {
		t.Fatalf("ready absent (repli sh) : %v\n%s", r.err, logs328(r))
	}
	if got := rd437(t, filepath.Join(r.root, "p.out")); got != "ok" {
		t.Errorf("étape POSIX sous le repli : %q", got)
	}
	r = run437{noBash: true, project: []st437{{"Échec sous sh", "echo avant > {ROOT}/q1.out\nfalse\necho apres > {ROOT}/q2.out"}}}.do(t)
	if ready328(r) {
		t.Error("ready posé malgré l'échec sous sh -e")
	}
	if _, err := os.Stat(filepath.Join(r.root, "q2.out")); err == nil {
		t.Error("sh -e : la commande après l'échec a été jouée")
	}
	if !strings.Contains(r.out, "setup en échec : Échec sous sh (code 1)") {
		t.Errorf("sous sh : « setup en échec : <nom> (code N) » attendu :\n%s", r.out)
	}
}

// Syntaxe propre à bash (tableaux, [[ ]]) : réussit quand bash est là.
func TestES1SyntaxeBash437(t *testing.T) {
	r := run437{project: []st437{{"bash", "a=(x y z)\nif [[ ${#a[@]} -eq 3 && \"${a[1]}\" == y ]]; then echo ok > {ROOT}/bashy.out; fi"}}}.do(t)
	if !ready328(r) || rd437(t, filepath.Join(r.root, "bashy.out")) != "ok" {
		t.Errorf("syntaxe bash : %v\n%s", r.err, logs328(r))
	}
}

// ES5 : setup_command borne chaque ÉTAPE (plusieurs commandes) ; dépassement → message de délai, code 124, ready non posé.
func TestES5DelaiParEtape437(t *testing.T) {
	r := run437{tsc: "1", project: []st437{
		{"Rapide", "echo un > {ROOT}/f.out\necho deux >> {ROOT}/f.out"},
		{"Trop longue", "echo debut > {ROOT}/slow.out\nexec tail -f /dev/null"},
	}}.do(t)
	if ready328(r) {
		t.Error("ready posé malgré le délai dépassé")
	}
	if !strings.Contains(r.out, "setup en échec : Trop longue — délai de 1 s dépassé (code 124)") {
		t.Errorf("message de délai attendu :\n%s", r.out)
	}
	if got := rd437(t, filepath.Join(r.root, "f.out")); got != "un\ndeux" {
		t.Errorf("une étape de plusieurs commandes sous le délai doit finir : %q", got)
	}
	if r.elapsed.Seconds() > 25 {
		t.Errorf("l'étape n'a pas été arrêtée au délai : %s", r.elapsed)
	}
}

// Progression « setup <i>/<n> » (étapes, pas lignes) et journal : « == setup : <n> étape(s) », « -- setup i/n : <libellé> » suivi du texte.
func TestProgressionEtJournal437(t *testing.T) {
	r := run437{project: []st437{
		{"Alpha", "echo a1\necho a2"},
		{"Beta", "cat {MARK}/phase > {ROOT}/phase2.out"},
		{"echo gamma\necho delta", "true"},
	}}.do(t)
	if !ready328(r) {
		t.Fatalf("ready absent : %v\n%s", r.err, logs328(r))
	}
	if got := rd437(t, filepath.Join(r.root, "phase2.out")); got != "setup 2/3" {
		t.Errorf("phase pendant l'étape 2 = %q, attendu « setup 2/3 » (3 étapes, pas 5 lignes)", got)
	}
	l := rd437(t, filepath.Join(r.root, "install.log"))
	for _, w := range []string{"== setup : 3 étape(s)", "-- setup 1/3 : Alpha", "-- setup 2/3 : Beta", "-- setup 3/3 : echo gamma"} {
		if !strings.Contains(l, w) {
			t.Errorf("journal sans %q :\n%s", w, l)
		}
	}
	if !strings.Contains(l, "a1") || !strings.Contains(l, "a2") {
		t.Errorf("le texte de l'étape n'est pas au journal :\n%s", l)
	}
}

// Groupe commun puis groupe projet : phases setup-common i/n puis setup i/n, dans l'ordre.
func TestGroupeCommunPuisProjet437(t *testing.T) {
	r := run437{
		common:  []st437{{"Commun", "echo c >> {ROOT}/order.out"}},
		project: []st437{{"Projet", "echo p >> {ROOT}/order.out\ncat {MARK}/phase > {ROOT}/ph.out"}},
	}.do(t)
	if !ready328(r) || rd437(t, filepath.Join(r.root, "order.out")) != "c\np" {
		t.Errorf("ordre commun puis projet : %v\n%s", r.err, logs328(r))
	}
	if got := rd437(t, filepath.Join(r.root, "ph.out")); got != "setup 1/1" {
		t.Errorf("phase du groupe projet = %q", got)
	}
	if l := rd437(t, filepath.Join(r.root, "install.log")); !strings.Contains(l, "-- setup-common 1/1 : Commun") {
		t.Errorf("journal du groupe commun :\n%s", l)
	}
}

// Jeton invalide : refus nommé avant tout décodage ni exécution (rien n'est joué) ; chaîne vide ignorée.
func TestJetonInvalideRefuse437(t *testing.T) {
	good := base64.StdEncoding.EncodeToString([]byte("echo x > {ROOT}/z.out"))
	for name, raw := range map[string]string{
		"caractère hors base64":     "TGFiZWw=:" + good + "$(touch /tmp/pwned437)",
		"point-virgule":             "TGFiZWw=:" + good + ";touch",
		"retour à la ligne injecté": "TGFiZWw=:" + good + "\nCL_EVIL=1",
	} {
		r := run437{rawSetup: raw}.do(t)
		if ready328(r) {
			t.Errorf("%s : ready posé", name)
		}
		if !strings.Contains(logs328(r), "setup en échec : environnement du projet invalide (CL_SETUP)") {
			t.Errorf("%s : refus nommé absent :\n%s", name, logs328(r))
		}
		if _, err := os.Stat(filepath.Join(r.root, "z.out")); err == nil {
			t.Errorf("%s : une étape a été jouée", name)
		}
	}
}

// ES9 : le script root ne lit le texte d'une étape que pour le transmettre au shell de l'étape, sous l'uid (setpriv), environnement propre, stdin fermé.
func TestES9ScriptRootNExecutePasLEtape437(t *testing.T) {
	s := UserBootstrapScript(1000, 1000)
	for _, bad := range []string{`eval "$SL`, "eval $SL", `. "$SL`, `sh -c "$SL"`, `bash -c "$SL"`} {
		if strings.Contains(s, bad) {
			t.Errorf("le script root exécute le texte des étapes (%s)", bad)
		}
	}
	if !strings.Contains(s, "env -i") || !strings.Contains(s, "</dev/null") {
		t.Error("l'étape doit tourner en environnement propre (env -i), stdin fermé")
	}
	r := run437{project: []st437{{"uid", "id -u > {ROOT}/uid.out"}}}.do(t)
	_ = r
	if b, err := os.ReadFile(filepath.Join(r.root, "setpriv.log")); err != nil || !strings.Contains(string(b), "setpriv") {
		t.Errorf("les étapes ne passent pas par setpriv : %v", err)
	}
}

// ES6 (critical) : marqueurs setup-<H> / setup-common-<H> identiques à la v8.2.3 pour un environnement à chaînes seules. H est recalculé ici avec la formule de la v8.2.3
// (cksum du texte regroupé décodé, sans saut de ligne final ; projet : texte commun + projet, puis cksum des fichiers watch — aucun).
func TestES6MarqueursInchanges437(t *testing.T) {
	cksum := func(text string) string {
		c := exec.Command("sh", "-c", `printf %s "$T" | cksum | cut -d' ' -f1,2 | tr ' ' -`)
		c.Env = append(os.Environ(), "T="+text)
		b, err := c.Output()
		if err != nil {
			t.Skip("cksum indisponible")
		}
		return strings.TrimSpace(string(b))
	}
	empty := func() string {
		b, _ := exec.Command("sh", "-c", `printf %s "" | cksum | cut -d' ' -f1`).Output()
		return strings.TrimSpace(string(b))
	}()
	chains := []st437{{"echo a", "echo a"}, {"cd x", "echo b\nif true; then echo c; fi"}}
	old := "echo a\necho b\nif true; then echo c; fi" // texte regroupé de la v8.2.3 : étapes jointes par \n, saut de ligne final retiré par $(…)
	r := run437{project: chains}.do(t)
	if !ready328(r) {
		t.Fatalf("ready absent : %v\n%s", r.err, logs328(r))
	}
	if want := "setup-" + cksum(old) + empty; !fileExists437(filepath.Join(r.markDir(), want)) {
		t.Errorf("marqueur %s absent (H v8.2.3) ; marqueurs : %v", want, listDir437(r.markDir()))
	}
	r = run437{common: chains}.do(t)
	if want := "setup-common-" + cksum(old); !fileExists437(filepath.Join(r.markDir(), want)) {
		t.Errorf("marqueur %s absent (H v8.2.3) ; marqueurs : %v", want, listDir437(r.markDir()))
	}
	// un second passage, mêmes étapes : setup NON rejoué (marqueur présent)
	r2 := run437{project: chains, onRoot: func(b bs313) {
		putFile(t, filepath.Join(b.mark, "setup-"+cksum(old)+empty), "")
	}}.do(t)
	if !ready328(r2) {
		t.Fatalf("ready absent : %v", r2.err)
	}
	if l := rd437(t, filepath.Join(r2.root, "install.log")); strings.Contains(l, "-- setup 1/2") {
		t.Errorf("setup rejoué malgré le marqueur v8.2.3 :\n%s", l)
	}
}

func fileExists437(p string) bool { _, err := os.Stat(p); return err == nil }

func listDir437(d string) []string {
	var o []string
	es, _ := os.ReadDir(d)
	for _, e := range es {
		o = append(o, e.Name())
	}
	return o
}

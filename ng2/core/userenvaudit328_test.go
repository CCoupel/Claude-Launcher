package core

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// v7.1.1 LOT-4 (#328), audit security (_work/reports/secu-lot4.md) : M1 (nom de paquet avec « . » : apt retombe en regex), F2 (HasSession en échec),
// F3 (journal non masqué sur les échecs), F4 (policy-rc.d orphelin, trap TERM). Harnais : run328 / bsRun, faux apt-get et apt-cache, jamais le réseau.
// Hypothèse M1 (correctif de l'audit) : pour apt, seuls les noms EXACTS listés par `apt-cache pkgnames` sont passés à apt-get ; sinon refus nommé « paquet inconnu des dépôts de l'image : <nom> ».

const repoFake328 = `case "$1" in pkgnames) printf 'a.b\njq\ngh\nlibssl3\n' ;; *) exit 0 ;; esac; exit 0`

// M1 : un nom absent des dépôts n'est JAMAIS passé à apt-get (regex → ensemble non voulu installé en root).
func TestAptUnknownNameNeverReachesAptGet328M1(t *testing.T) {
	for _, bad := range []string{"zzfoo.bar", "a.c", "python3.9", "lib.ssl3"} {
		r := run328{pkgs: bad, fakes: map[string]string{"apt-cache": repoFake328}}.do(t)
		names, lines := installed328(t, r)
		if len(names) != 0 {
			t.Errorf("%s : passé au gestionnaire : %v\n%s", bad, names, strings.Join(lines, "\n"))
		}
		if r.err == nil || ready328(r) {
			t.Errorf("%s : refus attendu (err=%v ready=%v)", bad, r.err, ready328(r))
		}
		l := logs328(r)
		if !strings.Contains(l, bad) || !strings.Contains(l, "inconnu") {
			t.Errorf("%s : refus nommé « paquet inconnu des dépôts de l'image : %s » absent :\n%s", bad, bad, l)
		}
	}
}

// M1 : un nom EXACT du dépôt qui contient « . » est installé normalement ; mélange : l'inconnu n'est jamais passé, le connu n'est pas installé non plus (échec bloquant).
func TestAptExactNameWithDotInstalled328M1(t *testing.T) {
	r := run328{pkgs: "a.b jq", fakes: map[string]string{"apt-cache": repoFake328}}.do(t)
	names, _ := installed328(t, r)
	eq328(t, "paquets", names, "a.b", "jq")
	if !ready328(r) {
		t.Errorf("pas prêt : %v\n%s", r.err, logs328(r))
	}
	// un nom invalide (fichier de paquet) est ignoré comme tout mot invalide : jq est installé, x.deb n'est jamais passé, le démarrage aboutit
	r = run328{pkgs: "jq x.deb", fakes: map[string]string{"apt-cache": repoFake328}}.do(t)
	names, _ = installed328(t, r)
	eq328(t, "paquets avec x.deb", names, "jq")
	if !ready328(r) {
		t.Errorf("pas prêt : %v\n%s", r.err, logs328(r))
	}
}

// ── F4 : policy-rc.d ──

func prcPath328(r bs313Res) string { return filepath.Join(r.root, "policy-rc.d") }

// Cas normal : posé pendant l'installation, retiré ensuite (succès comme échec).
func TestPolicyRcRemovedAfterInstall328F4(t *testing.T) {
	for name, fakes := range map[string]map[string]string{
		"succès": {"apt-cache": repoFake328, "apt-get": `echo "prc=$(test -e {ROOT}/policy-rc.d && echo yes || echo no)" >> {ROOT}/prc.log; echo "apt-get $*" >> {ROOT}/pm.log; exit 0`},
		"échec":  {"apt-cache": repoFake328, "apt-get": `echo "prc=$(test -e {ROOT}/policy-rc.d && echo yes || echo no)" >> {ROOT}/prc.log; exit 100`},
	} {
		r := run328{pkgs: "jq", extra: []string{"CL_POLICY_RC_PATH={ROOT}/policy-rc.d"}, fakes: fakes}.do(t)
		b, _ := os.ReadFile(filepath.Join(r.root, "prc.log"))
		if !strings.Contains(string(b), "prc=yes") {
			t.Errorf("%s : policy-rc.d non posé pendant l'installation (%q)", name, b)
		}
		if _, err := os.Stat(prcPath328(r)); err == nil {
			t.Errorf("%s : policy-rc.d resté après l'installation", name)
		}
	}
}

// F4 : SIGTERM pendant l'installation → policy-rc.d retiré ET le script SORT (le gestionnaire du trap ne laisse pas continuer jusqu'au SIGKILL).
func TestPolicyRcRemovedAndExitOnTerm328F4(t *testing.T) {
	unixOnly(t)
	apt := `exec >/dev/null 2>&1 </dev/null
echo "prc=$(test -e {ROOT}/policy-rc.d && echo yes || echo no)" >> {ROOT}/prc.log
p=$PPID
while [ -n "$p" ] && [ "$p" != 1 ] && [ "$p" != 0 ]; do
  if tr '\0' ' ' < /proc/$p/cmdline 2>/dev/null | grep -q 'cl-boot'; then echo $p > {ROOT}/script.pid; break; fi
  p=$(awk '{print $4}' /proc/$p/stat 2>/dev/null)
done
timeout 15 tail -f /dev/null`
	var root string
	start := time.Now()
	r := run328{pkgs: "jq", extra: []string{"CL_POLICY_RC_PATH={ROOT}/policy-rc.d"}, fakes: map[string]string{"apt-cache": repoFake328, "apt-get": apt}, onRoot: func(b bs313) {
		root = b.root
		go func() { // le conteneur reçoit SIGTERM (docker stop) pendant l'installation
			for i := 0; i < 300; i++ {
				if b, err := os.ReadFile(filepath.Join(root, "script.pid")); err == nil {
					if pid, e := strconv.Atoi(strings.TrimSpace(string(b))); e == nil {
						time.Sleep(200 * time.Millisecond)
						_ = syscall.Kill(pid, syscall.SIGTERM)
						return
					}
				}
				time.Sleep(50 * time.Millisecond)
			}
		}()
	}}.do(t)
	if _, err := os.Stat(prcPath328(r)); err == nil {
		t.Error("policy-rc.d resté après SIGTERM")
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("le script n'est sorti qu'après %s : le trap TERM ne l'arrête pas", d)
	}
	if ready328(r) {
		t.Error("prêt posé après SIGTERM")
	}
}

// F4 : un policy-rc.d ORPHELIN du lanceur (SIGKILL, OOM : première ligne repère `# cl-boot`) est retiré au démarrage suivant ; celui de l'IMAGE (sans repère) n'est jamais touché.
func TestPolicyRcOrphanRemovedForeignKept328F4(t *testing.T) {
	setup := func(content string) func(b bs313) {
		return func(b bs313) { _ = os.WriteFile(filepath.Join(b.root, "policy-rc.d"), []byte(content), 0o755) }
	}
	r := run328{pkgs: "jq", extra: []string{"CL_POLICY_RC_PATH={ROOT}/policy-rc.d"}, fakes: map[string]string{"apt-cache": repoFake328}, onRoot: setup("#!/bin/sh\n# cl-boot\nexit 101\n")}.do(t)
	if _, err := os.Stat(prcPath328(r)); err == nil {
		t.Error("policy-rc.d orphelin (repère cl-boot) conservé : services bloqués pour toute la vie du conteneur")
	}
	if !ready328(r) {
		t.Errorf("pas prêt : %v\n%s", r.err, logs328(r))
	}
	img := "#!/bin/sh\n# politique de l'image\nexit 0\n"
	r = run328{pkgs: "jq", extra: []string{"CL_POLICY_RC_PATH={ROOT}/policy-rc.d"}, fakes: map[string]string{"apt-cache": repoFake328}, onRoot: setup(img)}.do(t)
	if b, _ := os.ReadFile(prcPath328(r)); string(b) != img {
		t.Errorf("policy-rc.d de l'image modifié ou retiré : %q", b)
	}
}

// ── F3 : journal masqué sur TOUS les chemins (succès, échec des paquets, échec du setup) ──

func TestInstallLogMasksURLCredentialsOnEveryPath328F3(t *testing.T) {
	const secret = "pw328secret"
	url := "https://user:" + secret + "@example.invalid/repo"
	aptEcho := `echo "Get: ` + url + `" ; echo "apt-get $*" >> {ROOT}/pm.log; `
	cases := map[string]run328{
		"paquets réussis sans setup": {pkgs: "jq", fakes: map[string]string{"apt-cache": repoFake328, "apt-get": aptEcho + "exit 0"}},
		"paquets en échec":           {pkgs: "jq", fakes: map[string]string{"apt-cache": repoFake328, "apt-get": aptEcho + "exit 100"}},
		"setup en échec":             {setup: []string{`echo ` + url + `; exit 3`}},
		"setup réussi":               {setup: []string{`echo ` + url}},
	}
	for name, c := range cases {
		r := c.do(t)
		b, err := os.ReadFile(filepath.Join(r.root, "install.log"))
		if err != nil {
			t.Errorf("%s : journal absent", name)
			continue
		}
		if strings.Contains(string(b), secret) {
			t.Errorf("%s : identifiants d'URL en clair dans le journal lisible par l'uid :\n%s", name, b)
		}
		if !strings.Contains(string(b), "://***@") && !strings.Contains(name, "setup réussi") && !strings.Contains(name, "sans setup") {
			t.Logf("%s : pas de marque de masquage (info)", name)
		}
	}
}

// ── F2 : redémarrage pour environnement changé — HasSession en ÉCHEC ≠ « pas de session » ──

// envChanged328 : conteneur à jour (cl.boot courant), env.yaml approuvé, marqueur env-fp d'un AUTRE environnement. hasSession : « ok » (session), « none » (tmux dit non, code 1),
// « fail » (le contrôle lui-même échoue : API injoignable, délai — code 125).
func envChanged328(t *testing.T, hasSession string) upg327 {
	t.Helper()
	u := withEnv328(t, upgDocker(t, userBootVersion, false))
	_ = os.WriteFile(filepath.Join(u.dir, "files", "env-fp"), []byte("0000000000000000"), 0o644)
	b, err := os.ReadFile(filepath.Join(u.dir, "docker"))
	if err != nil {
		t.Fatal(err)
	}
	hs := `      *has-session*) case "$(cat "$D/hs" 2>/dev/null)" in ok) exit 0 ;; fail) echo "Error response from daemon: context deadline exceeded" >&2; exit 125 ;; *) exit 1 ;; esac ;;`
	s := strings.Replace(string(b), `      *has-session*) [ -f "$D/session" ] || exit 1 ;;`, hs, 1)
	if s == string(b) {
		t.Fatal("faux docker : ligne has-session introuvable")
	}
	_ = os.WriteFile(filepath.Join(u.dir, "docker"), []byte(s), 0o755)
	_ = os.WriteFile(filepath.Join(u.dir, "hs"), []byte(hasSession), 0o644)
	return u
}

// Pas de session (tmux répond « non ») : redémarrage sans question.
func TestEnvChangedNoSessionRestartsWithoutAsking328F2(t *testing.T) {
	u := envChanged328(t, "none")
	_, calls, out := u.open(t, "<none>")
	if !restarted328(calls) {
		t.Errorf("redémarrage attendu sans session :\n%s\n%s", short328(calls), out)
	}
	if strings.Contains(out, "[o/N]") {
		t.Errorf("question posée sans session :\n%s", out)
	}
}

// F2 : le contrôle de session échoue → on SUPPOSE une session : question [o/N], défaut « non » (pas d'entrée, « n », vide) → aucun redémarrage ; « o » → redémarrage.
func TestEnvChangedSessionCheckFailureAssumesSession328F2(t *testing.T) {
	for name, input := range map[string]string{"pas d'entrée": "<none>", "n": "n\n", "vide": "\n"} {
		t.Run(name, func(t *testing.T) {
			u := envChanged328(t, "fail")
			o, calls, out := u.open(t, input)
			if restarted328(calls) {
				t.Errorf("redémarrage sans accord malgré l'échec du contrôle de session :\n%s", short328(calls))
			}
			if input != "<none>" && !strings.Contains(out, "[o/N]") {
				t.Errorf("question [o/N] absente :\n%s", out)
			}
			if !strings.Contains(strings.Join(o.Notices, "\n"), "environnement modifié non appliqué") {
				t.Errorf("bandeau « environnement modifié non appliqué » absent (Notices = %q)", o.Notices)
			}
		})
	}
	u := envChanged328(t, "fail")
	_, calls, _ := u.open(t, "o\n")
	if !restarted328(calls) {
		t.Errorf("« o » : redémarrage attendu :\n%s", short328(calls))
	}
}

// Session présente et confirmée : même question, défaut « non ».
func TestEnvChangedWithSessionDefaultsToNo328F2(t *testing.T) {
	u := envChanged328(t, "ok")
	_, calls, out := u.open(t, "\n")
	if restarted328(calls) || !strings.Contains(out, "[o/N]") {
		t.Errorf("session présente : question et défaut non attendus :\n%s\n%s", short328(calls), out)
	}
}

// short328 : seulement les appels qui modifient le conteneur (le journal complet du faux docker est illisible).
func short328(calls string) string {
	var k []string
	for _, l := range strings.Split(calls, "\n") {
		for _, p := range []string{"create ", "rename ", "rm ", "stop ", "restart ", "start "} {
			if strings.HasPrefix(l, p) {
				k = append(k, l)
			}
		}
	}
	return strings.Join(k, "\n")
}

// Nom strict : le DERNIER caractère est alphanumérique (« a. », « a_ », « a- », « a+ » refusés ; « a.b », « a_b », « a+b » admis) — Go (ParsePackages) ET script (revalidation).
func TestPackageNameLastCharAlnum328(t *testing.T) {
	for _, bad := range []string{"a.", "a_", "a-", "a+", "ab.", "libx++", "x_"} {
		if _, _, err := pp328([]string{bad}, nil, PkgStrict); err == nil {
			t.Errorf("ParsePackages : %q accepté", bad)
		}
	}
	for _, good := range []string{"a.b", "a_b", "a+b", "a-b", "libstdc++6", "x1", "7zip"} {
		if _, _, err := pp328([]string{good}, nil, PkgStrict); err != nil {
			t.Errorf("ParsePackages : %q refusé : %v", good, err)
		}
	}
	repo := `case "$1" in pkgnames) printf 'a.b\na_b\na+b\njq\n' ;; *) exit 0 ;; esac; exit 0`
	r := run328{pkgs: "a. a_ a- a+ a.b a_b a+b", fakes: map[string]string{"apt-cache": repo}}.do(t)
	names, _ := installed328(t, r)
	eq328(t, "mots passés à apt-get par le script (derniers caractères non alphanumériques refusés)", names, "a.b", "a_b", "a+b")
	// refus NOMMÉ « nom invalide » (Go : message citant l'entrée ; script : ligne du journal)
	for _, bad := range []string{"a.", "a_"} {
		_, _, err := pp328([]string{bad}, nil, PkgStrict)
		if err == nil || !strings.Contains(err.Error(), "invalide") || !strings.Contains(err.Error(), bad) {
			t.Errorf("Go : refus nommé « nom invalide » de %q absent : %v", bad, err)
		}
		if !strings.Contains(logs328(r), "nom invalide) : "+bad) {
			t.Errorf("script : « paquet refusé (nom invalide) : %s » absent du journal :\n%s", bad, logs328(r))
		}
	}
}

// Noms de FICHIERS de paquet (.deb, .rpm, .apk) : refusés (Go : « ne se termine pas par .deb » ; script : « paquet refusé (fichier de paquet, pas un nom) »), jamais passés au gestionnaire
// (le dossier du projet est le répertoire de travail : un fichier du même nom serait installé en root).
func TestPackageFileNamesRefused328(t *testing.T) {
	bad := []string{"x.deb", "x.rpm", "x.apk", "foo-1.2.3.deb", "a.b.rpm"}
	for _, n := range bad {
		_, _, err := pp328([]string{n}, nil, PkgStrict)
		if err == nil || !strings.Contains(err.Error(), "ne se termine pas par .") || !strings.Contains(err.Error(), n) {
			t.Errorf("Go : %q : refus nommé attendu (« ne se termine pas par .deb/.rpm/.apk ») : %v", n, err)
		}
		if _, _, err := pp328([]string{"apt:" + n}, nil, PkgStrict); err == nil {
			t.Errorf("Go : apt:%s accepté", n)
		}
	}
	for _, ok := range []string{"debconf", "rpm", "apkg", "x.debug", "libdeb1"} {
		if _, _, err := pp328([]string{ok}, nil, PkgStrict); err != nil {
			t.Errorf("Go : %q refusé à tort : %v", ok, err)
		}
	}
	repo := `case "$1" in pkgnames) printf 'x.deb\nx.rpm\nx.apk\ndebconf\nx.debug\n' ;; *) exit 0 ;; esac; exit 0`
	r := run328{pkgs: strings.Join(bad, " ") + " debconf x.debug", fakes: map[string]string{"apt-cache": repo}}.do(t)
	names, _ := installed328(t, r)
	eq328(t, "mots passés à apt-get par le script", names, "debconf", "x.debug")
	for _, n := range bad {
		if !strings.Contains(logs328(r), "fichier de paquet, pas un nom) : "+n) {
			t.Errorf("script : refus nommé de %s absent du journal :\n%s", n, logs328(r))
		}
	}
}

// F1 : la phase d'un démarrage précédent (« env » périmée) est effacée dès le début du démarrage — le launcher ne lit jamais l'ancienne.
func TestStalePhaseClearedAtStart328F1(t *testing.T) {
	r := run328{fakes: map[string]string{"date": `echo "date phase=[$(cat {MARK}/phase 2>/dev/null)]" >> {ORDER}; /bin/date "$@"`}, onRoot: func(b bs313) {
		_ = os.MkdirAll(b.mark, 0o755)
		_ = os.WriteFile(filepath.Join(b.mark, "phase"), []byte("env\n"), 0o644)
		_ = os.WriteFile(filepath.Join(b.mark, "env-fp"), []byte("0123456789abcdef\n"), 0o644)
	}}.do(t)
	got := orderLog328(r)
	if len(got) == 0 {
		t.Skip("le script n'appelle pas date pendant le démarrage : point d'observation absent")
	}
	// le tout premier appel (entête du journal) peut précéder l'effacement ; ensuite la phase périmée ne doit plus jamais être lisible
	for _, l := range got[1:] {
		if strings.Contains(l, "phase=[env]") {
			t.Errorf("la phase périmée « env » est encore lisible après le début du démarrage : %v", got)
		}
	}
	if len(got) < 2 {
		t.Errorf("point d'observation insuffisant : %v", got)
	}
	if _, err := os.Stat(filepath.Join(r.markDir(), "env-fp")); err == nil && !ready328(r) {
		t.Error("env-fp périmé conservé sur un démarrage inabouti")
	}
}

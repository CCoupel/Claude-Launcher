package core

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// v7.1.1 LOT-4 (#328) — le script de démarrage d'un conteneur d'UTILISATEUR (UserBootstrapScript) joue l'environnement du projet PAR PHASE :
// paquets en root (4 bis) → `setup` sous l'uid (4 ter) → « prêt » ; puis le bootstrap.sh de l'ADMIN (non-régression, une seule variable CL_PKGS).
// Contrat : user-backends.md §5 bis (étapes 4 bis, 4 ter, 5, variables CL_*), §7 bis « Ordre de fusion et d'exécution ».
//
// Le script lit ses entrées dans l'ENVIRONNEMENT de son processus (le launcher les pose par le stdin du manifeste / `--env-file`, jamais dans un argv) :
// CL_PKGS (une liste, entrées canoniques séparées par une espace), CL_SETUP (commandes fusionnées, base64), CL_WATCH, CL_TIMEOUT_PACKAGES,
// CL_TIMEOUT_SETUP_COMMAND, CL_TIMEOUT_SETUP. Harnais : bsRun (userbootscript313_test.go) ; faux gestionnaires dans le PATH isolé ; jamais le réseau.
// Hypothèses d'API : marqueur `phase` dans le dossier des marqueurs, valeurs « packages » puis « setup <i>/<n> » ; journal /var/log/cl-install.log.

func init() { bsSysUtils = append(bsSysUtils, "base64", "setsid", "grep", "env", "tail") }

type run328 struct {
	pkgs     string
	setup    []string
	extra    []string          // variables d'environnement supplémentaires (« K=V »), jetons canaris compris
	fakes    map[string]string // outils : nom → corps ({ROOT} {MARK} {ORDER} substitués) ; « - » = absent
	pm       string            // « apt » (défaut), « apk », « dnf »
	noFinish bool
	onRoot   func(b bs313) // préparation supplémentaire (fichiers, goroutine) dans le harnais
}

func (c run328) rep(b bs313, s string) string {
	return strings.NewReplacer("{ROOT}", b.root, "{MARK}", b.mark, "{ORDER}", filepath.Join(b.root, "order.log")).Replace(s)
}

func (c run328) do(t *testing.T) bs313Res {
	t.Helper()
	envs := make([]string, 2+len(c.extra))
	for i := range envs {
		envs[i] = "X="
	}
	return bsRun(t, bsOpts{U: 1000, G: 1000, Env: envs, Setup: func(b bs313) {
		put := func(name, body string) {
			if body == "-" {
				_ = os.Remove(filepath.Join(b.root, "bin", name))
				return
			}
			if err := os.WriteFile(filepath.Join(b.root, "bin", name), []byte("#!/bin/sh\n"+c.rep(b, body)+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		pm := c.pm
		if pm == "" {
			pm = "apt"
		}
		logp := `echo "$0 $*" >> {ROOT}/pm.log; echo "` + pm + ` phase=$(cat {MARK}/phase 2>/dev/null)" >> {ORDER}; `
		switch pm {
		case "apt":
			put("apt-get", logp+"exit 0")
			put("dpkg", "exit 1")
		case "apk":
			put("apt-get", "-")
			put("apk", logp+`case "$1" in info) exit 1;; esac; exit 0`)
		case "dnf":
			put("apt-get", "-")
			put("dnf", logp+"exit 0")
			put("rpm", "exit 1")
		}
		if !c.noFinish { // fin du pid1 final : enregistre les variables CL_* qui lui restent
			put("sleep", `env | grep '^CL_' > {ROOT}/final.env; kill -TERM $PPID 2>/dev/null; exit 0`)
		}
		for n, body := range c.fakes {
			put(n, body)
		}
		if c.onRoot != nil {
			c.onRoot(b)
		}
		var setup string
		if len(c.setup) > 0 {
			var toks []string // #437 : un jeton par étape (libellé = première ligne)
			for _, s := range c.setup {
				t := c.rep(b, s)
				toks = append(toks, base64.StdEncoding.EncodeToString([]byte(strings.TrimSpace(strings.SplitN(t, "\n", 2)[0])))+":"+base64.StdEncoding.EncodeToString([]byte(t)))
			}
			setup = strings.Join(toks, " ")
		}
		envs[0], envs[1] = "CL_PKGS="+c.rep(b, c.pkgs), "CL_SETUP="+setup
		for i, e := range c.extra {
			envs[2+i] = c.rep(b, e)
		}
	}})
}

// installed : noms passés à un gestionnaire (sous-commande install / add), options exclues, journal pm.log du faux gestionnaire.
func installed328(t *testing.T, r bs313Res) (names []string, lines []string) {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(r.root, "pm.log"))
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		sub := -1
		for i, w := range f {
			if i > 0 && (w == "install" || w == "add") {
				sub = i
				break
			}
		}
		if sub < 0 {
			continue
		}
		lines = append(lines, l)
		for _, w := range f[sub+1:] {
			if !strings.HasPrefix(w, "-") {
				names = append(names, w)
			}
		}
	}
	sort.Strings(names)
	return names, lines
}

func orderLog328(r bs313Res) []string {
	b, _ := os.ReadFile(filepath.Join(r.root, "order.log"))
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func ready328(r bs313Res) bool {
	_, err := os.Stat(filepath.Join(r.markDir(), "ready"))
	return err == nil
}

func logs328(r bs313Res) string {
	b, _ := os.ReadFile(filepath.Join(r.root, "install.log"))
	return r.out + "\n" + string(b)
}

func eq328(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	sort.Strings(want)
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("%s = %v, attendu %v", what, got, want)
	}
}

// ── 4 bis : résolution des préfixes dans le script (même règle que core.ResolvePackages) ──

func TestUserScript328ResolvesPrefixApt(t *testing.T) {
	r := run328{pkgs: "gh apt:jq apk:zz dnf:yy yum:qq zypper:ww microdnf:mm"}.do(t)
	names, _ := installed328(t, r)
	eq328(t, "paquets passés à apt-get (préfixe de l'image gardé sans préfixe, autres gestionnaires ignorés)", names, "gh", "jq")
	if !ready328(r) {
		t.Errorf("ready absent : %v\n%s", r.err, logs328(r))
	}
	if !strings.Contains(logs328(r), "apk:zz") {
		t.Errorf("l'entrée ignorée n'est pas nommée au journal :\n%s", logs328(r))
	}
}

func TestUserScript328ResolvesPrefixApk(t *testing.T) {
	r := run328{pm: "apk", pkgs: "gh apk:github-cli apt:jq dnf:x zypper:z"}.do(t)
	names, _ := installed328(t, r)
	eq328(t, "paquets passés à apk add", names, "gh", "github-cli")
}

func TestUserScript328ResolvesPrefixDnfAliases(t *testing.T) {
	r := run328{pm: "dnf", pkgs: "p0 yum:a microdnf:b dnf:c apt:d apk:e"}.do(t)
	names, _ := installed328(t, r)
	eq328(t, "paquets passés à dnf (yum et microdnf valent dnf)", names, "p0", "a", "b", "c")
}

// `gh` et `apt:gh` : deux entrées, UN seul paquet à l'installation ; une seule transaction quand tout réussit.
func TestUserScript328DedupAndSingleTransaction(t *testing.T) {
	r := run328{pkgs: "gh apt:gh jq gh"}.do(t)
	names, lines := installed328(t, r)
	eq328(t, "paquets", names, "gh", "jq")
	if len(lines) != 1 {
		t.Errorf("%d transactions, attendu 1 (tous les paquets en une phase) :\n%s", len(lines), strings.Join(lines, "\n"))
	}
}

// Seule barrière avant le gestionnaire root : le script REVALIDE chaque mot (même expression que le launcher) — jamais d'option, de version ni de préfixe inconnu.
func TestUserScript328RevalidatesEveryWord(t *testing.T) {
	r := run328{pkgs: "-oDPkg::Pre-Invoke::=touch{ROOT}/pwned a=b foo:bar --allow-unauthenticated ok 'x;y' $(id) lib* ./x.deb"}.do(t)
	names, lines := installed328(t, r)
	all := strings.Join(lines, "\n")
	for _, bad := range []string{"Pre-Invoke", "a=b", "foo:bar", "allow-unauthenticated", "x;y", "$(id)", "lib*", "x.deb", "pwned"} {
		if strings.Contains(all, bad) {
			t.Errorf("mot refusé passé au gestionnaire : %q\n%s", bad, all)
		}
	}
	if _, err := os.Stat(filepath.Join(r.root, "pwned")); err == nil {
		t.Error("une option a été exécutée en root")
	}
	if len(names) != 1 || names[0] != "ok" {
		t.Errorf("paquets passés = %v, attendu seulement « ok »", names)
	}
}

// Pas de paquet, pas de setup : prêt, rien n'est installé, aucun marqueur de setup.
func TestUserScript328NothingToDo(t *testing.T) {
	r := run328{}.do(t)
	names, _ := installed328(t, r)
	if len(names) != 0 {
		t.Errorf("paquets installés sans demande : %v", names)
	}
	if !ready328(r) {
		t.Errorf("ready absent : %v\n%s", r.err, logs328(r))
	}
	if m, _ := filepath.Glob(filepath.Join(r.markDir(), "setup-*")); len(m) != 0 {
		t.Errorf("marqueur de setup sans setup : %v", m)
	}
}

// ── échec d'un paquet : refus nommé, bloquant, projet conservé arrêté ──

func TestUserScript328PackageFailureIsNamedAndBlocking(t *testing.T) {
	r := run328{pkgs: "goodpkg badpkg", fakes: map[string]string{
		"apt-get": `echo "apt-get $*" >> {ROOT}/pm.log; case " $* " in *" badpkg "*) echo "E: Unable to locate package badpkg" >&2; exit 100;; esac; exit 0`,
	}}.do(t)
	if r.err == nil {
		t.Error("le démarrage a réussi malgré un paquet en échec")
	}
	if ready328(r) {
		t.Error("ready posé malgré un paquet en échec")
	}
	l := logs328(r)
	line := ""
	for _, x := range strings.Split(l, "\n") {
		if strings.Contains(x, "paquets non installés") {
			line = x
		}
	}
	if line == "" || !strings.Contains(line, "badpkg") || strings.Contains(line, "goodpkg") {
		t.Errorf("refus nommé attendu « paquets non installés : badpkg » sans goodpkg ; ligne = %q\n%s", line, l)
	}
	if !strings.Contains(l, "cl-install.log") && !strings.Contains(line, "journal") {
		t.Errorf("le refus ne renvoie pas au journal :\n%s", l)
	}
	// transaction groupée échouée → paquet par paquet : goodpkg est installé seul, le journal nomme badpkg
	_, lines := installed328(t, r)
	good := false
	for _, x := range lines {
		if strings.Contains(x, "goodpkg") && !strings.Contains(x, "badpkg") {
			good = true
		}
	}
	if !good {
		t.Errorf("pas de reprise paquet par paquet :\n%s", strings.Join(lines, "\n"))
	}
}

// ── phases : paquets (root) → setup (uid) → prêt ──

func TestUserScript328PhaseOrder(t *testing.T) {
	line := func(n string) string {
		return `echo "` + n + ` phase=$(cat {MARK}/phase 2>/dev/null) ready=$(test -f {MARK}/ready && echo yes || echo no)" >> {ORDER}`
	}
	r := run328{pkgs: "gh", setup: []string{line("s1"), line("s2")}}.do(t)
	if !ready328(r) {
		t.Fatalf("ready absent : %v\n%s", r.err, logs328(r))
	}
	got := orderLog328(r)
	if len(got) != 3 || !strings.HasPrefix(got[0], "apt phase=packages") {
		t.Fatalf("ordre = %q, attendu : paquets (phase packages), puis s1, puis s2", got)
	}
	if !strings.HasPrefix(got[1], "s1 phase=setup 1/2") || !strings.HasSuffix(got[1], "ready=no") {
		t.Errorf("1re ligne de setup : %q (phase « setup 1/2 », pas encore prêt)", got[1])
	}
	if !strings.HasPrefix(got[2], "s2 phase=setup 2/2") || !strings.HasSuffix(got[2], "ready=no") {
		t.Errorf("2e ligne de setup : %q (phase « setup 2/2 », pas encore prêt)", got[2])
	}
	// marqueur posé après succès, par empreinte (une fois par conteneur et par empreinte)
	if m, _ := filepath.Glob(filepath.Join(r.markDir(), "setup-*")); len(m) != 1 {
		t.Errorf("marqueurs setup-<empreinte> = %v, attendu 1", m)
	}
}

// Tout le setup fusionné après TOUS les paquets : une ligne du commun peut s'appuyer sur un paquet du projet (une seule phase de paquets).
func TestUserScript328AllPackagesBeforeFirstSetupLine(t *testing.T) {
	r := run328{pkgs: "a apt:b c", setup: []string{`echo s1 >> {ORDER}`}}.do(t)
	got := orderLog328(r)
	n := 0
	for _, l := range got {
		if strings.HasPrefix(l, "apt ") {
			n++
		}
	}
	if n != 1 || len(got) < 2 || got[len(got)-1] != "s1" {
		t.Errorf("ordre = %q, attendu une seule phase de paquets avant s1", got)
	}
}

// Premier échec du setup : arrêt de la suite, refus nommé (commande et code), pas de prêt, pas de marqueur.
func TestUserScript328SetupFailure(t *testing.T) {
	r := run328{setup: []string{`echo s1 >> {ORDER}`, `echo s2 >> {ORDER}; exit 3`, `echo s3 >> {ORDER}`}}.do(t)
	if r.err == nil {
		t.Error("le démarrage a réussi malgré un setup en échec")
	}
	if ready328(r) {
		t.Error("ready posé malgré un setup en échec")
	}
	got := strings.Join(orderLog328(r), ",")
	if got != "s1,s2" {
		t.Errorf("commandes jouées = %q, attendu s1,s2 (la suite est arrêtée)", got)
	}
	l := logs328(r)
	if !strings.Contains(l, "setup en échec") || !strings.Contains(l, "exit 3") || !strings.Contains(l, "3") {
		t.Errorf("refus nommé absent (« setup en échec : <commande> (code 3) ») :\n%s", l)
	}
	if m, _ := filepath.Glob(filepath.Join(r.markDir(), "setup-*")); len(m) != 0 {
		t.Errorf("marqueur posé après un échec : %v", m)
	}
}

// ── isolement du setup : environnement propre, aucune variable CL_* ni jeton ──

func TestUserScript328SetupEnvIsClean(t *testing.T) {
	r := run328{pkgs: "gh", setup: []string{`env >> {ROOT}/setupenv.txt`},
		extra: []string{"GH_TOKEN=canary328tok", "CLAUDE_CODE_OAUTH_TOKEN=canary328oauth", "CL_TIMEOUT_SETUP=900"}}.do(t)
	b, err := os.ReadFile(filepath.Join(r.root, "setupenv.txt"))
	if err != nil {
		t.Fatalf("le setup n'a pas tourné : %v\n%s", err, logs328(r))
	}
	env := string(b)
	for _, bad := range []string{"CL_PKGS", "CL_SETUP", "CL_TIMEOUT", "CL_WATCH", "canary328tok", "canary328oauth", "GH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN"} {
		if strings.Contains(env, bad) {
			t.Errorf("le setup voit %q :\n%s", bad, env)
		}
	}
	for _, need := range []string{"HOME=", "PATH="} {
		if !strings.Contains(env, need) {
			t.Errorf("environnement du setup sans %s :\n%s", need, env)
		}
	}
}

// Les CL_* du démarrage sont retirées de l'environnement du pid1 avant l'exec final (crochets de test internes exceptés).
func TestUserScript328CLVarsRemovedFromPid1(t *testing.T) {
	r := run328{pkgs: "gh", setup: []string{`echo ok >> {ORDER}`},
		extra: []string{"CL_TIMEOUT_PACKAGES=300", "CL_TIMEOUT_SETUP=900", "CL_TIMEOUT_SETUP_COMMAND=300", "CL_WATCH=a.txt"}}.do(t)
	b, err := os.ReadFile(filepath.Join(r.root, "final.env"))
	if err != nil {
		t.Fatalf("pid1 final non observé : %v\n%s", err, logs328(r))
	}
	for _, l := range strings.Split(string(b), "\n") {
		for _, p := range []string{"CL_PKGS", "CL_SETUP", "CL_WATCH", "CL_TIMEOUT"} {
			if strings.HasPrefix(l, p) {
				t.Errorf("le pid1 final garde %q", l)
			}
		}
	}
}

// ── délais : une commande qui dépasse timeouts.setup_command est arrêtée ; le refus la nomme ──

func TestUserScript328SetupCommandTimeout(t *testing.T) {
	start := time.Now()
	r := run328{setup: []string{`echo before >> {ORDER}`, `timeout 60 tail -f /dev/null`, `echo after >> {ORDER}`},
		extra: []string{"CL_TIMEOUT_SETUP_COMMAND=2", "CL_TIMEOUT_SETUP=30"}}.do(t)
	if d := time.Since(start); d > 30*time.Second {
		t.Errorf("délai non tenu : %s", d)
	}
	if r.err == nil || ready328(r) {
		t.Errorf("setup interrompu mais le démarrage a abouti (err=%v ready=%v)", r.err, ready328(r))
	}
	if strings.Join(orderLog328(r), ",") != "before" {
		t.Errorf("commandes jouées = %v, attendu seulement « before »", orderLog328(r))
	}
	if l := logs328(r); !strings.Contains(l, "setup en échec") || !strings.Contains(l, "tail -f") {
		t.Errorf("refus nommé absent :\n%s", l)
	}
}

func TestUserScript328PackagesTimeout(t *testing.T) {
	start := time.Now()
	r := run328{pkgs: "slowpkg", extra: []string{"CL_TIMEOUT_PACKAGES=2"}, fakes: map[string]string{
		"apt-get": `echo "apt-get $*" >> {ROOT}/pm.log; exec timeout 60 tail -f /dev/null`,
	}}.do(t)
	if d := time.Since(start); d > 30*time.Second {
		t.Errorf("délai des paquets non tenu : %s", d)
	}
	if r.err == nil || ready328(r) {
		t.Errorf("installation interrompue mais le démarrage a abouti (err=%v ready=%v)", r.err, ready328(r))
	}
	if l := logs328(r); !strings.Contains(l, "paquets non installés") || !strings.Contains(l, "slowpkg") {
		t.Errorf("refus nommé absent :\n%s", l)
	}
}

// ── bootstrap.sh de l'ADMIN : une seule variable CL_PKGS, résolue par gestionnaire (non-régression) ──

func TestAdminBootstrap328NoPerManagerVariables(t *testing.T) {
	for _, v := range []string{"CL_PKGS_APT", "CL_PKGS_DNF", "CL_PKGS_APK", "CL_PKGS_ZYPPER"} {
		if strings.Contains(bootstrapScript, v) {
			t.Errorf("bootstrap.sh référence encore %s (supprimée au profit de CL_PKGS)", v)
		}
	}
	vars := bootstrapVars("/space/PROJETS/x/y", EnvSpec{Packages: []string{"gh", "apt:jq", "dnf:z"}})
	if !strings.Contains(vars, "CL_PKGS='gh apt:jq dnf:z'") && !strings.Contains(vars, `CL_PKGS="gh apt:jq dnf:z"`) {
		t.Errorf("CL_PKGS absent ou mal formé :\n%s", vars)
	}
	if strings.Contains(vars, "CL_PKGS_") {
		t.Errorf("variables par gestionnaire encore émises :\n%s", vars)
	}
}

// Le profil souple de l'admin garde sa forme : jq=1.6, libc6:i386 passent tels quels ; conversion de packages_by_manager à la lecture.
func TestAdminBootstrap328VarsFromLegacyFile(t *testing.T) {
	e, err := parseEnvFile([]byte("packages: [gh, libc6:i386]\npackages_by_manager:\n  apt: [jq=1.6]\n  yum: [x]\n"), "env.yaml")
	if err != nil {
		t.Fatal(err)
	}
	vars := bootstrapVars("/space/PROJETS/x/y", e)
	if !strings.Contains(vars, "gh libc6:i386 apt:jq=1.6 dnf:x") {
		t.Errorf("CL_PKGS = :\n%s", vars)
	}
}

var adminBase328 = map[string]bool{"tmux": true, "git": true, "bash": true, "sudo": true, "ca-certificates": true, "curl": true, "procps": true, "procps-ng": true,
	"libgcc": true, "libstdc++": true, "ripgrep": true, "shadow": true, "setpriv": true}

// adminPkgs328 : la partie « paquets système » du bootstrap.sh de l'admin, jouée avec UN gestionnaire présent ; rend les noms demandés (hors socle).
func adminPkgs328(t *testing.T, mgr, pkgs string) []string {
	t.Helper()
	unixOnly(t)
	root := t.TempDir()
	bin, sys := filepath.Join(root, "bin"), filepath.Join(root, "sys")
	_ = os.MkdirAll(bin, 0o755)
	_ = os.MkdirAll(sys, 0o755)
	for _, n := range append(bsSysUtils, "sed", "awk") {
		if p, e := exec.LookPath(n); e == nil {
			_ = os.Symlink(p, filepath.Join(sys, n))
		}
	}
	fake := func(name, body string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	fake("tmux", `[ "$1" = "-V" ] && echo "tmux 3.4"; exit 0`)
	fake("curl", "exit 0")
	fake(mgr, `echo "$0 $*" >> `+filepath.Join(root, "pm.log")+`; exit 0`)
	s := bootstrapScript
	i := strings.Index(s, `step "utilisateur`)
	if i < 0 {
		t.Fatal("repère « step \"utilisateur » introuvable dans bootstrap.sh")
	}
	script := s[:i] + "\nfi\n"
	cmd := exec.Command(filepath.Join(sys, "sh"), "-c", script)
	cmd.Env = []string{"PATH=" + bin + string(os.PathListSeparator) + sys, "HOME=" + root, "CL_PKGS=" + pkgs, "CL_HASH=h328"}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s : bootstrap en échec : %v\n%s", mgr, err, out)
	}
	b, _ := os.ReadFile(filepath.Join(root, "pm.log"))
	var names []string
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		sub := -1
		for i, w := range f {
			if i > 0 && (w == "install" || w == "add") {
				sub = i
				break
			}
		}
		if sub < 0 {
			continue
		}
		for _, w := range f[sub+1:] {
			if !strings.HasPrefix(w, "-") && !adminBase328[w] {
				names = append(names, w)
			}
		}
	}
	sort.Strings(names)
	return names
}

func TestAdminBootstrap328PerManager(t *testing.T) {
	all := "p0 apt:pa apk:pk dnf:pd zypper:pz yum:py microdnf:pm"
	for _, c := range []struct {
		mgr  string
		want []string
	}{
		{"apt-get", []string{"p0", "pa"}},
		{"dnf", []string{"p0", "pd", "py", "pm"}},
		{"microdnf", []string{"p0", "pd", "py", "pm"}},
		{"yum", []string{"p0", "pd", "py", "pm"}},
		{"apk", []string{"p0", "pk"}},
		{"zypper", []string{"p0", "pz"}},
	} {
		got := adminPkgs328(t, c.mgr, all)
		eq328(t, c.mgr, got, c.want...)
	}
}

// Profil souple : les versions et architectures de l'admin passent telles quelles ; doublon retiré sur le nom.
func TestAdminBootstrap328LaxEntriesAndDedup(t *testing.T) {
	got := adminPkgs328(t, "apt-get", "gh apt:gh jq=1.6 libc6:i386 apt:vim")
	eq328(t, "apt", got, "gh", "jq=1.6", "libc6:i386", "vim")
	if got := adminPkgs328(t, "apt-get", ""); len(got) != 0 {
		t.Errorf("sans paquet demandé : %v", got)
	}
}

package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const secret284 = "CANARYSECRET284-abc'def\"ghi$jkl\\mno #{x} ~/p"

// Audit sécurité LOT-4 (CRITIQUE) : avec un VRAI tmux, les variables posées par le fichier de commandes (tmuxEnvFileScript) n'apparaissent dans AUCUN argv (le serveur tmux
// garde l'argv de son premier client), arrivent intactes dans l'environnement de la session (valeur piégée : guillemets, $, \, #{…}, ~) et aucun fichier ne reste sur tmpfs.
func TestTmuxVraiSecretJamaisEnArgv284(t *testing.T) {
	unixOnly(t)
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux absent")
	}
	if st, err := os.Stat("/dev/shm"); err != nil || !st.IsDir() {
		t.Skip("pas de /dev/shm")
	}
	shmBefore := clEnvFiles284()
	sock := "cl284-" + filepath.Base(t.TempDir())
	tm := func(args ...string) *exec.Cmd {
		return exec.Command("tmux", append([]string{"-L", sock, "-f", "/dev/null"}, args...)...)
	}
	if out, err := tm("new-session", "-d", "-s", CtrSession, "sleep", "300").CombinedOutput(); err != nil {
		t.Skipf("tmux inutilisable ici : %v %s", err, out)
	}
	cleanupTmux284(t, tm)
	pidB, err := tm("display-message", "-p", "#{pid}").Output()
	if err != nil {
		t.Fatal(err)
	}
	pid := strings.TrimSpace(string(pidB))
	cmds, err := tmuxEnvCommands([]string{"CLAUDE_CODE_OAUTH_TOKEN=" + secret284, "GH_TOKEN=ghp_CANARY284", "PLAIN=ok"}, "-t ="+CtrSession)
	if err != nil {
		t.Fatal(err)
	}
	c := exec.Command("sh", "-c", tmuxEnvFileScript, "sh", "tmux", "-L", sock, "-f", "/dev/null", "source-file")
	c.Stdin = strings.NewReader(cmds)
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("source-file : %v %s", err, out)
	}
	// l'environnement de la session porte les valeurs EXACTES
	for k, want := range map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": secret284, "GH_TOKEN": "ghp_CANARY284", "PLAIN": "ok"} {
		out, err := tm("show-environment", "-t", CtrSession, k).Output()
		if err != nil || strings.TrimSpace(string(out)) != k+"="+want {
			t.Errorf("%s : %q %v (attendu %q)", k, out, err, k+"="+want)
		}
	}
	// aucun argv du serveur ni d'aucun processus de ce test ne contient une valeur secrète
	cmdline, _ := os.ReadFile("/proc/" + pid + "/cmdline")
	if strings.Contains(string(cmdline), "CANARY") {
		t.Errorf("argv du serveur tmux : %q", cmdline)
	}
	if ents := newCLEnvFiles284(shmBefore); len(ents) != 0 {
		t.Errorf("fichiers de commandes restés sur tmpfs : %v", ents)
	}
	// la forme -e de new-session, elle, mettrait le canari dans l'argv : le test détecterait une régression vers elle
	if strings.Contains(userSessionLaunchProbe(), "-e") {
		t.Error("la création de session passe des variables par -e")
	}
}

func userSessionLaunchProbe() string {
	return strings.Join(TmuxIn("new-session", "-d", "-s", CtrSession), " ")
}

// Faux exec STRICT : toute commande dont l'argv contient une valeur canari fait échouer le test — création de session, session existante, jeton GitHub et claude posés, retirés.
func TestAucuneValeurSecreteEnArgv284(t *testing.T) {
	dir, e := lotFake281(t)
	_ = os.WriteFile(filepath.Join(dir, "session"), nil, 0o644)
	const gh, cl, extra = "ghp_CANARYGH284", "sk-ant-oat01-CANARYCL284", "CANARYEXTRA284"
	for name, f := range map[string]func() error{
		"session existante : jeton GitHub": func() error { return e.userSetSessionToken("obj", nil, gh) },
		"session existante : jeton claude": func() error { return e.SetSessionClaudeToken("obj", cl) },
		"session existante : variables":    func() error { return e.userSetSessionEnv("obj", nil, []string{"EXTRA=" + extra}) },
		"retrait des jetons":               func() error { return e.userSetSessionToken("obj", nil, "") },
		"retrait du jeton claude":          func() error { return e.SetSessionClaudeToken("obj", "") },
	} {
		if err := f(); err != nil {
			t.Errorf("%s : %v", name, err)
		}
	}
	_ = os.Remove(filepath.Join(dir, "session"))
	if _, err := e.userNewSessionWithEnv("obj", nil, gh, []string{"CLAUDE_CODE_OAUTH_TOKEN=" + cl, "EXTRA=" + extra}, "", "new-session", "-d", "-s", CtrSession); err != nil {
		t.Errorf("création : %v", err)
	}
	calls, _ := os.ReadFile(filepath.Join(dir, "calls.log"))
	stdin, _ := os.ReadFile(filepath.Join(dir, "stdin.log"))
	for _, c := range []string{"CANARYGH284", "CANARYCL284", "CANARYEXTRA284"} {
		if strings.Contains(string(calls), c) {
			t.Errorf("%s dans un argv :\n%s", c, calls)
		}
		if !strings.Contains(string(stdin), c) {
			t.Errorf("%s absent du stdin", c)
		}
	}
	if regexp.MustCompile(`new-session[^\n]* -e `).Match(calls) {
		t.Errorf("new-session -e utilisé :\n%s", calls)
	}
}

// Admin : la consigne du navigateur porte le jeton d'appariement — jamais dans un argv. La session est créée sans variable, les variables arrivent par le fichier de commandes
// (stdin), le shell du premier pane est relancé ; aucune commande n'est tapée avec un secret.
func TestAdminSessionSansSecretEnArgv284(t *testing.T) {
	withHome(t)
	t.Setenv("CL_CACHE_DIR", t.TempDir())
	t.Setenv("CL_IN_CLUSTER", "1")
	t.Setenv("CL_WEB_URL", "https://launcher.example.org")
	dir, e := lotFake281(t)
	tok := BrowserPairToken()
	if tok == "" {
		t.Skip("pas de jeton d'appariement")
	}
	notes, err := e.NewCtrSessionWith("obj", "/share/ROOT/PROJETS/TEST/alpha", 100, 30, os.Stderr, []string{"CLAUDE_CODE_OAUTH_TOKEN=sk-ant-oat01-CANARYADM284"})
	if err != nil || len(notes) != 0 {
		t.Fatalf("création : %v %v", err, notes)
	}
	e.SetCtrBrowserPathsFor("obj", "/share/ROOT/PROJETS/TEST/alpha")
	calls, stdin := lotRead281(dir, "calls.log"), lotRead281(dir, "stdin.log")
	for _, secret := range []string{tok, "CANARYADM284"} {
		if strings.Contains(calls, secret) {
			t.Errorf("un secret dans un argv :\n%s", calls)
		}
	}
	if regexp.MustCompile(`new-session[^\n]* -e `).MatchString(calls) || strings.Contains(calls, "set-environment -t =cl CL_BROWSER") {
		t.Errorf("variable passée en argv :\n%s", calls)
	}
	if !strings.Contains(stdin, "CL_BROWSER_HINT=") || !strings.Contains(stdin, tok) || !strings.Contains(stdin, "CLAUDE_CODE_OAUTH_TOKEN=sk-ant-oat01-CANARYADM284") || !strings.Contains(calls, "respawn-pane") {
		t.Errorf("variables absentes du stdin ou pane non relancé :\n%s\n%s", stdin, calls)
	}
}

// Hub : avec un VRAI tmux, la consigne (jeton d'appariement) posée par SourceEnvLocal n'est dans aucun argv ; fichier supprimé.
func TestHubEnvSansSecretEnArgv284(t *testing.T) {
	unixOnly(t)
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux absent")
	}
	if st, err := os.Stat("/dev/shm"); err != nil || !st.IsDir() {
		t.Skip("pas de /dev/shm")
	}
	shmBefore := clEnvFiles284()
	sock := "clh284-" + filepath.Base(t.TempDir())
	tm := func(args ...string) *exec.Cmd {
		return exec.Command("tmux", append([]string{"-L", sock, "-f", "/dev/null"}, args...)...)
	}
	if out, err := tm("new-session", "-d", "-s", "hub", "sleep", "300").CombinedOutput(); err != nil {
		t.Skipf("tmux inutilisable ici : %v %s", err, out)
	}
	cleanupTmux284(t, tm)
	pidB, _ := tm("display-message", "-p", "#{pid}").Output()
	cmds, err := TmuxGlobalEnvCommands([]string{"CL_BROWSER_HINT=jeton PAIRCANARY284 \"q\" $x;", "CL_BROWSER_PATH_MAP=[]"})
	if err != nil {
		t.Fatal(err)
	}
	if err := SourceEnvLocal(tm, cmds); err != nil {
		t.Fatal(err)
	}
	if out, _ := tm("show-environment", "-g", "CL_BROWSER_HINT").Output(); strings.TrimSpace(string(out)) != `CL_BROWSER_HINT=jeton PAIRCANARY284 "q" $x;` {
		t.Errorf("valeur : %q", out)
	}
	cmdline, _ := os.ReadFile("/proc/" + strings.TrimSpace(string(pidB)) + "/cmdline")
	if strings.Contains(string(cmdline), "PAIRCANARY284") {
		t.Errorf("argv du serveur : %q", cmdline)
	}
	if ents := newCLEnvFiles284(shmBefore); len(ents) != 0 {
		t.Errorf("fichier resté : %v", ents)
	}
	if _, err := tmuxEnvCommands([]string{"A=x\ny"}, "-g"); err == nil {
		t.Error("valeur multi-ligne acceptée (injection de commande tmux)")
	}
}

// Rien n'est jamais tapé avec un secret : jeton GitHub et EXTRA_ENVS absents du texte tapé dans le shell du projet, settings.json à jour ou non.
func TestRienDeSecretTapeDansLeShell284(t *testing.T) {
	cfg := Config{GithubToken: "ghp_TYPED284", ExtraEnvs: []string{"MON_SECRET=SUPERSECRET284", "PLAIN=v"}, DisableMouse: true}
	for _, synced := range []bool{true, false} {
		for name, keys := range map[string]string{
			"hôte":      HostStartKeys(cfg, "/p", "claude", "", synced),
			"conteneur": UserStartCommandWith("cat", "p", "--model x"), // v8 : commande de l'instance — aucune config (donc aucun secret) en entrée ; CtrStartScript par chemin est mort (#299)
		} {
			if strings.Contains(keys, "ghp_TYPED284") || strings.Contains(keys, "SUPERSECRET284") || strings.Contains(keys, "PLAIN") {
				t.Errorf("%s (synced=%v) : secret tapé :\n%s", name, synced, keys)
			}
		}
	}
}

// Session créée avant le correctif : l'argv du serveur tmux porte encore un jeton → note nommée (ni arrêt ni recréation) ; sinon rien.
func TestSessionAncienneArgvNoteNommee284(t *testing.T) {
	unixOnly(t)
	dir := t.TempDir()
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
case "$1" in
  exec) case "$*" in *cmdline*) [ -f "` + dir + `/leak" ] && { echo "LEAK GH_TOKEN"; echo "LEAK MON_SECRET"; echo "LEAK GH_TOKEN"; } ;; esac ;;
esac
exit 0
`
	_ = os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	e := Engine{rcBackend(t)}
	if n := e.legacyArgvNotice("obj"); n != "" {
		t.Errorf("session saine : %q", n)
	}
	_ = os.WriteFile(filepath.Join(dir, "leak"), nil, 0o644)
	if n := e.legacyArgvNotice("obj"); !strings.Contains(n, "session créée avant le correctif de sécurité") || !strings.Contains(n, "GH_TOKEN, MON_SECRET") || strings.Count(n, "GH_TOKEN") != 1 || !strings.Contains(n, "ferme puis rouvre") {
		t.Errorf("session ancienne : %q (les NOMS des variables, une fois chacun)", n)
	}
}

// Le script de détection : sur un vrai fichier cmdline, il nomme toute variable « -e NOM=valeur » hors liste blanche, jamais une valeur.
func TestScriptDetectionArgvNomsSeulement284(t *testing.T) {
	unixOnly(t)
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux absent")
	}
	sock := "cld284-" + filepath.Base(t.TempDir())
	tm := func(args ...string) *exec.Cmd {
		return exec.Command("tmux", append([]string{"-L", sock, "-f", "/dev/null"}, args...)...)
	}
	// un serveur tmux dont l'argv porte des -e (comme avant le correctif)
	if out, err := tm("new-session", "-d", "-s", CtrSession, "-e", "LANG=C", "-e", "GH_TOKEN=ghp_VAL284", "-e", "MON_SECRET=VALEXTRA284", "-e", "CLAUDE_CODE_DISABLE_MOUSE=1", "sleep", "300").CombinedOutput(); err != nil {
		t.Skipf("tmux sans -e ou inutilisable : %v %s", err, out)
	}
	cleanupTmux284(t, tm)
	c := exec.Command("sh", "-c", tmuxArgvLeakScript, "sh", "tmux", "-L", sock, "-f", "/dev/null")
	out, err := c.Output()
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	if !strings.Contains(got, "LEAK GH_TOKEN") || !strings.Contains(got, "LEAK MON_SECRET") || strings.Contains(got, "LANG") || strings.Contains(got, "DISABLE_MOUSE") || strings.Contains(got, "VAL") {
		t.Errorf("détection : %q", got)
	}
}

// n1 : un fichier résiduel (sh tué en SIGKILL) de plus de 2 min est balayé au démarrage du script, un récent est gardé ; un dossier qui n'est pas un tmpfs : rien n'est posé.
func TestScriptTmpfsBalayageEtVerification284(t *testing.T) {
	unixOnly(t)
	if st, err := os.Stat("/dev/shm"); err != nil || !st.IsDir() {
		t.Skip("pas de /dev/shm")
	}
	if out, err := exec.Command("stat", "-f", "-c", "%T", "/dev/shm").Output(); err != nil || !strings.Contains(string(out), "tmpfs") {
		t.Skip("/dev/shm n'est pas un tmpfs ici")
	}
	old, err := os.CreateTemp("/dev/shm", ".cl-env.old*")
	if err != nil {
		t.Skip("/dev/shm non inscriptible")
	}
	old.Close()
	defer os.Remove(old.Name())
	fresh, _ := os.CreateTemp("/dev/shm", ".cl-env.fresh*")
	fresh.Close()
	defer os.Remove(fresh.Name())
	past := time.Now().Add(-10 * time.Minute)
	_ = os.Chtimes(old.Name(), past, past)
	c := exec.Command("sh", "-c", tmuxEnvFileScript, "sh", "true")
	c.Stdin = strings.NewReader("x\n")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("script : %v %s", err, out)
	}
	if _, err := os.Stat(old.Name()); err == nil {
		t.Error("fichier résiduel ancien non balayé")
	}
	if _, err := os.Stat(fresh.Name()); err != nil {
		t.Error("fichier récent supprimé")
	}
	// stat factice : le dossier n'est pas un tmpfs → rien n'est exécuté ni écrit
	bin := t.TempDir()
	_ = os.WriteFile(filepath.Join(bin, "stat"), []byte("#!/bin/sh\necho ext4\n"), 0o755)
	marker := filepath.Join(t.TempDir(), "ran")
	c = exec.Command("sh", "-c", tmuxEnvFileScript, "sh", "touch", marker)
	c.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	c.Stdin = strings.NewReader("x\n")
	if err := c.Run(); err == nil {
		t.Error("script réussi sur un dossier qui n'est pas un tmpfs")
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("commande exécutée malgré l'absence de tmpfs")
	}
}

// n2 : les options de claude, tapées dans le shell du projet, ne contiennent jamais un secret connu.
func TestClaudeOptionsSansSecret284(t *testing.T) {
	for _, v := range []string{"--model x --token ghp_ABCDEFGHIJKL123", "--k sk-ant-oat01-ABCDEFGHIJKLMN"} {
		if _, err := renderConfValue(claudeOptionsSetting284(t), v, false, "\n", nil); err == nil {
			t.Errorf("CLAUDE_OPTIONS %q accepté", v)
		}
	}
	if _, err := renderConfValue(claudeOptionsSetting284(t), "--model opus", false, "\n", nil); err != nil {
		t.Errorf("option normale refusée : %v", err)
	}
}

func claudeOptionsSetting284(t *testing.T) confSetting {
	t.Helper()
	s, ok := confSettingOf("CLAUDE_OPTIONS")
	if !ok {
		t.Fatal("CLAUDE_OPTIONS absent du modèle")
	}
	return s
}

// cleanupTmux284 : à la fin du test, le serveur tmux est tué ET son fichier socket supprimé (tmux 3.6 le laisse dans TMUX_TMPDIR : garde #154 de scripts/ci.sh).
func cleanupTmux284(t *testing.T, tm func(args ...string) *exec.Cmd) {
	t.Helper()
	out, _ := tm("display-message", "-p", "#{socket_path}").Output()
	path := strings.TrimSpace(string(out))
	t.Cleanup(func() {
		_ = tm("kill-server").Run()
		if path != "" {
			_ = os.Remove(path)
		}
	})
}

// /dev/shm est PARTAGÉ avec tout autre processus du poste (un launcher réel, un autre test) : les fichiers de commandes déjà là, ou posés puis supprimés par un autre, ne sont
// pas ceux de ce test — seuls les fichiers NOUVEAUX qui persistent (1 s) comptent.
func clEnvFiles284() map[string]bool {
	m := map[string]bool{}
	ents, _ := filepath.Glob("/dev/shm/.cl-env.*")
	for _, e := range ents {
		m[e] = true
	}
	return m
}

func newCLEnvFiles284(before map[string]bool) []string {
	var left []string
	for i := 0; i < 10; i++ {
		left = left[:0]
		for e := range clEnvFiles284() {
			if !before[e] {
				left = append(left, e)
			}
		}
		if len(left) == 0 {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return left
}

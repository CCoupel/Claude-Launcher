package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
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
	sock := "cl284-" + filepath.Base(t.TempDir())
	tm := func(args ...string) *exec.Cmd {
		return exec.Command("tmux", append([]string{"-L", sock, "-f", "/dev/null"}, args...)...)
	}
	if out, err := tm("new-session", "-d", "-s", CtrSession, "sleep", "300").CombinedOutput(); err != nil {
		t.Skipf("tmux inutilisable ici : %v %s", err, out)
	}
	defer tm("kill-server").Run()
	pidB, err := tm("display-message", "-p", "#{pid}").Output()
	if err != nil {
		t.Fatal(err)
	}
	pid := strings.TrimSpace(string(pidB))
	cmds, err := tmuxEnvCommands([]string{"CLAUDE_CODE_OAUTH_TOKEN=" + secret284, "GH_TOKEN=ghp_CANARY284", "PLAIN=ok"})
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
	if ents, _ := filepath.Glob("/dev/shm/.cl-env.*"); len(ents) != 0 {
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

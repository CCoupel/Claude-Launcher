package desktop

import (
	"os/exec"
	"strings"
	"testing"
)

// #290 J4 : le jeton collé de l'admin atteint la session tmux de l'HÔTE sans passer par l'argv (fichier de commandes sur tmpfs), et se retire.
func TestAdminHostClaudeToken290(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux absent")
	}
	sock := "cl290-" + strings.ReplaceAll(t.Name(), "/", "_")
	tmux := func(args ...string) *exec.Cmd { return exec.Command("tmux", append([]string{"-L", sock}, args...)...) }
	if out, err := tmux("new-session", "-d", "-s", "p", "sleep", "60").CombinedOutput(); err != nil {
		t.Skipf("tmux : %s", out)
	}
	t.Cleanup(func() { _ = tmux("kill-server").Run() })
	canary := "sk-ant-oat01-" + "CANARY" + "290HOST"
	if err := setHostClaudeToken(tmux, "=p", canary); err != nil {
		t.Fatal(err)
	}
	out, _ := tmux("show-environment", "-t", "=p", "CLAUDE_CODE_OAUTH_TOKEN").CombinedOutput()
	if !strings.Contains(string(out), canary) {
		t.Fatalf("jeton absent de l'environnement de la session : %s", out)
	}
	if ps, _ := exec.Command("ps", "-eo", "args").Output(); strings.Contains(string(ps), canary) {
		t.Error("jeton visible dans l'argv d'un processus")
	}
	if err := setHostClaudeToken(tmux, "=p", ""); err != nil {
		t.Fatal(err)
	}
	out, _ = tmux("show-environment", "-t", "=p", "CLAUDE_CODE_OAUTH_TOKEN").CombinedOutput()
	if strings.Contains(string(out), canary) {
		t.Errorf("jeton encore présent après retrait : %s", out)
	}
}

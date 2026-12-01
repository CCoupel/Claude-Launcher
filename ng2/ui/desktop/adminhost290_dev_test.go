package desktop

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// #290 J4 : le jeton collé de l'admin atteint la session tmux de l'HÔTE sans passer par l'argv (fichier de commandes sur tmpfs), et se retire.
func TestAdminHostClaudeToken290(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux absent")
	}
	t.Setenv("TMUX", "") // jamais le tmux d'une session englobante (la CI peut tourner dans tmux)
	// socket Unix : sun_path ≤ 104 caractères — un t.TempDir() (nom du test + TMPDIR de la CI) dépasse vite ; dossier COURT sous /tmp, socket explicite (-S), supprimés à la fin
	dir, derr := os.MkdirTemp("/tmp", "cl290")
	if derr != nil {
		t.Skipf("pas de dossier court : %v", derr)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sockPath := dir + "/s"
	tmux := func(args ...string) *exec.Cmd {
		c := exec.Command("tmux", append([]string{"-S", sockPath, "-f", "/dev/null"}, args...)...)
		c.Env = os.Environ()
		return c
	}
	if out, err := tmux("new-session", "-d", "-s", "p", "sleep 60").CombinedOutput(); err != nil {
		t.Skipf("tmux : %s", out)
	}
	t.Cleanup(func() { _ = tmux("kill-server").Run() })
	for i := 0; i < 100 && tmux("has-session", "-t", "=p").Run() != nil; i++ { // attente active du serveur, jamais un délai fixe
		time.Sleep(50 * time.Millisecond)
	}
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

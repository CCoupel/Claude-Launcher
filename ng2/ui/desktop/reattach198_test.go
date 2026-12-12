package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// `reattach {path}` (#198) : rattache l'onglet à une session tmux vivante, sans jamais rien créer.
func TestReattachNeCreeRien(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("pas de tmux sous Windows")
	}
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux absent")
	}
	dir := filepath.Join(base214(t), "TEST", "alpha") // v8 : projet du poste, rattaché par l'instance de l'identité (host/TEST/alpha)
	id := id214("TEST", "alpha")
	sock := "cl-desk-reat-" + strconv.Itoa(os.Getpid())
	t.Setenv("CL_DESK_SOCKET", sock)
	t.Cleanup(func() { _ = exec.Command("tmux", "-L", sock, "kill-server").Run() })
	fake := filepath.Join(t.TempDir(), "claude")
	_ = os.WriteFile(fake, []byte("#!/bin/sh\necho jamais lancé >> "+filepath.Join(t.TempDir(), "x")+"\nsleep 60\n"), 0o755)
	t.Setenv("CL_CLAUDE_BIN", fake)
	var r recorder
	a := newApp(t, r.emit)
	u := a.local.get(core.StationIdentity(), "")

	res := dispatchJSON(t, a, "reattach", map[string]any{"path": id})
	if res["ok"] != false {
		t.Fatalf("sans session : %v", res)
	}
	if u.term(id) != nil {
		t.Fatal("reattach a créé un onglet sans session")
	}
	if out, _ := exec.Command("tmux", "-L", sock, "list-sessions", "-F", "#{session_name}").CombinedOutput(); strings.Contains(string(out), hostSession(dir)) {
		t.Fatalf("reattach a créé une session tmux : %s", out)
	}

	// une session vivante du projet : rattachée, sans send-keys (la commande n'est pas relancée)
	if out, err := exec.Command("tmux", "-L", sock, "new-session", "-d", "-s", hostSession(dir), "-x", "100", "-y", "30", "sleep 300").CombinedOutput(); err != nil {
		t.Fatalf("tmux : %s", out)
	}
	res = dispatchJSON(t, a, "reattach", map[string]any{"path": id})
	if res["ok"] != true || res["tab"] != id || u.term(id) == nil {
		t.Fatalf("session vivante : %v", res)
	}
	deadline := time.Now().Add(30 * time.Second)
	for u.term(id).info().State != "ready" && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if got := u.term(id).info().State; got != "ready" {
		t.Errorf("état = %q", got)
	}
	// idempotent
	if res = dispatchJSON(t, a, "reattach", map[string]any{"path": id}); res["ok"] != true {
		t.Errorf("second appel : %v", res)
	}
	// projet inconnu
	if res = dispatchJSON(t, a, "reattach", map[string]any{"path": id214("TEST", "inconnu")}); res["ok"] != false {
		t.Errorf("projet inconnu : %v", res)
	}
}

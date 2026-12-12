//go:build !windows

package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"claude-launcher-ng2/core"
)

func TestIsDuplicateSession(t *testing.T) {
	for out, want := range map[string]bool{"duplicate session: p-alpha": true, "tmux: duplicate session: p-x\n": true, "no server running": false, "": false} {
		if isDuplicateSession(out) != want {
			t.Errorf("isDuplicateSession(%q) = %v", out, !want)
		}
	}
}

// Non-régression : plusieurs ouvertures SIMULTANÉES du même projet sur l'hôte (clic doublé, reprise après « ignorer ») —
// la course has-session → new-session ne produit plus « tmux : duplicate session » : tous se rattachent à UNE session.
func TestPrepareHostOuverturesSimultanees(t *testing.T) {
	dir := filepath.Join(base214(t), "TEST", "alpha")
	fakeClaudeSession214(t) // socket tmux isolé, faux claude, kill-server en fin de test
	var r recorder
	a := newApp(t, r.emit)
	t.Cleanup(func() { a.Stop() })
	n := core.Node{Name: "alpha", Path: dir, Project: true, Key: "alpha"}
	cfg := core.LoadConfig()
	const workers = 12
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		term := newProjTerm(a, n, 0)
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs <- term.prepareHost(cfg, "true", "", false)
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("ouverture simultanée en échec : %v", err)
		}
	}
	out, _ := exec.Command("tmux", "-L", deskSocket(), "list-sessions", "-F", "#{session_name}").Output()
	if got := strings.Fields(string(out)); len(got) != 1 || got[0] != hostSession(dir) {
		t.Errorf("sessions = %v, attendu une seule (%s)", got, hostSession(dir))
	}
}

// Le démarrage ne peut pas être tapé (send-keys échoue) : la session créée est supprimée, pas laissée vide pour que les
// ouvertures suivantes s'y rattachent.
func TestPrepareHostSendKeysEchoueSupprimeLaSession(t *testing.T) {
	dir := filepath.Join(base214(t), "TEST", "alpha")
	fakeClaudeSession214(t)
	real, err := exec.LookPath("tmux")
	if err != nil {
		t.Skip("tmux absent")
	}
	bin := t.TempDir()
	script := "#!/bin/sh\nfor a in \"$@\"; do [ \"$a\" = send-keys ] && { echo 'send-keys refusé (test)' >&2; exit 1; }; done\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "tmux"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	var r recorder
	a := newApp(t, r.emit)
	t.Cleanup(func() { a.Stop() })
	n := core.Node{Name: "alpha", Path: dir, Project: true, Key: "alpha"}
	term := newProjTerm(a, n, 0)
	if err := term.prepareHost(core.LoadConfig(), "true", "", false); err == nil || !strings.Contains(err.Error(), "send-keys") {
		t.Fatalf("erreur send-keys attendue : %v", err)
	}
	if out, _ := exec.Command(real, "-L", deskSocket(), "list-sessions", "-F", "#{session_name}").Output(); strings.TrimSpace(string(out)) != "" {
		t.Errorf("session laissée vivante : %q", out)
	}
}

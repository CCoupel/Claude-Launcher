package desktop

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// LOT-3.2 jalon 4 (dev) : Ouvrir un projet d'utilisateur — le MÊME projTerm s'attache (tmux -C) par « docker exec » sous l'uid ; le faux docker
// relaie les « exec … tmux … » vers un VRAI tmux sur une socket privée. Fermer arrête le conteneur.

func TestOuvrirEtFermerProjetUtilisateur275(t *testing.T) {
	u := ut4Start(t) // faux « ut4 » : exécute les vrais scripts du compagnon (garde de dossier/realpath comprise) et relaie les « exec … tmux … » vers un vrai tmux privé
	u.create(t)
	if r := u.do(t, "alice", "open", map[string]any{"path": p4}); r["tab"] != p4 {
		t.Fatalf("open : %v", r)
	}
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q (ready attendu) :\n%s", s, u.calls())
	}
	u.do(t, "alice", "termResize", map[string]any{"path": p4, "cols": 120, "rows": 40})
	if out, _ := exec.Command("tmux", "-L", u.sock, "list-sessions", "-F", "#{session_name}").Output(); !strings.Contains(string(out), "cl") {
		t.Errorf("session tmux « cl » absente : %q", out)
	}
	for _, c := range strings.Split(u.calls(), "\n") {
		if strings.HasPrefix(c, "ARGV: exec ") && !strings.Contains(c, "--user=2000:2000") && !strings.Contains(c, "-u 2000:2000 ") { // compagnon : « -u uid:gid »
			t.Errorf("exec hors uid du traitement : %s", c)
		}
	}
	if r := stopProject(func(m string, a map[string]any) map[string]any { return u.do(t, "alice", m, a) }, p4); r["ok"] != true {
		t.Fatalf("close : %v", r)
	}
	if s := u.waitTab(t, "alice", p4, "", 20*time.Second); s != "" {
		t.Errorf("onglet encore présent après Fermer : %q", s)
	}
	if b, _ := os.ReadFile(u.state); !strings.Contains(string(b), "|exited|") {
		t.Errorf("conteneur non arrêté :\n%s", b)
	}
	time.Sleep(300 * time.Millisecond) // le sondage ne relance rien
	for _, l := range strings.Split(string(mustRead(u.state)), "\n") {
		if strings.Contains(l, "|running|") && !strings.Contains(l, "--files-") && !strings.Contains(l, "cl.companion") {
			t.Errorf("projet relancé après Fermer : %s", l)
		}
	}
}

func mustRead(p string) []byte { b, _ := os.ReadFile(p); return b }

// #367 : prepDone est posé à la construction de l'onglet — un lecteur concurrent (Fermer) ne doit jamais voir de course ni de canal nil (go test -race).
func TestPrepDonePoseAvantPublication367(t *testing.T) {
	u := ut4Start(t)
	seen := make(chan chan struct{}, 4)
	restore := userTermPublishedHook.Set(func(tm *projTerm) { go func() { seen <- tm.prepDone }() }) // lecture sans verrou, comme waitRun, dès la publication
	t.Cleanup(func() { userTermPublishedHook.Set(restore) })
	u.create(t) // la création ouvre l'onglet
	select {
	case ch := <-seen:
		if ch == nil {
			t.Fatal("prepDone nil sur un onglet utilisateur publié")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("onglet jamais publié")
	}
}

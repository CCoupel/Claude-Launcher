package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// killClients259 : tue les clients tmux « -C attach-session » du faux serveur du test (la coupure de l'exec d'un backend).
func killClients259(t *testing.T, u *ut4) {
	t.Helper()
	out, _ := exec.Command("pgrep", "-f", "attach-session").Output()
	n := 0
	for _, f := range strings.Fields(string(out)) {
		if pid, err := strconv.Atoi(f); err == nil && pid != os.Getpid() {
			if b, _ := os.ReadFile("/proc/" + f + "/cmdline"); strings.Contains(string(b), "attach-session") && strings.Contains(string(b), u.sock) {
				_ = exec.Command("kill", "-9", f).Run()
				n++
			}
		}
	}
	if n == 0 {
		t.Fatal("aucun client tmux à couper")
	}
}

// noTermLeft259 : plus aucune goroutine de terminal (flusher/watcher) après la fin de l'onglet — attente active bornée, jamais de sleep fixe.
func noTermLeft259(t *testing.T, before int) {
	t.Helper()
	for i := 0; i < 100 && len(terminalGoroutines()) > before; i++ {
		time.Sleep(50 * time.Millisecond)
	}
	if gs := terminalGoroutines(); len(gs) > before {
		t.Errorf("%d goroutine(s) de terminal de plus qu'au début du test après la fin de l'onglet (fuite produit)", len(gs)-before)
	}
}

func startCalls259(u *ut4) int { return strings.Count(u.calls(), "ARGV: start ") }

// Exec coupé (backend injoignable) : l'onglet reste OUVERT « déconnecté » avec la raison, la saisie est refusée ; au retour, rattachement automatique à la MÊME session (même date de
// création), sans aucun démarrage.
func TestTerminalDeconnecteRattache259(t *testing.T) {
	old := userReconnectEvery.Set(300 * time.Millisecond)
	defer userReconnectEvery.Set(old)
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	starts := startCalls259(u)
	execfail := filepath.Join(u.files, "execfail")
	_ = os.WriteFile(execfail, nil, 0o644)
	killClients259(t, u)
	if s := u.waitTab(t, "alice", p4, "disconnected", 20*time.Second); s != "disconnected" {
		t.Fatalf("après la coupure : %q (déconnecté attendu, l'onglet reste ouvert)", s)
	}
	r := u.do(t, "alice", "termInput", map[string]any{"path": p4, "pane": "%0", "data": "x"})
	if res, _ := r["result"].(map[string]any); res != nil && (res["ok"] != false || res["reason"] != "disconnected") {
		t.Errorf("saisie en déconnexion : %v", r)
	}
	_ = os.Remove(execfail) // le backend revient
	if s := u.waitTab(t, "alice", p4, "ready", 30*time.Second); s != "ready" {
		t.Fatalf("après le retour : %q (rattachement automatique attendu)", s)
	}
	if startCalls259(u) != starts {
		t.Errorf("démarrage lancé pendant le rattachement (%d → %d)", starts, startCalls259(u))
	}
}

// Objet recréé (autre date de création) : jamais rattaché ni démarré — « projet redémarré ou arrêté : Ouvrir pour le relancer », l'onglet se termine.
func TestTerminalObjetRecreeSansDemarrage259(t *testing.T) {
	before := len(terminalGoroutines()) // fuites héritées d'autres tests : seule l'augmentation de CE test compte
	old := userReconnectEvery.Set(300 * time.Millisecond)
	defer userReconnectEvery.Set(old)
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	starts := startCalls259(u)
	execfail := filepath.Join(u.files, "execfail")
	_ = os.WriteFile(execfail, nil, 0o644)
	killClients259(t, u)
	if s := u.waitTab(t, "alice", p4, "disconnected", 20*time.Second); s != "disconnected" {
		t.Fatalf("après la coupure : %q", s)
	}
	_ = os.WriteFile(filepath.Join(u.files, "created"), []byte("T1\n"), 0o644) // le conteneur a été recréé
	_ = os.Remove(execfail)
	for i := 0; i < 200 && u.tabState(t, "alice", p4) != ""; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if s := u.tabState(t, "alice", p4); s != "" {
		t.Errorf("onglet toujours présent (%q) : projet recréé, la session n'est plus la même", s)
	}
	if startCalls259(u) != starts {
		t.Errorf("démarrage lancé (%d → %d) : « Ouvrir » seulement", starts, startCalls259(u))
	}
	noTermLeft259(t, before)
}

// Sécurité (b1) : un objet de même nom qui porte le cl.user d'un AUTRE propriétaire n'est jamais rattaché ni démarré — l'onglet se termine.
func TestTerminalAutreProprietaireJamaisRattache259(t *testing.T) {
	before := len(terminalGoroutines()) // fuites héritées d'autres tests : seule l'augmentation de CE test compte
	old := userReconnectEvery.Set(300 * time.Millisecond)
	defer userReconnectEvery.Set(old)
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	starts := startCalls259(u)
	execfail := filepath.Join(u.files, "execfail")
	_ = os.WriteFile(execfail, nil, 0o644)
	killClients259(t, u)
	if s := u.waitTab(t, "alice", p4, "disconnected", 20*time.Second); s != "disconnected" {
		t.Fatalf("après la coupure : %q", s)
	}
	b, _ := os.ReadFile(u.state)
	_ = os.WriteFile(u.state, []byte(strings.ReplaceAll(string(b), "cl.user=", "cl.user=autre-")), 0o644) // l'objet appartient maintenant à un autre
	_ = os.Remove(execfail)
	for i := 0; i < 200 && u.tabState(t, "alice", p4) != ""; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if s := u.tabState(t, "alice", p4); s != "" {
		t.Errorf("onglet rattaché à l'objet d'un autre propriétaire (%q)", s)
	}
	if startCalls259(u) != starts {
		t.Errorf("démarrage lancé (%d → %d)", starts, startCalls259(u))
	}
	noTermLeft259(t, before)
}

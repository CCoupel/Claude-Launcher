package desktop

import (
	"claude-launcher-ng2/core"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

const lastSessionExtra = `      *"leadSessionId"*) printf 'S 0123abcd-4567-89ab-cdef-0123456789ab %s\n' "$(( $(date +%s) - 3600 ))" ;;`

// #281 C2b : la dernière conversation, lue dans le conteneur en marche, est reprise à l'ouverture selon RESUME_MODE de l'utilisateur (always : sans question).
func TestRepriseALOuverture281(t *testing.T) {
	u := ut4StartWith(t, lastSessionExtra)
	if r := u.do(t, "alice", "configApply", map[string]any{"kind": "config.conf", "changes": changes281("RESUME_MODE", "always")}); r["saved"] != true {
		t.Fatalf("configApply : %v", r)
	}
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	calls := u.calls()
	if !strings.Contains(calls, "--resume '0123abcd-4567-89ab-cdef-0123456789ab'") || !strings.Contains(calls, "_rs=1;") {
		t.Errorf("reprise absente de la commande de démarrage :\n%s", calls)
	}
}

func TestRepriseNeverNeTapePasResume281(t *testing.T) {
	u := ut4StartWith(t, lastSessionExtra)
	if r := u.do(t, "alice", "configApply", map[string]any{"kind": "config.conf", "changes": changes281("RESUME_MODE", "never")}); r["saved"] != true {
		t.Fatalf("configApply never : %v", r) // sans cet enregistrement le mode reste « ask » et la reprise est (à raison) tapée
	}
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	if calls := u.calls(); strings.Contains(calls, "--resume") {
		sp, _ := core.NewIdentity("github-1111")
		b, _ := os.ReadFile(sp.SettingsPath())
		t.Errorf("reprise tapée malgré never (config.json : %s) :\n%s", b, calls)
	}
}

// L'icône « ↺ » de l'arbre suit la dernière lecture : conversation en suspens d'un projet dont le conteneur tourne, onglet fermé.
func TestIconeRepriseDeLArbre281(t *testing.T) {
	defer userResumeEvery.set(50 * time.Millisecond)()
	defer userCardEvery.set(100 * time.Millisecond)()
	u := ut4StartWith(t, lastSessionExtra)
	_, cancel := u.stream(t, "alice") // la boucle de carte ne tourne que pour un client connecté
	defer cancel()
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	u.do(t, "alice", "detach", map[string]any{"path": p4}) // onglet fermé, conteneur en marche
	u.do(t, "alice", "select", map[string]any{"path": p4})
	for i := 0; i < 80; i++ {
		if r := u.rowOf(t, "alice", p4); strings.Contains(fmt.Sprint(r["dot"]), "↺") {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("↺ absente de la ligne : %v", u.rowOf(t, "alice", p4))
}

package desktop

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// Gate LOT-3.2 (#275), point 4 : projet lancé ET ouvert → la carte ne dit jamais « arrêté » ; point 3 : « detach » (× de l'onglet) est
// accepté et retire l'onglet côté serveur.
func (u *ut4) rowOf(t *testing.T, user, path string) map[string]any {
	t.Helper()
	st := u.do(t, user, "init", map[string]any{})["state"].(map[string]any)
	for _, k := range []string{"rows", "tree"} {
		if rs, ok := st[k].([]any); ok {
			for _, r := range rs {
				if m := r.(map[string]any); m["path"] == path {
					return m
				}
			}
		}
	}
	t.Fatalf("ligne %s introuvable : %v", path, st)
	return nil
}

func TestCarteLanceeQuandOuvert275(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	if r := u.do(t, "alice", "close", map[string]any{"path": p4}); r["ok"] != true { // arrêté
		t.Fatalf("close : %v", r)
	}
	if b, _ := os.ReadFile(u.state); !strings.Contains(string(b), "|exited|") {
		t.Fatalf("conteneur non arrêté :\n%s", b)
	}
	if r := u.rowOf(t, "alice", p4); r["stopped"] != true { // découverte mise en cache AVANT l'ouverture : projet arrêté
		t.Fatalf("avant ouverture : %v", r)
	}
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	for i := 0; i < 20; i++ { // y compris après plusieurs sondages
		r := u.rowOf(t, "alice", p4)
		if r["stopped"] == true {
			t.Fatalf("projet ouvert et lancé mais carte « arrêté » (essai %d) : %v", i, r)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestDetachRetireLOnglet275(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	r := u.do(t, "alice", "detach", map[string]any{"path": p4})
	if r["error"] != nil {
		t.Fatalf("detach refusé : %v", r)
	}
	if s := u.tabState(t, "alice", p4); s != "" {
		t.Errorf("onglet toujours présent après detach : %q", s)
	}
	_ = fmt.Sprint()
}

// Fermer : l'onglet disparaît du serveur ET le conteneur est arrêté ; rouvrir repart d'une session neuve (jamais l'ancienne).
func TestFermerRetireLOngletEtArrete275(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	for _, m := range []string{"close", "closeConfirm"} {
		if r := u.do(t, "alice", m, map[string]any{"path": p4}); r["ok"] != true {
			t.Fatalf("%s : %v", m, r)
		}
	}
	if s := u.tabState(t, "alice", p4); s != "" {
		t.Errorf("onglet toujours présent après fermeture : %q", s)
	}
	if b, _ := os.ReadFile(u.state); !strings.Contains(string(b), "|exited|") {
		t.Errorf("conteneur non arrêté :\n%s", b)
	}
	if r := u.rowOf(t, "alice", p4); r["open"] == true || r["stopped"] != true {
		t.Errorf("carte après fermeture : %v", r)
	}
}

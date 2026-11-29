package desktop

import (
	"testing"
	"time"
)

const usageReadOK = `      *"===J"*) printf 'C1\nM %s\n===J\n{"limits":[{"kind":"session","percent":42,"severity":"ok"}]}' "$(date +%s)" ;;`
const usageReadNoLogin = `      *"===J"*) printf 'C0\n===J\n' ;;`

func usageState(t *testing.T, u *ut4) map[string]any {
	t.Helper()
	return u.do(t, "alice", "init", map[string]any{})["state"].(map[string]any)
}

// #281 J4 : consommation et connexion du backend du projet sélectionné, dans les champs existants (usage, login), lues dans un conteneur en marche.
func TestConsommationParBackend281(t *testing.T) {
	old := userUsageEvery
	userUsageEvery = 50 * time.Millisecond
	defer func() { userUsageEvery = old }()
	u := ut4StartWith(t, usageReadOK)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	if st := usageState(t, u); st["usage"] != nil && len(st["usage"].([]any)) > 0 {
		t.Fatalf("consommation sans projet sélectionné : %v", st["usage"])
	}
	u.do(t, "alice", "select", map[string]any{"path": p4})
	var st map[string]any
	for i := 0; i < 60; i++ {
		if st = usageState(t, u); st["usage"] != nil && len(st["usage"].([]any)) > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if st["usage"] == nil || len(st["usage"].([]any)) != 1 {
		t.Fatalf("consommation non affichée : %v", st)
	}
	if st["login"] != nil && st["login"] != "" {
		t.Errorf("alerte de connexion alors que le backend est connecté : %v", st["login"])
	}
}

func TestBackendNonConnecte281(t *testing.T) {
	old := userUsageEvery
	userUsageEvery = 50 * time.Millisecond
	defer func() { userUsageEvery = old }()
	u := ut4StartWith(t, usageReadNoLogin)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	u.do(t, "alice", "select", map[string]any{"path": p4})
	var st map[string]any
	for i := 0; i < 60; i++ {
		if st = usageState(t, u); st["login"] != nil && st["login"] != "" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if st["login"] == nil || st["loginBad"] != true {
		t.Fatalf("ligne « connexion à faire » absente : %v", st)
	}
}

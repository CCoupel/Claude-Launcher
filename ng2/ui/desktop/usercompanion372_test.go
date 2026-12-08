package desktop

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// LOT-2.2 (#372) — réglages d'un projet FERMÉ : lus et écrits par le compagnon, jamais en démarrant le projet (plus d'état transitoire « fichiers »).
// Faux docker à état de ut4 : le projet existe (créé, jamais ouvert) ; AUCUN compagnon n'existe sur ce backend → refus nommé, et surtout aucune commande
// de démarrage, d'arrêt ni de copie d'un projet.

// since372 : les appels docker faits APRÈS le point de départ (la création du projet démarre légitimement son conteneur).
func since372(u *ut4, from int) []string {
	l := strings.Split(u.calls(), "\n")
	if from > len(l) {
		from = len(l)
	}
	return l[from:]
}

func no372(t *testing.T, calls []string, what string) {
	t.Helper()
	for _, l := range calls {
		for _, bad := range []string{"ARGV: start ", "ARGV: stop ", "ARGV: restart ", "ARGV: cp ", "ARGV: scale ", "new-session", "CL_START_MODE", "cl-files-only"} {
			if strings.Contains(l, bad) {
				t.Errorf("%s : un projet fermé ne démarre jamais pour un réglage : %s", what, l)
			}
		}
	}
}

func TestReglagesProjetFermeSansCompagnonRefusNommeSansDemarrage(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	// la création ouvre l'onglet : attendre son état final (sans compagnon : « error ») — plus aucun démarrage en arrière-plan ensuite
	if s := u.waitTab(t, "alice", p4, "error", 40*time.Second); s != "error" && s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	from := len(strings.Split(u.calls(), "\n"))
	type rep struct {
		v  map[string]any
		st int
	}
	got := make(chan rep, 1)
	go func() {
		v, st := u.s.call("alice", px172Ext, `{"method":"projectSettings","args":{"path":"`+p4+`"}}`)
		got <- rep{v, st}
	}()
	select {
	case r := <-got:
		if r.st != 200 {
			t.Fatalf("statut HTTP %d", r.st)
		}
		// sans compagnon : refus nommé (ok:false + msg, ou error), jamais un contenu ni une attente
		res, _ := r.v["result"].(map[string]any)
		msg, refused := ed255Refusal(res, fmt.Sprint(r.v["error"]))
		if r.v["error"] == nil {
			msg, refused = ed255Refusal(res, "")
		}
		if !refused || msg == "" {
			t.Errorf("refus nommé attendu sans compagnon : %v", r.v)
		}
	case <-time.After(5 * time.Second): // critère d'acceptation : réponse en moins de 5 s, compagnon présent ou non
		t.Fatal("projectSettings d'un projet fermé sans compagnon : aucune réponse en 5 s (refus nommé immédiat attendu, jamais une attente)")
	}
	no372(t, since372(u, from), "lecture")
}

func TestEnregistrerReglagesProjetFermeSansCompagnonRefusSansDemarrage(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	// la création ouvre l'onglet : attendre son état final (sans compagnon : « error ») — plus aucun démarrage en arrière-plan ensuite
	if s := u.waitTab(t, "alice", p4, "error", 40*time.Second); s != "error" && s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	from := len(strings.Split(u.calls(), "\n"))
	res := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "changes": map[string]any{"env": map[string]any{"packages": []string{"tree"}}}})
	if res["ok"] == true {
		t.Errorf("sans compagnon, rien ne peut être écrit : %v", res)
	}
	no372(t, since372(u, from), "enregistrement")
}

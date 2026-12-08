package desktop

import (
	"fmt"
	"os"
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

// existing372 : un projet EXISTANT et FERMÉ posé directement dans l'état du faux docker (conteneur « exited »), sans création, donc sans compagnon.
func existing372(t *testing.T) (*ut4, int) {
	t.Helper()
	u := ut4StartOpt(t, "", false)
	line := "cl-4f3724e9-cat-proj|exited|img|cl.launcher=ng2,cl.boot=6,cl.backend=d,cl.user=github-1111,cl.category=cat,cl.project=proj,cl.image=docker.io/library/debian:12\n"
	if err := os.WriteFile(u.state, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	return u, len(strings.Split(u.calls(), "\n"))
}

func settingsWithin372(t *testing.T, u *ut4, method string, args string) map[string]any {
	t.Helper()
	got := make(chan map[string]any, 1)
	go func() {
		v, _ := u.s.call("alice", px172Ext, `{"method":"`+method+`","args":`+args+`}`)
		got <- v
	}()
	select {
	case v := <-got:
		return v
	case <-time.After(5 * time.Second):
		t.Fatalf("%s d'un projet fermé sans compagnon : aucune réponse en 5 s (refus nommé immédiat attendu)", method)
		return nil
	}
}

func refusCompagnon372(t *testing.T, v map[string]any) {
	t.Helper()
	text := strings.ToLower(fmt.Sprint(v))
	if !strings.Contains(text, "compagnon") {
		t.Errorf("refus citant le compagnon attendu, vu : %v", v)
	}
	if strings.Contains(text, "introuvable") {
		t.Errorf("« introuvable » : le projet existe, la cause est le compagnon : %v", v)
	}
}

func TestProjetFermeExistantSansCompagnonLectureRefusNommeImmediat(t *testing.T) {
	u, from := existing372(t)
	refusCompagnon372(t, settingsWithin372(t, u, "projectSettings", `{"path":"`+p4+`"}`))
	no372(t, since372(u, from), "lecture")
}

func TestProjetFermeExistantSansCompagnonEnregistrementRefusNommeImmediat(t *testing.T) {
	u, from := existing372(t)
	refusCompagnon372(t, settingsWithin372(t, u, "projectApply", `{"path":"`+p4+`","env":{"mtime":"x","changes":[{"op":"set","at":["packages"],"value":["tree"]}]}}`))
	no372(t, since372(u, from), "enregistrement")
}

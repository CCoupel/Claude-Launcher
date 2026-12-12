package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

// LOT-1.3 (#381) — déplacement d'un projet par l'instance d'identité : journal commun par identité (users/<id>/moves.json), reprise réelle, annulation,
// refus nommés, état initial intact en cas de refus. Faux docker à état de ut4 (le dossier du projet est le dossier des fichiers du faux : le déplacement du
// DOSSIER est vérifié par core/usermove_test.go, specs/move13 et companionfiles13_test.go ; ici : objets, journal, dialogue).

func objects13(u *ut4) []string {
	b, _ := os.ReadFile(u.state)
	var names []string
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if n, _, ok := strings.Cut(l, "|"); ok && n != "" {
			names = append(names, n)
		}
	}
	return names
}

func has13(l []string, n string) bool {
	for _, x := range l {
		if x == n {
			return true
		}
	}
	return false
}

// put13 : un projet EXISTANT et FERMÉ posé dans l'état du faux (conteneur « exited »), sans passer par la création qui l'ouvre.
func put13(t *testing.T, u *ut4, cat, name string) {
	t.Helper()
	obj := core.UserObjName("github-1111", cat, name)
	line := obj + "|exited|img|cl.launcher=ng2,cl.boot=6,cl.backend=d,cl.user=github-1111,cl.category=" + cat + ",cl.project=" + name + ",cl.image=docker.io/library/debian:12\n"
	f, err := os.OpenFile(u.state, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(line); err != nil {
		t.Fatal(err)
	}
}

func journal13(t *testing.T) []core.MoveEntry {
	t.Helper()
	sp, err := core.NewIdentity("github-1111")
	if err != nil {
		t.Fatal(err)
	}
	return sp.PendingMoves()
}

// Le succès complet (dossier ET objet) n'est pas jouable ici : le faux de ut4 mappe tout projet sur un seul dossier (la destination « existe » déjà). Le dossier est couvert par
// core/usermove_test.go, companionfiles13_test.go et specs/move13 ; l'objet et le journal par la reprise ci-dessous.

func TestUserMove13RefusNommesEtMondeIdentique(t *testing.T) {
	u := ut4Start(t)
	put13(t, u, "cat", "proj")
	put13(t, u, "cat", "autre")
	before := strings.Join(objects13(u), ",")
	for name, a := range map[string]map[string]any{
		"collision":      {"path": p4, "category": "cat", "name": "autre"},
		"nom ..":         {"path": p4, "name": "../x"},
		"catégorie ..":   {"path": p4, "category": ".."},
		"même endroit":   {"path": p4, "category": "cat", "name": "proj"},
		"nom absolu":     {"path": p4, "name": "/etc"},
		"projet inconnu": {"path": "d/cat/inconnu", "name": "x"},
	} {
		r := u.do(t, "alice", "projectMove", a)
		if r["ok"] == true {
			t.Errorf("%s : déplacement accepté (%v)", name, r)
		}
		if m, _ := r["msg"].(string); m == "" && r["error"] == nil {
			t.Errorf("%s : refus sans message : %v", name, r)
		}
	}
	if after := strings.Join(objects13(u), ","); after != before {
		t.Errorf("un refus a modifié les objets : %q → %q", before, after)
	}
	if j := journal13(t); len(j) != 0 {
		t.Errorf("un refus a laissé une entrée au journal : %+v", j)
	}
}

// Un autre utilisateur ne voit, ne reprend ni n'annule jamais le déplacement d'une identité (journal par identité).
func TestUserMove13JournalParIdentite(t *testing.T) {
	u := ut4Start(t)
	put13(t, u, "cat", "proj")
	sp, _ := core.NewIdentity("github-1111")
	if err := os.MkdirAll(sp.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	ent := []core.MoveEntry{{ID: "m-alice", From: "cat/proj", To: "autre/beta", Backend: "d", Done: []string{}, State: "partial", Failed: "ctr", Msg: "échec simulé"}}
	b, _ := json.Marshal(ent)
	if err := os.WriteFile(filepath.Join(sp.Dir(), "moves.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	info := u.do(t, "alice", "projectMoveInfo", map[string]any{"path": p4})
	p, _ := info["pending"].(map[string]any)
	if p == nil || p["id"] != "m-alice" {
		t.Fatalf("déplacement inachevé non annoncé à son identité : %v", info)
	}
	if bi := u.do(t, "bob", "projectMoveInfo", map[string]any{"path": p4}); bi["pending"] != nil {
		t.Errorf("l'entrée d'alice est visible de bob : %v", bi)
	}
	for _, m := range []string{"projectMoveResume", "projectMoveAbort"} {
		if r := u.do(t, "bob", m, map[string]any{"id": "m-alice"}); r["ok"] == true {
			t.Errorf("bob a pu agir sur le déplacement d'alice par %s : %v", m, r)
		}
	}
	if j := journal13(t); len(j) != 1 || j[0].ID != "m-alice" {
		t.Errorf("le journal d'alice a changé : %+v", j)
	}
	// un nouveau déplacement du même projet est refusé tant que l'inachevé existe
	if r := u.do(t, "alice", "projectMove", map[string]any{"path": p4, "name": "gamma"}); r["ok"] == true {
		t.Errorf("nouveau déplacement accepté malgré l'inachevé : %v", r)
	}
}

// Reprise réelle : « Reprendre » rejoue les étapes restantes (objet recréé aux nouveaux labels), l'entrée disparaît ; « Annuler » ramène à l'origine.
func TestUserMove13RepriseEtAnnulation(t *testing.T) {
	for _, action := range []string{"projectMoveResume", "projectMoveAbort"} {
		t.Run(action, func(t *testing.T) {
			u := ut4Start(t)
			put13(t, u, "cat", "proj")
			sp, _ := core.NewIdentity("github-1111")
			_ = os.MkdirAll(sp.Dir(), 0o700)
			done := []string{"dir"} // reprise : le dossier est déjà à destination, reste l'objet
			if action == "projectMoveAbort" {
				done = []string{} // annulation : rien de fait (le faux ne modélise pas le déplacement du dossier)
			}
			ent := []core.MoveEntry{{ID: "m1", From: "cat/proj", To: "autre/beta", Backend: "d", Done: done, State: "partial", Failed: "ctr", Msg: "arrêt simulé",
				Detail: map[string]string{"image": "docker.io/library/debian:12"}}}
			b, _ := json.Marshal(ent)
			if err := os.WriteFile(filepath.Join(sp.Dir(), "moves.json"), b, 0o600); err != nil {
				t.Fatal(err)
			}
			r := u.do(t, "alice", action, map[string]any{"id": "m1"})
			oldObj, newObj := core.UserObjName("github-1111", "cat", "proj"), core.UserObjName("github-1111", "autre", "beta")
			objs := objects13(u)
			if action == "projectMoveResume" {
				if r["ok"] != true || !has13(objs, newObj) || has13(objs, oldObj) {
					t.Errorf("reprise : %v, objets %v (attendu : seulement %s)", r, objs, newObj)
				}
			} else if r["ok"] != true || !has13(objs, oldObj) {
				t.Errorf("annulation : %v, objets %v (le projet doit rester à son chemin d'origine)", r, objs)
			}
			if j := journal13(t); len(j) != 0 {
				t.Errorf("entrée encore au journal après %s : %+v", action, j)
			}
		})
	}
}

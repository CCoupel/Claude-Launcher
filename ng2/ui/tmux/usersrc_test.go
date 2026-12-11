package tmux

import (
	"testing"

	"claude-launcher-ng2/core"
)

type fakeUserSrc struct {
	ps     []UserProject
	opened []string
	closed []string
	live   map[string]bool
}

func (f *fakeUserSrc) Live(id string) bool { return f.live[id] }
func (f *fakeUserSrc) AskClose(id string) (string, string) {
	if !f.live[id] {
		return "", "rien ne tourne, rien à fermer"
	}
	return "Fermer " + id + " ? claude · conteneur arrêté · o/N", ""
}
func (f *fakeUserSrc) ConfirmClose(id string, step func(string)) error {
	step("arrêt du conteneur…")
	f.closed = append(f.closed, id)
	return nil
}

func (f *fakeUserSrc) Projects() []UserProject { return f.ps }
func (f *fakeUserSrc) Open(id string, _ core.CtrOpenIO) (core.CtrOpen, error) {
	f.opened = append(f.opened, id)
	return core.CtrOpen{Canceled: true}, nil
}

// Les projets conteneur de l'identité s'ajoutent à l'arbre du hub (en-tête « backend / catégorie », projets en profondeur 1, clé propre), les dossiers restent ;
// un id n'est jamais pris pour un chemin, et ctr-attach d'un id passe par l'instance (jamais core.OpenCtr).
func TestProjetsConteneurDeLIdentiteDansLHub(t *testing.T) {
	oldSrc, oldUser := Src, userSrc
	t.Cleanup(func() { Src, userSrc = oldSrc, oldUser })
	Src.Tree = func([]string) []core.Node {
		return []core.Node{{Name: "dossier", Path: "/r/dossier", Project: true, Key: "dossier"}}
	}
	f := &fakeUserSrc{ps: []UserProject{
		{ID: "pod1/infra/b", Backend: "pod1", Category: "infra", Name: "b"},
		{ID: "pod1/infra/a", Backend: "pod1", Category: "infra", Name: "a", Running: true},
		{ID: "pod1/app/z", Backend: "pod1", Category: "app", Name: "z"},
	}}
	SetUserSource(f)
	ns := Src.Tree(nil)
	var heads, projs []string
	for _, n := range ns[1:] {
		if n.Project {
			projs = append(projs, n.Path)
			if n.Depth != 1 || n.Key == "" {
				t.Errorf("projet %+v", n)
			}
		} else {
			heads = append(heads, n.Name)
		}
	}
	if len(ns) < 1 || ns[0].Path != "/r/dossier" || len(heads) != 2 || heads[0] != "pod1 / app" || len(projs) != 3 || projs[1] != "pod1/infra/a" {
		t.Fatalf("arbre = %+v", ns)
	}
	if !isUserID("pod1/infra/a") || isUserID("/r/dossier") || isUserID("host/INFRA/a") || isUserID("") {
		t.Error("isUserID : id d'identité / chemin / host")
	}
	if err := runCtrAttach("pod1/infra/a", ""); err != nil || len(f.opened) != 1 || f.opened[0] != "pod1/infra/a" {
		t.Errorf("ctr-attach d'un id : err=%v ouvertures=%v", err, f.opened)
	}
}

// Fermeture d'un projet d'identité : la question et l'arrêt viennent de l'instance (jamais core.StopSession path-based du hub).
func TestFermetureDUnProjetDeLIdentiteParLInstance(t *testing.T) {
	oldSrc, oldUser := Src, userSrc
	t.Cleanup(func() { Src, userSrc = oldSrc, oldUser })
	f := &fakeUserSrc{live: map[string]bool{"pod1/infra/a": true}}
	userSrc = f
	var steps []string
	pl := closePlan{node: core.Node{Name: "a", Path: "pod1/infra/a", Key: "c-pod1-a", Project: true}, user: true}
	if err := runClose(pl, func(s string) { steps = append(steps, s) }); err != nil || len(f.closed) != 1 || f.closed[0] != "pod1/infra/a" || len(steps) == 0 {
		t.Errorf("fermeture : err=%v fermés=%v étapes=%v", err, f.closed, steps)
	}
	if q, msg := userSrc.AskClose("pod1/infra/b"); q != "" || msg == "" {
		t.Errorf("rien à fermer : %q %q", q, msg)
	}
}

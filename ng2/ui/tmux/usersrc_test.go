package tmux

import (
	"testing"

	"claude-launcher-ng2/core"
)

type fakeUserSrc struct {
	ps     []UserProject
	opened []string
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
	Src.Tree = func([]string) []core.Node { return []core.Node{{Name: "dossier", Path: "/r/dossier", Project: true, Key: "dossier"}} }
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

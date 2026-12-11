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

func (f *fakeUserSrc) Git(string) core.GitInfo          { return core.GitInfo{IsRepo: true, Branch: "trunk"} }
func (f *fakeUserSrc) Teammates(string) []core.Teammate { return []core.Teammate{{Name: "dev"}} }
func (f *fakeUserSrc) TrustPending(id string) bool      { return f.live["trust:"+id] }
func (f *fakeUserSrc) TrustInfo(id string) (core.EnvTrustInfo, error) {
	return core.EnvTrustInfo{Path: id}, nil
}
func (f *fakeUserSrc) TrustAnswer(id, c, sha string) (bool, error) {
	f.closed = append(f.closed, "trust:"+c+":"+sha)
	return false, nil
}
func (f *fakeUserSrc) AskForce(id string) string {
	if f.live["force:"+id] {
		return "Forcer la fermeture de " + id + " ? · o/N"
	}
	return ""
}
func (f *fakeUserSrc) ConfirmForce(id string) error {
	f.closed = append(f.closed, "force:"+id)
	return nil
}
func (f *fakeUserSrc) State(ids []string) map[string]UserState {
	out := map[string]UserState{}
	for _, id := range ids {
		out[id] = UserState{Found: core.Found{Backend: "pod1", Name: "cl-x", Project: id, Running: f.live[id]}, HasLive: f.live[id], Live: core.LiveSess{Panes: 2, Claude: true}}
	}
	return out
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

// Approbation (#215), git et équipe d'un projet d'identité : lus et répondus par l'instance (même écran, mêmes réponses), jamais par le système de fichiers du hub.
func TestApprobationGitEquipeDUnProjetDeLIdentite(t *testing.T) {
	oldSrc, oldUser := Src, userSrc
	t.Cleanup(func() { Src, userSrc = oldSrc, oldUser })
	f := &fakeUserSrc{live: map[string]bool{"trust:pod1/infra/a": true}}
	SetUserSource(f)
	if !trustPending("pod1/infra/a") || trustPending("pod1/infra/z") {
		t.Error("approbation en attente : id d'identité")
	}
	if info, err := trustInfo("pod1/infra/a"); err != nil || info.Path != "pod1/infra/a" {
		t.Errorf("boîte d'approbation : %+v %v", info, err)
	}
	if retry, err := trustAnswer("pod1/infra/a", "accept", "sha1"); err != nil || retry || f.closed[len(f.closed)-1] != "trust:accept:sha1" {
		t.Errorf("réponse : retry=%v err=%v %v", retry, err, f.closed)
	}
	if g := Src.Git("pod1/infra/a"); g.Branch != "trunk" {
		t.Errorf("git : %+v", g)
	}
	if tm := Src.Teammates("pod1/infra/a"); len(tm) != 1 || tm[0].Name != "dev" {
		t.Errorf("équipe : %+v", tm)
	}
}

func TestFermetureForceeDUnProjetDeLIdentite(t *testing.T) {
	oldSrc, oldUser := Src, userSrc
	t.Cleanup(func() { Src, userSrc = oldSrc, oldUser })
	f := &fakeUserSrc{live: map[string]bool{"force:pod1/infra/a": true}}
	userSrc = f
	pl := closePlan{node: core.Node{Name: "a", Path: "pod1/infra/a", Key: "c-pod1-a", Project: true}, user: true, force: true}
	if err := runClose(pl, func(string) {}); err != nil || len(f.closed) != 1 || f.closed[0] != "force:pod1/infra/a" {
		t.Errorf("fermeture forcée : err=%v %v", err, f.closed)
	}
}

// Pastilles : l'état d'un projet d'identité (conteneur, session) alimente la vue du hub comme celui d'un projet ordinaire.
func TestEtatDUnProjetDeLIdentiteDansLaVueDuHub(t *testing.T) {
	oldUser := userSrc
	t.Cleanup(func() { userSrc = oldUser })
	userSrc = &fakeUserSrc{live: map[string]bool{"pod1/infra/a": true}}
	v := readCtrView([]string{"pod1/infra/a"})
	if !v.env["pod1/infra/a"] || v.assign["pod1/infra/a"] != "pod1" || !v.found["pod1/infra/a"].Running || v.live["pod1/infra/a"].Panes != 2 {
		t.Errorf("vue = %+v", v)
	}
}

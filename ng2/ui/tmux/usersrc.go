package tmux

import (
	"path/filepath"
	"sort"

	"claude-launcher-ng2/core"
)

// Projets CONTENEUR de l'identité du poste (v8) : découverts et ouverts par l'instance de l'identité (ui/desktop, façade HubUser, injectée par main.go) — le hub
// ne recode aucune règle (R1, sceau d'approbation, journal, reprise des anciens conteneurs). Le backend `host` reste lu et ouvert par le hub (tmux local).
// Clés : un projet d'identité est repéré par son id <backend>/<cat>/<proj> (jamais un chemin) ; isUserID est la seule distinction.

// UserProject : un projet conteneur de l'identité.
type UserProject struct {
	ID, Backend, Category, Name string
	Running                     bool
}

// UserSource : la façade de l'instance de l'identité utilisée par le hub.
type UserSource interface {
	Projects() []UserProject
	Open(id string, io core.CtrOpenIO) (core.CtrOpen, error)
	Live(id string) bool
	AskClose(id string) (question, msg string)
	ConfirmClose(id string, step func(string)) error
}

var userSrc UserSource

// SetUserSource : active les projets conteneur de l'identité dans l'arbre et l'ouverture du hub (nil : rien ne change).
func SetUserSource(s UserSource) {
	userSrc = s
	if s == nil {
		return
	}
	base := Src.Tree
	Src.Tree = func(roots []string) []core.Node { return append(base(roots), userNodes(s.Projects())...) }
}

// isUserID : le chemin d'un nœud est l'id d'un projet d'identité (pas un chemin du système de fichiers).
func isUserID(p string) bool {
	if userSrc == nil || p == "" || filepath.IsAbs(p) {
		return false
	}
	bn, _, _, err := core.ParseUserProjectID(p)
	return err == nil && bn != core.HostBackendName
}

// userNodes : les projets conteneur groupés par « backend / catégorie » (profondeur 0 = en-tête, 1 = projet), triés.
func userNodes(ps []UserProject) []core.Node {
	sort.Slice(ps, func(i, j int) bool { return ps[i].ID < ps[j].ID })
	var out []core.Node
	last := ""
	for i, p := range ps {
		head := p.Backend + " / " + p.Category
		if head != last {
			out = append(out, core.Node{Name: head})
			last = head
		}
		out = append(out, core.Node{Name: p.Name, Path: p.ID, Depth: 1, Project: true, Key: "c-" + p.Backend + "-" + p.Name,
			Last: i+1 == len(ps) || ps[i+1].Backend != p.Backend || ps[i+1].Category != p.Category})
	}
	return out
}

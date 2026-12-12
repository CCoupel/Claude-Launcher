package tmux

import "claude-launcher-ng2/core"

// Source : d'où le hub lit l'arbre des projets et leur état. Par défaut le système de fichiers (core) ; le binaire injecte la source de l'instance de
// l'identité (ui/desktop) au démarrage du hub — le hub ne connaît ni l'instance ni ses types (pas de cycle d'imports). Les fonctions sont des
// variables : les tests de la coque les remplacent sans toucher au reste.
type Source struct {
	Tree      func(roots []string) []core.Node
	Git       func(dir string) core.GitInfo
	Template  func(proj, latest string) core.TemplateState
	Teammates func(proj string) []core.Teammate
}

// Src : la source courante du hub.
var Src = Source{
	Tree:      core.ScanTree,
	Git:       core.ReadGit,
	Template:  core.ReadTemplate,
	Teammates: core.ReadTeammates,
}

// SetSource : remplace les lectures fournies (les champs nil gardent la valeur par défaut).
func SetSource(s Source) {
	if s.Tree != nil {
		Src.Tree = s.Tree
	}
	if s.Git != nil {
		Src.Git = s.Git
	}
	if s.Template != nil {
		Src.Template = s.Template
	}
	if s.Teammates != nil {
		Src.Teammates = s.Teammates
	}
}

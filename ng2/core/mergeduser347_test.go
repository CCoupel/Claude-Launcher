package core

import (
	"strings"
	"testing"
)

// #347 : la vue fusionnée d'un projet d'utilisateur inclut l'environnement COMMUN de l'utilisateur (origine « common »), avant le template et le projet ; délais clé par clé.
func TestMergedUserEnvLinesIncludesCommon347(t *testing.T) {
	common := EnvSpec{Packages: []string{"jq"}, Setup: []string{"echo commun"}, Timeouts: EnvTimeouts{"packages": 600, "setup": 1200}}
	proj := []byte("packages: [tree, jq]\nsetup:\n  - echo projet\ntimeouts:\n  setup: 1800\n")
	tpl := []byte("packages: [git2]\n")
	lines, err := MergedUserEnvLines(proj, tpl, common)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l.Text + "|" + l.From + "\n")
	}
	got := b.String()
	for _, w := range []string{"  - jq|common", "  - git2|template", "  - tree|project", "  - echo commun|common", "  - echo projet|project", "  packages: 600|common", "  setup: 1800|project"} {
		if !strings.Contains(got, w) {
			t.Errorf("ligne %q absente de la vue fusionnée :\n%s", w, got)
		}
	}
	if strings.Index(got, "jq|common") > strings.Index(got, "git2|template") || strings.Index(got, "git2|template") > strings.Index(got, "tree|project") {
		t.Errorf("ordre commun → template → projet non respecté :\n%s", got)
	}
	if strings.Contains(got, "|launcher") {
		t.Errorf("origine « launcher » chez un utilisateur :\n%s", got)
	}
}

// #347 : l'aperçu fusionné de l'ADMIN n'affiche pas de bloc timeouts (ignoré pour ses conteneurs).
func TestMergedAdminNoTimeouts347(t *testing.T) {
	for _, l := range mergedLines(EnvSpec{Timeouts: EnvTimeouts{"setup": 5}}, EnvSpec{}, EnvSpec{Timeouts: EnvTimeouts{"setup": 9}}) {
		if strings.HasPrefix(l.Text, "timeouts") {
			t.Errorf("timeouts dans l'aperçu admin : %+v", l)
		}
	}
}

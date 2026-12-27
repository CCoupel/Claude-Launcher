package core

import (
	"os"
	"path/filepath"
	"testing"
)

// Projet QUALIF toto/qa-v821-tpl : registre déclaré, AUCUN dossier .claude/agents → les teammates du registre sont réglables (compagnon créé à la volée) ; cdp et hors registre non.
func nodirProj(t *testing.T) string {
	t.Helper()
	proj := t.TempDir()
	c250Write(t, filepath.Join(proj, ".claude", "project-config.json"),
		`{"agents":{"registry":[{"name":"dev-backend","tag":"v5"},{"name":"qa","tag":"v5"},{"name":"code-reviewer","tag":"v5"},{"name":"cdp","tag":"v5"}]}}`)
	return proj
}

func TestEditableSansDossierAgents451(t *testing.T) {
	proj := nodirProj(t)
	got := map[string]bool{}
	for _, tm := range ReadTeammates(proj) {
		got[tm.Name] = tm.Editable
	}
	for _, n := range []string{"dev-backend", "qa", "code-reviewer"} {
		if !got[n] {
			t.Errorf("%s : editable attendu sans .claude/agents", n)
		}
	}
	if e, ok := got["cdp"]; !ok || e {
		t.Errorf("cdp : présent et non réglable attendu, obtenu présent=%v editable=%v", ok, e)
	}
	if _, ok := got["inconnu"]; ok {
		t.Error("un agent hors registre ne doit pas apparaître")
	}
}

func TestSetOverrideSansTemplateCreeCompagnonPuisDefautLeSupprime451(t *testing.T) {
	proj := nodirProj(t)
	c250MustSet(t, proj, "qa", s250("opus"), s250("high"))
	b, err := os.ReadFile(c250Companion(proj, "qa"))
	if err != nil {
		t.Fatalf("compagnon non créé : %v", err)
	}
	m, e := frontKeysOf(b)
	if m != "opus" || e != "high" {
		t.Errorf("frontmatter = %q/%q, attendu opus/high", m, e)
	}
	c250MustSet(t, proj, "qa", s250("default"), s250("default"))
	if c250Exists(c250Companion(proj, "qa")) {
		t.Error("« default » sans template doit supprimer la surcharge (compagnon vide retiré)")
	}
	if _, err := c250Set(t, proj, "cdp", s250("opus"), nil); err == nil {
		t.Error("cdp : refus attendu")
	}
	if _, err := c250Set(t, proj, "inconnu", s250("opus"), nil); err == nil {
		t.Error("hors registre : refus attendu")
	}
}

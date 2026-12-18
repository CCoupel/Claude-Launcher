package desktop

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// v8.2.1 LOT-2.2 (#419) — la carte Projet d'un projet de CONTENEUR dit s'il est géré par template, et sa version (indicateur « tpl » de la légende), d'après l'instantané du compagnon.

func tplFile419(t *testing.T, dir, rel, body string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func registry419(t *testing.T, dir string) {
	t.Helper()
	tplFile419(t, dir, ".claude/project-config.json", `{"agents":{"registry":[{"name":"dev-backend","tag":"v5.24.1"},{"name":"qa","tag":"v5.24.1"}]}}`)
	tplFile419(t, dir, ".claude/agents/dev-backend.template.md", "---\nmodel: opus\n---\n")
	tplFile419(t, dir, ".claude/agents/qa.template.md", "---\nmodel: sonnet\n---\n")
}

// tplText419 : le texte de l'indicateur « tpl » de la carte Projet ("" : aucun).
func tplText419(c map[string]any) string {
	leg, _ := c["legend"].([]any)
	for _, x := range leg {
		if m, ok := x.(map[string]any); ok && m["slot"] == "tpl" {
			s, _ := m["text"].(string)
			return s
		}
	}
	return ""
}

var version419 = regexp.MustCompile(`v?\d+\.\d+\.\d+`)

func TestV821CarteProjetGereParTemplateAvecVersion419(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	registry419(t, u.files)
	tplFile419(t, u.files, ".claude/.template-source.json", `{"tag":"v0.0.1"}`)
	tplFile419(t, u.files, "TEMPLATE_claude/.template-source.json", `{"tag":"v5.24.1"}`) // celui-ci prime
	openReady328(t, u)
	txt := tplText419(card419(t, u))
	if txt == "" || strings.Contains(txt, "non géré") || !strings.Contains(txt, "v5.24.1") || strings.Contains(txt, "v0.0.1") {
		t.Errorf("indicateur template = %q (géré, v5.24.1 attendu)", txt)
	}
}

func TestV821CarteProjetGereSansVersionInventee419(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	registry419(t, u.files)
	openReady328(t, u)
	txt := tplText419(card419(t, u))
	if strings.Contains(txt, "non géré") {
		t.Errorf("projet à registre d'agents déclaré « non géré » : %q", txt)
	}
	if version419.MatchString(txt) {
		t.Errorf("version inventée sans .template-source.json : %q", txt)
	}
}

func TestV821CarteProjetSansRegistreNonGere419(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	openReady328(t, u)
	if txt := tplText419(card419(t, u)); !strings.Contains(txt, "non géré") {
		t.Errorf("sans registre : « non géré par template » attendu, %q", txt)
	}
}

func TestV821CarteProjetTemplateIdentiqueOuvertOuNon419(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	registry419(t, u.files)
	tplFile419(t, u.files, "TEMPLATE_claude/.template-source.json", `{"tag":"v5.24.1"}`)
	openReady328(t, u)
	open := tplText419(card419(t, u))
	u.do(t, "alice", "detach", map[string]any{"path": p4})
	closed := tplText419(card419(t, u))
	if open != closed || !strings.Contains(open, "v5.24.1") {
		t.Errorf("indicateur : ouvert %q, non ouvert %q", open, closed)
	}
}

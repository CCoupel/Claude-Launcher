package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

// Étapes setup / on_start (#437, contracts/env-steps.md) : un élément est une chaîne (une ou plusieurs lignes) ou un objet { name, run }.
// Une étape = un seul shell. Une étape se réécrit sous sa forme d'origine (chaîne → chaîne, objet → objet, clés dans l'ordre name, run).

// stepNameMax : longueur d'un nom d'étape (P3).
const stepNameMax = 80

// Step : une étape de setup ou d'on_start.
type Step struct {
	Name string   // objet seulement : libellé obligatoire
	Run  []string // objet seulement : commandes, mises bout à bout avec \n
	Obj  bool     // forme objet
	Str  string   // forme chaîne
}

// StepStr : étape en forme chaîne.
func StepStr(s string) Step { return Step{Str: s} }

// StepObj : étape en forme objet.
func StepObj(name string, run ...string) Step {
	return Step{Name: name, Run: append([]string(nil), run...), Obj: true}
}

// StepsOf : étapes en forme chaîne.
func StepsOf(ss ...string) []Step {
	out := make([]Step, 0, len(ss))
	for _, s := range ss {
		out = append(out, StepStr(s))
	}
	return out
}

// Text : le texte exécuté par l'étape (un seul script).
func (s Step) Text() string {
	if s.Obj {
		return strings.Join(s.Run, "\n")
	}
	return s.Str
}

// Blank : le texte ne contient aucune commande (chaîne vide ou blanche : ignorée, comme avant).
func (s Step) Blank() bool { return strings.TrimSpace(s.Text()) == "" }

// Label : le nom d'une étape objet, sinon la première ligne non vide de son texte.
func (s Step) Label() string {
	if s.Obj {
		return stripCtl(s.Name)
	}
	for _, l := range strings.Split(s.Str, "\n") {
		if t := strings.TrimSpace(l); t != "" {
			return stripCtl(t)
		}
	}
	return ""
}

// stripCtl : retire les caractères de contrôle (C0, 0x7f, C1 0x80-0x9f et caractères invisibles/bidi) d'un libellé affiché (équivalent du tr -d '\000-\037' du script).
func stripCtl(t string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) || invisibleRune(r) {
			return -1
		}
		return r
	}, t)
}

// StepTexts : textes des étapes non blanches, dans l'ordre.
func StepTexts(steps []Step) []string {
	out := make([]string, 0, len(steps))
	for _, s := range steps {
		if !s.Blank() {
			out = append(out, s.Text())
		}
	}
	return out
}

// VisibleSteps : étapes non blanches, dans l'ordre (celles qui sont exécutées et comptées).
func VisibleSteps(steps []Step) []Step {
	out := make([]Step, 0, len(steps))
	for _, s := range steps {
		if !s.Blank() {
			out = append(out, s)
		}
	}
	return out
}

// StepsHasObj : au moins une étape en forme objet.
func StepsHasObj(steps []Step) bool {
	for _, s := range steps {
		if s.Obj {
			return true
		}
	}
	return false
}

// StepsFingerprintText : texte d'empreinte d'une liste d'étapes (contrat §6). Toutes des chaînes : le texte historique (chaînes jointes par \n, blanches comprises) ;
// au moins un objet : « cl.steps.v2 » puis <longueur>:<texte> par étape (le nom n'y entre pas ; les frontières, si).
func StepsFingerprintText(steps []Step) string {
	if !StepsHasObj(steps) {
		ss := make([]string, len(steps))
		for i, s := range steps {
			ss[i] = s.Str
		}
		return strings.Join(ss, "\n")
	}
	var b strings.Builder
	b.WriteString("cl.steps.v2")
	for _, s := range steps {
		if s.Blank() {
			continue
		}
		t := s.Text()
		fmt.Fprintf(&b, "%d:%s", len(t), t)
	}
	return b.String()
}

// StepsBytes : taille des textes des étapes joints par \n (mesure de maxSetupBytes, inchangée pour des chaînes).
func StepsBytes(steps []Step) int {
	n := 0
	for i, s := range steps {
		if i > 0 {
			n++
		}
		n += len(s.Text())
	}
	return n
}

// StepsFlatLines : une chaîne par ligne non vide du texte regroupé — forme transmise aux conteneurs dont le script de démarrage (cl.boot < 7) lit ligne par ligne.
func StepsFlatLines(steps []Step) []Step {
	var out []Step
	for _, l := range strings.Split(strings.Join(StepTexts(steps), "\n"), "\n") {
		if l != "" {
			out = append(out, StepStr(l))
		}
	}
	return out
}

// ── validation ────────────────────────────────────────────────────────────────────────────────

func stepErr(list string, i int, format string, a ...any) error {
	return fmt.Errorf("%s[%d] : %s", list, i, fmt.Sprintf(format, a...))
}

// Check : valide une étape objet (clé, nom, run) ; list et i nomment l'élément dans le message.
func (s Step) check(list string, i int) error {
	if !s.Obj {
		return nil
	}
	nm := strings.TrimSpace(s.Name)
	switch {
	case nm == "":
		return stepErr(list, i, "name obligatoire (non vide)")
	case len([]rune(s.Name)) > stepNameMax:
		return stepErr(list, i, "name de %d caractères au plus", stepNameMax)
	case strings.IndexFunc(s.Name, unicode.IsControl) >= 0:
		return stepErr(list, i, "name : caractère de contrôle refusé")
	case len(s.Run) == 0:
		return fmt.Errorf("%s[%d].run : liste de commandes attendue", list, i)
	}
	for _, c := range s.Run {
		if strings.TrimSpace(c) != "" {
			return nil
		}
	}
	return fmt.Errorf("%s[%d].run : aucune commande", list, i)
}

// CheckSteps : valide une liste d'étapes (nom de la liste : « setup » ou « on_start »).
func CheckSteps(list string, steps []Step) error {
	for i, s := range steps {
		if err := s.check(list, i); err != nil {
			return err
		}
	}
	return nil
}

// stepFromNode : lit un élément YAML (chaîne ou objet).
func stepFromNode(list string, i int, n *yaml.Node) (Step, error) {
	switch n.Kind {
	case yaml.ScalarNode:
		if n.Tag == "!!str" || n.Tag == "" {
			return StepStr(n.Value), nil
		}
	case yaml.MappingNode:
		st := Step{Obj: true}
		seenName, seenRun := false, false
		for k := 0; k+1 < len(n.Content); k += 2 {
			key, val := n.Content[k], n.Content[k+1]
			switch key.Value {
			case "name":
				if seenName {
					return Step{}, stepErr(list, i, "clé en double « name »")
				}
				seenName = true
				if val.Kind != yaml.ScalarNode || val.Tag != "!!str" {
					return Step{}, stepErr(list, i, "name : texte attendu")
				}
				st.Name = val.Value
			case "run":
				if seenRun {
					return Step{}, stepErr(list, i, "clé en double « run »")
				}
				seenRun = true
				if val.Kind != yaml.SequenceNode {
					return Step{}, fmt.Errorf("%s[%d].run : liste de commandes attendue", list, i)
				}
				st.Run = []string{}
				for _, c := range val.Content {
					if c.Kind != yaml.ScalarNode || c.Tag != "!!str" {
						return Step{}, fmt.Errorf("%s[%d].run : liste de commandes attendue", list, i)
					}
					st.Run = append(st.Run, c.Value)
				}
			default:
				return Step{}, stepErr(list, i, "clé inconnue « %s » (name, run)", key.Value)
			}
		}
		if !seenName {
			return Step{}, stepErr(list, i, "name obligatoire (non vide)")
		}
		if !seenRun {
			return Step{}, fmt.Errorf("%s[%d].run : liste de commandes attendue", list, i)
		}
		if err := st.check(list, i); err != nil {
			return Step{}, err
		}
		return st, nil
	}
	return Step{}, stepErr(list, i, "chaîne ou { name, run } attendu")
}

func stepsFromNode(list string, n *yaml.Node) ([]Step, error) {
	if n.Kind == yaml.ScalarNode && n.Tag == "!!null" { // « setup: » sans valeur : liste vide
		return nil, nil
	}
	if n.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("%s : liste attendue", list)
	}
	out := make([]Step, 0, len(n.Content))
	for i, c := range n.Content {
		s, err := stepFromNode(list, i, c)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// UnmarshalYAML : une étape lue seule ; les messages indexés (setup[i]) viennent de CheckStepsYAML, appelé avant par parseEnvFileP.
func (s *Step) UnmarshalYAML(n *yaml.Node) error {
	v, err := stepFromNode("étape", 0, n)
	if err != nil {
		return err
	}
	*s = v
	return nil
}

// MarshalYAML : forme d'origine (chaîne, ou objet name puis run).
func (s Step) MarshalYAML() (any, error) { return StepNode(s), nil }

// CheckStepsYAML : valide setup et on_start d'un document, refus nommés avec l'indice de l'étape.
func CheckStepsYAML(b []byte) error {
	var doc struct {
		Setup   yaml.Node `yaml:"setup"`
		OnStart yaml.Node `yaml:"on_start"`
	}
	if yaml.Unmarshal(b, &doc) != nil {
		return nil // la syntaxe est refusée par la lecture suivante
	}
	for _, c := range []struct {
		name string
		n    *yaml.Node
	}{{"setup", &doc.Setup}, {"on_start", &doc.OnStart}} {
		if c.n.Kind == 0 {
			continue
		}
		if _, err := stepsFromNode(c.name, c.n); err != nil {
			return err
		}
	}
	return nil
}

// StepNode : nœud YAML d'une étape sous sa forme d'origine.
func StepNode(s Step) *yaml.Node {
	if !s.Obj {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s.Str}
	}
	run := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, c := range s.Run {
		run.Content = append(run.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: c})
	}
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "name"}, {Kind: yaml.ScalarNode, Tag: "!!str", Value: s.Name},
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "run"}, run}}
}

func stepsNode(steps []Step) *yaml.Node {
	n := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, s := range steps {
		n.Content = append(n.Content, StepNode(s))
	}
	return n
}

// MarshalJSON : chaîne → chaîne JSON ; objet → { "name", "run" } dans cet ordre.
func (s Step) MarshalJSON() ([]byte, error) {
	if !s.Obj {
		return json.Marshal(s.Str)
	}
	run := s.Run
	if run == nil {
		run = []string{}
	}
	return json.Marshal(struct {
		Name string   `json:"name"`
		Run  []string `json:"run"`
	}{s.Name, run})
}

// UnmarshalJSON : chaîne ou objet { name, run } (clés exactes, refus nommés du contrat §2).
func (s *Step) UnmarshalJSON(b []byte) error {
	return s.unmarshalJSONAt("étape", 0, b)
}

func (s *Step) unmarshalJSONAt(list string, i int, b []byte) error {
	t := bytes.TrimSpace(b)
	if len(t) > 0 && t[0] == '"' {
		var str string
		if err := json.Unmarshal(t, &str); err != nil {
			return stepErr(list, i, "chaîne ou { name, run } attendu")
		}
		*s = StepStr(str)
		return nil
	}
	if len(t) == 0 || t[0] != '{' {
		return stepErr(list, i, "chaîne ou { name, run } attendu")
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(t, &m); err != nil {
		return stepErr(list, i, "chaîne ou { name, run } attendu")
	}
	st := Step{Obj: true}
	for k, v := range m {
		switch k {
		case "name":
			if json.Unmarshal(v, &st.Name) != nil {
				return stepErr(list, i, "name : texte attendu")
			}
		case "run":
			var run []string
			if json.Unmarshal(v, &run) != nil || run == nil {
				return fmt.Errorf("%s[%d].run : liste de commandes attendue", list, i)
			}
			st.Run = run
		default:
			return stepErr(list, i, "clé inconnue « %s » (name, run)", k)
		}
	}
	if _, ok := m["name"]; !ok {
		return stepErr(list, i, "name obligatoire (non vide)")
	}
	if _, ok := m["run"]; !ok {
		return fmt.Errorf("%s[%d].run : liste de commandes attendue", list, i)
	}
	if err := st.check(list, i); err != nil {
		return err
	}
	*s = st
	return nil
}

// ParseStepsJSON : tableau JSON d'étapes (valeur d'un « set » de setup ou d'on_start), validé.
func ParseStepsJSON(list string, b []byte) ([]Step, error) {
	var raw []json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil || raw == nil {
		return nil, fmt.Errorf("%s : liste attendue", list)
	}
	out := make([]Step, 0, len(raw))
	for i, r := range raw {
		var s Step
		if err := s.unmarshalJSONAt(list, i, r); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// stepPreview : texte d'une étape dans l'aperçu fusionné (§7) — le texte d'une chaîne d'une ligne ; sinon le libellé puis une ligne par commande, indentée de quatre espaces (le préfixe « - » est ajouté par l'appelant).
func stepPreview(s Step) string {
	t := s.Text()
	if !s.Obj && !strings.Contains(strings.Trim(t, "\n"), "\n") {
		return strings.TrimSpace(t)
	}
	var b strings.Builder
	b.WriteString(s.Label())
	for _, l := range strings.Split(t, "\n") {
		b.WriteString("\n    " + l)
	}
	return b.String()
}

// nzSteps : jamais nil (« setup »: [] et non null).
func nzSteps(l []Step) []Step {
	if l == nil {
		return []Step{}
	}
	return l
}

// OnStartStepScript : (#437) une étape on_start = un shell, dans le dossier du projet ($1), le texte en $2 ; bash -e -c si bash est dans le PATH, sinon sh -e -c.
const OnStartStepScript = `cd "$1" 2>/dev/null; if command -v bash >/dev/null 2>&1; then exec bash -e -c "$2" bash; fi; exec sh -e -c "$2" sh`

// StepExitSuffix : « (code N) » d'une étape en échec (code inconnu : le message de l'erreur, nettoyé).
func StepExitSuffix(err error) string {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return fmt.Sprintf(" (code %d)", ee.ExitCode())
	}
	return " : " + ScrubMessage(err.Error())
}

// SetupSteps et OnStartSteps : alias de []Step (lecture des listes setup et on_start).
type (
	SetupSteps   = []Step
	OnStartSteps = []Step
)

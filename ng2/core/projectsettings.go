package core

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// ── Réglages d'un projet (#148, LOT-3.2) ──────────────────────────────────
//
// Ce que la fenêtre Réglages montre et écrit pour UN projet : backend attribué,
// image, couleur, env.yaml du projet (modèle + écriture par yaml.v3 Node, comme
// backends.yaml) et l'environnement fusionné avec la provenance de chaque
// élément. Mêmes validations que le chargement réel (un seul code).

// PackagesConvertedNote : note affichée avec les entrées converties de packages_by_manager.
const PackagesConvertedNote = "converti depuis packages_by_manager (obsolète) — enregistrer écrit la forme unique"

// EnvModel : env.yaml du projet en modèle (clés absentes : listes vides).
type EnvModel struct {
	Image        string            `json:"image"`
	Packages     []string          `json:"packages"`
	PackagesNote string            `json:"packages_note"` // non vide : le fichier portait packages_by_manager (obsolète), converti dans « packages » — enregistrer écrit la forme unique
	Timeouts     map[string]int    `json:"timeouts"`      // délais du démarrage (conteneurs d'utilisateur) : clés présentes seulement
	Setup        []Step            `json:"setup"`
	Watch        []string          `json:"watch"`
	OnStart      []Step            `json:"on_start"`
	Local        []string          `json:"local"`
	Mounts       []MountModel      `json:"mounts"`
	Prefer       string            `json:"prefer"`
	Env          map[string]string `json:"env"` // variables du projet (#285) : NOM → valeur
}

// MountModel : un montage en plus ; RO absent = lecture seule par défaut.
type MountModel struct {
	Path string `json:"path"`
	RO   *bool  `json:"ro,omitempty"`
}

// ReadEnvModel : modèle d'un env.yaml (contenu vide : modèle vide).
func ReadEnvModel(content []byte) (EnvModel, error) {
	m := EnvModel{Packages: []string{}, Timeouts: map[string]int{}, Setup: []Step{}, Watch: []string{},
		OnStart: []Step{}, Local: []string{}, Mounts: []MountModel{}, Env: map[string]string{}}
	var e EnvSpec
	if err := CheckStepsYAML(content); err != nil {
		return m, fmt.Errorf("env.yaml : %w", err)
	}
	if err := yaml.Unmarshal(content, &e); err != nil {
		return m, fmt.Errorf("env.yaml : %w", err)
	}
	m.Image, m.Prefer = e.Image, e.Prefer
	if e.Setup != nil {
		m.Setup = e.Setup
	}
	if e.OnStart != nil {
		m.OnStart = e.OnStart
	}
	for _, p := range []struct {
		dst *[]string
		src []string
	}{{&m.Packages, e.Packages}, {&m.Watch, e.Watch}, {&m.Local, e.Local}} {
		if p.src != nil {
			*p.dst = p.src
		}
	}
	if pp, err := ParsePackages(e.Packages, e.PackagesByManager, PkgLoose); err == nil {
		m.Packages = append([]string{}, pp.Entries...)
		if pp.Converted {
			m.PackagesNote = PackagesConvertedNote
		}
	}
	for k, v := range e.Timeouts {
		m.Timeouts[k] = v
	}
	for _, mt := range e.Mounts {
		m.Mounts = append(m.Mounts, MountModel{Path: mt.Path, RO: mt.RO})
	}
	for k, v := range e.Env {
		m.Env[k] = v
	}
	return m, nil
}

// MergedLine : une ligne de l'aperçu fusionné ; From : template, launcher ou
// project pour un élément, vide pour une ligne d'intitulé.
type MergedLine struct {
	Text string `json:"text"`
	From string `json:"from"`
}

// MergedEnvLines : environnement fusionné du projet — env-template.yaml, env.yaml
// du launcher (étapes et paquets ajoutés à tous les conteneurs) et env.yaml du
// projet (projectContent : son texte, éventuellement modifié) — ligne par
// ligne avec la provenance de chaque élément. Même fusion que le démarrage d'un
// conteneur (withProject puis withLauncher) : listes réunies sans doublon (le
// premier qui porte l'élément le revendique), étapes du launcher, du template
// puis du projet, image et prefer du projet prioritaires, montages réunis par
// chemin.
func MergedEnvLines(proj string, projectContent []byte) ([]MergedLine, error) {
	var p, t, l EnvSpec
	if len(strings.TrimSpace(string(projectContent))) > 0 {
		var err error
		if p, err = parseEnvFile(projectContent, envFile); err != nil {
			return nil, err
		}
	}
	if tb, err := readEnvFileConf(envTemplatePath(proj), envTemplateFile); err == nil {
		var err error
		if t, err = parseEnvFile(tb, envTemplateFile); err != nil {
			return nil, err
		}
	}
	l, err := loadLauncherEnv()
	if err != nil {
		return nil, err
	}
	return mergedLines(p, t, l), nil
}

// MergedUserEnvLines : MergedEnvLines d'un projet d'UTILISATEUR — textes lus par exec ; common : l'environnement COMMUN de l'utilisateur (Mes paramètres › Conteneurs, users/<uid>/env.yaml : paquets, setup,
// on_start, délais), origine « common » ; jamais l'env.yaml du launcher de l'administrateur. Même fusion qu'à l'ouverture (commun → template → projet, #347).
func MergedUserEnvLines(projectContent, templateContent []byte, common EnvSpec) ([]MergedLine, error) {
	var p, t EnvSpec
	var err error
	if len(strings.TrimSpace(string(projectContent))) > 0 {
		if p, err = parseEnvFile(projectContent, envFile); err != nil {
			return nil, err
		}
	}
	if len(strings.TrimSpace(string(templateContent))) > 0 {
		if t, err = parseEnvFile(templateContent, envTemplateFile); err != nil {
			return nil, err
		}
	}
	return mergedLinesFrom(p, t, common, "common"), nil
}

func mergedLines(p, t, l EnvSpec) []MergedLine { return mergedLinesFrom(p, t, l, "launcher") }

// mergedLinesFrom : mergedLines ; lname : origine annoncée pour l'environnement de niveau « launcher » (« launcher » chez l'admin, « common » chez l'utilisateur).
func mergedLinesFrom(p, t, l EnvSpec, lname string) []MergedLine {
	var out []MergedLine
	add := func(text, from string) { out = append(out, MergedLine{text, from}) }

	switch {
	case p.Image != "":
		add("image: "+p.Image, "project")
	case t.Image != "":
		add("image: "+t.Image, "template")
	}
	if p.Prefer != "" {
		add("prefer: "+p.Prefer, "project")
	}
	type item struct{ text, from string }
	union3 := func(srcs ...[]item) []item {
		seen := map[string]bool{}
		var all []item
		for _, s := range srcs {
			for _, it := range s {
				if !seen[it.text] {
					seen[it.text] = true
					all = append(all, it)
				}
			}
		}
		return all
	}
	tag := func(from string, l []string) []item {
		var r []item
		for _, s := range l {
			r = append(r, item{s, from})
		}
		return r
	}
	list := func(name string, items []item) {
		if len(items) == 0 {
			return
		}
		add(name+":", "")
		for _, it := range items {
			for i, ln := range strings.Split(it.text, "\n") {
				if i == 0 {
					ln = "  - " + ln
				}
				add(ln, it.from)
			}
		}
	}
	list("packages", union3(tag(lname, l.Packages), tag("template", t.Packages), tag("project", p.Packages)))
	// étapes : jamais dédoublonnées, dans l'ordre d'exécution
	steps := func(name string, ls, ts, ps []Step) {
		var all []item
		for _, g := range []struct {
			from string
			ss   []Step
		}{{lname, ls}, {"template", ts}, {"project", ps}} {
			for _, s := range VisibleSteps(g.ss) {
				all = append(all, item{stepPreview(s), g.from})
			}
		}
		list(name, all)
	}
	steps("setup", l.Setup, t.Setup, p.Setup)
	steps("on_start", l.OnStart, t.OnStart, p.OnStart)
	// délais du démarrage (#328) : clé par clé, le plus spécifique l'emporte (projet > template > commun) ; origine de chaque valeur
	if lname == "common" && len(l.Timeouts)+len(t.Timeouts)+len(p.Timeouts) > 0 { // aperçu utilisateur seulement : ignoré pour les conteneurs de l'admin
		from := map[string]string{}
		val := map[string]int{}
		for _, src := range []struct {
			n string
			m EnvTimeouts
		}{{lname, l.Timeouts}, {"template", t.Timeouts}, {"project", p.Timeouts}} {
			for k, v := range src.m {
				from[k], val[k] = src.n, v
			}
		}
		keys := make([]string, 0, len(val))
		for k := range val {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		add("timeouts:", "")
		for _, k := range keys {
			add("  "+k+": "+strconv.Itoa(val[k]), from[k])
		}
	}
	list("watch", union3(tag("template", t.Watch), tag("project", p.Watch)))
	list("local", union3(tag("template", t.Local), tag("project", p.Local)))
	var mounts []item
	idx := map[string]int{}
	for _, src := range []struct {
		from string
		ms   []EnvMount
	}{{"template", t.Mounts}, {"project", p.Mounts}} {
		for _, m := range src.ms {
			txt := "{ path: " + m.Path
			if m.RO != nil {
				txt += ", ro: " + strconv.FormatBool(*m.RO)
			}
			txt += " }"
			if i, ok := idx[m.Path]; ok {
				if m.RO != nil {
					mounts[i] = item{txt, src.from} // le projet l'emporte
				}
				continue
			}
			idx[m.Path] = len(mounts)
			mounts = append(mounts, item{txt, src.from})
		}
	}
	list("mounts", mounts)
	if len(p.Env)+len(t.Env) > 0 { // variables : le projet l'emporte sur le template ; l'origine de chaque valeur est dite
		names := map[string]string{}
		for k := range t.Env {
			names[k] = "template"
		}
		for k := range p.Env {
			names[k] = "project"
		}
		keys := make([]string, 0, len(names))
		for k := range names {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		add("env:", "")
		for _, k := range keys {
			v := t.Env[k]
			if names[k] == "project" {
				v = p.Env[k]
			}
			add("  "+k+": "+v, names[k])
		}
	}
	return out
}

// ProjectSettings : ce que projectSettings rend (hors « open », connu de
// l'interface).
type ProjectSettings struct {
	Assigned bool     `json:"assigned"`
	Backend  string   `json:"backend"`
	Backends []string `json:"backends"`
	Image    string   `json:"image"`
	Images   []string `json:"images"`
	// ImageOutOfList : l'image du projet n'est plus dans la liste de l'utilisateur (retirée depuis) — montrée hors liste, refusée à l'ouverture (§7 bis) ;
	// ImageDefault : le défaut actuel de l'utilisateur, en regard (↺ pour s'y aligner : copié à la création, jamais propagé aux projets existants, PC1)
	ImageOutOfList bool     `json:"imageOutOfList,omitempty"`
	ImageDefault   string   `json:"imageDefault,omitempty"`
	Color          string   `json:"color"`
	ColorAuto      bool     `json:"colorAuto"`
	Palette        []string `json:"palette"`
	// organisation de la fenêtre du projet (#153) : effective, vraie tant que le projet suit LAYOUT_MODE
	Layout     string         `json:"layout"`
	LayoutAuto bool           `json:"layoutAuto"`
	Layouts    []LayoutChoice `json:"layouts"`
	// masquage des teammates inactifs du projet (#209) : choix du projet — auto | default | none
	HideIdle string `json:"hideIdle"`
	// modèle et effort de claude du projet (#451) : valeur de la liste ou « inherit » (suit le compte) ; effective : valeur retenue
	// au lancement et sa source (CLAUDE_OPTIONS > projet > settings.json > compte > none)
	Model        string          `json:"model"`
	Effort       string          `json:"effort"`
	Effective    *Launch         `json:"effective,omitempty"`
	Env          EnvModel        `json:"env"`
	EnvPath      string          `json:"envPath"`
	EnvMtime     string          `json:"envMtime"`
	EnvExists    bool            `json:"envExists"`
	TemplatePath string          `json:"templatePath"`
	HasTemplate  bool            `json:"hasTemplate"`
	Merged       []MergedLine    `json:"merged"`
	Problems     []ConfigProblem `json:"problems"`
}

// LayoutChoice : une organisation proposée dans les réglages d'un projet.
type LayoutChoice struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// LayoutChoices : organisations proposées (même liste pour tous les projets).
func LayoutChoices() []LayoutChoice {
	return []LayoutChoice{{ID: LayoutTop, Label: "Leader en haut"}, {ID: LayoutLeft, Label: "Leader à gauche"}}
}

// ReadProjectSettings : réglages du projet proj. changes (facultatif) : aperçu
// d'un env.yaml modifié, calculé sans rien écrire (modèle, aperçu fusionné et
// problèmes sont ceux du texte modifié).
func ReadProjectSettings(proj string, cfg Config, changes []ConfigChange) ProjectSettings {
	s := ProjectSettings{Problems: []ConfigProblem{}, Merged: []MergedLine{}, EnvPath: EnvPath(proj), TemplatePath: envTemplatePath(proj)}
	name := ReadAssignments()
	s.Backend, s.Assigned = name[proj]
	s.Backends = []string{}
	if _, refused := LocalRefusal(BackendConf{Name: "host", Type: "host"}); !refused {
		s.Backends = append(s.Backends, "host")
	}
	for _, b := range CtrBackends() {
		s.Backends = append(s.Backends, b.Name)
	}
	if e, err := LoadEnv(proj); err == nil {
		s.Image = e.Image
	}
	s.Images = append([]string(nil), BaseImages()...)
	if s.Image != "" {
		found := false
		for _, im := range s.Images {
			found = found || im == s.Image
		}
		if !found {
			s.Images = append([]string{s.Image}, s.Images...)
		}
	}
	base := filepath.Base(proj)
	_, explicit := cfg.ProjectColors[base]
	s.Color, s.ColorAuto = cfg.ProjectColor(base), !explicit
	_, explicitLayout := cfg.ProjectLayouts[base]
	s.Layout, s.LayoutAuto, s.Layouts = cfg.LayoutOf(base), !explicitLayout, LayoutChoices()
	s.HideIdle = cfg.HideIdleModeOf(base)
	if sj, err := os.ReadFile(filepath.Join(proj, ".claude", "settings.json")); err == nil || os.IsNotExist(err) {
		l := EffectiveLaunch(cfg, proj, sj, cfg.ClaudeOptions)
		s.Effective = &l
	}
	s.Model, s.Effort = cmp.Or(projectKeyed(cfg.ProjectModels, proj), DefaultInherit), cmp.Or(projectKeyed(cfg.ProjectEfforts, proj), DefaultInherit)
	s.Palette = cfg.Palette
	if s.Palette == nil {
		s.Palette = []string{}
	}
	s.HasTemplate = ConfExists(envTemplatePath(proj))
	var content []byte
	if b, err := readEnvFileConf(EnvPath(proj), envFile); err == nil {
		content = b
		s.EnvExists = true
		if st, err := os.Stat(ConfActualPath(EnvPath(proj))); err == nil {
			s.EnvMtime = st.ModTime().Format(time.RFC3339Nano)
		}
	}
	if len(changes) > 0 {
		if out, err := ApplyConfigChanges(ConfProjectEnv, content, changes); err != nil {
			s.Problems = append(s.Problems, ConfigProblem{Severity: SevError, Message: err.Error()})
		} else {
			content = out
		}
	}
	var err error
	if s.Env, err = ReadEnvModel(content); err != nil {
		s.Problems = append(s.Problems, ConfigProblem{Severity: SevError, Message: err.Error()})
	}
	if m, err := MergedEnvLines(proj, content); err == nil {
		s.Merged = m
	} else {
		s.Problems = append(s.Problems, ConfigProblem{Severity: SevError, Message: err.Error()})
	}
	if len(strings.TrimSpace(string(content))) > 0 || s.EnvExists {
		s.Problems = append(s.Problems, ValidateProjectEnv(proj, content)...)
	}
	return s
}

// ── Couleur du projet : PROJECT_COLORS de config.conf ─────────────────────

// Formes bash reconnues d'affectation de PROJECT_COLORS :
//   - un littéral de tableau, seul ou précédé de declare/typeset/local/export
//     (avec ses options, -A, -gA…) : « PROJECT_COLORS=(["a"]="1" …) », « += » compris ;
//   - une déclaration sans valeur (« declare -A PROJECT_COLORS ») ;
//   - des affectations d'éléments (« PROJECT_COLORS["a"]=1 », « PROJECT_COLORS[a]=1 »).
//
// Toute autre ligne qui cite PROJECT_COLORS (boucle, eval, unset…) n'est pas
// reconnue : SetProjectColor refuse plutôt que d'écrire à côté.
// SetProjectColor : config.conf (src) avec la couleur de name dans PROJECT_COLORS ;
// color vide : l'entrée est retirée (couleur automatique). Seule cette clé est
// touchée : voir setProjectArray.
func SetProjectColor(src, name, color string) (string, error) {
	if color != "" {
		if n, err := strconv.Atoi(color); err != nil || n < 0 || n > 255 || strconv.Itoa(n) != color {
			return "", fmt.Errorf("couleur « %s » : un indice de 0 à 255 est attendu", color)
		}
	}
	return setProjectArray(src, "PROJECT_COLORS", name, color)
}

// SetProjectLayout : config.conf (src) avec l'organisation de name dans PROJECT_LAYOUTS (top | left) ;
// layout vide : l'entrée est retirée (le projet suit LAYOUT_MODE). Mêmes garanties que SetProjectColor.
func SetProjectLayout(src, name, layout string) (string, error) {
	if layout != "" && !ValidLayout(layout) {
		return "", fmt.Errorf("organisation « %s » : top ou left attendu", layout)
	}
	return setProjectArray(src, "PROJECT_LAYOUTS", name, layout)
}

// SetProjectHideIdle : config.conf (src) avec le masquage de name dans PROJECT_HIDE_IDLE (auto | none) ; mode vide ou
// « default » : l'entrée est retirée (le projet suit TEAM_HIDE_IDLE_ENABLED). Mêmes garanties que SetProjectLayout. #209
func SetProjectHideIdle(src, name, mode string) (string, error) {
	if mode == HideIdleDefault {
		mode = ""
	}
	if mode != "" && !ValidHideIdle(mode) {
		return "", fmt.Errorf("masquage « %s » : auto, none ou default attendu", mode)
	}
	return setProjectArray(src, "PROJECT_HIDE_IDLE", name, mode)
}

// SetProjectModel : config.conf (src) avec le modèle de name dans PROJECT_MODELS (valeur de Models) ; "inherit" ou vide : l'entrée est
// retirée (le projet suit le compte). Valeur hors liste : refus avant toute écriture. #451
func SetProjectModel(src, name, model string) (string, error) {
	if model == DefaultInherit {
		model = ""
	}
	if model != "" && model != LaunchDefault && validLaunchValue(Models, model) == "" {
		return "", fmt.Errorf("modèle « %s » : %s, default ou inherit attendu", model, strings.Join(Models, ", "))
	}
	return setProjectArray(src, "PROJECT_MODELS", name, model)
}

// SetProjectEffort : SetProjectModel pour l'effort (PROJECT_EFFORTS, valeur de Efforts). #451
func SetProjectEffort(src, name, effort string) (string, error) {
	if effort == DefaultInherit {
		effort = ""
	}
	if effort != "" && effort != LaunchDefault && validLaunchValue(Efforts, effort) == "" {
		return "", fmt.Errorf("effort « %s » : %s, default ou inherit attendu", effort, strings.Join(Efforts, ", "))
	}
	return setProjectArray(src, "PROJECT_EFFORTS", name, effort)
}

// DefaultInherit : valeur de projectApply « model » / « effort » qui retire la surcharge du projet (hérite du compte).
const DefaultInherit = "inherit"

// setProjectArray : config.conf (src) avec la valeur de name dans le tableau associatif array
// (PROJECT_COLORS, PROJECT_LAYOUTS) ; value vide : l'entrée est retirée. Seule cette clé est
// touchée : le reste du fichier, commentaires compris, et les couleurs des autres
// projets sont conservés, quelle que soit la forme bash (littéral de tableau,
// affectations d'éléments, déclaration seule). Forme non reconnue : erreur,
// jamais une seconde déclaration qui écraserait le tableau. Aucune mention de
// PROJECT_COLORS : une déclaration est ajoutée en fin de fichier.
func setProjectArray(src, array, name, color string) (string, error) {
	if name == "" || strings.ContainsAny(name, "\"'\\$`\n\r") {
		return "", fmt.Errorf("nom de projet « %s » non utilisable comme clé de %s", name, array)
	}
	q := regexp.QuoteMeta(array)
	colorsLiteral := regexp.MustCompile(`(?m)^[ \t]*(?:(?:declare|typeset|local|export|readonly)[ \t]+(?:-[A-Za-z]+[ \t]+)*)?` + q + `\+?=\(`)
	colorsDeclare := regexp.MustCompile(`^[ \t]*(?:declare|typeset|local)[ \t]+(?:-[A-Za-z]+[ \t]+)+` + q + `[ \t]*(?:#.*)?$`)
	colorsElement := regexp.MustCompile(`^[ \t]*` + q + `\[[^\]]+\]\+?=`)
	errForm := fmt.Errorf("%s est écrit dans config.conf d'une façon que l'interface ne sait pas modifier (boucle, eval, unset…) : modifier le fichier à la main", array)
	entry := `["` + name + `"]="` + color + `"`
	nameRe := `\[[ \t]*["']?` + regexp.QuoteMeta(name) + `["']?[ \t]*\]`
	valRe := `(?:"[^"]*"|'[^']*'|[^\s)#]*)`

	// 1. littéraux de tableau : étendues [open, end[ (entre « ( » et « ) »)
	type span struct{ start, open, end int }
	var blocks []span
	for _, loc := range colorsLiteral.FindAllStringIndex(src, -1) {
		end := loc[1]
		closed := false
		for inQ := byte(0); end < len(src) && !closed; end++ {
			c := src[end]
			switch {
			case inQ != 0:
				if c == inQ {
					inQ = 0
				}
			case c == '"' || c == '\'':
				inQ = c
			case c == '#':
				for end < len(src) && src[end] != '\n' {
					end++
				}
				end--
			case c == ')':
				closed = true
				end--
			}
		}
		if !closed {
			return "", fmt.Errorf("%s : parenthèse fermante introuvable", array)
		}
		blocks = append(blocks, span{loc[0], loc[1], end})
	}
	inBlock := func(pos int) bool {
		for _, b := range blocks {
			if pos >= b.start && pos <= b.end {
				return true
			}
		}
		return false
	}
	// 2. lignes hors littéral : déclaration seule, éléments, ou forme inconnue
	var declEnd []int // fin des lignes de déclaration / d'élément (pour l'insertion)
	type elemLine struct{ start, end int }
	var elems []elemLine
	for pos := 0; pos < len(src); {
		le := strings.IndexByte(src[pos:], '\n')
		next := len(src)
		if le >= 0 {
			next = pos + le + 1
		} else {
			le = len(src) - pos
		}
		line := src[pos : pos+le]
		code := strings.TrimLeft(line, " \t")
		if code != "" && !strings.HasPrefix(code, "#") && strings.Contains(code, array) && !inBlock(pos+len(line)-len(code)) {
			switch {
			case colorsDeclare.MatchString(line):
				declEnd = append(declEnd, next)
			case colorsElement.MatchString(line):
				declEnd = append(declEnd, next)
				elems = append(elems, elemLine{pos, next})
			default:
				return "", errForm
			}
		}
		pos = next
	}
	// 3. l'entrée existe-t-elle ? toutes ses occurrences sont mises à jour (la dernière gagne en bash)
	found := false
	var edits []struct {
		from, to int
		with     string
	}
	for _, b := range blocks {
		blk := src[b.open:b.end]
		re := regexp.MustCompile(nameRe + `[ \t]*=[ \t]*` + valRe)
		for _, m := range re.FindAllStringIndex(blk, -1) {
			found = true
			from, to, with := b.open+m[0], b.open+m[1], entry
			if color == "" { // retrait : la ligne entière si l'entrée y est seule
				with = ""
				ls := strings.LastIndex(src[:from], "\n") + 1
				le := strings.IndexByte(src[to:], '\n')
				if le >= 0 && strings.TrimSpace(src[ls:from]) == "" && strings.TrimSpace(src[to:to+le]) == "" {
					from, to = ls, to+le+1
				}
			}
			edits = append(edits, struct {
				from, to int
				with     string
			}{from, to, with})
		}
	}
	for _, e := range elems {
		line := src[e.start:e.end]
		re := regexp.MustCompile(`^([ \t]*` + q + `)` + nameRe + `(\+?=[ \t]*)` + valRe)
		if m := re.FindStringSubmatchIndex(line); m != nil {
			found = true
			if color == "" {
				edits = append(edits, struct {
					from, to int
					with     string
				}{e.start, e.end, ""})
			} else {
				edits = append(edits, struct {
					from, to int
					with     string
				}{e.start + m[3], e.start + m[1], `["` + name + `"]` + line[m[4]:m[5]] + `"` + color + `"`})
			}
		}
	}
	apply := func() string {
		sort.Slice(edits, func(i, j int) bool { return edits[i].from > edits[j].from })
		out := src
		for _, e := range edits {
			out = out[:e.from] + e.with + out[e.to:]
		}
		return out
	}
	if found {
		return apply(), nil
	}
	if color == "" {
		return src, nil
	}
	// 4. entrée absente : dans le dernier littéral, sinon après la dernière
	//    déclaration / affectation d'élément, sinon nouvelle déclaration
	if n := len(blocks); n > 0 {
		b := blocks[n-1]
		blk := src[b.open:b.end]
		switch {
		case strings.Contains(blk, "\n"):
			ls := strings.LastIndex(blk, "\n") + 1
			if strings.TrimSpace(blk[ls:]) == "" {
				return src[:b.open+ls] + "  " + entry + "\n" + src[b.open+ls:], nil
			}
			return src[:b.end] + "\n  " + entry + "\n" + src[b.end:], nil
		case strings.TrimSpace(blk) == "":
			return src[:b.open] + blk + entry + src[b.end:], nil
		}
		return src[:b.end] + " " + entry + src[b.end:], nil
	}
	if n := len(declEnd); n > 0 {
		at := declEnd[0]
		for _, d := range declEnd {
			at = max(at, d)
		}
		line := array + `["` + name + `"]="` + color + `"`
		if at > 0 && src[at-1] != '\n' {
			return src + "\n" + line + "\n", nil
		}
		return src[:at] + line + "\n" + src[at:], nil
	}
	if src != "" && !strings.HasSuffix(src, "\n") {
		src += "\n"
	}
	return src + "declare -A " + array + "=(\n  " + entry + "\n)\n", nil
}

// ApplyProjectConfAll : ApplyProjectConf avec le masquage des teammates inactifs (hide : auto | none | default ; nil : inchangé).
func ApplyProjectConfAll(name string, color, layout, hide *string) ([]ConfigProblem, error) {
	return ApplyProjectConfLaunch(name, color, layout, hide, nil, nil)
}

// ApplyProjectConfLaunch : ApplyProjectConfAll avec le modèle et l'effort du projet (model, effort : valeur de la liste ou inherit ; nil : inchangé). #451
func ApplyProjectConfLaunch(name string, color, layout, hide, model, effort *string) ([]ConfigProblem, error) {
	var ps []ConfigProblem
	err := WithinShare(ShareWriteTimeoutNow(), func() (e error) {
		ps, e = applyProjectConfAll(name, color, layout, hide, model, effort)
		return e
	})
	if IsShareTimeout(err) {
		return nil, err
	}
	return ps, err
}

func applyProjectConfAll(name string, color, layout, hide, model, effort *string) ([]ConfigProblem, error) {
	path := ConfigPath()
	src, expected := defaultConfig, time.Time{}
	if b, err := os.ReadFile(path); err == nil {
		src = string(b)
		if st, err := os.Stat(path); err == nil {
			expected = st.ModTime()
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	out, err := src, error(nil)
	if color != nil {
		if out, err = SetProjectColor(out, name, *color); err != nil {
			return nil, err
		}
	}
	if layout != nil {
		if out, err = SetProjectLayout(out, name, *layout); err != nil {
			return nil, err
		}
	}
	if hide != nil {
		if out, err = SetProjectHideIdle(out, name, *hide); err != nil {
			return nil, err
		}
	}
	if model != nil {
		if out, err = SetProjectModel(out, name, *model); err != nil {
			return nil, err
		}
	}
	if effort != nil {
		if out, err = SetProjectEffort(out, name, *effort); err != nil {
			return nil, err
		}
	}
	if out == src && !expected.IsZero() {
		return nil, nil
	}
	return SaveConfig(ConfConf, path, []byte(out), expected)
}

// ── Application des réglages d'un projet ──────────────────────────────────

// ProjectChange : ce que projectApply demande ; chaque partie est facultative.
type ProjectChange struct {
	Backend *string // « host » : sur l'hôte
	Image   *string
	Color   *string // vide : couleur automatique
	Layout  *string // top | left ; vide : retire l'entrée (le projet suit LAYOUT_MODE) ; nil : inchangé
	// HideIdle : auto | none écrit l'entrée de PROJECT_HIDE_IDLE ; default (ou vide) la retire ; nil : inchangé (#209)
	HideIdle *string
	// Model, Effort : valeur de la liste fermée écrite dans PROJECT_MODELS / PROJECT_EFFORTS ; inherit retire l'entrée (hérite du
	// compte) ; nil : inchangé (#451). Permis sur un projet ouvert : pris en compte au prochain lancement.
	Model, Effort *string
	Env           *EnvChange
	// EnvGuard : refus d'écrire l'environnement du projet (env.yaml, backend, image) — "" : permis. Appelé avant toute
	// écriture ET revérifié juste avant chacune (le projet a pu s'ouvrir entre-temps). Nil : seul « ouvert ici » (open) compte.
	EnvGuard func() []string `json:"-"`
	// EnvRecheck : revérification RAPIDE (état mémorisé, sans moteur) juste avant chaque écriture, sous verrou ; nil : seul
	// « ouvert ici » (open). EnvGuard, lui, n'est évalué qu'UNE fois, avant toute écriture.
	EnvRecheck func() []string `json:"-"`
}

// UnverifiablePrefix : début de la réponse d'une vérification (propriétaire, conteneur) qui n'a pas pu se faire — backend
// injoignable ou délai dépassé. Pour l'env.yaml ce n'est PAS un refus (avertissement) ; pour un déplacement, si.
const UnverifiablePrefix = "backend injoignable"

// EnvWarnUnknown : avertissement rendu quand l'état du conteneur n'a pu être vérifié (écriture quand même permise).
const EnvWarnUnknown = "état du conteneur inconnu (backend injoignable) : s'appliquera à la prochaine ouverture"

// EnvEditCheck : blockers CERTAINS (ouvert ici, autre launcher confirmé, conteneur / pod actif confirmé) qui interdisent de
// modifier l'environnement du projet, et avertissements (vérification impossible : backend injoignable). Mêmes sources que le
// déplacement, sauf « déplacement inachevé ». Le flux d'approbation d'un dépôt cloné (#215) n'en dépend pas.
func EnvEditCheck(env MoveEnv, path string) (blockers, warns []string) {
	if env.OpenHere != nil && env.OpenHere(path) {
		blockers = append(blockers, "projet ouvert dans ce launcher")
	}
	foreign := ForeignOwnerChecked
	if env.Foreign != nil {
		foreign = env.Foreign
	}
	run := runningCtr
	if env.Running != nil {
		run = env.Running
	}
	// propriétaire et conteneur interrogés EN PARALLÈLE : la durée est celle du plus lent (bornée par l'appelant), pas la somme
	var who, what string
	done := make(chan struct{})
	go func() { what = run(path); close(done) }()
	who = foreign(path)
	<-done
	if strings.HasPrefix(who, UnverifiablePrefix) {
		warns = append(warns, EnvWarnUnknown)
	} else if who != "" {
		blockers = append(blockers, "projet ouvert par un autre launcher ("+who+")")
	}
	if strings.HasPrefix(what, UnverifiablePrefix) {
		if len(warns) == 0 {
			warns = append(warns, EnvWarnUnknown)
		}
	} else if what != "" {
		blockers = append(blockers, "conteneur ou pod en cours d'exécution ("+what+")")
	}
	return blockers, warns
}

// EnvBlockUnknown : blocker d'un changement de BACKEND ou d'IMAGE quand l'état du conteneur n'a pu être vérifié (moteur
// injoignable, échec rapide ou délai) : fail-closed — recréer un conteneur qu'on ne voit pas serait destructif. L'env.yaml
// seul, lui, est écrit avec un avertissement (EnvWarnUnknown).
const EnvBlockUnknown = UnverifiablePrefix + " : état du conteneur non vérifiable"

// EnvExecBlockers : blockers d'un changement de backend / d'image (F2, projectApply backend|image) = ceux de l'env.yaml
// PLUS « non vérifiable » (fail-closed).
func EnvExecBlockers(env MoveEnv, path string) []string {
	b, w := EnvEditCheck(env, path)
	if len(w) > 0 {
		b = append(b, EnvBlockUnknown)
	}
	return b
}

// EnvExecRefusal : "" si le backend / l'image du projet peut être changé, sinon la raison.
func EnvExecRefusal(env MoveEnv, path string) string {
	return EnvEditMessage(EnvExecBlockers(env, path))
}

// EnvEditBlockers : les blockers certains de EnvEditCheck.
func EnvEditBlockers(env MoveEnv, path string) []string {
	b, _ := EnvEditCheck(env, path)
	return b
}

// EnvEditMessage : message de refus — la première raison, puis la consigne.
func EnvEditMessage(blockers []string) string {
	if len(blockers) == 0 {
		return ""
	}
	if strings.HasPrefix(blockers[0], UnverifiablePrefix) { // pas un projet à fermer : un moteur à retrouver
		return blockers[0] + " — réessayer quand le backend répond"
	}
	return blockers[0] + " — fermez le projet pour modifier son environnement"
}

// EnvChange : changements de l'env.yaml du projet, avec la date d'ouverture.
type EnvChange struct {
	MTime   string
	Changes []ConfigChange
}

// EnvResult : issue de l'écriture de l'env.yaml (comme configSave).
type EnvResult struct {
	Saved    bool            `json:"saved,omitempty"`
	Invalid  bool            `json:"invalid,omitempty"`
	Conflict bool            `json:"conflict,omitempty"`
	Problems []ConfigProblem `json:"problems,omitempty"`
	MTime    string          `json:"mtime,omitempty"`
}

// ProjectResult : résultat de ApplyProjectSettings.
type ProjectResult struct {
	OK       bool       `json:"ok"`
	Msg      string     `json:"msg,omitempty"`
	Note     string     `json:"note,omitempty"`
	Env      *EnvResult `json:"env,omitempty"`        // présent aussi sur un échec POSTÉRIEUR à son écriture (résultat partiel)
	Color    bool       `json:"colorSaved,omitempty"` // config.conf écrite (relue à chaud côté interface)
	Field    string     `json:"field,omitempty"`      // « env » : écriture de l'environnement refusée (projet ou conteneur actif)
	Blockers []string   `json:"blockers,omitempty"`   // avec Field « env » : les raisons du refus
	Timeout  bool       `json:"timeout,omitempty"`    // config.conf non écrite dans SHARE_WRITE_TIMEOUT (partage injoignable, #220)
}

// ApplyProjectSettings applique les parties demandées. open : le projet est
// ouvert (backend et image refusés, comme F2). Ordre : contrôles sans écriture,
// puis env.yaml (un échec arrête tout), puis couleur, puis backend et image.
func ApplyProjectSettings(proj string, open bool, in ProjectChange) ProjectResult {
	fail := func(f string, a ...any) ProjectResult { return ProjectResult{Msg: fmt.Sprintf(f, a...)} }
	// 1. contrôles
	backend, image := "", ""
	if in.Backend != nil || in.Image != nil {
		if open {
			r := ProjectResult{Field: "env", Blockers: []string{"projet ouvert dans ce launcher"}} // même refus que l'env.yaml
			r.Msg = EnvEditMessage(r.Blockers)
			return r
		}
		if in.Backend == nil {
			cur, ok := ReadAssignments()[proj]
			if !ok || cur == "host" {
				return fail("backend à choisir avec l'image")
			}
			backend = cur
		} else {
			backend = *in.Backend
		}
		if backend != "host" {
			if _, ok := FindBackend(backend); !ok {
				return fail("backend « %s » inconnu (backends.yaml)", backend)
			}
			if b, _ := FindBackend(backend); b.Type == "host" {
				backend = "host"
			} else if _, ok := EngineOf(b); !ok {
				return fail("backend « %s » sans conteneurs", backend)
			}
		}
		if backend != "host" {
			if in.Image != nil {
				image = *in.Image
			} else if e, err := LoadEnv(proj); err == nil {
				image = e.Image
			}
			if strings.TrimSpace(image) == "" {
				return fail("image de base à choisir pour un backend conteneur")
			}
		}
	}
	if in.Color != nil {
		if _, err := SetProjectColor("", filepath.Base(proj), *in.Color); err != nil {
			return fail("%v", err)
		}
	}
	if in.Layout != nil {
		if _, err := SetProjectLayout("", filepath.Base(proj), *in.Layout); err != nil {
			return fail("%v", err)
		}
	}
	if in.HideIdle != nil {
		if _, err := SetProjectHideIdle("", filepath.Base(proj), *in.HideIdle); err != nil {
			return fail("%v", err)
		}
	}
	if in.Model != nil {
		if _, err := SetProjectModel("", filepath.Base(proj), *in.Model); err != nil {
			return fail("%v", err)
		}
	}
	if in.Effort != nil {
		if _, err := SetProjectEffort("", filepath.Base(proj), *in.Effort); err != nil {
			return fail("%v", err)
		}
	}
	// l'environnement (env.yaml, backend, image) n'est modifié ni projet ouvert ni conteneur actif (ici ou ailleurs)
	envWrite := (in.Env != nil && len(in.Env.Changes) > 0) || in.Backend != nil || in.Image != nil
	openOnly := func() []string {
		if open { // seul « ouvert ici » est connu ici (pas d'accès aux moteurs depuis cette fonction)
			return []string{"projet ouvert dans ce launcher"}
		}
		return nil
	}
	envBlockers := func() []string { // contrôle complet, une seule fois
		if !envWrite {
			return nil
		}
		if in.EnvGuard != nil {
			return in.EnvGuard()
		}
		return openOnly()
	}
	envRecheck := func() []string { // revérification rapide avant chaque écriture
		if !envWrite {
			return nil
		}
		if in.EnvRecheck != nil {
			return in.EnvRecheck()
		}
		return openOnly()
	}
	envRefused := func(b []string) ProjectResult {
		return ProjectResult{Msg: EnvEditMessage(b), Field: "env", Blockers: b}
	}
	if b := envBlockers(); len(b) > 0 {
		return envRefused(b)
	}
	res := ProjectResult{OK: true}
	// 2. env.yaml du projet — l'image demandée y entre par les mêmes changements :
	//    une seule écriture du fichier
	if in.Env != nil && len(in.Env.Changes) > 0 {
		if backend != "" && backend != "host" && image != "" {
			in.Env.Changes = append(append([]ConfigChange(nil), in.Env.Changes...), ConfigChange{Op: "set", At: []string{"image"}, Value: image})
		}
		var expected time.Time
		if in.Env.MTime != "" {
			t, err := time.Parse(time.RFC3339Nano, in.Env.MTime)
			if err != nil {
				return fail("date d'ouverture invalide : %v", err)
			}
			expected = t
		}
		var content []byte
		if b, err := readEnvFileConf(EnvPath(proj), envFile); err == nil {
			content = b
		}
		out, err := ApplyConfigChanges(ConfProjectEnv, content, in.Env.Changes)
		if err != nil {
			return ProjectResult{Env: &EnvResult{Invalid: true, Problems: []ConfigProblem{{Severity: SevError, Message: err.Error()}}}}
		}
		ps, err := SaveConfigGuarded(ConfProjectEnv, EnvPath(proj), out, expected, nil, envRecheck) // revérifiée sous verrou
		var locked *EnvLockedError
		switch {
		case errors.As(err, &locked):
			return envRefused(locked.Blockers)
		case err == ErrConfigConflict:
			cur := ""
			if st, e := os.Stat(ConfActualPath(EnvPath(proj))); e == nil {
				cur = st.ModTime().Format(time.RFC3339Nano)
			}
			return ProjectResult{Env: &EnvResult{Conflict: true, MTime: cur, Problems: ps}}
		case err == ErrConfigInvalid:
			return ProjectResult{Env: &EnvResult{Invalid: true, Problems: ps}}
		case err != nil:
			return fail("env.yaml : %v", err)
		}
		er := &EnvResult{Saved: true, Problems: ps}
		if st, e := os.Stat(ConfActualPath(EnvPath(proj))); e == nil {
			er.MTime = st.ModTime().Format(time.RFC3339Nano)
		}
		res.Env, res.Note = er, "pris en compte à la prochaine ouverture du projet (bootstrap du conteneur)"
	}
	// 3. couleur et organisation : un seul enregistrement de config.conf
	if in.Color != nil || in.Layout != nil || in.HideIdle != nil || in.Model != nil || in.Effort != nil {
		if _, err := ApplyProjectConfLaunch(filepath.Base(proj), in.Color, in.Layout, in.HideIdle, in.Model, in.Effort); err != nil {
			// partiel : l'env.yaml est déjà écrit, l'interface doit en connaître le résultat
			res.OK, res.Msg = false, "config.conf : "+err.Error()
			if IsShareTimeout(err) {
				res.Timeout, res.Msg = true, err.Error()
			}
			if err == ErrConfigInvalid || err == ErrConfigConflict {
				res.Msg += " — réessayer, ou éditer config.conf à la main"
			}
			return res
		}
		res.Color = true
	}
	// 4. backend et image
	if in.Backend != nil || in.Image != nil {
		if b := envRecheck(); len(b) > 0 { // revérifié à l'écriture
			r := envRefused(b)
			r.Env, r.Color = res.Env, res.Color
			return r
		}
		var err error
		if backend == "host" {
			err = ApplyExec(proj, "", "")
		} else {
			err = ApplyExec(proj, image, backend)
		}
		if err != nil {
			res.OK, res.Msg = false, err.Error() // partiel : env.yaml et couleur déjà écrits
			return res
		}
	}
	return res
}

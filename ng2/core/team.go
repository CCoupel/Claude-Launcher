package core

import (
	"cmp"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Composition de la team d'un projet, pour la vue « ◈ État » : les teammates du
// registre du template (project-config.json → agents.registry[], instances
// agents.generic[]), la version de leur copie, la présence d'un compagnon,
// leur modèle et effort, et la version de claude des teammates lancés.

type Teammate struct {
	Name, Tag     string
	Companion     bool
	Model, Effort string // valeur résolue : compagnon > template (#250, P3 : plus le modèle réel du spawn)
	Claude        string // version de claude si lancé
	Count         int    // instances lancées
	RunModel      string // modèle réel d'un teammate lancé (config.json de la team) ; "" si inconnu

	// réglage modèle / effort depuis la carte (#250)
	CompFile              string // compagnon à écrire, relatif à .claude/agents ("generic.<nom>.md" pour une instance)
	ModelSrc, EffortSrc   string // "companion" (clé présente dans le compagnon) ou "template"
	TplModel, TplEffort   string // référence : template (instance : generic.md s'il fixe la clé)
	CompModel, CompEffort string // valeurs explicites du compagnon ("" si clé absente)
	Editable              bool   // le template porte model: ou effort:
}

// frontKeys : model/effort du frontmatter d'un fichier d'agent.
func frontKeys(path string) (model, effort string) {
	b, err := readFileRetry(path)
	if err != nil {
		return "", ""
	}
	return frontKeysOf(b)
}

// frontKeysOf : model/effort du frontmatter d'un fichier d'agent déjà lu.
func frontKeysOf(b []byte) (model, effort string) {
	lines := strings.Split(string(b), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return "", ""
	}
	for _, l := range lines[1:] {
		l = strings.TrimSpace(l)
		if l == "---" {
			break
		}
		k, v, ok := strings.Cut(l, ":")
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		switch {
		case !ok:
		case k == "model":
			model = v
		case k == "effort":
			effort = v
		}
	}
	return model, effort
}

var ClaudeVerRe = regexp.MustCompile(`^\d+\.\d+\.\d+`)

// ReadTeammates : teammates déclarés par le template dans le projet. Sans
// registre (projet antérieur), les copies *.template.md, au tag du projet.
func ReadTeammates(proj string) []Teammate {
	return teammatesFrom(localAgentSrc{proj})
}

// agentSrc : où lire le registre et les fichiers d'agents d'un projet — le disque (admin natif) ou l'interface fichiers (compagnon, adaptateur local).
type agentSrc interface {
	file(rel string) ([]byte, bool) // contenu de <projet>/<rel>, absent : (nil, false)
	names() []string                // noms des fichiers *.template.md de .claude/agents (repli sans registre)
	tag() string                    // version du template du projet (repli sans registre)
}

type localAgentSrc struct{ proj string }

func (l localAgentSrc) file(rel string) ([]byte, bool) {
	b, err := readFileRetry(filepath.Join(l.proj, filepath.FromSlash(rel)))
	return b, err == nil
}

func (l localAgentSrc) names() []string {
	files, _ := filepath.Glob(filepath.Join(l.proj, ".claude", "agents", "*.template.md"))
	var out []string
	for _, f := range files {
		out = append(out, strings.TrimSuffix(filepath.Base(f), ".template.md"))
	}
	return out
}

func (l localAgentSrc) tag() string { return TemplateTag(l.proj) }

// leaderTeammate : le leader (teamleader) quand le registre du projet ne le déclare pas : réglable, sans template (compagnon teamleader.md créé à la volée).
func leaderTeammate() Teammate {
	return Teammate{Name: teamleaderAgent, CompFile: teamleaderAgent + ".md", Editable: true, ModelSrc: "template", EffortSrc: "template"}
}

// notTeammate : entrées du registre qui ne sont pas des teammates (jamais réglables depuis la carte TEAM).
var notTeammate = map[string]bool{"cdp": true}

// teammatesFrom : le registre du projet lu par src (une seule logique, quel que soit le support).
func teammatesFrom(src agentSrc) []Teammate {
	const agents = ".claude/agents/"
	has := func(f string) bool {
		b, ok := src.file(agents + f)
		return ok && len(b) > 0
	}
	keys := func(f string) (string, string) {
		if b, ok := src.file(agents + f); ok {
			return frontKeysOf(b)
		}
		return "", ""
	}
	var cfg struct {
		Agents struct {
			Registry []struct{ Name, Tag string } `json:"registry"`
			Generic  []struct{ Name string }      `json:"generic"`
		} `json:"agents"`
	}
	if b, ok := src.file(".claude/project-config.json"); ok {
		_ = json.Unmarshal(b, &cfg)
	}
	// mk : le compagnon (ou la spécification d'instance) prime sur le template
	// instance générique : generic.template.md, puis generic.md (commun aux instances, repli), puis generic.<nom>.md
	mk := func(name, tag, tpl, comp string) Teammate {
		t := Teammate{Name: name, Tag: tag, Companion: has(comp), CompFile: comp}
		t.TplModel, t.TplEffort = keys(tpl + ".template.md")
		t.Editable = !notTeammate[name] // tout agent du registre est réglable, même sans template : le compagnon est créé à la volée (frontmatter model:/effort:)
		if comp != tpl+".md" {          // instance : generic.md sert de référence
			if m, e := keys(tpl + ".md"); m != "" || e != "" {
				t.TplModel, t.TplEffort = cmp.Or(m, t.TplModel), cmp.Or(e, t.TplEffort)
			}
			t.Companion = t.Companion || has(tpl+".md")
		}
		t.CompModel, t.CompEffort = keys(comp)
		t.Model, t.Effort = cmp.Or(t.CompModel, t.TplModel), cmp.Or(t.CompEffort, t.TplEffort)
		t.ModelSrc, t.EffortSrc = "template", "template"
		if t.CompModel != "" {
			t.ModelSrc = "companion"
		}
		if t.CompEffort != "" {
			t.EffortSrc = "companion"
		}
		return t
	}
	var out []Teammate
	for _, r := range cfg.Agents.Registry {
		if r.Name == "generic" && len(cfg.Agents.Generic) > 0 {
			for _, g := range cfg.Agents.Generic {
				out = append(out, mk(g.Name, r.Tag, "generic", "generic."+g.Name+".md"))
			}
			continue
		}
		out = append(out, mk(r.Name, r.Tag, r.Name, r.Name+".md"))
	}
	if len(out) > 0 {
		return out
	}
	tag := src.tag()
	for _, n := range src.names() {
		out = append(out, mk(n, tag, n, n+".md"))
	}
	return out
}

// teamMembers : pane tmux → membre de la team, pour la team du projet dont un
// pane est vivant (la plus récente si plusieurs).
func teamMembers(proj string, live map[string]bool) map[string]TeamMember {
	dirs, _ := filepath.Glob(filepath.Join(ClaudeDir(), "teams", "*", "config.json"))
	var best map[string]TeamMember
	var bestT int64
	for _, f := range dirs {
		cfg, err := ReadTeam(f)
		if err != nil || len(cfg.Members) == 0 || path.Clean(cfg.Members[0].Cwd) != path.Clean(ClaudePath(proj)) {
			continue
		}
		m := map[string]TeamMember{}
		for _, mb := range cfg.Members {
			if live[mb.PaneID] {
				m[mb.PaneID] = mb
			}
		}
		st, _ := os.Stat(f)
		if len(m) > 0 && st != nil && st.ModTime().UnixNano() > bestT {
			best, bestT = m, st.ModTime().UnixNano()
		}
	}
	return best
}

// claudeVersion : version de claude tournant dans un pane. claude nomme son
// processus d'après sa version (teammates) ; sinon (leader, lancé par un
// shell), le binaire du processus claude du pane ou de ses enfants
// (~/.local/share/claude/versions/<v>, Linux seulement).
func claudeVersion(cmd, pid string) string {
	if v := ClaudeVerRe.FindString(cmd); v != "" {
		return v
	}
	if pid == "" { // pane d'un conteneur : PID d'un autre espace, rien à lire ici
		return ""
	}
	pids := []string{pid}
	if b, err := os.ReadFile("/proc/" + pid + "/task/" + pid + "/children"); err == nil {
		pids = append(pids, strings.Fields(string(b))...)
	}
	for _, p := range pids {
		if c, _ := os.ReadFile("/proc/" + p + "/comm"); strings.TrimSpace(string(c)) != "claude" {
			continue
		}
		if exe, err := os.Readlink("/proc/" + p + "/exe"); err == nil {
			return ClaudeVerRe.FindString(filepath.Base(exe))
		}
	}
	return ""
}

// TeamLine : une ligne de la carte TEAM, par instance de teammate (#136) : les
// instances lancées (fenêtre du projet et réserve), puis les teammates du
// registre non démarrés.
type TeamLine struct {
	Name, Tag     string
	Agent         string // entrée du registre du template (deploy pour « deployer »)
	Companion     bool
	Model, Effort string // valeur résolue (#250, P3)
	Claude        string // version de claude si lancé
	Pane          string // %id, vide si non démarré
	Started       bool
	Active        bool
	Hidden        bool // mis de côté dans la réserve
	Pinned        bool // visible fixé à la main (= Forced, conservé)
	Forced        bool // #455 : forcé visible (entrée « s » de @cl_panevis)
	IdleLeft      int  // secondes avant masquage automatique (0 : sans objet)

	// réglage modèle / effort (#250) : sources, références, modèle réel d'un teammate lancé s'il diffère de la valeur
	// résolue (RunModel), éditable depuis la carte
	ModelSrc, EffortSrc, TplModel, TplEffort string
	Running                                  *TeamRunning
	Editable                                 bool
	InRegistry                               bool // l'agent est une entrée du registre du projet (faux : type de teammate hors registre, ex. « claude », « general-purpose »)

	// état du template (TplInfo.Apply) : ok / late / "" (neutre), version
	// cible ("" si inconnue), fichier compagnon ("" si aucun)
	TplState, TplTarget, CompanionFile string

	// écarts de la ligne avec l'en-tête de la carte (ApplyTeamHead) : OddTpl, OddClaude
	Odd []string
}

// TeamLines : lignes de la carte TEAM. tm : registre (ReadTeammates), panes :
// recensement unique (ProjectPanes : fenêtre + réserve), choices : @cl_panevis,
// hideIdle : TEAM_HIDE_IDLE, now : heure Unix. Le leader (pane hors team) vient
// en premier sous le nom « leader » ; les instances suivent par pane.
func TeamLines(tm []Teammate, proj string, panes []ProjPane, choices map[string]string, hideIdle int, now int64) []TeamLine {
	live := map[string]bool{}
	for _, p := range panes {
		live[p.ID] = true
	}
	return TeamLinesFor(tm, teamMembers(proj, live), panes, choices, hideIdle, now)
}

// registryName : nom de teammate dans la team → entrée du registre du template,
// quand ils diffèrent (CLAUDE.md, table « Agents Disponibles » : colonne Fichier).
var registryName = map[string]string{
	"deployer": "deploy", "planner": "implementation-planner", "marketing": "marketing-release",
	"teamleader": "teamleader", "leader": "teamleader",
}

// LiveMembers : membres d'une team déjà lue (tc) dont le pane est vivant ; pour
// les appelants qui gardent la team en mémoire (pas de relecture des fichiers).
func LiveMembers(tc *TeamConfig, panes []ProjPane) map[string]TeamMember {
	live := map[string]bool{}
	for _, p := range panes {
		live[p.ID] = true
	}
	m := map[string]TeamMember{}
	if tc != nil {
		for _, mb := range tc.Members {
			if mb.PaneID != "" && live[mb.PaneID] {
				m[mb.PaneID] = mb
			}
		}
	}
	return m
}

// TeamLinesFor : TeamLines avec les membres déjà connus (LiveMembers).
func TeamLinesFor(tm []Teammate, members map[string]TeamMember, panes []ProjPane, choices map[string]string, hideIdle int, now int64) []TeamLine {
	reg := map[string]Teammate{}
	for _, t := range tm {
		reg[t.Name] = t
	}
	tc := TeamConfig{}
	for _, mb := range members {
		tc.Members = append(tc.Members, mb)
	}
	vp := visPanes(panes, &tc)
	prot := map[string]bool{}
	for _, v := range vp {
		prot[v.ID] = v.Protected
	}
	sorted := append([]ProjPane(nil), panes...)
	sort.SliceStable(sorted, func(i, j int) bool { return paneNum(sorted[i].ID) < paneNum(sorted[j].ID) })
	leaderID := ""
	if len(sorted) > 0 {
		leaderID = sorted[0].ID
	}
	var lines, leaders []TeamLine
	started := map[string]bool{}
	for _, p := range sorted {
		mb, ok := members[p.ID]
		name, typ := mb.Name, mb.AgentType
		if !ok && p.ID != leaderID {
			continue // pane ouvert à la main : pas un teammate
		}
		if !ok || name == "team-lead" {
			name, typ = "leader", "teamleader"
		}
		t := reg[typ]
		for _, k := range []string{name, registryName[name], registryName[typ]} {
			if t.Name == "" {
				t = reg[k]
			}
		}
		if t.Name == "" && typ == teamleaderAgent { // leader d'un projet dont le registre ne le déclare pas : réglable quand même (compagnon + settings.json créés à la volée)
			t = leaderTeammate()
		}
		inReg := t.Name != ""
		agent := cmp.Or(t.Name, typ)
		started[typ], started[name], started[agent] = true, true, true
		if t.Name == "" { // lancé hors registre : pas de valeur résolue, le modèle réel fait foi, non réglable
			t.Model = mb.Model
		}
		l := TeamLine{Name: name, Agent: agent, Tag: t.Tag, Companion: t.Companion, Model: t.Model, Effort: t.Effort,
			ModelSrc: t.ModelSrc, EffortSrc: t.EffortSrc, TplModel: t.TplModel, TplEffort: t.TplEffort, Editable: t.Editable, InRegistry: inReg,
			Running: runningOf(runModelDiff(t.Model, cmp.Or(mb.Model, t.RunModel))),
			Claude:  claudeVersion(p.Cmd, p.PID), Pane: p.ID, Started: true, Hidden: p.Hidden && hideIdle >= 0 && choices[p.ID] != visPinned, // désactivé : jamais « caché »
			Pinned: choices[p.ID] == visPinned, Forced: choices[p.ID] == visPinned}
		l.Active = ok && mb.IsActive // isActive du config.json (claude en mode tmux, #433) ; le leader n'est pas dans la team
		if !prot[p.ID] && !l.Active && choices[p.ID] != visPinned && hideIdle > 0 && !p.Hidden {
			l.IdleLeft = max(hideIdle-int(now-cmpIdle(p.IdleAt, now)), 0)
		}
		if prot[p.ID] {
			leaders = append(leaders, l)
		} else {
			lines = append(lines, l)
		}
	}
	lines = append(leaders, lines...)
	for _, t := range tm {
		if !started[t.Name] {
			lines = append(lines, TeamLine{Name: t.Name, Agent: t.Name, Tag: t.Tag, Companion: t.Companion, Model: t.Model, Effort: t.Effort,
				ModelSrc: t.ModelSrc, EffortSrc: t.EffortSrc, TplModel: t.TplModel, TplEffort: t.TplEffort, Editable: t.Editable, InRegistry: true})
		}
	}
	return lines
}

// TeamRunning : ce qui tourne quand cela diffère de la valeur résolue (⟳ sur la carte) ; Effort : seulement s'il
// est connu (non relevé au spawn : jamais renseigné, R2 du plan).
type TeamRunning struct {
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
}

func runningOf(model string) *TeamRunning {
	if model == "" {
		return nil
	}
	return &TeamRunning{Model: model}
}

// runModelDiff : modèle réel d'un teammate lancé s'il diffère de la valeur résolue (⟳ sur la carte), "" sinon. Le
// résolu est un alias (opus) ou un identifiant ; le réel, souvent un identifiant (claude-opus-4-6[1m]).
func runModelDiff(resolved, real string) string {
	r := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(real), "claude-"))
	w := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(resolved), "claude-"))
	if r == "" || w == "" || r == w || strings.HasPrefix(r, w+"-") || strings.HasPrefix(r, w+"[") {
		return ""
	}
	return real
}

func cmpIdle(at, now int64) int64 {
	if at == 0 {
		return now
	}
	return at
}

func paneNum(id string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(id, "%"))
	if err != nil {
		return 1 << 30
	}
	return n
}

// ── Team existante d'un projet (#231) ─────────────────────────────────────

// StartSessionPath : commande /start-session du template — sa présence dans le projet = projet géré.
func StartSessionPath(proj string) string {
	return filepath.Join(proj, ".claude", "commands", "start-session.md")
}

// TeamExists : la team du projet existe sur le disque (<CLAUDE_CONFIG_DIR>/teams/<team_name>/config.json) — une
// reprise, pas un démarrage neuf. team_name est lu dans <projet>/.claude/project-config.json ; absent, illisible ou
// suspect : une team dont le premier membre a le projet pour cwd (règle de teamMembers). Constat en Go, sur le
// dossier partagé (aucun wsl.exe / kubectl exec).
func TeamExists(proj string) bool {
	teams := filepath.Join(ClaudeDir(), "teams")
	if b, err := os.ReadFile(filepath.Join(proj, ".claude", "project-config.json")); err == nil {
		var pc struct {
			TeamName string `json:"team_name"`
		}
		if json.Unmarshal(b, &pc) == nil {
			if n := strings.TrimSpace(pc.TeamName); n != "" && n != "." && n != ".." && !strings.ContainsAny(n, `/\`) {
				// team_name connu : seule cette team compte (pas de balayage de toutes les teams quand elle manque)
				_, err := os.Stat(filepath.Join(teams, n, "config.json"))
				return err == nil
			}
		}
	}
	files, _ := filepath.Glob(filepath.Join(teams, "*", "config.json"))
	want := path.Clean(ClaudePath(proj))
	for _, f := range files {
		if cfg, err := ReadTeam(f); err == nil && len(cfg.Members) > 0 && path.Clean(cfg.Members[0].Cwd) == want {
			return true
		}
	}
	return false
}

// tagOf : le champ tag d'un .template-source.json.
func tagOf(b []byte) string {
	var s struct {
		Tag string `json:"tag"`
	}
	if json.Unmarshal(b, &s) == nil {
		return s.Tag
	}
	return ""
}

// MarkStartedFromTeam : projet NON ouvert (aucun pane lisible) : les lignes dont l'agent figure dans la config de team du projet sont marquées démarrées « d'après la team » (#419) ;
// le leader n'est jamais une ligne du registre. tc nil : lignes inchangées.
// InProcess : le membre tourne dans le processus du leader (aucun pane tmux : tmuxPaneId « in-process » ou backendType « in-process »).
func (m TeamMember) InProcess() bool { return m.Backend == "in-process" || m.PaneID == "in-process" }

// MarkStartedInProcess : projet OUVERT — les teammates in-process de la team (sans pane tmux, donc absents des lignes de panes) sont « spawnés » (Started) ; ils ne peuvent pas être
// « actifs » (ni isActive ni titre de pane). Les membres tmux dont le pane n'est pas vivant restent « déclarés » : seul un pane vivant les spawne.
func MarkStartedInProcess(lines []TeamLine, tc *TeamConfig) []TeamLine {
	if tc == nil {
		return lines
	}
	for i := range lines {
		l := &lines[i]
		if l.Started {
			continue
		}
		for _, mb := range tc.Members {
			if mb.Name != "team-lead" && mb.InProcess() && (mb.Name == l.Name || mb.Name == l.Agent || mb.AgentType == l.Agent || registryName[mb.Name] == l.Agent) {
				l.Started = true
				break
			}
		}
	}
	return lines
}

func MarkStartedFromTeam(lines []TeamLine, tc *TeamConfig) []TeamLine {
	if tc == nil {
		return lines
	}
	for i := range lines {
		l := &lines[i]
		if l.Started {
			continue
		}
		for _, mb := range tc.Members {
			if mb.Name == "team-lead" {
				continue
			}
			if mb.Name == l.Name || mb.Name == l.Agent || mb.AgentType == l.Agent || registryName[mb.Name] == l.Agent {
				l.Started = true
				break
			}
		}
	}
	return lines
}

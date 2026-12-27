package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"gopkg.in/yaml.v3"
	"os"
	"regexp"
	"strings"
	"time"
)

// Configuration de l'utilisateur = configuration de l'admin FILTRÉE par clé (contracts/user-backends.md §7 bis, #281 cycle 2).
// Stockage : users/<uid>/config.json › conf (clés de config.conf, valeurs typées) et users/<uid>/env.yaml. Rien n'est jamais écrit dans le config.conf
// ni l'env.yaml de l'admin, et aucun bash n'est lancé : les valeurs sont contrôlées par le validateur de confmodel puis lues par Go.

// userConfKeyList : les 19 clés admises (liste blanche). Tout le reste de config.conf est réservé à l'administrateur.
var userConfKeyList = []string{
	"LAYOUT_MODE", "LAYOUT_LEFT_LEADER_PCT",
	"CLAUDE_OPTIONS", "CLAUDE_MODEL", "CLAUDE_EFFORT", "CLAUDE_DISABLE_MOUSE", "CLAUDE_EXPERIMENTAL_TEAMS", "EXTRA_ENVS",
	"RESUME_MODE", "RESUME_MAX_AGE_H",
	"ATTENTION_NOTIFY", "TEAM_HIDE_IDLE_ENABLED", "TEAM_HIDE_IDLE", "LAYOUT_2ROW_LEADER_PCT", "LAYOUT_3ROW_LEADER_NUM", "LAYOUT_3ROW_MID_NUM", "LAYOUT_3ROW_DEN",
	"CTR_STOP_ON_EXIT", "USAGE_REFRESH_SEC",
}

var userConfKeys = func() map[string]bool {
	m := map[string]bool{}
	for _, k := range userConfKeyList {
		m[k] = true
	}
	return m
}()

// UserConfKeyAllowed : la clé est ouverte à l'utilisateur.
func UserConfKeyAllowed(key string) bool { return userConfKeys[key] }

// MinUserUsageRefreshSec : borne basse de USAGE_REFRESH_SEC pour un utilisateur (300 s : chaque lecture est une requête minimale sur le quota de l'utilisateur ; l'admin garde 60 s avec les identifiants du hub, §7 bis).
const MinUserUsageRefreshSec = 300

// maxUserEnvBytes : taille de users/<uid>/env.yaml.
const maxUserEnvBytes = 64 << 10

// userEnvReservedRE : noms refusés dans EXTRA_ENVS (§7 bis). La liste « sensible » de l'admin (proxy, exécution de code…) ne vise pas l'utilisateur : ses variables
// n'atteignent que SON conteneur ; seuls les noms que le launcher pose lui-même sont réservés.
var userEnvReservedRE = regexp.MustCompile(`^(GH_.*|GITHUB_.*|GIT_CONFIG.*|CLAUDE_CONFIG_DIR|CLAUDE_CODE_OAUTH_TOKEN|HOME|PATH|XDG_.*|LANG|CL_.*|TMUX.*)$`)

// userClaudeOptionsRE : CLAUDE_OPTIONS est tapé dans le shell du projet de l'utilisateur : arguments simples seulement (jamais de chaînage, redirection ou
// substitution) ; « $NOM » / « ${NOM} » admis (variables permises, développées par SON shell).
var userClaudeOptionsRE = regexp.MustCompile(`^[A-Za-z0-9 _=.,:/@+${}-]*$`)

// UserEnvNameReserved : le nom de variable ne peut pas être posé par l'utilisateur.
func UserEnvNameReserved(name string) bool {
	return userEnvReservedRE.MatchString(strings.ToUpper(name))
}

// ── lecture ──────────────────────────────────────────────────────────────────────────────────────────

// userConfMap : conf de config.json, valeurs normalisées (entiers, booléens, listes) ; l'ancien champ claude_options est lu comme CLAUDE_OPTIONS.
func userConfMap(st UserSettings) map[string]any {
	out := map[string]any{}
	for k, v := range st.Conf {
		set, ok := confSettingOf(k)
		if !ok || !userConfKeys[k] {
			continue
		}
		if n, ok := normConfValue(set, v); ok {
			out[k] = n
		}
	}
	if _, has := out["CLAUDE_OPTIONS"]; !has && st.ClaudeOptions != "" {
		out["CLAUDE_OPTIONS"] = st.ClaudeOptions
	}
	return out
}

// normConfValue : valeur JSON → type du réglage (int, bool, string, []string).
func normConfValue(s confSetting, v any) (any, bool) {
	switch s.Type {
	case "int":
		n, ok := confInt(v)
		return n, ok
	case "bool":
		switch x := v.(type) {
		case bool:
			return x, true
		}
		if n, ok := confInt(v); ok && (n == 0 || n == 1) {
			return n == 1, true
		}
		return nil, false
	case "enum", "string", "path":
		str, ok := v.(string)
		return str, ok
	case "list", "intlist":
		l, ok := confStrings(v)
		return l, ok
	}
	return nil, false
}

// UserConfText : conf de l'espace rendue en texte « NOM=valeur » (jamais exécuté : lu par scanConf, pas par bash). Seules les clés posées y figurent ;
// une clé absente est le défaut de la plateforme.
func (s Identity) UserConfText() (string, error) {
	st, err := s.LoadSettings()
	if err != nil {
		return "", err
	}
	return confMapText(userConfMap(st)), nil
}

func confMapText(conf map[string]any) string {
	var b strings.Builder
	b.WriteString("# Réglages du launcher de ton espace (clés admises seulement ; une clé absente = le défaut de la plateforme)\n")
	for _, k := range userConfKeyList {
		v, ok := conf[k]
		if !ok {
			continue
		}
		set, _ := confSettingOf(k)
		if txt, err := renderConfValue(set, v, false, "\n", nil); err == nil {
			b.WriteString(k + "=" + txt + "\n")
		}
	}
	return b.String()
}

// UserConfVersion : empreinte de conf (conflit d'enregistrement : config.json change aussi pour les préférences d'affichage, donc pas son mtime).
func (s Identity) UserConfVersion() string {
	st, err := s.LoadSettings()
	if err != nil {
		return ""
	}
	return confVersion(userConfMap(st))
}

func confVersion(conf map[string]any) string {
	b, _ := json.Marshal(conf) // les clés d'une map sont triées par encoding/json
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// UserConfModel : le modèle de la page Launcher de l'utilisateur — celui de l'admin, restreint aux clés ouvertes ; les rubriques sans clé disparaissent
// (« github » reste : la boîte GitHub est rendue d'après §8). Jamais de valeur d'une clé réservée.
func (s Identity) UserConfModel(iface string) (ConfModel, error) {
	text, err := s.UserConfText()
	if err != nil {
		return ConfModel{}, err
	}
	m := ReadConfModel(text).WithEffects(iface, false)
	used := map[string]bool{"github": true}
	settings := []ConfSettingView{}
	for _, v := range m.Settings {
		if !userConfKeys[v.Key] {
			continue
		}
		used[v.Group] = true
		settings = append(settings, v)
	}
	groups := []ConfGroup{}
	for _, g := range m.Groups {
		if used[g.ID] {
			groups = append(groups, g)
		}
	}
	// bornes de la plateforme : la borne basse de la consommation est celle de l'utilisateur
	for i := range settings {
		if settings[i].Key == "USAGE_REFRESH_SEC" {
			settings[i].Min = ip(MinUserUsageRefreshSec)
			settings[i].Help = "Minimum 300 s : le launcher lit ta consommation avec ton jeton claude (une lecture coûte un jeton généré)."
			if n, ok := settings[i].Default.(int); ok && n < MinUserUsageRefreshSec {
				settings[i].Default = MinUserUsageRefreshSec
			}
			if n, ok := settings[i].Value.(int); ok && n < MinUserUsageRefreshSec && !settings[i].Set {
				settings[i].Value = MinUserUsageRefreshSec
			}
		}
	}
	m.Groups, m.Settings = groups, settings
	m.Unrecognized = []string{}
	return m, nil
}

// ── validation et écriture ───────────────────────────────────────────────────────────────────────────

func userConfProblem(msg string) []ConfigProblem {
	return []ConfigProblem{{Severity: SevError, Message: msg}}
}

// ParseUserConfText : texte proposé (éditeur de texte ou changements appliqués) → conf validée. Chaque clé hors liste blanche est refusée nommément, une
// instruction autre qu'une affectation simple aussi ; chaque valeur passe par le validateur de confmodel (types, bornes, EXTRA_ENVS) puis les règles propres
// à l'utilisateur (borne de 300 s, noms réservés). Rien n'est écrit ici.
func ParseUserConfText(text string) (map[string]any, []ConfigProblem) {
	if len(text) > maxUserEnvBytes {
		return nil, userConfProblem("réglages trop volumineux (64 Kio au plus)")
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	stmts, other := scanConf(text)
	var ps []ConfigProblem
	if strings.TrimSpace(other) != "" {
		ps = append(ps, ConfigProblem{Severity: SevError, Message: "seules des affectations NOM=valeur sont admises"})
	}
	for _, st := range stmts {
		if !userConfKeys[st.Name] {
			ps = append(ps, ConfigProblem{Severity: SevError, Message: "« " + nameForMsg(st.Name) + " » : réservée à l'administrateur"})
			continue
		}
		if st.PlusEq || st.Compound {
			ps = append(ps, ConfigProblem{Severity: SevError, Message: st.Name + " : forme d'affectation non admise (valeur simple attendue)"})
		}
	}
	if len(ps) > 0 {
		return nil, ps
	}
	conf := map[string]any{}
	for _, v := range ReadConfModel(text).Settings {
		if !v.Set || v.Value == nil {
			continue
		}
		set, _ := confSettingOf(v.Key)
		cur, _ := confStrings(v.Value) // noms « sensibles » de l'admin non visés ici : les noms réservés de l'utilisateur le sont (userConfRule)
		if _, err := renderConfValue(set, v.Value, false, "\n", cur); err != nil {
			ps = append(ps, ConfigProblem{Severity: SevError, Message: err.Error()})
			continue
		}
		if msg := userConfRule(v.Key, v.Value); msg != "" {
			ps = append(ps, ConfigProblem{Severity: SevError, Message: msg})
			continue
		}
		conf[v.Key] = v.Value
	}
	if len(ps) > 0 {
		return nil, ps
	}
	if l, mid, den := confIntOr(conf, "LAYOUT_3ROW_LEADER_NUM", 3), confIntOr(conf, "LAYOUT_3ROW_MID_NUM", 2), confIntOr(conf, "LAYOUT_3ROW_DEN", 7); l+mid >= den {
		return nil, userConfProblem(fmt.Sprintf("mise en page des teams : le dénominateur (%d) doit dépasser la somme des numérateurs (%d + %d)", den, l, mid))
	}
	return conf, nil
}

func confIntOr(conf map[string]any, key string, def int) int {
	if n, ok := conf[key].(int); ok {
		return n
	}
	return def
}

// userConfRule : règles propres à l'utilisateur ; "" si la valeur est admise.
func userConfRule(key string, v any) string {
	switch key {
	case "USAGE_REFRESH_SEC":
		if n, ok := v.(int); ok && n < MinUserUsageRefreshSec {
			return fmt.Sprintf("USAGE_REFRESH_SEC : minimum %d s (la plateforme ne descend pas en dessous)", MinUserUsageRefreshSec)
		}
	case "EXTRA_ENVS":
		items, _ := confStrings(v)
		for _, it := range items {
			name, val, _ := strings.Cut(it, "=")
			if UserEnvNameReserved(name) {
				return "EXTRA_ENVS : la variable « " + nameForMsg(name) + " » est réservée (jeton GitHub, git, chemins, locale et variables du launcher)"
			}
			if strings.Contains(val, "$") { // la valeur est posée telle quelle dans la session (tmux -e) : « $NOM » ne serait jamais remplacé
				return "EXTRA_ENVS : « " + nameForMsg(name) + " » : « $ » n'est pas développé (valeur littérale) — écris la valeur en clair"
			}
		}
	case "CLAUDE_OPTIONS":
		if s, _ := v.(string); !userClaudeOptionsRE.MatchString(s) {
			return "CLAUDE_OPTIONS : seuls des arguments simples sont admis (lettres, chiffres, espaces et - _ = . , : / @ + ${NOM}) ; pas de ; | & ' < > ( ) ! * ? ~ #"
		}
	}
	return ""
}

// ApplyUserConfChanges : changements structurés (set / delete d'une clé) appliqués à la conf de l'espace, puis enregistrés comme SaveUserConfText.
// Chaque clé doit être ouverte ; chaque valeur passe par le validateur de confmodel (types, bornes) et les règles de l'utilisateur.
func (s Identity) ApplyUserConfChanges(changes []ConfigChange, version string) ([]ConfigProblem, error) {
	st, err := s.LoadSettings()
	if err != nil {
		return nil, err
	}
	conf := userConfMap(st)
	for i, ch := range changes {
		if len(ch.At) != 1 || !userConfKeys[ch.At[0]] {
			name := ""
			if len(ch.At) > 0 {
				name = ch.At[0]
			}
			return userConfProblem("« " + nameForMsg(name) + " » : réservée à l'administrateur"), ErrConfigInvalid
		}
		key := ch.At[0]
		set, _ := confSettingOf(key)
		switch ch.Op {
		case "delete":
			delete(conf, key)
		case "set":
			nv, ok := normConfValue(set, ch.Value)
			if !ok {
				return userConfProblem(key + " : valeur invalide (type attendu : " + set.Type + ")"), ErrConfigInvalid
			}
			if msg := userConfRule(key, nv); msg != "" { // bornes et noms propres à l'utilisateur d'abord : le message nomme la borne de 300 s
				return userConfProblem(msg), ErrConfigInvalid
			}
			cur, _ := confStrings(ch.Value)
			if _, rerr := renderConfValue(set, ch.Value, false, "\n", cur); rerr != nil {
				return userConfProblem(fmt.Sprintf("changement %d : %v", i+1, rerr)), ErrConfigInvalid
			}
			conf[key] = nv
		default:
			return userConfProblem(fmt.Sprintf("changement %d : opération %q inconnue (set, delete)", i+1, ch.Op)), ErrConfigInvalid
		}
	}
	return s.SaveUserConfText(confMapText(conf), version)
}

// SaveUserConfText : valide puis écrit config.json › conf (atomique, verrou, 0600) ; les autres champs de config.json sont conservés ; version : celle de
// UserConfVersion à l'ouverture (autre : ErrConfigConflict). L'ancien champ claude_options est retiré à cette écriture.
func (s Identity) SaveUserConfText(text, version string) ([]ConfigProblem, error) {
	conf, ps := ParseUserConfText(text)
	if len(ps) > 0 {
		return ps, ErrConfigInvalid
	}
	if err := s.Ensure(); err != nil {
		return nil, err
	}
	err := s.UpdateSettings(func(st *UserSettings) error {
		if cur := confVersion(userConfMap(*st)); version != cur && !(version == "" && len(userConfMap(*st)) == 0) {
			return ErrConfigConflict
		}
		st.Conf, st.ClaudeOptions = conf, ""
		if len(st.Conf) == 0 {
			st.Conf = nil
		}
		return nil
	})
	return nil, err
}

// ── configuration effective ──────────────────────────────────────────────────────────────────────────

// UserPalette : palette par défaut des projets de l'utilisateur (les couleurs sont réservées à l'admin, §7 bis).
var UserPalette = []string{"17", "52", "22", "53", "58", "23", "54", "238", "18", "59"}

// DefaultUserConfig : les défauts de la plateforme (ceux de LoadConfig) sans aucune lecture du config.conf de l'admin.
func DefaultUserConfig() Config {
	return Config{AttentionNotify: true, UsageRefreshSec: MinUserUsageRefreshSec, ShareWriteTimeoutSec: 10,
		ProjectColors: map[string]string{}, ProjectLayouts: map[string]string{}, ProjectHideIdle: map[string]string{}, ProjectModels: map[string]string{}, ProjectEfforts: map[string]string{},
		LayoutMode: LayoutTop, LayoutLeftLeaderPct: 46, Layout2RowLeaderPct: 50, Layout3RowLeaderNum: 3, Layout3RowMidNum: 2, Layout3RowDen: 7,
		BrightenStep: 1, DarkenStep: 1, TeamHideIdle: 30, ResumeMode: "ask", ResumeMaxAgeH: 24,
		DisableMouse: true, ExpTeams: true, Palette: append([]string(nil), UserPalette...)}
}

// UserConfig : la configuration effective de l'utilisateur — les défauts de la plateforme complétés de SA conf. Jamais le config.conf de l'admin.
func (s Identity) UserConfig() Config {
	cfg := DefaultUserConfig()
	st, err := s.LoadSettings()
	if err != nil {
		return cfg
	}
	conf := userConfMap(st)
	setInt := func(key string, dst *int) {
		if n, ok := conf[key].(int); ok {
			*dst = n
		}
	}
	setBool := func(key string, dst *bool) {
		if b, ok := conf[key].(bool); ok {
			*dst = b
		}
	}
	if m, ok := conf["LAYOUT_MODE"].(string); ok && ValidLayout(m) {
		cfg.LayoutMode = m
	}
	if m, ok := conf["RESUME_MODE"].(string); ok {
		cfg.ResumeMode = m
	}
	if o, ok := conf["CLAUDE_OPTIONS"].(string); ok {
		cfg.ClaudeOptions = o
	}
	if m, ok := conf["CLAUDE_MODEL"].(string); ok {
		cfg.ClaudeModel = validLaunchValue(Models, m)
	}
	if e, ok := conf["CLAUDE_EFFORT"].(string); ok {
		cfg.ClaudeEffort = validLaunchValue(Efforts, e)
	}
	if e, ok := conf["EXTRA_ENVS"].([]string); ok {
		cfg.ExtraEnvs = e
	}
	setInt("LAYOUT_LEFT_LEADER_PCT", &cfg.LayoutLeftLeaderPct)
	setInt("RESUME_MAX_AGE_H", &cfg.ResumeMaxAgeH)
	setInt("TEAM_HIDE_IDLE", &cfg.TeamHideIdle)
	setInt("LAYOUT_2ROW_LEADER_PCT", &cfg.Layout2RowLeaderPct)
	setInt("LAYOUT_3ROW_LEADER_NUM", &cfg.Layout3RowLeaderNum)
	setInt("LAYOUT_3ROW_MID_NUM", &cfg.Layout3RowMidNum)
	setInt("LAYOUT_3ROW_DEN", &cfg.Layout3RowDen)
	setInt("USAGE_REFRESH_SEC", &cfg.UsageRefreshSec)
	// bornes de la plateforme revérifiées à l'USAGE (même code qu'à l'enregistrement : jamais une valeur hors borne appliquée)
	d := DefaultUserConfig()
	for key, ptr := range map[string]*int{"LAYOUT_LEFT_LEADER_PCT": &cfg.LayoutLeftLeaderPct, "RESUME_MAX_AGE_H": &cfg.ResumeMaxAgeH, "TEAM_HIDE_IDLE": &cfg.TeamHideIdle,
		"LAYOUT_2ROW_LEADER_PCT": &cfg.Layout2RowLeaderPct, "LAYOUT_3ROW_LEADER_NUM": &cfg.Layout3RowLeaderNum, "LAYOUT_3ROW_MID_NUM": &cfg.Layout3RowMidNum, "LAYOUT_3ROW_DEN": &cfg.Layout3RowDen} {
		if set, ok := confSettingOf(key); ok && (set.Min != nil && *ptr < *set.Min || set.Max != nil && *ptr > *set.Max) {
			switch key {
			case "LAYOUT_LEFT_LEADER_PCT":
				*ptr = d.LayoutLeftLeaderPct
			case "RESUME_MAX_AGE_H":
				*ptr = d.ResumeMaxAgeH
			case "TEAM_HIDE_IDLE":
				*ptr = d.TeamHideIdle
			case "LAYOUT_2ROW_LEADER_PCT":
				*ptr = d.Layout2RowLeaderPct
			case "LAYOUT_3ROW_LEADER_NUM":
				*ptr = d.Layout3RowLeaderNum
			case "LAYOUT_3ROW_MID_NUM":
				*ptr = d.Layout3RowMidNum
			case "LAYOUT_3ROW_DEN":
				*ptr = d.Layout3RowDen
			}
		}
	}
	if cfg.Layout3RowLeaderNum+cfg.Layout3RowMidNum >= cfg.Layout3RowDen {
		cfg.Layout3RowLeaderNum, cfg.Layout3RowMidNum, cfg.Layout3RowDen = d.Layout3RowLeaderNum, d.Layout3RowMidNum, d.Layout3RowDen
	}
	if cfg.UsageRefreshSec < MinUserUsageRefreshSec {
		cfg.UsageRefreshSec = MinUserUsageRefreshSec
	}
	if cfg.ResumeMode != "ask" && cfg.ResumeMode != "always" && cfg.ResumeMode != "never" {
		cfg.ResumeMode = d.ResumeMode
	}
	setBool("CLAUDE_DISABLE_MOUSE", &cfg.DisableMouse)
	setBool("CLAUDE_EXPERIMENTAL_TEAMS", &cfg.ExpTeams)
	setBool("ATTENTION_NOTIFY", &cfg.AttentionNotify)
	setBool("CTR_STOP_ON_EXIT", &cfg.CtrStopOnExit)
	if b, ok := conf["TEAM_HIDE_IDLE_ENABLED"].(bool); ok {
		cfg.TeamHideIdleDisabled = !b
	}
	return cfg
}

// ── env.yaml de l'utilisateur ────────────────────────────────────────────────────────────────────────

// UserEnvPath : users/<uid>/env.yaml (commun de l'utilisateur ; vide pour l'admin).
func (s Identity) UserEnvPath() string {
	return s.Dir() + "/env.json"
}

// userEnvKeys : clés admises dans l'env.yaml commun d'un utilisateur (#328) — `packages_by_manager` est encore LU (obsolète, converti).
var userEnvKeys = map[string]bool{"packages": true, "packages_by_manager": true, "setup": true, "on_start": true, "timeouts": true}

// maxSetupBytes : taille du `setup` fusionné transmis au conteneur (CL_SETUP) — 32 Kio.
const maxSetupBytes = 32 << 10

// ValidateUserEnv : env.yaml commun de l'utilisateur — packages (format unique, profil strict), setup, on_start et
// timeouts ; AUCUN autre champ : image, mounts, env, watch… sont refusés nommément ; 64 Kio au plus ; même analyseur.
func ValidateUserEnv(content []byte) []ConfigProblem {
	if len(content) > maxUserEnvBytes {
		return userConfProblem("env.yaml trop volumineux (64 Kio au plus)")
	}
	if js := JSONSyntaxProblems(content); js != nil {
		return js
	}
	var ps []ConfigProblem
	var keys map[string]any
	if err := yaml.Unmarshal(content, &keys); err != nil {
		return []ConfigProblem{problemFromErr(fmt.Errorf("env.yaml : %w", err), content)}
	}
	ps = append(ps, confConvertProblems(content)...)
	for k := range keys {
		if !userEnvKeys[k] {
			ps = append(ps, ConfigProblem{Line: keyLine(content, k), Severity: SevError,
				Message: ScrubMessage("clé « " + nameForMsg(k) + " » non admise dans l'env.yaml commun de ton espace (admises : packages, setup, on_start, timeouts)")})
		}
	}
	e, err := parseEnvFileStrict(content, "env.json")
	if err != nil {
		return append(ps, problemFromErr(err, content, quotedNames(err.Error())...))
	}
	if e.PackagesConverted() {
		ps = append(ps, ConfigProblem{Line: keyLine(content, "packages_by_manager"), Severity: SevWarning, Message: ParsePackagesObsolete})
	}
	if n := StepsBytes(e.Setup); n > maxSetupBytes {
		ps = append(ps, ConfigProblem{Line: keyLine(content, "setup"), Severity: SevError, Message: "setup trop volumineux (32 Kio au plus)"})
	}
	ps = append(ps, setupSudoWarnings(content, "setup", e.Setup)...)
	ps = append(ps, setupSudoWarnings(content, "on_start", e.OnStart)...)
	return ps
}

// setupSudoWarnings : avertissement (jamais une erreur) pour chaque ligne de setup / on_start qui COMMENCE par un gestionnaire de paquets sans sudo (#329) : le traitement tourne sous l'uid.
func setupSudoWarnings(content []byte, key string, steps []Step) (ps []ConfigProblem) {
	var lines []string
	for _, s := range steps {
		lines = append(lines, strings.Split(s.Text(), "\n")...)
	}
	for _, l := range lines {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		switch f[0] {
		case "apt", "apt-get", "apk", "dnf", "yum":
			line := keyLine(content, key)
			for i, c := range strings.Split(string(content), "\n") {
				if strings.Contains(c, strings.TrimSpace(l)) {
					line = i + 1
					break
				}
			}
			ps = append(ps, ConfigProblem{Line: line, Severity: SevWarning,
				Message: key + " s'exécute sous ton uid : écris `sudo <commande>` ou mets le paquet dans « Paquets » (« " + ScrubMessage(f[0]) + " » sans sudo)"})
		}
	}
	return ps
}

// LoadUserEnv : contenu de l'env.yaml commun ("" sans fichier) et sa date.
func (s Identity) LoadUserEnv() (content string, mtime time.Time, exists bool, err error) {
	p := s.UserEnvPath()
	if p == "" {
		return "", time.Time{}, false, errors.New("espace de l'admin : env.yaml du launcher")
	}
	if _, jerr := os.Lstat(p); jerr != nil && ConfExists(p) { // YAML seul : converti à la lecture (#408)
		_ = readEnvConfStrictOrNil(p)
	}
	p = ConfActualPath(p) // le YAML seulement s'il n'a pas pu être converti
	st, serr := os.Lstat(p)
	if errors.Is(serr, os.ErrNotExist) {
		return "", time.Time{}, false, nil
	}
	if serr != nil || !st.Mode().IsRegular() || st.Size() > maxUserEnvBytes {
		return "", time.Time{}, false, errors.New("env.yaml de l'espace illisible (lien, taille)")
	}
	b, rerr := ReadConfFile(p, nil)
	if rerr != nil {
		return "", time.Time{}, false, rerr
	}
	return string(b), st.ModTime(), true, nil
}

// SaveUserEnv : valide puis écrit l'env.yaml commun (copie .bak, atomique 0600, conflit de date).
func (s Identity) SaveUserEnv(content []byte, expected time.Time) ([]ConfigProblem, error) {
	ps := ValidateUserEnv(content)
	if HasErrors(ps) {
		return ps, ErrConfigInvalid
	}
	if err := s.Ensure(); err != nil {
		return ps, err
	}
	p := s.UserEnvPath()
	return ps, WithFileLock(p, func() error { return saveBackendsLocked(p, content, expected) })
}

// UserEnvSpec : l'env.yaml commun analysé (zéro si absent ou invalide : la fusion continue sans lui).
func (s Identity) UserEnvSpec() EnvSpec {
	e, _ := s.UserEnvSpecNote()
	return e
}

// UserCommonInvalidNote : bandeau d'ouverture quand l'env.yaml commun est invalide — il est ignoré, et le dit (jamais en silence).
const UserCommonInvalidNote = "env.yaml commun de ton espace invalide : ignoré pour ce démarrage (corrige-le dans Mes paramètres › Conteneurs)"

// UserEnvSpecNote : UserEnvSpec et le bandeau « commun invalide » (vide si le fichier est absent ou valide).
func (s Identity) UserEnvSpecNote() (EnvSpec, string) {
	c, _, ok, err := s.LoadUserEnv()
	if err != nil || !ok {
		return EnvSpec{}, ""
	}
	if HasErrors(ValidateUserEnv([]byte(c))) {
		return EnvSpec{}, UserCommonInvalidNote
	}
	e, perr := parseEnvFileStrict([]byte(c), "env.json")
	if perr != nil {
		return EnvSpec{}, UserCommonInvalidNote
	}
	return e, ""
}

// UserSessionEnv : variables NOM=valeur posées dans la session tmux de l'utilisateur à l'ouverture d'un projet — souris, teams, puis EXTRA_ENVS de SA conf
// (noms réservés déjà refusés à l'enregistrement, revérifiés ici). Jamais de jeton GitHub (§8 : canal à part).
func (c Config) UserSessionEnv() []string {
	env, _ := c.UserSessionEnvReport()
	return env
}

// UserSessionEnvReport : UserSessionEnv et les noms des variables ÉCARTÉES (réservées, nom ou valeur invalide) — l'interface le dit, jamais en silence.
func (c Config) UserSessionEnvReport() (env, skipped []string) {
	for _, v := range c.EnvVars() {
		if UserEnvNameReserved(v.K) || strings.ContainsAny(v.V, "\n\r\x00") || strings.ContainsAny(v.K, "=\n\r\x00") {
			skipped = append(skipped, nameForMsg(v.K))
			continue
		}
		env = append(env, v.K+"="+v.V)
	}
	return env, skipped
}

// nameForMsg : nom de clé ou de variable repris dans un message — tronqué à 64 caractères.
func nameForMsg(s string) string {
	if r := []rune(s); len(r) > 64 {
		return string(r[:64]) + "…"
	}
	return s
}

// readEnvConfStrictOrNil : lecture de l'env commun (conversion au passage, profil strict des paquets) ; le contenu n'est pas gardé.
func readEnvConfStrictOrNil(p string) error {
	_, err := readEnvFileConfStrict(p, "env.json")
	return err
}

package core

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"claude-launcher-ng2/internal/tun"
	"claude-launcher-ng2/platform"
)

// ── Fichiers de configuration en texte brut (#117) ────────────────────────
//
// Consulter, valider et enregistrer les fichiers de configuration du launcher
// depuis l'interface : config.conf, backends.yaml, env.yaml (outillage de
// l'utilisateur) et le env.yaml d'un projet. La validation passe par le code
// du chargement réel (bash ou confLite pour config.conf, backendsOf pour
// backends.yaml, parseEnvFile et la fusion de LoadEnv pour env.yaml) ; les
// erreurs bloquent l'enregistrement, les avertissements non. L'enregistrement
// est atomique, garde une copie .bak et refuse d'écraser un fichier modifié
// sur le disque depuis son ouverture. projects.json et les caches sont des
// états, pas de la configuration : exclus. API réutilisée par l'interface
// structurée (v6.1.0).

// ConfigKind : type d'un fichier de configuration.
type ConfigKind string

const (
	ConfConf        ConfigKind = "config.conf"   // Ng2ConfigDir()/config.conf
	ConfBackends    ConfigKind = "backends.yaml" // Ng2ConfigDir()/backends.yaml
	ConfLauncherEnv ConfigKind = "env.yaml"      // Ng2ConfigDir()/env.yaml (bootstrap du launcher)
	ConfProjectEnv  ConfigKind = "project-env"   // <projet>/.claude-launcher/env.yaml
)

// ConfigFile : un fichier de configuration, présent ou non.
type ConfigFile struct {
	Kind    ConfigKind `json:"kind"`
	Label   string     `json:"label"`
	Path    string     `json:"path"`
	Exists  bool       `json:"exists"`
	ModTime time.Time  `json:"modTime"`
	Size    int64      `json:"size"`
	// projet : env-template.yaml du template (lecture seule), s'il existe
	Template string `json:"template,omitempty"`
}

// ConfigProblem : erreur (bloque l'enregistrement) ou avertissement, avec sa
// ligne (0 : tout le fichier).
type ConfigProblem struct {
	Line     int    `json:"line"`
	Severity string `json:"severity"` // error, warning
	Message  string `json:"message"`
	// Cat : catégorie d'un refus d'hôte (forme, plage, résolution) pour l'audit serveur — jamais montrée à l'utilisateur
	Cat string `json:"-"`
}

const (
	SevError   = "error"
	SevWarning = "warning"
)

// HasErrors : au moins une erreur (l'enregistrement est refusé).
func HasErrors(ps []ConfigProblem) bool {
	for _, p := range ps {
		if p.Severity == SevError {
			return true
		}
	}
	return false
}

var (
	// ErrConfigConflict : le fichier a changé sur le disque depuis son ouverture.
	ErrConfigConflict = errors.New("le fichier a été modifié sur le disque depuis son ouverture")
	// ErrConfigInvalid : erreurs de validation, rien n'est écrit.
	ErrConfigInvalid = errors.New("erreurs dans le fichier : enregistrement refusé")
)

func configFile(kind ConfigKind, label, path string) ConfigFile {
	f := ConfigFile{Kind: kind, Label: label, Path: path}
	if kind != ConfConf { // ouvrir l'éditeur = lire : un YAML seul est converti d'abord (#408, contrat §4)
		if _, err := os.Stat(path); err != nil && ConfExists(path) {
			if kind == ConfProjectEnv {
				if proj, ok := projectOfEnvConf(path); ok {
					ConvertProjectEnv(proj)
				}
			} else {
				EnsureConverted(path, nil)
			}
		}
	}
	sp := path
	if kind != ConfConf {
		sp = ConfActualPath(path)
	}
	if st, err := os.Stat(sp); err == nil && !st.IsDir() { // le YAML seulement s'il n'a pas pu être converti (lecture seule, invalide)
		f.Exists, f.ModTime, f.Size = true, st.ModTime(), st.Size()
	}
	return f
}

// ConfigFiles : fichiers de configuration du launcher, et ceux du projet si
// project n'est pas vide.
func ConfigFiles(project string) []ConfigFile {
	out := []ConfigFile{
		configFile(ConfConf, "config.conf — réglages du launcher", ConfigPath()),
		configFile(ConfBackends, "backends.json — backends, pools, réglages par machine", BackendsPath()),
		configFile(ConfLauncherEnv, "env.json — outillage ajouté à chaque conteneur", LauncherEnvPath()),
	}
	if project != "" {
		f := configFile(ConfProjectEnv, "env.json du projet "+filepath.Base(project), EnvPath(project))
		if ConfExists(envTemplatePath(project)) {
			f.Template = envTemplatePath(project)
		}
		out = append(out, f)
	}
	return out
}

// configPathOK : path est bien le fichier de ce type (l'éditeur n'écrit rien
// d'autre que ces fichiers).
func configPathOK(kind ConfigKind, path string) bool {
	clean := filepath.Clean(path)
	switch kind {
	case ConfConf:
		return clean == filepath.Clean(ConfigPath())
	case ConfBackends:
		return clean == filepath.Clean(BackendsPath())
	case ConfLauncherEnv:
		return clean == filepath.Clean(LauncherEnvPath())
	case ConfProjectEnv:
		return filepath.Base(clean) == "env.json" && filepath.Base(filepath.Dir(clean)) == ".claude-launcher" &&
			filepath.IsAbs(clean)
	}
	return false
}

// ConfigTemplate : contenu proposé pour un fichier absent.
func ConfigTemplate(kind ConfigKind) string {
	switch kind {
	case ConfConf:
		return defaultConfigFor()
	case ConfBackends:
		return backendsExample
	case ConfLauncherEnv:
		return launcherEnvExample
	case ConfProjectEnv:
		return projectEnvExample
	}
	return ""
}

const backendsExample = `{
  "backends": {}
}
`

const launcherEnvExample = `{
  "packages": []
}
`

const projectEnvExample = `{
  "image": "docker.io/library/debian:12"
}
`

var lineRe = regexp.MustCompile(`line (\d+)`)

// problemFromErr : erreur de chargement → problème, ligne tirée du message
// (« yaml: line 3: … », « line 4: cannot unmarshal … »), sinon cherchée dans
// le contenu (nom de backend, valeur citée « … »).
func problemFromErr(err error, content []byte, find ...string) ConfigProblem {
	msg := err.Error()
	p := ConfigProblem{Severity: SevError, Message: msg}
	if m := lineRe.FindStringSubmatch(msg); m != nil {
		p.Line, _ = strconv.Atoi(m[1])
		return p
	}
	// d'abord une clé YAML de ce nom (« bad: »), puis le texte n'importe où
	for _, s := range find {
		if l := keyLine(content, s); s != "" && l > 0 {
			p.Line = l
			return p
		}
	}
	for _, s := range find {
		if s == "" {
			continue
		}
		if l := lineOf(content, s); l > 0 {
			p.Line = l
			return p
		}
	}
	return p
}

// keyLine : première ligne (1…) où name est une clé YAML (« name: », « - name: »).
func keyLine(content []byte, name string) int {
	re, err := regexp.Compile(`^\s*(-\s*)?["']?` + regexp.QuoteMeta(name) + `["']?\s*:`)
	if err != nil {
		return 0
	}
	for i, l := range strings.Split(string(content), "\n") {
		if re.MatchString(l) {
			return i + 1
		}
	}
	return 0
}

// lineOf : première ligne (1…) qui contient s.
func lineOf(content []byte, s string) int {
	for i, l := range strings.Split(string(content), "\n") {
		if strings.Contains(l, s) {
			return i + 1
		}
	}
	return 0
}

var quotedRe = regexp.MustCompile(`[«"]\s?([^»"]+?)\s?[»"]`)

// quotedNames : noms cités dans un message (« backend "x" », « local « y » »).
func quotedNames(msg string) []string {
	var out []string
	for _, m := range quotedRe.FindAllStringSubmatch(msg, -1) {
		out = append(out, m[1])
	}
	return out
}

// ValidateConfig : problèmes du contenu d'un fichier de configuration, par le
// code du chargement réel. Sans erreur, le fichier peut être enregistré ; les
// avertissements (backend refusé sous Windows, racine introuvable…) n'y
// font pas obstacle.
func ValidateConfig(kind ConfigKind, content []byte) []ConfigProblem {
	if kind != ConfConf {
		if js := JSONSyntaxProblems(content); js != nil { // texte présenté comme du JSON mais invalide : erreur de syntaxe JSON, ligne exacte (#408)
			return js
		}
	}
	ps := validateConfig(kind, content)
	if kind != ConfConf {
		ps = append(ps, confConvertProblems(content)...)
	}
	sortProblems(ps)
	return ps
}

func validateConfig(kind ConfigKind, content []byte) []ConfigProblem {
	switch kind {
	case ConfConf:
		return validateConf(content)
	case ConfBackends:
		return validateBackends(content, runtime.GOOS, hubName())
	case ConfLauncherEnv:
		if _, err := parseEnvFile(content, "env.json"); err != nil {
			return []ConfigProblem{problemFromErr(err, content, quotedNames(err.Error())...)}
		}
		// mêmes clés que loadLauncherEnv : les autres sont réservées au env.yaml d'un
		// projet, et le bootstrap des conteneurs échouerait au lancement suivant
		var keys map[string]any
		_ = yaml.Unmarshal(content, &keys)
		var ps []ConfigProblem
		if e, err := parseEnvFile(content, "env.json"); err == nil {
			for _, w := range e.PackageWarnings() {
				ps = append(ps, ConfigProblem{Line: keyLine(content, "packages"), Severity: SevWarning, Message: w})
			}
		}
		for k := range keys {
			if k == "timeouts" {
				ps = append(ps, ConfigProblem{Line: keyLine(content, k), Severity: SevError, Message: TimeoutsUserOnly})
			} else if !launcherEnvKeys[k] {
				ps = append(ps, ConfigProblem{Line: keyLine(content, k), Severity: SevError,
					Message: "clé « " + k + " » réservée au env.yaml d'un projet (ici : packages, setup, on_start)"})
			}
		}
		return ps
	case ConfProjectEnv:
		return validateProjectEnv(content, "")
	}
	return []ConfigProblem{{Severity: SevError, Message: "type de fichier inconnu : " + string(kind)}}
}

// ValidateProjectEnv : env.yaml d'un projet, fusionné avec son
// env-template.yaml (même fusion que LoadEnv : « image » obligatoire au total).
func ValidateProjectEnv(project string, content []byte) []ConfigProblem {
	if js := JSONSyntaxProblems(content); js != nil {
		return js
	}
	ps := validateProjectEnv(content, project)
	ps = append(ps, confConvertProblems(content)...)
	sortProblems(ps)
	return ps
}

func validateProjectEnv(content []byte, project string) []ConfigProblem {
	p, err := parseEnvFile(content, envFile)
	if err != nil {
		return []ConfigProblem{problemFromErr(err, content, quotedNames(err.Error())...)}
	}
	var ps []ConfigProblem
	var keys map[string]any
	_ = yaml.Unmarshal(content, &keys)
	e := p
	if project != "" {
		if tb, err := readEnvFileConf(envTemplatePath(project), envTemplateFile); err == nil {
			t, err := parseEnvFile(tb, envTemplateFile)
			if err != nil {
				ps = append(ps, ConfigProblem{Severity: SevWarning, Message: "env-template.yaml du template : " + err.Error()})
			} else {
				e = t.withProject(p)
			}
		}
	}
	if e.Image == "" {
		ps = append(ps, ConfigProblem{Severity: SevError, Message: "« image » manquante (ni dans env.yaml ni dans env-template.yaml)"})
	}
	for _, m := range CheckProjectEnvVars(e.Env, false) { // variables du projet (#285)
		ps = append(ps, ConfigProblem{Line: lineOf(content, "env"), Severity: SevError, Message: m})
	}
	if pr, ok := keys["prefer"].(string); ok && pr != "" {
		if _, found := FindBackend(pr); !found {
			ps = append(ps, ConfigProblem{Line: lineOf(content, "prefer"), Severity: SevWarning, Message: "prefer : backend « " + pr + " » absent de backends.yaml"})
		}
	}
	return ps
}

// MergedProjectEnv : environnement fusionné (env-template.yaml puis env.yaml
// édité), en YAML, pour l'affichage en lecture seule.
func MergedProjectEnv(project string, content []byte) (string, error) {
	p, err := parseEnvFile(content, envFile)
	if err != nil {
		return "", err
	}
	e := p
	if tb, err := readEnvFileConf(envTemplatePath(project), envTemplateFile); err == nil {
		t, err := parseEnvFile(tb, envTemplateFile)
		if err != nil {
			return "", err
		}
		e = t.withProject(p)
	}
	e.raw = nil
	b, err := yaml.Marshal(e)
	return string(b), err
}

// validateBackends : même contrôle que LoadBackends (backendsOf), plus les
// avertissements : backends refusés sous Windows, réglages de la machine
// (hubs) ignorés, serveur web du navigateur.
func validateBackends(content []byte, goos, host string) []ConfigProblem {
	var f backendsFile
	if err := yaml.Unmarshal(content, &f); err != nil {
		return []ConfigProblem{problemFromErr(fmt.Errorf("backends.yaml : %w", err), content)}
	}
	bs, err := backendsOf(f)
	if err != nil {
		return []ConfigProblem{problemFromErr(err, content, quotedNames(err.Error())...)}
	}
	var ps []ConfigProblem
	// références : le backend par défaut doit exister (une suppression ou un
	// renommage qui l'oublie est refusé, par l'éditeur texte comme par Réglages)
	if d := f.Defaults.Backend; d != "" {
		known := false
		for _, b := range bs {
			known = known || b.Name == d
		}
		if !known {
			ps = append(ps, ConfigProblem{Line: lineOf(content, d), Severity: SevError,
				Message: "defaults.backend désigne un backend inexistant : " + d})
		}
	}
	if d := f.Defaults.Image; d != "" && len(f.Images) > 0 {
		in := false
		for _, im := range f.Images {
			in = in || im == d
		}
		if !in {
			ps = append(ps, ConfigProblem{Line: lineOf(content, d), Severity: SevWarning,
				Message: "defaults.image « " + d + " » n'est pas dans la liste images (elle sera proposée en plus)"})
		}
	}
	if InCluster() { // mode serveur : ssh refusé à l'enregistrement (P13) ; le mode poste le garde
		for _, b := range bs {
			if sshBackend(b) {
				ps = append(ps, ConfigProblem{Line: keyLine(content, b.Name), Severity: SevError, Message: "backend " + b.Name + " : " + SSHRefusal})
			}
		}
	}
	ev := runtimeEngineEnv()
	for _, b := range bs {
		if b.Name == "host" && goos == "windows" {
			continue // host implicite : refusé sans bruit
		}
		if pr, refused := localRefusal(goos, b, ev); refused {
			ps = append(ps, ConfigProblem{Line: keyLine(content, b.Name), Severity: SevWarning, Message: "backend " + b.Name + " : " + pr.What})
		}
	}
	// migration du coffre (#201) : un backend dont l'ancien coffre diffère du coffre commun (le coffre commun est gardé)
	conflicts := map[string]bool{}
	for _, c := range SecretsMigrationConflicts() {
		conflicts[c] = true
	}
	for _, b := range bs {
		if conflicts[b.Name] {
			ps = append(ps, ConfigProblem{Line: keyLine(content, b.Name), Severity: SevWarning,
				Message: "backend " + b.Name + " : l'ancien coffre des secrets diffère du coffre commun (coffre commun conservé, ancien coffre intact) ; vérifier les secrets de ce backend dans les Réglages"})
		}
	}
	for _, w := range resolveHubSettingsFor(f, host, goos).warns {
		ps = append(ps, ConfigProblem{Line: lineOf(content, "paths"), Severity: SevWarning, Message: "hubs." + host + " : " + w})
	}
	if _, err := resolveBrowserServer(f, host); err != nil {
		ps = append(ps, ConfigProblem{Line: lineOf(content, "browser_server"), Severity: SevError, Message: err.Error()})
	}
	// desktop_web (#163) : valeur illisible ou adresse de browser_server = erreur ; hors boucle locale = avertissement
	if dw, err := resolveDesktopWebFor(f, host, goos); err != nil {
		ps = append(ps, ConfigProblem{Line: lineOf(content, "desktop_web"), Severity: SevError, Message: err.Error()})
	} else if dw.Warn != "" {
		ps = append(ps, ConfigProblem{Line: lineOf(content, "desktop_web"), Severity: SevWarning, Message: dw.Warn})
	}
	return ps
}

// validateConf : config.conf. Linux/macOS : syntaxe par bash -n, puis le
// fichier sourcé comme au chargement (ses messages d'erreur sont des
// avertissements : le chargement les ignore) ; Windows : guillemets et
// parenthèses (lecture de confLite). Puis le chargement lui-même : racines
// introuvables, chemins Linux sans correspondance.
func validateConf(content []byte) []ConfigProblem {
	// fichier écrit sous Windows (CRLF) : jugé sur ses lignes, bash ne lit pas le « \r »
	content = bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))
	dir, err := os.MkdirTemp("", "cl-conf-")
	if err != nil {
		return []ConfigProblem{{Severity: SevError, Message: err.Error()}}
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "config.conf")
	if err := os.WriteFile(tmp, content, 0o600); err != nil {
		return []ConfigProblem{{Severity: SevError, Message: err.Error()}}
	}
	var ps []ConfigProblem
	if runtime.GOOS == "windows" {
		ps = append(ps, confLiteCheck(string(content))...)
	} else if _, err := exec.LookPath("bash"); err == nil {
		var syn bytes.Buffer
		c := exec.Command("bash", "-n", tmp)
		c.Stderr = &syn
		if c.Run() != nil {
			ps = append(ps, bashProblems(syn.String(), tmp, SevError)...)
			if len(ps) == 0 {
				ps = append(ps, ConfigProblem{Severity: SevError, Message: "syntaxe bash invalide"})
			}
			return ps
		}
		var run bytes.Buffer
		c = exec.Command("bash", "-c", `source "$1" >/dev/null`, "_", tmp)
		c.Env = EnvWithout("CLAUDE_CONFIG_DIR")
		c.Stderr = &run
		_ = c.Run()
		ps = append(ps, bashProblems(run.String(), tmp, SevWarning)...)
	}
	if HasErrors(ps) {
		return ps
	}
	cfg := loadConfigAt(tmp)
	if os.Getenv("CL_ROOTS") == "" {
		for _, r := range cfg.Roots {
			if st, err := os.Stat(r); err != nil || !st.IsDir() {
				ps = append(ps, ConfigProblem{Line: lineOf(content, "GITHUB_DIR"), Severity: SevWarning, Message: "racine de projets introuvable : " + r})
			}
		}
	}
	for _, w := range cfg.layoutWarns {
		key := "LAYOUT_MODE"
		switch {
		case strings.HasPrefix(w, "LAYOUT_LEFT"):
			key = "LAYOUT_LEFT_LEADER_PCT"
		case strings.HasPrefix(w, "PROJECT_LAYOUTS"):
			key = "PROJECT_LAYOUTS"
		case strings.HasPrefix(w, "PROJECT_HIDE_IDLE"):
			key = "PROJECT_HIDE_IDLE"
		}
		ps = append(ps, ConfigProblem{Line: lineOf(content, key), Severity: SevWarning, Message: w})
	}
	for _, u := range cfg.Unmapped {
		ps = append(ps, ConfigProblem{Line: lineOf(content, strings.Fields(u)[0]), Severity: SevWarning, Message: u + " : aucune correspondance Linux → Windows (hubs.<machine>.paths de backends.yaml)"})
	}
	return ps
}

var bashLineRe = regexp.MustCompile(`line (\d+): (.*)`)

// bashProblems : messages de bash (« fichier: line 3: … ») → problèmes.
func bashProblems(stderr, file, sev string) []ConfigProblem {
	var out []ConfigProblem
	for _, l := range strings.Split(strings.TrimSpace(stderr), "\n") {
		l = strings.TrimSpace(strings.ReplaceAll(l, file+": ", ""))
		if l == "" {
			continue
		}
		p := ConfigProblem{Severity: sev, Message: l}
		if m := bashLineRe.FindStringSubmatch(l); m != nil {
			p.Line, _ = strconv.Atoi(m[1])
			p.Message = m[2]
		}
		out = append(out, p)
	}
	return out
}

// confLiteCheck : ce que confLite ne sait pas lire — guillemet non fermé,
// parenthèse non fermée ou en trop —, ligne par ligne.
func confLiteCheck(src string) []ConfigProblem {
	var ps []ConfigProblem
	line, quote, quoteLine, depth, openLine := 1, byte(0), 0, 0, 0
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '\n':
			line++
		case quote != 0:
			if c == '\\' && quote == '"' && i+1 < len(src) {
				i++
				if src[i] == '\n' {
					line++
				}
			} else if c == quote {
				quote = 0
			}
		case c == '#' && (i == 0 || strings.IndexByte(" \t\n;(", src[i-1]) >= 0):
			for i < len(src) && src[i] != '\n' {
				i++
			}
			i--
		case c == '\\' && i+1 < len(src):
			i++
			if src[i] == '\n' {
				line++
			}
		case c == '\'' || c == '"':
			quote, quoteLine = c, line
		case c == '(':
			if depth == 0 {
				openLine = line
			}
			depth++
		case c == ')':
			if depth == 0 {
				ps = append(ps, ConfigProblem{Line: line, Severity: SevError, Message: "« ) » sans « ( »"})
			} else {
				depth--
			}
		}
	}
	if quote != 0 {
		ps = append(ps, ConfigProblem{Line: quoteLine, Severity: SevError, Message: "guillemet " + string(quote) + " non fermé"})
	}
	if depth > 0 {
		ps = append(ps, ConfigProblem{Line: openLine, Severity: SevError, Message: "« ( » non fermée"})
	}
	return ps
}

// SaveConfig : enregistre content dans path (fichier de type kind) — validé
// d'abord (erreurs : rien n'est écrit, ErrConfigInvalid), refusé si le fichier
// a changé sur le disque depuis son ouverture (expectedMtime : sa date à
// l'ouverture, zéro s'il était absent ; ErrConfigConflict), copie .bak de la
// version précédente, écriture atomique (fichier temporaire puis rename).
// Rend les problèmes (avertissements compris).
func SaveConfig(kind ConfigKind, path string, content []byte, expectedMtime time.Time) ([]ConfigProblem, error) {
	return SaveConfigGuarded(kind, path, content, expectedMtime, nil, nil)
}

// ErrEnvLocked : écriture de l'env.yaml refusée (projet ouvert, ouvert ailleurs, conteneur actif) ; voir EnvLockedError.
var ErrEnvLocked = errors.New("environnement non modifiable")

// EnvLockedError : le refus et ses blockers (errors.Is(err, ErrEnvLocked)).
type EnvLockedError struct{ Blockers []string }

func (e *EnvLockedError) Error() string   { return EnvEditMessage(e.Blockers) }
func (e *EnvLockedError) Is(t error) bool { return t == ErrEnvLocked }

// SaveConfigGuarded : SaveConfig ; pour un env.yaml de projet seulement : guard (peut être lent : moteurs, propriétaire) est
// appelé AVANT toute écriture et hors de tout verrou ; recheck (RAPIDE : état mémorisé, sans moteur) est REVÉRIFIÉ juste avant
// l'écriture, sous le verrou d'env.yaml — un moteur lent ne retient donc jamais trust.json.lock ni env.yaml.lock. Nil : sans objet.
func SaveConfigGuarded(kind ConfigKind, path string, content []byte, expectedMtime time.Time, guard, recheck func() []string) ([]ConfigProblem, error) {
	if kind != ConfProjectEnv {
		guard, recheck = nil, nil
	}
	if guard != nil {
		if b := guard(); len(b) > 0 {
			return nil, &EnvLockedError{Blockers: b}
		}
	}
	if !configPathOK(kind, path) {
		return nil, fmt.Errorf("%s : pas un fichier de configuration %s", path, kind)
	}
	var ps []ConfigProblem
	if kind == ConfProjectEnv {
		ps = ValidateProjectEnv(filepath.Dir(filepath.Dir(path)), content)
	} else {
		ps = ValidateConfig(kind, content)
	}
	if HasErrors(ps) {
		return ps, ErrConfigInvalid
	}
	if kind != ConfConf {
		if _, jerr := os.Stat(path); jerr != nil && ConfExists(path) {
			EnsureConverted(path, nil) // seul le YAML existe : conversion d'abord (contrat §4)
		}
	}
	actual := path
	if kind != ConfConf {
		actual = ConfActualPath(path) // JSON, ou le YAML qui n'a pas pu être converti (invalide : l'utilisateur le corrige ici)
	}
	st, err := os.Stat(actual)
	switch {
	case err == nil && (expectedMtime.IsZero() || !st.ModTime().Equal(expectedMtime)):
		return ps, ErrConfigConflict
	case err != nil && !os.IsNotExist(err):
		return ps, err
	case err != nil && !expectedMtime.IsZero():
		return ps, ErrConfigConflict // supprimé depuis l'ouverture
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return ps, err
	}
	mode := os.FileMode(0o644)
	if kind == ConfConf {
		mode = 0o600 // jeton GitHub possible
	}
	if err == nil {
		if kind != ConfConf { // config.conf : toujours 0600 (jeton), même si elle était plus ouverte
			mode = st.Mode().Perm()
		}
		old, rerr := os.ReadFile(actual)
		if rerr != nil {
			return ps, rerr
		}
		bak := ConfJSONPath(path) + ".bak" // .bak du JSON, jamais du YAML (nom trompeur) : un YAML non converti n'est sauvegardé que par son .back_<date>
		if kind == ConfConf {
			bak = path + ".bak"
		}
		if actual != path && kind != ConfConf {
			bak = actual + ".bak"
		}
		if berr := WriteFileAtomic(bak, old, mode); berr != nil { // 0600 d'emblée, jamais écrite puis resserrée
			return ps, fmt.Errorf("copie .bak : %w", berr)
		}
	}
	if kind == ConfProjectEnv { // écriture du launcher : l'empreinte approuvée d'un projet cloné suit (pas de re-demande)
		return ps, withTrustRefresh(filepath.Dir(filepath.Dir(path)), func() ([]byte, error) {
			var werr error
			if recheck == nil {
				werr = writeConfigBody(kind, path, content, mode)
			} else {
				werr = WithFileLock(path, func() error { // même ordre de verrous que setEnvImage : approbation, puis env.yaml
					if b := recheck(); len(b) > 0 { // revérifié juste avant l'écriture (état mémorisé)
						return &EnvLockedError{Blockers: b}
					}
					return writeConfigBody(kind, path, content, mode)
				})
			}
			return confBody(kind, content), werr
		})
	}
	werr := writeConfigBody(kind, path, content, mode)
	if werr == nil && actual != path {
		_ = os.Rename(actual, confBackupName(actual)) // le YAML corrigé dans l'éditeur est remplacé par le JSON : gardé en .back_<date>
	}
	if werr == nil && kind == ConfBackends {
		notifyBackendsFile(path)
	}
	return ps, werr
}

// writeConfigBody : config.conf tel quel ; les autres fichiers en JSON (#408).
func writeConfigBody(kind ConfigKind, path string, content []byte, mode os.FileMode) error {
	if kind == ConfConf {
		return WriteFileAtomic(path, content, mode)
	}
	return WriteConfFile(path, content, mode)
}

// confBody : le contenu tel qu'il est sur disque (JSON), pour le sceau d'approbation.
func confBody(kind ConfigKind, content []byte) []byte {
	if kind == ConfConf {
		return content
	}
	if jb, err := ConfToJSON(content); err == nil {
		return jb
	}
	return content
}

// atomicBeforeReplace : point d'injection des tests (#217) — appelé entre l'écriture du temporaire et le rename ;
// une erreur abandonne l'écriture (la cible est intacte, le temporaire est retiré).
var atomicBeforeReplace func(tmp, path string) error

// replaceFile : rename (retry Windows) injectable en test.
var replaceFile = platform.ReplaceFile

// WriteFileAtomic : temporaire du même dossier (0600 d'emblée), écriture, fsync, droits, rename sur path
// (platform.ReplaceFile), fsync du dossier (Unix). L'ancien contenu reste intact en cas d'échec.
func WriteFileAtomic(path string, content []byte, mode os.FileMode) error {
	if err := guardWrite(path); err != nil { // isolation des tests (isolation.go)
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	ok := false
	defer func() {
		if !ok {
			os.Remove(tmp)
		}
	}()
	if _, err := f.Write(content); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil && runtime.GOOS != "windows" {
		return err
	}
	if atomicBeforeReplace != nil {
		if err := atomicBeforeReplace(tmp, path); err != nil {
			return err
		}
	}
	if err := replaceFile(tmp, path); err != nil {
		if errors.Is(err, platform.ErrReplaceBusy) {
			return fmt.Errorf("%s verrouillé par un autre programme : %w", filepath.Base(path), err)
		}
		return err
	}
	ok = true
	_ = platform.SyncDir(filepath.Dir(path))
	return nil
}

// createExclusiveAtomic : crée path avec son contenu complet ou pas du tout, sans jamais écraser : temporaire
// puis os.Link (échec si path existe) ; liens impossibles (partage réseau) : création exclusive directe.
func createExclusiveAtomic(path string, data []byte, perm os.FileMode) (bool, error) {
	if err := guardWrite(path); err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return createExclusive(path, data, perm)
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	_, werr := f.Write(data)
	if serr := f.Sync(); werr == nil {
		werr = serr
	}
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return false, werr
	}
	_ = os.Chmod(tmp, perm)
	switch lerr := os.Link(tmp, path); {
	case lerr == nil:
		_ = platform.SyncDir(filepath.Dir(path))
		return true, nil
	case errors.Is(lerr, os.ErrExist):
		return false, nil
	default:
		return createExclusive(path, data, perm)
	}
}

// configTmpMaxAge : âge au-delà duquel un « .config.conf.tmp-* » est un reste d'écriture interrompue. #217
var configTmpMaxAge = tun.Of(10 * time.Minute)

var configTmpRe = regexp.MustCompile(`^\.config\.conf(\.bak)?\.tmp-[A-Za-z0-9]+$`)

// sweepConfigTmp : supprime les « .config.conf.tmp-<n> » de plus de configTmpMaxAge du dossier de config ;
// rend le nombre supprimé. Erreurs ignorées.
func sweepConfigTmp() int {
	d := Ng2ConfigDir()
	ents, err := os.ReadDir(d)
	if err != nil {
		return 0
	}
	n, limit := 0, time.Now().Add(-configTmpMaxAge.Get())
	for _, e := range ents {
		name := e.Name()
		if e.IsDir() || !configTmpRe.MatchString(name) {
			continue
		}
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && info.ModTime().Before(limit) {
			if os.Remove(filepath.Join(d, name)) == nil {
				n++
			}
		}
	}
	return n
}

// sortProblems : par ligne, erreurs d'abord.
func sortProblems(ps []ConfigProblem) {
	sort.SliceStable(ps, func(i, j int) bool {
		if ps[i].Line != ps[j].Line {
			return ps[i].Line < ps[j].Line
		}
		return ps[i].Severity == SevError && ps[j].Severity != SevError
	})
}

// ConfigReloadNote : ce qu'un enregistrement change sans redémarrer, pour les fichiers qui n'ont pas encore de pastille d'effet
// (#226 : config.conf a `effect` / `apply`, donc pas de note). "" pour config.conf et les types inconnus.
func ConfigReloadNote(kind ConfigKind) string {
	switch kind {
	case ConfBackends:
		return "relu : backends, pools, correspondance de chemins, outils requis, serveur web du navigateur"
	case ConfLauncherEnv, ConfProjectEnv:
		return "pris en compte à la prochaine ouverture du projet (bootstrap du conteneur)"
	}
	return ""
}

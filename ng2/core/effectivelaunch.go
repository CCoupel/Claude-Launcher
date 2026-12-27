package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Modèle et effort de claude par défaut (#451, contrat desktop-dispatch « v8.4.0 — modèle et effort de Claude par défaut »).
// Priorité, par réglage (modèle et effort indépendants) : CLAUDE_OPTIONS > surcharge du projet > .claude/settings.json du
// projet > compte > rien. Une seule fonction pour les deux modes (poste et serveur) : EffectiveLaunch.

// Sources d'un réglage de lancement.
const (
	LaunchSrcOptions  = "options"  // --model / --effort de CLAUDE_OPTIONS
	LaunchSrcProject  = "project"  // surcharge du projet (PROJECT_MODELS / PROJECT_EFFORTS, ProjectMeta)
	LaunchSrcSettings = "settings" // .claude/settings.json du projet (model, effortLevel)
	LaunchSrcAccount  = "account"  // CLAUDE_MODEL / CLAUDE_EFFORT du compte
	LaunchSrcNone     = "none"     // défaut de Claude Code
)

// LaunchDefault : valeur de PROJECT_MODELS / PROJECT_EFFORTS / ProjectMeta (et de projectApply « model » / « effort ») « Défaut de Claude Code » :
// le projet n'impose rien et ignore le réglage du compte (settings.json de claude reste lu par claude lui-même).
const LaunchDefault = "default"

// Launch : valeur effective du modèle et de l'effort au lancement, avec leur source (projectSettings.effective, teamHead.launch).
//
// Sécurité (audit F2) : model et effort viennent aussi de CLAUDE_OPTIONS et de settings.json (texte libre) ; seules les sources project et account, validées en
// liste fermée [a-z], passent par LaunchArgs et sont donc tapées dans le shell du projet.
type Launch struct {
	Model     string `json:"model"`
	ModelSrc  string `json:"modelSrc"`
	Effort    string `json:"effort"`
	EffortSrc string `json:"effortSrc"`
}

// validLaunchValue : v si elle figure dans la liste fermée list, "" sinon. Alphabet [a-z] : la valeur peut être tapée dans le shell du projet.
func validLaunchValue(list []string, v string) string {
	v = strings.TrimSpace(v)
	if slices.Contains(list, v) {
		return v
	}
	return ""
}

// optionValue : valeur de --flag dans options (formes « --flag x » et « --flag=x »), "" si absente ; la dernière occurrence l'emporte (comme claude).
func optionValue(options, flag string) (string, bool) {
	f := strings.Fields(options)
	val, found := "", false
	for i := 0; i < len(f); i++ {
		switch {
		case f[i] == flag && i+1 < len(f):
			val, found = f[i+1], true
			i++
		case strings.HasPrefix(f[i], flag+"="):
			val, found = strings.TrimPrefix(f[i], flag+"="), true
		}
	}
	return val, found
}

// settingsLaunch : model et effortLevel de premier niveau d'un settings.json (chaînes non vides) ; JSON illisible : rien.
func settingsLaunch(settingsJSON []byte) (model, effort string) {
	var s struct {
		Model       any `json:"model"`
		EffortLevel any `json:"effortLevel"`
	}
	if len(settingsJSON) == 0 || json.Unmarshal(settingsJSON, &s) != nil {
		return "", ""
	}
	model, _ = s.Model.(string)
	effort, _ = s.EffortLevel.(string)
	return strings.TrimSpace(model), strings.TrimSpace(effort)
}

// EffectiveLaunch : modèle et effort effectifs d'un projet. proj : nom ou identifiant du projet (clé de cfg.ProjectModels / ProjectEfforts) ;
// settingsJSON : contenu de .claude/settings.json du projet (nil : absent ou illisible) ; claudeOptions : CLAUDE_OPTIONS effectives.
// Une valeur de projet ou de compte hors liste fermée est ignorée (jamais tapée dans le shell).
func EffectiveLaunch(cfg Config, proj string, settingsJSON []byte, claudeOptions string) Launch {
	l := Launch{ModelSrc: LaunchSrcNone, EffortSrc: LaunchSrcNone}
	sm, se := settingsLaunch(settingsJSON)
	pick := func(opt, projV, setV, accV string, list []string) (string, string) {
		noAccount := projV == LaunchDefault // « Défaut de Claude Code » choisi pour ce projet : le compte n'est pas appliqué
		projV, accV = validLaunchValue(list, projV), validLaunchValue(list, accV)
		if noAccount {
			accV = ""
		}
		switch {
		case opt != "":
			return opt, LaunchSrcOptions
		case projV != "":
			return projV, LaunchSrcProject
		case setV != "":
			return setV, LaunchSrcSettings
		case accV != "":
			return accV, LaunchSrcAccount
		}
		return "", LaunchSrcNone
	}
	om, _ := optionValue(claudeOptions, "--model")
	oe, _ := optionValue(claudeOptions, "--effort")
	l.Model, l.ModelSrc = pick(om, projectKeyed(cfg.ProjectModels, proj), sm, cfg.ClaudeModel, Models)
	l.Effort, l.EffortSrc = pick(oe, projectKeyed(cfg.ProjectEfforts, proj), se, cfg.ClaudeEffort, Efforts)
	if l.Model == "" {
		l.ModelSrc = LaunchSrcNone
	}
	if l.Effort == "" {
		l.EffortSrc = LaunchSrcNone
	}
	return l
}

// projectKeyed : valeur d'un tableau par projet — clé exacte d'abord (identifiant complet d'un projet d'utilisateur), puis nom de base.
func projectKeyed(m map[string]string, proj string) string {
	if v := m[proj]; v != "" {
		return v
	}
	return m[filepath.Base(proj)]
}

// LaunchArgs : arguments à ajouter à la commande de claude (« --model m --effort e », précédés d'un espace), seulement pour les
// sources project et account ; options, settings et none : rien (Claude Code lit lui-même ses options et son settings.json).
func (l Launch) LaunchArgs() string {
	var b strings.Builder
	if (l.ModelSrc == LaunchSrcProject || l.ModelSrc == LaunchSrcAccount) && validLaunchValue(Models, l.Model) != "" {
		b.WriteString(" --model " + l.Model)
	}
	if (l.EffortSrc == LaunchSrcProject || l.EffortSrc == LaunchSrcAccount) && validLaunchValue(Efforts, l.Effort) != "" {
		b.WriteString(" --effort " + l.Effort)
	}
	return b.String()
}

// Masked : source prioritaire sur settings.json pour le teamleader (P7) — "options" | "project" | "" par réglage.
func (l Launch) Masked() (model, effort string) {
	m := func(src string) string {
		if src == LaunchSrcOptions || src == LaunchSrcProject {
			return src
		}
		return ""
	}
	return m(l.ModelSrc), m(l.EffortSrc)
}

// launchArgsOf : arguments --model / --effort à ajouter au lancement du projet path du poste (settings.json lu sur le disque ; absent ou illisible : traité comme absent).
func (c Config) launchArgsOf(path string) string {
	sj, _ := os.ReadFile(filepath.Join(path, ".claude", "settings.json"))
	return EffectiveLaunch(c, path, sj, c.ClaudeOptions).LaunchArgs()
}

// LaunchArgsWith : arguments --model / --effort pour un projet dont settings.json est déjà lu (mode serveur : lu par le compagnon) ; settingsJSON nil : absent.
func (c Config) LaunchArgsWith(proj string, settingsJSON []byte) string {
	return EffectiveLaunch(c, proj, settingsJSON, c.ClaudeOptions).LaunchArgs()
}

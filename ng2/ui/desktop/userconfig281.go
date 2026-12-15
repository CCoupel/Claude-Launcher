package desktop

import (
	"errors"
	"fmt"
	"os"
	"time"

	"claude-launcher-ng2/core"
)

// Pages Launcher et Conteneurs d'un utilisateur (#281 cycle 2, contracts/user-backends.md §7 bis) : les méthodes configFiles / configOpen / configModel /
// configValidate / configSave / configApply de l'admin, servies pour SES deux fichiers — config.json › conf (clés de config.conf admises) et env.yaml
// commun — sans jamais toucher au config.conf ni à l'env.yaml de l'admin. Hors R1 : les clés sont filtrées côté serveur.

// userConfFile : « config.conf » de l'espace — le fichier virtuel config.json › conf.
func (u *userSpace) userConfFile() core.ConfigFile {
	f := core.ConfigFile{Kind: core.ConfConf, Label: "config.conf — réglages du launcher de ton espace", Path: "config.json"}
	if st, err := os.Stat(u.sp.SettingsPath()); err == nil {
		f.Exists, f.ModTime, f.Size = true, st.ModTime(), st.Size()
	}
	return f
}

// userEnvFile : env.yaml commun de l'espace.
func (u *userSpace) userEnvFile() core.ConfigFile {
	f := core.ConfigFile{Kind: core.ConfLauncherEnv, Label: "env.json — environnement commun de tes conteneurs", Path: "env.json"}
	if _, jerr := os.Stat(u.sp.UserEnvPath()); jerr != nil && core.ConfExists(u.sp.UserEnvPath()) {
		core.EnsureConverted(u.sp.UserEnvPath(), nil) // YAML seul : converti à l'ouverture (#408)
	}
	if st, err := os.Stat(core.ConfActualPath(u.sp.UserEnvPath())); err == nil {
		f.Exists, f.ModTime, f.Size = true, st.ModTime(), st.Size()
	}
	return f
}

// userKindServed : le fichier désigné est l'un des deux fichiers propres à l'utilisateur.
func userKindServed(kind core.ConfigKind) bool {
	return kind == core.ConfConf || kind == core.ConfLauncherEnv
}

// userKindCall : méthode de configuration sur config.conf ou env.yaml de l'espace.
func (u *userSpace) userKindCall(c webCall, method string, kind core.ConfigKind, content, mtime string, changes []core.ConfigChange) (any, error) {
	switch method {
	case "configOpen":
		return u.userKindOpen(kind)
	case "configValidate":
		if kind == core.ConfConf {
			_, ps := core.ParseUserConfText(content)
			return map[string]any{"problems": nonNilProblems(ps), "merged": ""}, nil
		}
		return map[string]any{"problems": core.ScrubProblems(nonNilProblems(core.ValidateUserEnv([]byte(content)))), "merged": ""}, nil
	case "configModel":
		return u.userKindModel(kind)
	case "configSave":
		return u.userKindSave(kind, content, mtime)
	case "configApply":
		return u.userKindApply(kind, changes, mtime)
	}
	return nil, fmt.Errorf("%s : %s", method, msgNoSpaceMethod)
}

// nonNilProblems : problèmes sans valeur de l'utilisateur ; les messages de la conf sont fabriqués par le serveur (noms de clés connus ou tronqués, jamais une
// valeur) : seuls ceux de l'analyseur YAML de l'env.yaml passent par ScrubMessage.
func nonNilProblems(ps []core.ConfigProblem) []core.ConfigProblem {
	if ps == nil {
		return []core.ConfigProblem{}
	}
	return ps
}

func (u *userSpace) userKindOpen(kind core.ConfigKind) (ConfigDoc, error) {
	if kind == core.ConfConf {
		text, err := u.sp.UserConfText()
		if err != nil {
			return ConfigDoc{}, err
		}
		d := ConfigDoc{ConfigFile: u.userConfFile(), Content: text, MTime: u.sp.UserConfVersion(), Problems: []core.ConfigProblem{}}
		_, d.Problems = core.ParseUserConfText(text)
		d.Problems = nonNilProblems(d.Problems)
		return d, nil
	}
	content, mt, exists, err := u.sp.LoadUserEnv()
	if err != nil {
		return ConfigDoc{}, err
	}
	d := ConfigDoc{ConfigFile: u.userEnvFile(), Content: content, Problems: []core.ConfigProblem{}}
	if exists {
		d.MTime = mt.Format(time.RFC3339Nano)
	} else {
		d.Content, d.FromTemp = core.ConfigTemplate(core.ConfLauncherEnv), true
	}
	d.Problems = core.ScrubProblems(nonNilProblems(core.ValidateUserEnv([]byte(d.Content))))
	return d, nil
}

func (u *userSpace) userKindModel(kind core.ConfigKind) (any, error) {
	d, err := u.userKindOpen(kind)
	if err != nil {
		return nil, err
	}
	var model any
	var merr error
	switch kind {
	case core.ConfConf:
		var m core.ConfModel
		if m, merr = u.sp.UserConfModel(core.IfaceDesktop); merr == nil {
			model = m
		}
	default:
		content := d.Content
		if d.FromTemp {
			content = ""
		}
		model, merr = core.ReadLauncherEnvModel([]byte(content))
	}
	if merr != nil && len(d.Problems) == 0 {
		d.Problems = core.ScrubProblems([]core.ConfigProblem{{Severity: core.SevError, Message: merr.Error()}})
	}
	return map[string]any{"path": d.Path, "mtime": d.MTime, "exists": d.Exists, "problems": d.Problems, "model": model}, nil
}

// userKindResult : réponse d'enregistrement, même forme que celle de backends.yaml.
func (u *userSpace) userKindResult(kind core.ConfigKind, ps []core.ConfigProblem, err error) (any, error) {
	mtime := func() string {
		d, derr := u.userKindOpen(kind)
		if derr != nil {
			return ""
		}
		return d.MTime
	}
	switch {
	case errors.Is(err, core.ErrConfigConflict):
		return map[string]any{"conflict": true, "mtime": mtime(), "problems": nonNilProblems(ps)}, nil
	case errors.Is(err, core.ErrConfigInvalid):
		out := map[string]any{"invalid": true, "problems": nonNilProblems(ps), "mtime": mtime()}
		if len(ps) > 0 { // refus lisible aussi sous la forme {ok:false, msg} (mêmes clients que les autres écritures de l'espace)
			out["ok"], out["msg"] = false, ps[0].Message
		}
		return out, nil
	case err != nil:
		return nil, err
	}
	u.cfgChanged()
	return map[string]any{"saved": true, "problems": nonNilProblems(ps), "note": core.ConfigReloadNote(kind), "mtime": mtime()}, nil
}

// cfgChanged : un réglage de l'espace a changé — mode du jeton relu, état renvoyé (effets « immédiats » : mise en page, masquage, notifications).
func (u *userSpace) cfgChanged() {
	u.githubModeForget()
	u.cfgForget()
	for _, t := range u.allTerms() {
		t.applyNow()
	}
	u.pushState()
	u.kickCard()
}

func (u *userSpace) userKindSave(kind core.ConfigKind, content, mtime string) (any, error) {
	if kind == core.ConfConf {
		ps, err := u.sp.SaveUserConfText(content, mtime)
		return u.userKindResult(kind, ps, err)
	}
	var expected time.Time
	if mtime != "" {
		var perr error
		if expected, perr = time.Parse(time.RFC3339Nano, mtime); perr != nil {
			return nil, fmt.Errorf("date d'ouverture invalide : %v", perr)
		}
	}
	ps, err := u.sp.SaveUserEnv([]byte(content), expected)
	return u.userKindResult(kind, ps, err)
}

func (u *userSpace) userKindApply(kind core.ConfigKind, changes []core.ConfigChange, mtime string) (any, error) {
	if kind == core.ConfConf {
		ps, err := u.sp.ApplyUserConfChanges(changes, mtime)
		return u.userKindResult(kind, ps, err)
	}
	cur, _, _, err := u.sp.LoadUserEnv()
	if err != nil {
		return nil, err
	}
	out, aerr := core.ApplyConfigChanges(core.ConfLauncherEnv, []byte(cur), changes)
	if aerr != nil {
		return map[string]any{"invalid": true, "problems": core.ScrubProblems([]core.ConfigProblem{{Severity: core.SevError, Message: aerr.Error()}})}, nil
	}
	return u.userKindSave(kind, string(out), mtime)
}

// allTerms : les onglets ouverts de l'instance.
func (u *userSpace) allTerms() []*projTerm {
	u.tabs.mu.Lock()
	defer u.tabs.mu.Unlock()
	out := make([]*projTerm, 0, len(u.tabs.terms))
	for _, t := range u.tabs.terms {
		out = append(out, t)
	}
	return out
}

// baseConfig : la configuration effective de l'espace (défauts de la plateforme + sa conf), relue au plus toutes les 2 s : config() est appelée à chaque
// envoi d'état et à chaque lecture des terminaux. Un enregistrement la relit aussitôt (cfgForget).
func (u *userSpace) baseConfig() core.Config {
	u.cfgMu.Lock()
	defer u.cfgMu.Unlock()
	st, err := os.Stat(u.sp.SettingsPath())
	if u.cfgAt.IsZero() || time.Since(u.cfgAt) > 2*time.Second || err != nil || !st.ModTime().Equal(u.cfgMtime) { // une édition extérieure se voit aussitôt (mtime), sans relire à chaque envoi d'état
		u.cfgBase, u.cfgAt = u.sp.UserConfig(), time.Now()
		u.cfgMtime = time.Time{}
		if err == nil {
			u.cfgMtime = st.ModTime()
		}
	}
	c := u.cfgBase
	c.ProjectColors, c.ProjectLayouts, c.ProjectHideIdle = map[string]string{}, map[string]string{}, map[string]string{}
	c.Palette = append([]string(nil), c.Palette...)
	return c
}

func (u *userSpace) cfgForget() {
	u.cfgMu.Lock()
	u.cfgAt = time.Time{}
	u.cfgMu.Unlock()
}

// sessionGone : la session du projet a disparu (fin de claude). Projet d'utilisateur : seulement si l'absence est CERTAINE (une erreur d'exec ne ferme rien) ; admin : comme avant.
func (t *projTerm) sessionGone() bool {
	if t.user != nil {
		return t.user.e.SessionAbsentSure(t.ctr)
	}
	return !t.e.HasSession(t.ctr)
}

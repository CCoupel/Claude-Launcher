package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"claude-launcher-ng2/core"
)

// Jeton GitHub PROPRE à un projet (hotfix v8.2.3, contracts/user-backends.md §8 « Jeton GitHub propre à un projet ») : même forme que le jeton claude du projet (#287).
// Résolution : jeton du projet > jeton de l'identité (githubForOpen) > aucun. Jamais la valeur dans une réponse.

// githubForOpenProject : le jeton GitHub de l'ouverture d'un projet — celui du projet s'il existe et se lit, sinon celui de l'identité. Un jeton de projet illisible n'est pas
// remplacé en silence : note nommée, puis repli sur l'identité.
func (u *userSpace) githubForOpenProject(backend, cat, nm string) (token string, notes []string) {
	tok, err := u.sp.ProjectPat(backend, cat, nm)
	if err == nil && tok != "" {
		return tok, nil
	}
	tok, notes = u.githubForOpen()
	if err != nil {
		notes = append([]string{"jeton GitHub du projet illisible : ressaisis-le (repli sur ton jeton en attendant)"}, notes...)
	}
	return tok, notes
}

// effectiveGithubToken : le jeton GitHub que recevrait une session du projet maintenant ("" : aucun).
func (u *userSpace) effectiveGithubToken(backend, cat, nm string) string {
	tok, _ := u.githubForOpenProject(backend, cat, nm)
	return tok
}

// projectGithubStatus : {set, sha256?, login?, expires?, source: project|user|none, unreadable?} — la source EFFECTIVE à la prochaine ouverture ; jamais la valeur.
func (u *userSpace) projectGithubStatus(backend, cat, nm string) map[string]any {
	info, err := u.sp.ProjectPatStatus(backend, cat, nm)
	out := map[string]any{"set": info.Set, "source": "none"}
	if _, isHost := u.hostProjectDir(backend, cat, nm); isHost {
		out["host"] = true // projet de l'hôte : le jeton propre est sans effet (hotfix v8.2.3)
	}
	if info.Set {
		out["source"], out["sha256"] = "project", info.SHA256
		if info.Login != "" {
			out["login"] = info.Login
		}
		if info.Expires != "" {
			out["expires"] = info.Expires
		}
		return out
	}
	if err != nil {
		if errors.Is(err, core.ErrVaultUnreadable) {
			out["unreadable"] = true
		} else {
			out["error"] = core.ScrubMessage(err.Error())
		}
	}
	if tok, _, rerr := u.sp.ResolveGithubToken(&u.ghOAuth); rerr == nil && tok != "" {
		out["source"] = "user"
	}
	return out
}

// propagateProjectGithub : pose (ou retire, tok vide) le jeton GitHub dans la session tmux du SEUL projet s'il est en marche, sous le plafond d'exec. Le claude déjà lancé garde
// l'ancienne valeur ; ses nouveaux panes et la relance prennent la nouvelle.
func (u *userSpace) propagateProjectGithub(e core.Engine, p core.UserProject, tok string) {
	if !p.Running || p.Object == "" || e.B.Name == "" {
		return
	}
	if rel, gerr := u.gateOf().AcquireExec(u.sp.ID); gerr == nil {
		defer rel()
		_ = e.SetSessionGithubToken(p.Object, tok)
	}
}

// projectGithubCall : projectGithubTokenStatus | projectGithubTokenSet | projectGithubTokenDelete.
func (u *userSpace) projectGithubCall(c webCall, method string, raw json.RawMessage) (any, error) {
	var in struct {
		Path  string `json:"path"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("%s : arguments invalides", method)
	}
	token := in.Token
	in.Token = ""
	bn, cat, nm, err := core.ParseUserProjectID(in.Path)
	if err != nil || core.CheckUserBackendName(bn) != nil || core.ValidUserProjectName(cat) != "" || core.ValidUserProjectName(nm) != "" {
		return refusal("path", "invalid", "identifiant de projet invalide"), nil
	}
	var eng core.Engine
	var proj core.UserProject
	if dir, isHost := u.hostProjectDir(bn, cat, nm); isHost {
		if fi, serr := os.Stat(dir); serr != nil || !fi.IsDir() {
			return refusal("path", "invalid", "projet introuvable"), nil
		}
	} else {
		var ok bool
		if eng, proj, ok = u.owned(in.Path); !ok {
			return refusal("path", "invalid", "projet introuvable"), nil
		}
	}
	fail := func(msg string) (any, error) { return map[string]any{"ok": false, "msg": core.ScrubMessage(msg)}, nil }
	switch method {
	case "projectGithubTokenStatus":
		return u.projectGithubStatus(bn, cat, nm), nil
	case "projectGithubTokenSet":
		if msg := u.admitVerify(time.Now()); msg != "" {
			return map[string]any{"ok": false, "code": "rate", "status": 429, "msg": msg}, nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		res, serr := u.sp.ProjectPatSet(ctx, bn, cat, nm, token, core.SecretWrite{Source: "navigateur", User: c.userLabel()})
		token = ""
		if serr != nil {
			return fail(serr.Error())
		}
		u.propagateProjectGithub(eng, proj, u.effectiveGithubToken(bn, cat, nm))
		u.projectGithubAudit(c, "set", cat+"/"+nm)
		u.pushState()
		out := map[string]any{"ok": true, "login": res.Login}
		if res.Expires != "" {
			out["expires"] = res.Expires
		}
		return out, nil
	case "projectGithubTokenDelete":
		if derr := u.sp.ProjectPatDelete(bn, cat, nm, core.SecretWrite{Source: "navigateur", User: c.userLabel()}); derr != nil {
			return fail(derr.Error())
		}
		u.propagateProjectGithub(eng, proj, u.effectiveGithubToken(bn, cat, nm)) // retour au jeton de l'identité (ou aucun)
		u.projectGithubAudit(c, "delete", cat+"/"+nm)
		u.pushState()
		return map[string]any{"ok": true}, nil
	}
	return nil, fmt.Errorf("%s : %s", method, msgNoSpaceMethod)
}

// projectGithubAudit : user.vault.set | user.vault.delete {kind: github-project, project} — jamais la valeur.
func (u *userSpace) projectGithubAudit(c webCall, action, project string) {
	if u.audit == nil {
		return
	}
	role := ""
	if c.User != nil {
		role = c.User.Role
	}
	u.audit(core.AuditEntry{User: u.login, Role: role, Method: "user.vault." + action, Kind: "github-project", Project: project, OK: true})
}

// githubFollowErr : le jeton GitHub du projet n'a pas suivi (suppression, purge, déplacement) : journalisé, jamais un échec de l'opération.
func githubFollowErr(action string, err error) {
	if err != nil {
		log.Printf("jeton GitHub du projet non suivi (%s) : %s — à ressaisir ou supprimer dans les réglages du projet", action, core.ScrubMessage(err.Error()))
	}
}

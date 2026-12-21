package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"claude-launcher-ng2/core"
)

// Jeton GitHub de l'utilisateur (contracts/user-backends.md §8, §11, #281) : état, choix de la source, PAT. Jamais la valeur d'un jeton dans une réponse.

// githubPassAccessToken : la plateforme transmet le jeton de la connexion (chart auth.passAccessToken → CL_AUTH_PASS_ACCESS_TOKEN=1).
func githubPassAccessToken() bool { return os.Getenv("CL_AUTH_PASS_ACCESS_TOKEN") == "1" }

// githubCall : githubTokenStatus | githubTokenMode | githubPatSet | githubPatDelete.
func (u *userSpace) githubCall(c webCall, method string, raw json.RawMessage) (any, error) {
	fail := func(msg string) (any, error) { return map[string]any{"ok": false, "msg": core.ScrubMessage(msg)}, nil }
	switch method {
	case "githubTokenStatus":
		return u.githubStatus(), nil
	case "githubTokenMode":
		var in struct {
			Mode string `json:"mode"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, fmt.Errorf("%s : arguments invalides", method)
		}
		if in.Mode != core.GithubTokenPAT && in.Mode != core.GithubTokenOAuth {
			return fail("mode inconnu : pat ou oauth attendu")
		}
		if in.Mode == core.GithubTokenOAuth && !githubPassAccessToken() {
			return fail("la plateforme ne transmet pas le jeton de la connexion : demande son activation à l'administrateur, ou utilise un PAT")
		}
		if err := u.sp.UpdateSettings(func(st *core.UserSettings) error { st.GithubToken = in.Mode; return nil }); err != nil {
			return fail("enregistrement impossible")
		}
		u.githubModeForget()
		return map[string]any{"ok": true, "mode": in.Mode}, nil
	case "githubPatSet":
		var in struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, fmt.Errorf("%s : arguments invalides", method)
		}
		if msg := u.admitVerify(time.Now()); msg != "" {
			return map[string]any{"ok": false, "code": "rate", "status": 429, "msg": msg}, nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		res, err := u.sp.PatSet(ctx, in.Token, u.loginName(), core.SecretWrite{Source: "navigateur", User: c.userLabel()})
		in.Token = ""
		if err != nil {
			return fail(err.Error())
		}
		out := map[string]any{"ok": true, "login": res.Login, "expires": res.Expires}
		if res.Warning != "" {
			out["warning"] = res.Warning
		}
		return out, nil
	case "githubPatDelete":
		if err := u.sp.PatDelete(core.SecretWrite{Source: "navigateur", User: c.userLabel()}); err != nil {
			return fail(err.Error())
		}
		return map[string]any{"ok": true}, nil
	}
	return nil, fmt.Errorf("%s : %s", method, msgNoSpaceMethod)
}

// githubStatus : {mode, pat:{set, sha256, login, expires}, oauth:{available, present, since, expires}} — jamais une valeur de jeton.
func (u *userSpace) githubStatus() map[string]any {
	mode := core.GithubTokenPAT
	if st, err := u.sp.LoadSettings(); err == nil && st.GithubToken != "" {
		mode = st.GithubToken
	}
	pat, err := u.sp.PatStatus()
	out := map[string]any{"mode": mode, "pat": pat}
	if err != nil {
		out["patError"] = core.ScrubMessage(err.Error())
	}
	o := u.ghOAuth.State()
	oa := map[string]any{"available": githubPassAccessToken(), "present": o.Present}
	if !githubPassAccessToken() {
		oa["reason"] = "non transmis par la plateforme (auth.passAccessToken) : demande son activation à l'administrateur, ou utilise un PAT"
	}
	if o.Present {
		oa["since"], oa["expired"] = o.Since.UTC().Format(time.RFC3339), o.Expired
		if !o.Expires.IsZero() {
			oa["expires"] = o.Expires.UTC().Format(time.RFC3339)
		}
	}
	out["oauth"] = oa
	return out
}

// githubForOpen : le jeton résolu pour l'ouverture d'un projet (choix de l'utilisateur : PAT du coffre ou jeton de la connexion) et les notes nommées. Mode
// oauth sans jeton : ouverture sans jeton avec la note P1, jamais de repli sur le PAT. Coffre non conforme : ouverture sans jeton, la raison est dite.
func (u *userSpace) githubForOpen() (token string, notes []string) {
	tok, src, err := u.sp.ResolveGithubToken(&u.ghOAuth)
	if err != nil {
		return "", []string{core.ScrubMessage(err.Error())}
	}
	if tok == "" {
		if st, lerr := u.sp.LoadSettings(); lerr == nil && st.GithubToken == core.GithubTokenOAuth {
			if githubPassAccessToken() {
				notes = append(notes, "jeton de la connexion absent : `gh`, git et milestones sans accès GitHub — choisis un PAT ou reconnecte-toi")
			} else {
				notes = append(notes, "jeton de la connexion non transmis par la plateforme : `gh`, git et milestones sans accès GitHub — choisis un PAT ou demande l'activation à l'administrateur")
			}
		}
		return "", notes
	}
	if src == core.GithubSourceOAuth {
		if o := u.ghOAuth.State(); o.Present && o.Expired {
			notes = append(notes, "jeton de la connexion expiré (refusé par GitHub) : reconnecte-toi ou utilise un PAT")
		}
	}
	return tok, notes
}

// githubAlertKind : type de bandeau d'une note d'ouverture (préfixe « github- » : jamais masquable côté utilisateur).
func githubAlertKind(note string) string {
	switch {
	case strings.Contains(note, "`gh` absent"):
		return "github-gh"
	case strings.Contains(note, "claude sans jeton"):
		return "claude-absent"
	case strings.Contains(note, "jeton claude refusé"):
		return "claude-refuse"
	case strings.Contains(note, "jeton claude créé il y a 11 mois"):
		return "claude-vieux"
	case strings.Contains(note, "session créée avant le correctif de sécurité"):
		return "ctr-argv"
	case strings.Contains(note, "consigne du navigateur non installée"):
		return "claude-hook"
	case strings.Contains(note, "tmux"):
		return "github-tmux"
	case strings.Contains(note, "jeton de la connexion absent"), strings.Contains(note, "jeton de la connexion non transmis"):
		return "github-oauth"
	case strings.Contains(note, "expiré"):
		return "github-expire"
	case strings.Contains(note, "configuration git impossible"):
		return "github-setup"
	case strings.Contains(note, "coffre non conforme"), strings.Contains(note, "jeton GitHub du projet illisible"):
		return "github-vault"
	case strings.Contains(note, "env.yaml") || strings.Contains(note, "setup en échec") || strings.Contains(note, "on_start en échec"):
		return "ctr-env"
	case strings.Contains(note, "variables d'environnement non transmises") || strings.Contains(note, "variables d'environnement ignorées"):
		return "ctr-env"
	}
	return "github-misc"
}

// setGithubNotices : les notes de la dernière ouverture remplacent les précédentes (vide : plus de bandeau).
func (u *userSpace) setGithubNotices(notes []string) { u.setProjectNotices(notes, "", "") }

// setProjectNotices : comme setGithubNotices, pour les notes d'UN projet (#311) : chaque texte nomme le projet (« cat/proj : … ») et l'alerte porte son chemin de ligne (champ project).
// #349 : les notes sont rangées PAR PROJET (clé « projet|genre ») : l'ouverture d'un projet ne remplace que les siennes — sinon l'ouverture d'un autre projet (ou la reconnexion d'un onglet) effaçait aussitôt le bandeau « environnement modifié non appliqué ».
// project vide (setGithubNotices) : notes du compte, qui remplacent l'ensemble comme avant.
func (u *userSpace) setProjectNotices(notes []string, project, label string) {
	u.tabs.mu.Lock()
	defer u.tabs.mu.Unlock()
	if u.ghNotices == nil {
		u.ghNotices, u.ghNoticeProj = map[string]string{}, map[string]string{}
	}
	for key := range u.ghNotices { // les notes précédentes de CE projet (ou du compte) sont remplacées
		if project == "" || u.ghNoticeProj[key] == project { // notes du compte (setGithubNotices) : remplacent tout, comme avant
			delete(u.ghNotices, key)
			delete(u.ghNoticeProj, key)
		}
	}
	for _, n := range notes {
		key := project + "|" + githubAlertKind(n)
		if u.ghNotices[key] == "" {
			if label != "" {
				n = label + " : " + n
			}
			u.ghNotices[key], u.ghNoticeProj[key] = n, project
		}
	}
}

// githubAlerts : bandeaux nommés du snapshot de l'utilisateur — les notes de la dernière ouverture et l'échéance du jeton de la connexion (orange,
// jamais cliquables, jamais masquables). Même composant d'alertes que l'admin.
func (u *userSpace) githubAlerts() []Alert {
	u.tabs.mu.Lock()
	m := make(map[string]string, len(u.ghNotices))
	for k, v := range u.ghNotices {
		m[k] = v
	}
	pm := make(map[string]string, len(u.ghNoticeProj))
	for k, v := range u.ghNoticeProj {
		pm[k] = v
	}
	u.tabs.mu.Unlock()
	if u.githubModeCached() == core.GithubTokenOAuth {
		if o := u.ghOAuth.State(); o.Present {
			if o.Expired {
				m["|github-expire"] = "jeton de la connexion expiré (refusé par GitHub) : reconnecte-toi ou utilise un PAT"
			}
		}
	}
	kinds := make([]string, 0, len(m))
	for k := range m {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	out := []Alert{}
	for _, k := range kinds {
		kind := k[strings.LastIndex(k, "|")+1:] // clé « projet|genre » (#349)
		out = append(out, Alert{Kind: kind, Text: core.ScrubMessage(m[k]), Color: "orange", Click: false, Project: pm[k]})
	}
	return append(out, u.claudeUsageAlerts()...)
}

// githubModeCached : choix du jeton (pat | oauth), relu au plus toutes les 5 s — githubAlerts est appelé à chaque envoi d'état. githubTokenMode l'invalide.
func (u *userSpace) githubModeCached() string {
	u.modeMu.Lock()
	defer u.modeMu.Unlock()
	if time.Since(u.modeAt) > 5*time.Second {
		u.modeVal = ""
		if st, err := u.sp.LoadSettings(); err == nil {
			u.modeVal = st.GithubToken
		}
		u.modeAt = time.Now()
	}
	return u.modeVal
}

func (u *userSpace) githubModeForget() {
	u.modeMu.Lock()
	u.modeAt = time.Time{}
	u.modeMu.Unlock()
}

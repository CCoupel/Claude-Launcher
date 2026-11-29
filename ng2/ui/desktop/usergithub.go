package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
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
		u.prefsMu.Lock()
		defer u.prefsMu.Unlock()
		st, err := u.sp.LoadSettings()
		if err != nil {
			return fail("réglages illisibles")
		}
		st.GithubToken = in.Mode
		if err := u.sp.SaveSettings(st); err != nil {
			return fail("enregistrement impossible")
		}
		return map[string]any{"ok": true, "mode": in.Mode}, nil
	case "githubPatSet":
		var in struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, fmt.Errorf("%s : arguments invalides", method)
		}
		if msg := u.admitSecret(time.Now()); msg != "" {
			return map[string]any{"ok": false, "code": "rate", "status": 429, "msg": msg}, nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		res, err := u.sp.PatSet(ctx, in.Token, u.login, core.SecretWrite{Source: "navigateur", User: c.userLabel()})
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
		oa["reason"] = "la plateforme ne transmet pas le jeton de la connexion (auth.passAccessToken) : demande son activation à l'administrateur, ou utilise un PAT"
	}
	if o.Present {
		oa["since"], oa["expires"] = o.Since.UTC().Format(time.RFC3339), o.Expires.UTC().Format(time.RFC3339)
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
			notes = append(notes, "jeton de la connexion absent : `gh`, git et milestones sans accès GitHub — choisis un PAT ou demande l'activation à l'administrateur")
		}
		return "", notes
	}
	if src == core.GithubSourceOAuth {
		if o := u.ghOAuth.State(); o.Present && time.Until(o.Expires) <= 0 {
			notes = append(notes, "jeton de la connexion expiré (8 h) : reconnecte-toi ou utilise un PAT")
		}
	}
	return tok, notes
}

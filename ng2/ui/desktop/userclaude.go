package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"claude-launcher-ng2/core"
)

// Jeton claude de l'utilisateur (contracts/user-backends.md §4, §11, #286) : état, collage (vérifié), suppression. Jamais la valeur dans une réponse.

// claudeCall : claudeTokenStatus | claudeTokenSet | claudeTokenDelete.
func (u *userSpace) claudeCall(c webCall, method string, raw json.RawMessage) (any, error) {
	fail := func(msg string) (any, error) { return map[string]any{"ok": false, "msg": core.ScrubMessage(msg)}, nil }
	switch method {
	case "claudeTokenStatus":
		return u.claudeStatus(), nil
	case "claudeTokenSet":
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
		since, err := u.sp.ClaudeTokenSet(ctx, in.Token, core.SecretWrite{Source: "navigateur", User: c.userLabel()})
		in.Token = ""
		if err != nil {
			return fail(err.Error())
		}
		u.claudeUsageForget() // la consommation est relue avec ce jeton
		u.pushState()
		return map[string]any{"ok": true, "since": since.Format(time.RFC3339)}, nil
	case "claudeTokenDelete":
		if err := u.sp.ClaudeTokenDelete(core.SecretWrite{Source: "navigateur", User: c.userLabel()}); err != nil {
			return fail(err.Error())
		}
		u.claudeUsageForget()
		u.pushState()
		return map[string]any{"ok": true}, nil
	}
	return nil, fmt.Errorf("%s : %s", method, msgNoSpaceMethod)
}

// claudeStatus : {set, sha256, since, usage:{ok, err?}} — jamais la valeur.
func (u *userSpace) claudeStatus() map[string]any {
	info, err := u.sp.ClaudeTokenStatus()
	out := map[string]any{"set": info.Set}
	if info.Set {
		out["sha256"] = info.SHA256
		if !info.Since.IsZero() {
			out["since"] = info.Since.UTC().Format(time.RFC3339)
		}
	}
	if err != nil {
		out["error"] = core.ScrubMessage(err.Error())
	}
	out["usage"] = u.claudeUsageState()
	return out
}

// claudeForOpen : le jeton claude de l'utilisateur pour l'ouverture d'un projet (le même pour toutes ses sessions) et les notes nommées : absent, refusé au dernier
// relevé, vieux de 11 mois, coffre non conforme. La session s'ouvre toujours : sans jeton, claude demandera /login.
func (u *userSpace) claudeForOpen() (token string, notes []string) {
	tok, err := u.sp.ReadClaudeToken()
	if err != nil {
		return "", []string{core.ScrubMessage(err.Error())}
	}
	if tok == "" {
		return "", []string{"claude sans jeton : colle un jeton (claude setup-token) dans Réglages › Launcher › Consommation"}
	}
	if info, _ := u.claudeTokenInfo(); !info.Since.IsZero() && time.Since(info.Since) > core.ClaudeTokenOld {
		notes = append(notes, claudeOldMsg)
	}
	u.usageCache.mu.Lock()
	refused := u.usageCache.have && u.usageCache.usage.Expired
	u.usageCache.mu.Unlock()
	if refused {
		notes = append(notes, claudeRefusedMsg)
	}
	return tok, notes
}

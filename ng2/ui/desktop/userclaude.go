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
	case "claudeUsageRefresh":
		return u.claudeUsageRefresh(), nil
	case "claudeTokenStatus":
		return u.claudeStatus(), nil
	case "claudeTokenSet":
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
		since, err := u.sp.ClaudeTokenSet(ctx, in.Token, core.SecretWrite{Source: "navigateur", User: c.userLabel()})
		in.Token = ""
		if err != nil {
			return fail(err.Error())
		}
		u.claudeUsageForget() // la consommation est relue avec ce jeton
		tok, _ := u.sp.ReadClaudeToken()
		u.propagateClaudeToken(tok) // les sessions déjà ouvertes : nouveaux panes avec le nouveau jeton (P4)
		u.pushState()
		out := map[string]any{"ok": true, "since": since.Format(time.RFC3339), "usageReadable": true}
		if info, _ := u.sp.ClaudeTokenStatus(); info.UsageUnreadable {
			out["usageReadable"], out["warning"] = false, claudeUnreadableMsg
		}
		return out, nil
	case "claudeTokenDelete":
		u.claudeUsageForget() // avant la suppression : l'entrée partagée de l'empreinte de l'ancien jeton est purgée
		if err := u.sp.ClaudeTokenDelete(core.SecretWrite{Source: "navigateur", User: c.userLabel()}); err != nil {
			return fail(err.Error())
		}
		u.claudeUsageForget()
		u.propagateClaudeToken("") // retiré des sessions ouvertes (nouveaux panes) : plus de jeton supprimé qui traîne
		u.pushState()
		return map[string]any{"ok": true}, nil
	}
	return nil, fmt.Errorf("%s : %s", method, msgNoSpaceMethod)
}

// claudeStatus : {set, sha256, since, usage:{ok, err?}} — jamais la valeur.
func (u *userSpace) claudeStatus() map[string]any {
	info, err := u.sp.ClaudeTokenStatus()
	out := map[string]any{"set": info.Set, "source": "none"}
	if info.Set {
		out["source"] = "token"
		out["sha256"] = info.SHA256
		if !info.Since.IsZero() {
			out["since"] = info.Since.UTC().Format(time.RFC3339)
		}
	}
	if err != nil {
		out["error"] = core.ScrubMessage(err.Error())
	}
	out["usage"] = u.claudeUsageState()
	if info.UsageUnreadable {
		out["usage"] = map[string]any{"ok": false, "unreadable": true, "err": claudeUnreadableMsg}
	}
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

// propagateClaudeToken : pose (ou retire, tok vide) CLAUDE_CODE_OAUTH_TOKEN dans la session tmux de chaque projet EN MARCHE de l'utilisateur, en tâche de fond, sous
// le plafond d'exec (jamais de démarrage). Le claude déjà lancé garde l'ancienne valeur ; les nouveaux panes et teammates prennent la nouvelle.
func (u *userSpace) propagateClaudeToken(tok string) {
	type target struct{ backend, obj, srv string }
	var ts []target
	u.proj.mu.Lock()
	for b, d := range u.proj.disc {
		if d == nil || d.err != nil {
			continue
		}
		for _, p := range d.projects {
			if p.Running && p.Object != "" {
				ts = append(ts, target{b, p.Object, p.Server})
			}
		}
	}
	u.proj.mu.Unlock()
	if len(ts) == 0 {
		return
	}
	go func() {
		es, _, err := u.engines()
		if err != nil {
			return
		}
		for _, t := range ts {
			eng, ok := es[t.backend]
			if !ok {
				continue
			}
			eng = eng.ForProject(core.UserProject{Server: t.srv})
			if rel, gerr := u.gateOf().AcquireExec(u.sp.UID); gerr == nil {
				_ = eng.SetSessionClaudeToken(t.obj, tok)
				rel()
			}
		}
	}()
}

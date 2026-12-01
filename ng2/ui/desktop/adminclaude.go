package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"claude-launcher-ng2/core"
)

// Jeton claude d'un COMPTE ADMIN (contracts/user-backends.md §4 « Admin : même mécanique que l'utilisateur », #286, PA1) : même boîte, mêmes méthodes, coffre propre à chaque
// compte (<config>/admins/<compte>/vault/_claude/). Source : le jeton collé, sinon les identifiants du hub (.claude commun, /login), sinon rien — et la source est dite.

type adminClaudeState struct {
	mu        sync.Mutex
	verifs    map[string][]time.Time // vérifications de jeton par compte (plafond dédié)
	openers   map[string]string      // projet → compte qui a CRÉÉ la session ouverte (posé à la création de l'onglet, effacé à la fermeture)
	refreshed time.Time
	accts     adminAccts                           // instances mandataires des comptes (consommation par compte, J3)
	next      map[string]string                    // projet → compte dont l'ouverture est demandée (consommé par adminTokenForOpen)
	apply     func(e core.Engine, ctr, tok string) // pose ou retire le jeton d'une session ouverte (remplacé par les tests)
}

func adminAccount(c webCall) (string, error) {
	if c.User == nil { // fenêtre native, accès par jeton : le poste local
		return "local-admin", nil
	}
	return core.AdminAccountOf(*c.User)
}

// noteOpener : retient le compte qui ouvre le projet (open, reattach).
func (a *App) noteOpener(c webCall, raw json.RawMessage) {
	var arg struct {
		Path string `json:"path"`
	}
	if json.Unmarshal(raw, &arg) != nil || arg.Path == "" {
		return
	}
	acc, err := adminAccount(c)
	if err != nil { // pas un compte admin (users.enabled=false : un utilisateur passe par l'App commune) : aucun ouvreur, jamais le jeton du dernier admin
		a.adminClaude.mu.Lock()
		delete(a.adminClaude.next, arg.Path)
		a.adminClaude.mu.Unlock()
		return
	}
	a.mu.Lock()
	cur := a.terms[arg.Path]
	a.mu.Unlock()
	if cur != nil && !cur.isReadOnly() && cur.info().State != "error" { // onglet vivant : un rattachement n'en change pas l'ouvreur (a.open le garde tel quel)
		return
	}
	a.adminClaude.mu.Lock()
	if a.adminClaude.next == nil {
		a.adminClaude.next = map[string]string{}
	}
	a.adminClaude.next[arg.Path] = acc // devient l'ouvreur quand l'onglet est réellement créé (adminTokenForOpen), jamais à un simple rattachement
	a.adminClaude.mu.Unlock()
}

// forgetOpener : plus d'ouvreur connu pour ce projet (session fermée, ou ouverte par un compte qui n'est pas admin).
func (a *App) forgetOpener(path string) {
	a.adminClaude.mu.Lock()
	delete(a.adminClaude.openers, path)
	a.adminClaude.mu.Unlock()
}

// adminTokenForOpen : à la CRÉATION de l'ouverture d'un projet — le compte demandeur devient l'ouvreur de la session, et son jeton collé est rendu ("" : aucun, les
// identifiants du hub servent alors ; aucun demandeur admin : jamais le jeton d'un autre).
func (a *App) adminTokenForOpen(path string) string {
	a.adminClaude.mu.Lock()
	acc := a.adminClaude.next[path]
	delete(a.adminClaude.next, path)
	if a.adminClaude.openers == nil {
		a.adminClaude.openers = map[string]string{}
	}
	if acc == "" {
		delete(a.adminClaude.openers, path)
	} else {
		a.adminClaude.openers[path] = acc
	}
	a.adminClaude.mu.Unlock()
	if acc == "" {
		return ""
	}
	tok, _ := core.AdminClaudeStore(acc).ReadClaudeToken()
	return tok
}

// adminClaudeCall : claudeTokenStatus | claudeTokenSet | claudeTokenDelete du compte appelant. Jamais la valeur dans une réponse.
func (a *App) adminClaudeCall(c webCall, method string, raw json.RawMessage) (any, error) {
	fail := func(msg string) (any, error) { return map[string]any{"ok": false, "msg": core.ScrubMessage(msg)}, nil }
	acc, err := adminAccount(c)
	if err != nil {
		return fail("compte admin indéterminé : " + err.Error())
	}
	st := core.AdminClaudeStore(acc)
	switch method {
	case "claudeUsageRefresh": // v7.1.0 : la consommation de l'admin est celle des identifiants du hub (relevé commun) ; relecture demandée, au plus une par minute
		a.adminClaude.mu.Lock()
		left := time.Minute - time.Since(a.adminClaude.refreshed)
		if !a.adminClaude.refreshed.IsZero() && left > 0 {
			a.adminClaude.mu.Unlock()
			return map[string]any{"ok": false, "retryIn": int(left/time.Second) + 1, "msg": "une lecture par minute au plus : réessaie dans un instant"}, nil
		}
		a.adminClaude.refreshed = time.Now()
		a.adminClaude.mu.Unlock()
		go a.readUsage()
		return map[string]any{"ok": true}, nil
	case "claudeTokenStatus":
		return a.adminClaudeStatus(acc, st), nil
	case "claudeTokenSet":
		var in struct {
			Token string `json:"token"`
		}
		if json.Unmarshal(raw, &in) != nil {
			return nil, fmt.Errorf("%s : arguments invalides", method)
		}
		a.adminClaude.mu.Lock()
		if a.adminClaude.verifs == nil {
			a.adminClaude.verifs = map[string][]time.Time{}
		}
		l := a.adminClaude.verifs[acc]
		msg := admitVerifyList(&l, time.Now())
		a.adminClaude.verifs[acc] = l
		a.adminClaude.mu.Unlock()
		if msg != "" {
			return map[string]any{"ok": false, "code": "rate", "status": 429, "msg": msg}, nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		since, serr := st.ClaudeTokenSet(ctx, in.Token, core.SecretWrite{Source: "navigateur", User: c.userLabel()})
		in.Token = ""
		if serr != nil {
			return fail(serr.Error())
		}
		a.adminAcct(acc).claudeUsageForget() // la consommation de ce compte est relue avec le nouveau jeton
		a.propagateAdminClaude(acc, st)
		out := map[string]any{"ok": true, "since": since.Format(time.RFC3339), "usageReadable": true}
		if info, _ := st.ClaudeTokenStatus(); info.UsageUnreadable {
			out["usageReadable"], out["warning"] = false, claudeUnreadableMsg
		}
		return out, nil
	case "claudeTokenDelete":
		a.adminAcct(acc).claudeUsageForget() // avant la suppression : purge l'entrée partagée de l'ancienne empreinte
		if derr := st.ClaudeTokenDelete(core.SecretWrite{Source: "navigateur", User: c.userLabel()}); derr != nil {
			return fail(derr.Error())
		}
		a.adminAcct(acc).claudeUsageForget() // la consommation de ce compte est relue avec le nouveau jeton
		a.propagateAdminClaude(acc, st)
		return map[string]any{"ok": true}, nil
	}
	return nil, fmt.Errorf("%s : méthode inconnue", method)
}

// adminClaudeStatus : {set, sha256, since, source: token|hub|none, hub, usage} — la source est dite ; jamais la valeur.
func (a *App) adminClaudeStatus(acc string, st core.ClaudeStore) map[string]any {
	info, err := st.ClaudeTokenStatus()
	out := map[string]any{"set": info.Set, "hub": core.HubClaudeLogin(), "source": "none"}
	switch {
	case info.Set:
		out["source"], out["sha256"] = "token", info.SHA256
		if !info.Since.IsZero() {
			out["since"] = info.Since.UTC().Format(time.RFC3339)
		}
	case core.HubClaudeLogin():
		out["source"] = "hub"
	}
	// source EFFECTIVE de la consommation (#290) : le jeton collé du compte s'il y en a un (instantané par client), sinon les identifiants du hub
	out["tokenSet"], out["usageSource"] = info.Set, "none"
	switch {
	case info.Set:
		out["usageSource"] = "token"
		out["usage"] = a.adminAcct(acc).claudeUsageState()
	case core.HubClaudeLogin():
		out["usageSource"] = "hub"
	}
	if err != nil {
		out["error"] = core.ScrubMessage(err.Error())
	}
	if info.UsageUnreadable {
		out["usage"] = map[string]any{"ok": false, "unreadable": true, "err": claudeUnreadableMsg}
	}
	return out
}

// propagateAdminClaude : pose ou retire CLAUDE_CODE_OAUTH_TOKEN dans la session de chaque projet conteneur OUVERT par ce compte (les nouveaux panes en héritent).
func (a *App) propagateAdminClaude(acc string, st core.ClaudeStore) {
	tok, _ := st.ReadClaudeToken()
	type target struct {
		e    core.Engine
		ctr  string
		host *projTerm
	}
	var ts []target
	a.mu.Lock()
	a.adminClaude.mu.Lock()
	for path, t := range a.terms {
		if a.adminClaude.openers[path] == acc {
			t.mu.Lock()
			e, ctr := t.e, t.ctr
			t.mu.Unlock()
			if ctr != "" {
				ts = append(ts, target{e: e, ctr: ctr})
			} else if t.host.Load() {
				ts = append(ts, target{host: t})
			}
		}
	}
	a.adminClaude.mu.Unlock()
	a.mu.Unlock()
	if len(ts) == 0 {
		return
	}
	apply := a.adminClaude.apply
	if apply == nil {
		apply = func(e core.Engine, ctr, tok string) { _ = e.SetSessionClaudeToken(ctr, tok) }
	}
	go func() {
		for _, t := range ts {
			if t.host != nil { // session de l'hôte : variable de session du tmux local ; le claude déjà lancé garde l'ancienne valeur
				_, sess := t.host.hostTarget()
				if sess != "" {
					_ = setHostClaudeToken(t.host.localTmux, "="+sess, tok)
				}
				continue
			}
			apply(t.e, t.ctr, tok)
		}
	}()
}

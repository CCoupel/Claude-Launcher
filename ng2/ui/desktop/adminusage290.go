package desktop

import (
	"bytes"
	"encoding/json"
	"sync"
	"time"

	"claude-launcher-ng2/core"
)

// Consommation et bandeaux claude PAR COMPTE ADMIN (#290, J3 ; contracts/user-backends.md §4 « Admin ») : l'instantané de l'interface de l'admin est commun à tous ses clients ; ce qui vient
// du jeton collé d'un compte (consommation, ligne de connexion, alertes claude-*) est superposé à l'état envoyé à CE compte seulement. Sans jeton collé, l'état est celui d'aujourd'hui
// (identifiants du hub, /api/oauth/usage, borne de 60 s). Même code de lecture que l'utilisateur (en-têtes de limites), même cache par empreinte, recul 429 par jeton.

type adminAccts struct {
	mu sync.Mutex
	m  map[string]*userSpace
}

// adminAcct : l'instance « mandataire » du compte — ni backends ni projets, seulement la lecture de sa consommation avec SON jeton.
func (a *App) adminAcct(acc string) *userSpace {
	a.adminClaude.accts.mu.Lock()
	defer a.adminClaude.accts.mu.Unlock()
	if a.adminClaude.accts.m == nil {
		a.adminClaude.accts.m = map[string]*userSpace{}
	}
	u := a.adminClaude.accts.m[acc]
	if u == nil {
		u = &userSpace{
			acctKey:   "admin:" + acc,
			storeFn:   func() core.ClaudeStore { return core.AdminClaudeStore(acc) },
			refreshFn: func() int { return max(a.conf().UsageRefreshSec, core.MinUserUsageRefreshSec) }, // une lecture par jeton coûte un jeton généré : 300 s au moins
			openFn:    func() bool { a.mu.Lock(); defer a.mu.Unlock(); return len(a.terms) > 0 },
			notifyFn:  a.changed,
			done:      make(chan struct{}),
		}
		a.adminClaude.accts.m[acc] = u
	}
	return u
}

// overlayAdminState : superpose à l'état d'interface st (JSON décodé) ce qui vient du jeton collé du compte acc. Sans jeton collé : rien (la consommation des identifiants du hub), sauf le
// bandeau « claude sans jeton » quand aucune source n'existe (ni jeton collé, ni connexion /login du hub : même règle que l'utilisateur, #416).
func (a *App) overlayAdminState(acc string, st map[string]any) {
	u := a.adminAcct(acc)
	info, _ := u.claudeTokenInfo()
	alerts, _ := st["alerts"].([]any)
	add := func(al Alert) {
		raw, _ := json.Marshal(al)
		var m any
		_ = json.Unmarshal(raw, &m)
		alerts = append(alerts, m)
	}
	if !info.Set {
		if !core.HubClaudeLogin() {
			add(Alert{Kind: "claude-absent", Text: "claude sans jeton : colle un jeton (claude setup-token) dans Réglages › Launcher › Consommation", Color: "orange"})
			st["alerts"] = alerts
		}
		return
	}
	var tmp Snapshot
	u.fillUserUsage(&tmp)
	for _, k := range []string{"usage", "usageMsg", "stale", "usageAt", "login", "loginBad"} {
		delete(st, k)
	}
	if len(tmp.Usage) > 0 {
		st["usage"] = tmp.Usage
	}
	if tmp.UsageMsg != "" {
		st["usageMsg"] = tmp.UsageMsg
	}
	if tmp.Stale != "" {
		st["stale"] = tmp.Stale
	}
	if tmp.UsageAt != "" {
		st["usageAt"] = tmp.UsageAt
	}
	if tmp.Login != "" {
		st["login"] = tmp.Login
	}
	if tmp.LoginBad {
		st["loginBad"] = true
	}
	for _, al := range u.claudeUsageAlerts() {
		add(al)
	}
	if !info.Since.IsZero() && time.Since(info.Since) > core.ClaudeTokenOld {
		add(Alert{Kind: "claude-vieux", Text: claudeOldMsg, Color: "orange"})
	}
	u.usageCache.mu.Lock()
	refused := u.usageCache.refused
	u.usageCache.mu.Unlock()
	if refused {
		add(Alert{Kind: "claude-refuse", Text: claudeRefusedMsg, Color: "orange"})
	}
	st["alerts"] = alerts
}

// personalizeState : l'évènement « state » (JSON complet {"name":"state","data":{…}}) personnalisé pour le compte acc ; autres évènements ou compte sans jeton à superposer : inchangé.
func (a *App) personalizeState(b []byte, acc string) []byte {
	// json.Marshal d'une map trie les clés : « name » vient en tête ({"name":"state","data":…}) OU en queue ({"data":…,"name":"state"}, forme de emitTo / sendTo) — #400
	if !bytes.HasPrefix(b, []byte(`{"name":"state"`)) && !bytes.HasSuffix(b, []byte(`,"name":"state"}`)) {
		return b
	}
	var ev struct {
		Name string         `json:"name"`
		Data map[string]any `json:"data"`
	}
	if json.Unmarshal(b, &ev) != nil || ev.Data == nil {
		return b
	}
	a.overlayAdminState(acc, ev.Data)
	out, err := json.Marshal(ev)
	if err != nil {
		return b
	}
	return out
}

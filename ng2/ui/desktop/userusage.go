package desktop

import (
	"context"
	"sync"
	"time"

	"claude-launcher-ng2/core"
)

// Consommation claude.ai de l'UTILISATEUR (#286, contracts/user-backends.md §4) : lue par le launcher avec le jeton du coffre de l'utilisateur, mêmes champs
// et même présentation que l'admin (usage, usageMsg, stale, login, loginBad), quel que soit le projet sélectionné. Cache en mémoire, aucun fichier.

// userUsageEvery : relecture ; var : réduite par les tests. 0 : USAGE_REFRESH_SEC de la conf de l'utilisateur (≥ 300 s).
var userUsageEvery = atomicDuration(0)

const (
	claudeUnreadableMsg = "jeton enregistré : la consommation n'est pas lisible avec un jeton setup-token (portée insuffisante) ; elle reste visible dans claude (/usage)"
	claudeAbsentMsg     = "jeton claude absent : colle un jeton (claude setup-token) dans Réglages › Launcher › Consommation"
	claudeRefusedMsg    = "jeton claude refusé ou expiré : recrée-le"
	claudeOldMsg        = "jeton claude créé il y a 11 mois : à renouveler"
)

type userUsageCache struct {
	mu      sync.Mutex
	usage   core.Usage
	have    bool
	at      time.Time // dernière tentative
	until   time.Time // pas de lecture avant (échec, 429)
	wait    time.Duration
	loading bool
	gen     int // change à chaque jeton collé ou supprimé : une lecture en cours avec l'ancien jeton est ignorée
	tok     core.ClaudeTokenInfo
	tokErr  string
	tokAt   time.Time
}

// claudeUsageForget : un nouveau jeton (ou plus de jeton) : consommation et état relus.
func (u *userSpace) claudeUsageForget() {
	c := &u.usageCache
	c.mu.Lock()
	c.usage, c.have, c.at, c.until, c.wait, c.tokAt = core.Usage{}, false, time.Time{}, time.Time{}, 0, time.Time{}
	c.gen++
	c.mu.Unlock()
}

// claudeTokenInfo : état du jeton (jamais la valeur), relu au plus toutes les 5 s — appelé à chaque envoi d'état.
func (u *userSpace) claudeTokenInfo() (core.ClaudeTokenInfo, string) {
	c := &u.usageCache
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.tokAt) > 5*time.Second {
		info, err := u.sp.ClaudeTokenStatus()
		c.tok, c.tokErr = info, ""
		if err != nil {
			c.tokErr = core.ScrubMessage(err.Error())
		}
		c.tokAt = time.Now()
	}
	return c.tok, c.tokErr
}

// fillUserUsage : champs de consommation et de connexion de l'état. Jamais d'attente : la lecture part en tâche de fond et l'état est renvoyé à sa fin.
func (u *userSpace) fillUserUsage(s *Snapshot) {
	info, terr := u.claudeTokenInfo()
	if !info.Set {
		s.UsageMsg = claudeAbsentMsg
		if terr != "" {
			s.UsageMsg = terr
		}
		return
	}
	if info.UsageUnreadable { // jeton valable pour l'inférence mais refusé par le point de consommation : rien à lire, rien d'« expiré »
		s.UsageMsg = claudeUnreadableMsg
		if !info.Since.IsZero() && time.Since(info.Since) > core.ClaudeTokenOld {
			s.Login = "⚠ " + claudeOldMsg
		}
		return
	}
	refresh := u.config().UsageRefreshSec
	c := &u.usageCache
	c.mu.Lock()
	cur, have := c.usage, c.have
	start := !c.loading && time.Now().After(c.until) && time.Since(c.at) > u.usageEvery()
	if start {
		c.loading = true
	}
	gen := c.gen
	c.mu.Unlock()
	if start {
		go u.readUsage(gen)
	}
	if !have {
		fillUsageRows(s, core.Usage{Loading: true}, refresh)
	} else {
		fillUsageRows(s, cur, refresh)
	}
	// connexion : celle du jeton de l'utilisateur, jamais « /login » d'un backend
	s.Login, s.LoginBad = "", false
	switch {
	case have && cur.Expired:
		s.Login, s.LoginBad = "✗ "+claudeRefusedMsg, true
	case !info.Since.IsZero() && time.Since(info.Since) > core.ClaudeTokenOld:
		s.Login = "⚠ " + claudeOldMsg
	}
}

// readUsage : une lecture avec le jeton du coffre (en mémoire le temps de l'appel) ; le résultat n'est gardé que si le jeton n'a pas changé entre-temps.
func (u *userSpace) readUsage(gen int) {
	c := &u.usageCache
	finish := func(f func()) {
		c.mu.Lock()
		if c.gen == gen {
			f()
		}
		c.loading = false
		c.mu.Unlock()
		u.pushState()
	}
	tok, err := u.sp.ReadClaudeToken()
	if err != nil || tok == "" {
		finish(func() { c.at = time.Now() })
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	res := core.FetchUserUsage(ctx, tok)
	tok = ""
	every := u.usageEvery()
	finish(func() {
		now := time.Now()
		c.at = now
		switch {
		case res.Refused:
			c.usage.Err, c.usage.Expired = core.AuthErr, true
			c.until = now.Add(every)
			c.have = true
		case res.TooMany:
			c.wait = core.NextUsageWait(c.wait, res.Wait)
			c.until = now.Add(c.wait)
			c.usage.Err, c.usage.Expired = "trop d’appels à l’endpoint, nouvel essai vers "+c.until.Format("15:04"), false
			c.have = true // l'erreur est dite comme chez l'admin (fillUsageRows), même sans taux gardé
		case res.Err != "":
			c.until = now.Add(5 * time.Minute)
			c.usage.Err, c.usage.Expired = res.Err, false
			c.have = true // l'erreur est dite comme chez l'admin (fillUsageRows), même sans taux gardé
		default:
			c.wait, c.until = 0, time.Time{}
			c.usage = core.Usage{Limits: res.Limits, ReadAt: now}
			c.have = true
		}
	})
}

// claudeUsageState : {ok, err?} de la dernière lecture, pour claudeTokenStatus.
func (u *userSpace) claudeUsageState() map[string]any {
	c := &u.usageCache
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.have && c.usage.Err == "" {
		return map[string]any{"ok": true}
	}
	m := map[string]any{"ok": false}
	if c.usage.Err != "" {
		m["err"] = c.usage.Err
	}
	return m
}

// usageEvery : cadence de relecture — USAGE_REFRESH_SEC de SA conf (≥ 300 s), sauf valeur réglée par un test.
func (u *userSpace) usageEvery() time.Duration {
	if d := userUsageEvery.get(); d > 0 {
		return d
	}
	return time.Duration(u.config().UsageRefreshSec) * time.Second
}

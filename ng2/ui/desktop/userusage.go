package desktop

import (
	"context"
	"fmt"
	"sync"
	"time"

	"claude-launcher-ng2/core"
)

// Consommation claude.ai de l'UTILISATEUR (#286, #291 ; contracts/user-backends.md §4) : lue par le launcher avec le jeton du coffre de l'utilisateur, par les EN-TÊTES de limites d'une requête
// minimale (core.ReadClaudeLimits), mêmes champs et même présentation que l'admin (usage, usageMsg, stale, login, loginBad), quel que soit le projet sélectionné. Cache en mémoire, PAR EMPREINTE du jeton
// (partagé par les instances du même compte), aucun fichier ; le jeton n'est en mémoire que le temps de l'appel.

// userUsageEvery : relecture ; var : réduite par les tests. 0 : USAGE_REFRESH_SEC de la conf de l'utilisateur (≥ 300 s).
var userUsageEvery = atomicDuration(0)

// usageIdleEvery : sans projet ouvert, une lecture par intervalle de cette durée au plus (le compte « actif » : client connecté ET (projet ouvert OU dernière lecture de plus de 30 min)).
// N'agit que pour une cadence normale (≥ 1 min) : les tests qui réduisent la cadence ne sont pas ralentis.
const usageIdleEvery = 30 * time.Minute

// usageMinSpacing : deux lectures du même compte ne se suivent jamais de moins de ce délai, quelle que soit la cadence réglée (la borne de l'utilisateur est de 300 s ; ceci protège des cadences
// réduites par les tests et d'une rafale d'états poussés).
const usageMinSpacing = 300 * time.Millisecond

// usageShareMin : une lecture récente faite par une AUTRE instance du même jeton est reprise telle quelle, sans appel, pendant au moins ce délai.
const usageShareMin = 2 * time.Second

const (
	claudeAbsentMsg  = "jeton claude absent : colle un jeton (claude setup-token) dans Réglages › Launcher › Consommation"
	claudeRefusedMsg = "jeton claude refusé ou révoqué (un nouveau jeton révoque l'ancien) : recrée-le avec `claude setup-token`"
	claudeOldMsg     = "jeton claude créé il y a 11 mois : à renouveler"
)

// claudeUnreadableMsg : conservé pour l'admin (identifiants du hub, v7.1.0) ; plus utilisé pour un jeton collé : un jeton qui ne donne pas la consommation est refusé à la saisie.
const claudeUnreadableMsg = "jeton enregistré : la consommation n'est pas lisible avec un jeton setup-token (portée insuffisante) ; elle reste visible dans claude (/usage)"

// sharedUsage : l'état d'un jeton (par empreinte), partagé par les instances du même compte : une seule lecture en vol, le recul et la valeur communs.
type sharedUsage struct {
	mu      sync.Mutex
	usage   core.Usage
	read    core.RateReading
	have    bool
	at      time.Time
	until   time.Time
	wait    time.Duration
	loading bool
	refused bool
	owner   *userSpace // l'instance qui a lu en dernier
}

var sharedUsages sync.Map // empreinte → *sharedUsage

func sharedUsageOf(fp string) *sharedUsage {
	v, _ := sharedUsages.LoadOrStore(fp, &sharedUsage{})
	return v.(*sharedUsage)
}

type userUsageCache struct {
	mu      sync.Mutex
	usage   core.Usage
	read    core.RateReading
	have    bool
	at      time.Time // dernière tentative
	until   time.Time // pas de lecture avant (429)
	wait    time.Duration
	loading bool
	refused bool // 401/403 : plus de lecture jusqu'à un nouveau jeton
	gen     int  // change à chaque jeton collé ou supprimé : une lecture en cours avec l'ancien jeton est ignorée
	tok     core.ClaudeTokenInfo
	tokErr  string
	tokAt   time.Time
	forced  time.Time // dernière lecture demandée par « Rafraîchir »
}

// usageKey : clé du cache partagé — empreinte du jeton et serveur lu (core.TokenFingerprint) et espace du compte : seules les instances du MÊME compte partagent une lecture.
func (u *userSpace) usageKey(tok string) string {
	if u.acctKey != "" { // compte admin (J3) : son coffre, jamais celui d'un autre
		return core.TokenFingerprint(tok) + "@" + u.acctKey
	}
	return core.TokenFingerprint(tok) + "@" + u.sp.Dir()
}

// claudeStore : le coffre du jeton de CE compte (utilisateur : son espace ; compte admin : admins/<compte>).
func (u *userSpace) claudeStore() core.ClaudeStore {
	if u.storeFn != nil {
		return u.storeFn()
	}
	return u.sp.ClaudeStore()
}

// refreshSec : USAGE_REFRESH_SEC du compte (utilisateur : SA conf ; compte admin : celle du launcher).
func (u *userSpace) refreshSec() int {
	if u.refreshFn != nil {
		return u.refreshFn()
	}
	return u.config().UsageRefreshSec
}

// usageNotify : l'état d'interface a changé (la lecture est finie).
func (u *userSpace) usageNotify() {
	if u.notifyFn != nil {
		u.notifyFn()
		return
	}
	u.pushState()
}

// claudeUsageForget : un nouveau jeton (ou plus de jeton) : consommation et état relus ; l'état partagé de l'ancien jeton est oublié.
func (u *userSpace) claudeUsageForget() {
	if tok, err := u.claudeStore().ReadClaudeToken(); err == nil && tok != "" {
		sharedUsages.Delete(u.usageKey(tok))
	}
	c := &u.usageCache
	c.mu.Lock()
	c.usage, c.read, c.have, c.at, c.until, c.wait, c.refused, c.tokAt = core.Usage{}, core.RateReading{}, false, time.Time{}, time.Time{}, 0, false, time.Time{}
	c.gen++
	c.mu.Unlock()
}

// claudeTokenInfo : état du jeton (jamais la valeur), relu au plus toutes les 5 s — appelé à chaque envoi d'état.
func (u *userSpace) claudeTokenInfo() (core.ClaudeTokenInfo, string) {
	c := &u.usageCache
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.tokAt) > 5*time.Second {
		info, err := u.claudeStore().ClaudeTokenStatus()
		c.tok, c.tokErr = info, ""
		if err != nil {
			c.tokErr = core.ScrubMessage(err.Error())
		}
		c.tokAt = time.Now()
	}
	return c.tok, c.tokErr
}

// usageActive : le compte est actif — au moins un client web connecté ET (un projet ouvert OU dernière lecture de plus de 30 min). Sinon la dernière valeur reste affichée, datée.
func (u *userSpace) usageActive(last time.Time, every time.Duration) bool {
	if u.clients.Load() <= 0 {
		return false
	}
	if every < time.Minute { // cadence réduite (tests) : pas de ralentissement
		return true
	}
	open := false
	if u.openFn != nil {
		open = u.openFn()
	} else {
		u.tabs.mu.Lock()
		open = len(u.tabs.terms) > 0
		u.tabs.mu.Unlock()
	}
	return open || last.IsZero() || time.Since(last) > usageIdleEvery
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
	refresh := u.refreshSec()
	every := u.usageEvery()
	c := &u.usageCache
	c.mu.Lock()
	cur, have, refused := c.usage, c.have, c.refused
	start := !c.loading && !c.refused && time.Now().After(c.until) && time.Since(c.at) > max(every, usageMinSpacing) && u.usageActive(c.at, every)
	if start {
		c.loading = true
	}
	gen := c.gen
	c.mu.Unlock()
	if start {
		go u.readUsage(gen, false)
	}
	if !have {
		fillUsageRows(s, core.Usage{Loading: true}, refresh)
	} else {
		fillUsageRows(s, cur, refresh)
	}
	// connexion : celle du jeton de l'utilisateur, jamais « /login » d'un backend
	s.Login, s.LoginBad = "", false
	switch {
	case refused:
		s.Login, s.LoginBad = "✗ "+claudeRefusedMsg, true
	case !info.Since.IsZero() && time.Since(info.Since) > core.ClaudeTokenOld:
		s.Login = "⚠ " + claudeOldMsg
	}
}

// readUsage : une lecture avec le jeton du coffre (en mémoire le temps de l'appel) ; le résultat n'est gardé que si le jeton n'a pas changé entre-temps. force : « Rafraîchir » (cadence ignorée).
func (u *userSpace) readUsage(gen int, force bool) {
	c := &u.usageCache
	done := func(f func()) {
		c.mu.Lock()
		if c.gen == gen {
			f()
		}
		c.loading = false
		c.mu.Unlock()
		u.usageNotify()
	}
	tok, err := u.claudeStore().ReadClaudeToken()
	if err != nil || tok == "" {
		done(func() { c.at = time.Now() })
		return
	}
	ent := sharedUsageOf(u.usageKey(tok))
	every := u.usageEvery()
	ent.mu.Lock()
	switch {
	case ent.loading: // une autre instance du même jeton lit déjà : on reprendra son résultat
		ent.mu.Unlock()
		tok = ""
		done(func() { c.at = time.Now().Add(-every + usageShareMin) })
		return
	case !force && ent.have && ent.owner != u && time.Since(ent.at) < max(every, usageShareMin): // lecture récente d'une autre instance : reprise sans appel
		usage, rd, until, wait, refused := ent.usage, ent.read, ent.until, ent.wait, ent.refused
		ent.mu.Unlock()
		tok = ""
		done(func() {
			c.usage, c.read, c.have, c.until, c.wait, c.refused, c.at = usage, rd, true, until, wait, refused, time.Now()
		})
		return
	}
	ent.loading = true
	ent.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	r := core.ReadClaudeLimits(ctx, tok)
	tok = ""
	now := time.Now()
	ent.mu.Lock()
	switch {
	case r.Code == 401 || r.Code == 403:
		ent.refused, ent.usage.Err, ent.usage.Expired, ent.have = true, core.AuthErr, true, true
	case r.Code == 429 && r.Have && (r.Reading.Five.Status == "rejected" || r.Reading.Seven.Status == "rejected"): // limite atteinte : on affiche la limite (en-têtes), recul conservé
		ent.wait = core.NextUsageWait(ent.wait, r.Retry)
		ent.until = now.Add(ent.wait)
		ent.read = r.Reading
		ent.usage = core.Usage{Limits: r.Reading.Limits(), ReadAt: now}
		ent.have = true
	case r.Code == 429:
		ent.wait = core.NextUsageWait(ent.wait, r.Retry)
		ent.until = now.Add(ent.wait)
		ent.usage.Err, ent.usage.Expired = fmt.Sprintf("trop d’appels à l’endpoint, nouvel essai vers %s", ent.until.Format("15:04")), false
	case r.Code == 200 && r.Have:
		ent.wait, ent.until, ent.refused = 0, time.Time{}, false
		ent.read = r.Reading
		ent.usage = core.Usage{Limits: r.Reading.Limits(), ReadAt: now}
		ent.have = true
	default: // réseau, 5xx, 200 sans limites : la valeur précédente reste, datée ; nouvel essai à l'intervalle suivant
		if e := core.ClaudeReadErr(r); e != nil {
			ent.usage.Err = e.Error()
		} else {
			ent.usage.Err = "consommation non lue"
		}
		ent.usage.Expired = false
		ent.have = ent.have || r.Code != 0
	}
	ent.at, ent.owner, ent.loading = now, u, false
	usage, rd, until, wait, refused, have := ent.usage, ent.read, ent.until, ent.wait, ent.refused, ent.have
	ent.mu.Unlock()
	done(func() {
		c.usage, c.read, c.have, c.until, c.wait, c.refused, c.at = usage, rd, have, until, wait, refused, now
	})
}

// claudeUsageRefresh : « Rafraîchir » — relecture immédiate, au plus une par minute ; {ok:true} ou {ok:false, retryIn, msg}.
func (u *userSpace) claudeUsageRefresh() map[string]any {
	info, _ := u.claudeTokenInfo()
	if !info.Set {
		return map[string]any{"ok": false, "msg": claudeAbsentMsg}
	}
	c := &u.usageCache
	c.mu.Lock()
	if left := time.Minute - time.Since(c.forced); !c.forced.IsZero() && left > 0 {
		c.mu.Unlock()
		return map[string]any{"ok": false, "retryIn": int(left/time.Second) + 1, "msg": "une lecture par minute au plus : réessaie dans un instant"}
	}
	c.forced = time.Now()
	if c.refused || c.loading {
		c.mu.Unlock()
		return map[string]any{"ok": true}
	}
	c.loading = true
	gen := c.gen
	c.mu.Unlock()
	go u.readUsage(gen, true)
	return map[string]any{"ok": true}
}

// claudeUsageState : {ok, err?, renew?, stale?, readAt?, nextReadAt?} de la dernière lecture, pour claudeTokenStatus.
func (u *userSpace) claudeUsageState() map[string]any {
	c := &u.usageCache
	c.mu.Lock()
	defer c.mu.Unlock()
	m := map[string]any{"ok": c.have && c.usage.Err == "" && !c.usage.ReadAt.IsZero()}
	if c.usage.Err != "" {
		m["err"] = c.usage.Err
	}
	if c.refused {
		m["renew"] = true
	}
	if !c.usage.ReadAt.IsZero() {
		m["readAt"] = c.usage.ReadAt.UTC().Format(time.RFC3339)
		if c.usage.Err != "" {
			m["stale"] = true
		}
		next := c.usage.ReadAt.Add(u.usageEvery())
		if c.until.After(next) {
			next = c.until
		}
		m["nextReadAt"] = next.UTC().Format(time.RFC3339)
	}
	return m
}

// claudeUsageAlerts : seuil d'avertissement (orange) ou limite atteinte (rouge) d'après les statuts de la dernière lecture ; non masquables, non cliquables.
func (u *userSpace) claudeUsageAlerts() []Alert {
	c := &u.usageCache
	c.mu.Lock()
	rd, have := c.read, c.have
	c.mu.Unlock()
	if !have {
		return nil
	}
	var out []Alert
	for _, w := range []struct {
		name string
		w    core.RateWindow
	}{{"session", rd.Five}, {"semaine", rd.Seven}} {
		switch w.w.Status {
		case "rejected":
			until := "plus tard"
			if !w.w.Reset.IsZero() {
				until = core.FormatReset(w.w.Reset.UTC().Format(time.RFC3339))
			}
			out = append(out, Alert{Kind: "claude-limite-" + w.name, Text: "limite claude atteinte jusqu'à " + until + " (" + w.name + ")", Color: "red", Click: false})
		case "allowed_warning":
			out = append(out, Alert{Kind: "claude-seuil-" + w.name, Text: "consommation claude : seuil d'avertissement atteint (" + w.name + ")", Color: "orange", Click: false})
		}
	}
	return out
}

// usageEvery : cadence de relecture — USAGE_REFRESH_SEC de SA conf (≥ 300 s), sauf valeur réglée par un test.
func (u *userSpace) usageEvery() time.Duration {
	if d := userUsageEvery.get(); d > 0 {
		return d
	}
	return time.Duration(u.refreshSec()) * time.Second
}

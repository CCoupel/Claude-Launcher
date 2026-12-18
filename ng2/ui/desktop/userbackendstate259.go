package desktop

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"claude-launcher-ng2/core"
	"claude-launcher-ng2/internal/tun"
)

// États des backends d'un utilisateur (contracts/user-backends.md §10, #259) : classés par le sondeur (core.Prober), exposés à l'arbre (rowUnreach), à la fiche (backendStates),
// aux alertes (backend-<nom>, non masquables) et à l'audit. Rien ici ne lit le texte d'une erreur.

// userBackendNow : horloge des états (injectée par les tests : alerte à 5 min, since).
var userBackendNow = tun.Of(time.Now)

func userBackendClock() time.Time { return userBackendNow.Get()() }

// backendAlertAfter : une alerte d'injoignabilité n'apparaît qu'après ce délai (décision utilisateur Q1) ; forbidden et degraded : immédiate.
const backendAlertAfter = 5 * time.Minute

var errBackendPaused = errors.New("backend en pause")

// sondeur : le sondeur des backends de CET utilisateur (créé à la demande) ; ses changements d'état partent à l'audit.
func (u *userSpace) sondeur() *core.Prober {
	u.proj.mu.Lock()
	defer u.proj.mu.Unlock()
	if u.proj.pr == nil {
		u.proj.pr = core.NewProber(userBackendClock)
		u.proj.pr.SetOnChange(u.auditHealth)
	}
	return u.proj.pr
}

// observeHealth : résultat d'une lecture faite hors du sondeur (première lecture synchrone).
func (u *userSpace) observeHealth(backend string, err error) {
	before, after := u.sondeur().Observe(backend, err)
	if before.State != after.State {
		u.auditHealth(backend, before, after)
	}
}

// auditHealth : backend.unreachable {backend, état, depuis} au passage dans un état autre que ok ; backend.ok {backend, durée} au retour. Sans secret, sans message brut.
func (u *userSpace) auditHealth(backend string, before, after core.BackendHealth) {
	if u.audit == nil {
		return
	}
	role := core.RoleUser
	if u.sp.IsAdmin() { // le rôle réel de l'identité (un admin voit aussi les backends de la plateforme)
		role = core.RoleAdmin
	}
	e := core.AuditEntry{User: u.login, Role: role, Target: backend, OK: true}
	if after.State == core.StateOK {
		e.Method = "backend.ok"
		if !before.Since.IsZero() {
			e.Reason = "duration=" + userBackendClock().Sub(before.Since).Round(time.Second).String()
		}
	} else {
		e.Method, e.Err = "backend.unreachable", string(after.State)
		e.Reason = "since=" + after.Since.UTC().Format(time.RFC3339)
	}
	u.audit(e)
}

// syncPause : la mise en pause déclarée (paused: true) est appliquée au sondeur ; les transitions partent à l'audit ; une reprise demande une relecture immédiate.
func (u *userSpace) syncPause(bs []core.BackendConf) {
	pr := u.sondeur()
	for _, b := range bs {
		was := pr.Health(b.Name).State == core.StatePaused
		if was == b.Paused {
			continue
		}
		pr.SetPaused(b.Name, b.Paused)
		if u.audit != nil {
			m := "backend.resumed"
			if b.Paused {
				m = "backend.paused"
			}
			u.audit(core.AuditEntry{User: u.login, Role: core.RoleUser, Method: m, Target: b.Name, OK: true})
		}
		if !b.Paused {
			u.proj.mu.Lock()
			delete(u.proj.disc, b.Name) // reprise : sondage immédiat (la prochaine lecture est synchrone)
			u.proj.mu.Unlock()
		}
	}
}

// healthOf : l'état classé d'un backend déclaré (en pause : paused ; jamais sondé : ok).
func (u *userSpace) healthOf(backend string) core.BackendHealth {
	return u.sondeur().Health(backend)
}

// stateText : le texte court d'un état pour l'arbre et la fiche (sans message brut).
func stateText(h core.BackendHealth) string {
	switch h.State {
	case core.StatePaused:
		return "⏸ en pause"
	case core.StateForbidden:
		return "identifiants à renouveler"
	case core.StateDegraded:
		if h.Reason != "" {
			return h.Reason
		}
		return "droits insuffisants"
	case core.StateRefused:
		return "ssh interdit en mode serveur"
	case core.StateUnreachable:
		if !h.Since.IsZero() {
			return "injoignable depuis " + h.Since.Local().Format("15:04")
		}
	}
	return "backend injoignable"
}

// backendStatesUser : backendStates d'un utilisateur — par backend {state, since, reason, machines?} (§10) ; un secret manquant garde ses champs (ok, text, code) et l'état forbidden.
func (u *userSpace) backendStatesUser() map[string]any {
	bs, err := u.sp.LoadBackends()
	if err != nil {
		return map[string]any{}
	}
	u.syncPause(bs)
	disc, _ := u.discoverCached()
	es, _, _ := u.engines()
	secrets := u.secretMessages()
	out := map[string]any{}
	for _, b := range bs {
		h := u.healthOf(b.Name)
		m := map[string]any{"state": string(h.State)}
		if !h.Since.IsZero() {
			m["since"] = h.Since.UTC().Format(time.RFC3339)
		}
		if h.State != core.StateOK {
			m["reason"] = stateText(h)
		}
		if msg := secrets[b.Name]; msg != "" {
			m["ok"], m["text"], m["code"], m["state"], m["reason"] = false, msg, core.SecretMissingCode, string(core.StateForbidden), msg
		}
		if e, ok := es[b.Name]; ok {
			if e.B.IsPool() && e.PoolRefusal() != "" { // pool au volume non partagé : refused, seul « Fermer » reste permis
				m["state"], m["reason"], m["text"] = "refused", "shared", core.ScrubMessage(e.PoolRefusal())
				if t := e.PoolRefusedSince(); !t.IsZero() {
					m["since"] = t.UTC().Format(time.RFC3339)
				}
			}
			m["companion"] = companionState(e.CompanionStatus())
		}
		if d := disc[b.Name]; d != nil && len(d.down) > 0 { // pool : l'état est par machine
			var ms []map[string]any
			for _, mc := range d.down {
				ms = append(ms, map[string]any{"name": mc, "state": string(core.StateUnreachable), "reason": "injoignable"})
			}
			m["machines"] = ms
		}
		out[b.Name] = m
	}
	return out
}

// discoverCached : la découverte DÉJÀ en cache (jamais de lecture du backend).
func (u *userSpace) discoverCached() (map[string]*userDisc, bool) {
	u.proj.mu.Lock()
	defer u.proj.mu.Unlock()
	out := map[string]*userDisc{}
	for k, v := range u.proj.disc {
		out[k] = v
	}
	return out, len(out) > 0
}

// backendAlerts : une alerte par backend, non masquable : injoignable depuis 5 min, identifiants à renouveler, droits insuffisants (ces deux-là immédiatement) ; retirée au retour ou à la mise
// en pause. Orange, non cliquable.
func (u *userSpace) backendAlerts() []Alert {
	bs, err := u.sp.LoadBackends()
	if err != nil {
		return nil
	}
	now := userBackendClock()
	var out []Alert
	names := make([]string, 0, len(bs))
	for _, b := range bs {
		names = append(names, b.Name)
	}
	sort.Strings(names)
	for _, n := range names {
		h := u.healthOf(n)
		var text string
		switch h.State {
		case core.StateUnreachable:
			if now.Sub(h.Since) < backendAlertAfter {
				continue
			}
			text = fmt.Sprintf("backend %s injoignable depuis %d min", shortBackend(n), int(now.Sub(h.Since)/time.Minute))
		case core.StateForbidden:
			text = fmt.Sprintf("backend %s : identifiants à renouveler", shortBackend(n))
		case core.StateDegraded:
			text = fmt.Sprintf("backend %s : %s", shortBackend(n), stateText(h))
		default:
			continue
		}
		if u.sp.PlatformBackend(n) {
			text += " (backend de la plateforme)"
		}
		out = append(out, Alert{Kind: "backend-" + n, Text: core.ScrubMessage(text), Color: "orange", Click: false})
	}
	return out
}

func shortBackend(n string) string { return strings.TrimSpace(n) }

// stateGate : refus nommé d'une ÉCRITURE vers un backend hors ligne (injoignable, identifiants, droits, en pause) ; jamais mise en file. nil si le backend est utilisable.
func (u *userSpace) stateGate(backend string) map[string]any {
	h := u.healthOf(backend)
	switch h.State {
	case core.StateUnreachable, core.StateForbidden, core.StateDegraded, core.StateRefused:
		return refusal("backend", "offline", "backend "+backend+" : "+stateText(h)+" — l'action n'est pas mise en file, réessaie au retour du backend")
	case core.StatePaused:
		return refusal("backend", "paused", "backend en pause : reprends-le dans sa fiche")
	}
	return nil
}

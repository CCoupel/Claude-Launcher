package desktop

import (
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"claude-launcher-ng2/core"
)

// Méthodes R1 account* (contracts/accounts.md §5), capacité serveur : mode proxy, administrateur seulement. Appelées sur le
// pont web (le registre est celui du serveur) ; jamais agrégées dans l'audit (ligne d'intention, ligne de résultat, puis une
// ligne account.* par action réussie, §8).

var accountMethods = map[string]bool{
	"accountList": true, "accountDecide": true, "accountSetRole": true, "accountSetState": true,
	"accountRevoke": true, "accountStopProjects": true, "accountForget": true, "accountSetLimits": true, "accountSetAllowPrivate": true,
}

var accountIDRE = regexp.MustCompile(`^(github-[0-9]{1,19}|local-admin)$`)

type accountLimitsView struct {
	MaxProjects int `json:"maxProjects"`
	MaxRunning  int `json:"maxRunning"`
	Custom      struct {
		MaxProjects bool `json:"maxProjects"`
		MaxRunning  bool `json:"maxRunning"`
	} `json:"custom"`
}

type accountView struct {
	AllowPrivate   *bool                 `json:"allowPrivate,omitempty"` // #387 : option du compte « réseaux privés » (absente = suit le global ; effectif = global OU compte)
	ID             string                `json:"id"`
	Login          string                `json:"login"`
	State          string                `json:"state"`
	Role           string                `json:"role"`
	Managed        string                `json:"managed,omitempty"`
	Limits         accountLimitsView     `json:"limits"`
	RequestedAt    string                `json:"requestedAt,omitempty"`
	Message        string                `json:"message,omitempty"`
	DecidedAt      string                `json:"decidedAt,omitempty"`
	DecidedBy      string                `json:"decidedBy,omitempty"`
	DecidedByLogin string                `json:"decidedByLogin,omitempty"`
	Reason         string                `json:"reason,omitempty"`
	History        []core.AccountHistory `json:"history"`
}

func acctRFC(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// acctFail : réponse d'un refus d'une méthode account* ({ok:false, code, msg}).
func acctFail(err error) map[string]any {
	code := core.AccountErrCode(err)
	if code == "" {
		code = core.AcctErrRegistry
	}
	return map[string]any{"ok": false, "code": code, "msg": err.Error()}
}

func acctInvalid(msg string) map[string]any {
	return map[string]any{"ok": false, "code": core.AcctErrInvalid, "msg": msg}
}

func limitsView(l core.AccountLimits) accountLimitsView {
	v := accountLimitsView{MaxProjects: core.UserMaxProjects(), MaxRunning: core.UserMaxRunning()}
	if l.MaxProjects != nil {
		v.MaxProjects, v.Custom.MaxProjects = *l.MaxProjects, true
	}
	if l.MaxRunning != nil {
		v.MaxRunning, v.Custom.MaxRunning = *l.MaxRunning, true
	}
	return v
}

// loginsByUID : uid → login connu (registre, puis index des logins).
func loginsByUID(snap map[string]core.AccountEntry) map[string]string {
	out := map[string]string{core.LocalAdminID: core.LocalAdminLogin}
	for l, u := range core.UserIndexLogins() {
		out[u] = l
	}
	for u, e := range snap {
		if e.Login != "" {
			out[u] = e.Login
		}
	}
	return out
}

func (w *webBridge) viewOf(uid string, e core.AccountEntry, logins map[string]string) accountView {
	v := accountView{AllowPrivate: e.AllowPrivate, ID: uid, Login: e.Login, State: e.State, Role: e.Role, Limits: limitsView(e.Limits), Message: e.Message,
		RequestedAt: acctRFC(e.RequestedAt), DecidedAt: acctRFC(e.DecidedAt), DecidedBy: e.DecidedBy, Reason: e.Reason,
		History: append([]core.AccountHistory{}, e.History...)}
	if v.Login == "" {
		v.Login = logins[uid]
	}
	if e.DecidedBy != "" {
		v.DecidedByLogin = logins[e.DecidedBy]
	}
	return v
}

// accountViews : tous les comptes — comptes Helm (actifs d'office, marqués), compte local, puis registre.
func (w *webBridge) accountViews() ([]accountView, map[string]core.AccountEntry, error) {
	snap, err := w.accounts.Snapshot()
	if err != nil {
		snap = map[string]core.AccountEntry{}
	}
	logins := loginsByUID(snap)
	byLogin := map[string]string{}
	for u, l := range logins {
		byLogin[l] = u
	}
	var out []accountView
	helm := w.accounts.HelmLogins()
	hl := make([]string, 0, len(helm))
	for l := range helm {
		hl = append(hl, l)
	}
	sort.Strings(hl)
	for _, l := range hl {
		uid := byLogin[l]
		e := snap[uid]
		v := w.viewOf(uid, core.AccountEntry{Login: l, Limits: e.Limits, AllowPrivate: e.AllowPrivate}, logins)
		v.State, v.Role, v.Login = core.AccountActive, helm[l], l
		v.Managed = "helm-" + helm[l]
		out = append(out, v)
	}
	if w.accounts.LocalAdminEnabled() {
		e := snap[core.LocalAdminID]
		v := w.viewOf(core.LocalAdminID, core.AccountEntry{Limits: e.Limits, AllowPrivate: e.AllowPrivate}, logins)
		v.Login, v.State, v.Role, v.Managed = core.LocalAdminLogin, core.AccountActive, core.RoleAdmin, "local"
		out = append(out, v)
	}
	for _, uid := range core.SortedIDs(snap) {
		e := snap[uid]
		if !e.Known() || helm[e.Login] != "" || uid == core.LocalAdminID {
			continue
		}
		out = append(out, w.viewOf(uid, e, logins))
	}
	return out, snap, err
}

func (w *webBridge) accountList(raw json.RawMessage) any {
	var in struct {
		State string `json:"state"`
	}
	_ = json.Unmarshal(raw, &in)
	switch in.State {
	case "", "all", "pending", "active", "suspended", "rejected", "revoked", "helm":
	default:
		return acctInvalid("filtre inconnu")
	}
	all, snap, err := w.accountViews()
	counts := map[string]int{"pending": 0, "active": 0, "suspended": 0, "rejected": 0, "revoked": 0, "helm": 0}
	list := []accountView{}
	for _, a := range all {
		if a.Managed != "" {
			counts["helm"]++
		} else {
			counts[a.State]++
		}
		switch {
		case in.State == "" || in.State == "all":
			list = append(list, a)
		case in.State == "helm" && a.Managed != "":
			list = append(list, a)
		case a.Managed == "" && a.State == in.State:
			list = append(list, a)
		}
	}
	_ = snap
	out := map[string]any{"ok": true, "accounts": list, "counts": counts, "registration": core.RegistrationOpen(), "maxPending": core.MaxPending(),
		"defaults":           map[string]int{"maxProjects": core.UserMaxProjects(), "maxRunning": core.UserMaxRunning()},
		"allowPrivateGlobal": core.UsersAllowPrivate()}
	if err != nil {
		out["error"] = core.RefusalRegistry
	}
	return out
}

// accountOne : la vue d'un compte après modification.
func (w *webBridge) accountOne(uid string) any {
	all, _, _ := w.accountViews()
	for _, a := range all {
		if a.ID == uid {
			return a
		}
	}
	return nil
}

// actorUID : identité de l'administrateur qui appelle (garde-fou « self »).
func actorUID(id *core.Principal) string {
	if id == nil {
		return ""
	}
	if id.Local() {
		return core.LocalAdminID
	}
	uid, err := core.ResolveUID(id.Login)
	if err != nil {
		return ""
	}
	return uid
}

// stopFor : arrête les projets en marche du compte uid (rôle conservé dans le registre : un admin voit aussi les backends de la plateforme).
func (w *webBridge) stopFor(uid string) []core.StopResult {
	sp, err := core.NewIdentity(uid)
	if err != nil {
		return []core.StopResult{{Err: "identité invalide"}}
	}
	if e, ok, _ := w.accounts.Lookup(uid); ok && e.Role == core.RoleAdmin {
		sp = sp.WithCaps(core.AdminCaps)
	}
	res := core.StopIdentityProjects(sp, nil)
	if res == nil {
		res = []core.StopResult{}
	}
	return res
}

// acctAudit : ligne account.* (accounts.md §8) — jamais le message du demandeur.
func (w *webBridge) acctAudit(r *http.Request, id *core.Principal, action, target, project, reason string, ok bool, errStr string) {
	if w.audit == nil || id == nil {
		return
	}
	_ = w.audit.Record(core.AuditEntry{User: id.Login, Role: id.Role, Src: requestSource(r), Method: "account." + action, Target: target,
		Project: project, Reason: reason, OK: ok, Err: errStr})
}

func (w *webBridge) auditStops(r *http.Request, id *core.Principal, uid string, stops []core.StopResult) {
	for _, s := range stops {
		es := ""
		if !s.OK {
			es = s.Err
		}
		w.acctAudit(r, id, "stop", uid, s.Project, "", s.OK, es)
	}
}

func fail0(err error) any { return acctFail(err) }

// accountCall exécute une méthode account*. Appelant : administrateur du mode proxy (vérifié par l'appelant).
func (w *webBridge) accountCall(r *http.Request, id *core.Principal, method string, raw json.RawMessage) any {
	if w.access != core.AccessProxy || w.accounts == nil {
		return map[string]any{"ok": false, "code": "mode", "msg": "réservé au mode serveur (accès par proxy)"}
	}
	switch method {
	case "accountList":
		return w.accountList(raw)
	}
	var in struct {
		ID       string `json:"id"`
		Decision string `json:"decision"`
		Role     string `json:"role"`
		State    string `json:"state"`
		Reason   string `json:"reason"`
		Limits   *struct {
			MaxProjects *int `json:"maxProjects"`
			MaxRunning  *int `json:"maxRunning"`
		} `json:"limits"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return acctInvalid("arguments illisibles")
	}
	if !accountIDRE.MatchString(in.ID) {
		return acctInvalid("identité invalide")
	}
	by, uid := actorUID(id), in.ID
	if by == "" && method != "accountSetLimits" && method != "accountStopProjects" { // garde-fou « soi-même » impossible à tenir : refus fermé
		return fail0(&core.AccountError{Code: core.AcctErrRegistry, Msg: "identité de l'administrateur non résolue : réessaie dans un instant"})
	}
	fail := func(err error) any { return acctFail(err) }
	done := func(action string, extra map[string]any) any {
		w.acctAudit(r, id, action, uid, "", in.Reason, true, "")
		out := map[string]any{"ok": true, "account": w.accountOne(uid)}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	switch method {
	case "accountDecide":
		var lim *core.AccountLimits
		if in.Limits != nil {
			lim = &core.AccountLimits{MaxProjects: in.Limits.MaxProjects, MaxRunning: in.Limits.MaxRunning}
		}
		switch in.Decision {
		case "accept":
			if _, err := w.accounts.DecideRequest(by, uid, true, in.Role, lim, in.Reason); err != nil {
				return fail(err)
			}
			return done("accept", nil)
		case "reject":
			if _, err := w.accounts.DecideRequest(by, uid, false, "", nil, in.Reason); err != nil {
				return fail(err)
			}
			return done("reject", nil)
		}
		return acctInvalid("décision inconnue (accept ou reject)")
	case "accountSetRole":
		if _, err := w.accounts.SetRole(by, uid, in.Role); err != nil {
			return fail(err)
		}
		return done("role", nil)
	case "accountSetState":
		if _, err := w.accounts.SetState(by, uid, in.State, in.Reason); err != nil {
			return fail(err)
		}
		if in.State == core.AccountSuspended { // état écrit AVANT l'arrêt (accès coupé quoi qu'il arrive, §7)
			stops := w.stopFor(uid)
			w.auditStops(r, id, uid, stops)
			return done("suspend", map[string]any{"stopped": stops})
		}
		return done("reactivate", nil)
	case "accountRevoke":
		if _, err := w.accounts.Revoke(by, uid, in.Reason); err != nil {
			return fail(err)
		}
		stops := w.stopFor(uid)
		w.auditStops(r, id, uid, stops)
		return done("revoke", map[string]any{"stopped": stops})
	case "accountStopProjects":
		e, ok, err := w.accounts.Lookup(uid)
		if err != nil {
			return fail(err)
		}
		if !ok || !e.Known() {
			return fail(&core.AccountError{Code: core.AcctErrUnknown, Msg: "compte inconnu"})
		}
		if e.State != core.AccountSuspended && e.State != core.AccountRevoked {
			return fail(&core.AccountError{Code: core.AcctErrTransition, Msg: "transition refusée : le compte n'est ni suspendu ni révoqué"})
		}
		stops := w.stopFor(uid)
		w.auditStops(r, id, uid, stops)
		return map[string]any{"ok": true, "stopped": stops}
	case "accountSetAllowPrivate": // #387 : administrateur seul (R1 en amont) ; {id, allow: true|false|null} ; null = suit le réglage global
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(raw, &fields)
		var nv *bool
		switch v := strings.TrimSpace(string(fields["allow"])); v {
		case "true", "false":
			b := v == "true"
			nv = &b
		case "null":
		default:
			return acctInvalid("allow : booléen ou null attendu")
		}
		old, _, err := w.accounts.SetAllowPrivate(uid, nv)
		if err != nil {
			return fail(err)
		}
		fmtv := func(b *bool) string {
			if b == nil {
				return "global"
			}
			return strconv.FormatBool(*b)
		}
		w.acctAudit(r, id, "allowPrivate", uid, "", fmtv(old)+" → "+fmtv(nv), true, "") // qui (acteur), quel compte, ancienne → nouvelle valeur ; aucun secret
		return map[string]any{"ok": true, "account": w.accountOne(uid)}                 // une seule ligne d'audit (account.allowPrivate, ci-dessus) : pas de done()
	case "accountForget":
		if err := w.accounts.Forget(by, uid); err != nil {
			return fail(err)
		}
		w.acctAudit(r, id, "forget", uid, "", "", true, "")
		return map[string]any{"ok": true}
	case "accountSetLimits":
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(raw, &fields)
		patch := func(name string) (core.LimitPatch, bool) {
			v, has := fields[name]
			if !has {
				return core.LimitPatch{}, true
			}
			s := strings.TrimSpace(string(v))
			if s == "null" {
				return core.LimitPatch{Set: true}, true
			}
			n, err := strconv.Atoi(s)
			if err != nil || n < 1 || n > 1000 {
				return core.LimitPatch{}, false
			}
			return core.LimitPatch{Set: true, Val: &n}, true
		}
		p, ok1 := patch("maxProjects")
		q, ok2 := patch("maxRunning")
		if !ok1 || !ok2 {
			return acctInvalid("limite invalide (entier de 1 à 1000, ou null)")
		}
		if _, err := w.accounts.SetLimits(uid, p, q); err != nil {
			return fail(err)
		}
		return done("limits", nil)
	}
	return acctInvalid("méthode inconnue")
}

// serveAccountCall : /api/call d'une méthode account* — refus R1 pour un non-administrateur, intention puis résultat au journal.
func (w *webBridge) serveAccountCall(rw http.ResponseWriter, r *http.Request, id *core.Principal, method string, args json.RawMessage) {
	reply := func(res any) {
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(map[string]any{"result": res})
	}
	if !core.R1Allowed(w.access, id) {
		res := map[string]any{"ok": false, "forbidden": core.RoleAdmin, "msg": msgR1}
		w.auditCall(r, id, method, args, res, nil, accountTarget(args), true)
		reply(res)
		return
	}
	if w.audit != nil && id != nil {
		if aerr := w.audit.Record(core.AuditEntry{User: id.Login, Role: id.Role, Src: requestSource(r), Method: auditClientMethod(method), Target: accountTarget(args), OK: true, Phase: "intent"}); aerr != nil {
			reply(map[string]any{"ok": false, "msg": aerr.Error()})
			return
		}
	}
	res := w.accountCall(r, id, method, args)
	w.auditCall(r, id, method, args, res, nil, accountTarget(args), true)
	reply(res)
}

// accountTarget : identité visée, pour la ligne d'audit R1 (jamais une valeur ni un message).
func accountTarget(args json.RawMessage) string {
	var in struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(args, &in)
	if accountIDRE.MatchString(in.ID) {
		return in.ID
	}
	return ""
}

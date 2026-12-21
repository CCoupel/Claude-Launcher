package desktop

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"

	"claude-launcher-ng2/core"
)

// Méthodes R1 containerSecurity* (contracts/container-security.md §9), capacité serveur : administrateur seulement, dans les deux modes.
// Jamais agrégées dans l'audit (ligne d'intention, ligne de résultat, puis une ligne containersecurity.* par écriture réussie, §11).

var containerSecurityMethods = map[string]bool{
	"containerSecurityGet": true, "containerSecuritySetDefault": true, "containerSecuritySetIdentity": true,
}

// csEnv : contexte d'un appel — mode, acteur et écrivain d'audit (nil hors mode serveur).
type csEnv struct {
	server  bool
	actor   string // identité de l'administrateur (updatedBy)
	user    string // login affiché dans l'audit
	role    string
	src     string
	audit   func(core.AuditEntry)
	known   func(id string) bool      // mode serveur : le compte existe et n'est ni rejeté ni révoqué
	logins  func() map[string]string  // uid → login
	backend func() []core.BackendConf // backends de la plateforme (NsCheck)
}

func csFailure(err error) map[string]any {
	var se *core.SecError
	if errors.As(err, &se) {
		out := map[string]any{"ok": false, "code": se.Code, "msg": se.Msg}
		if se.Field != "" {
			out["field"] = se.Field
		}
		return out
	}
	return map[string]any{"ok": false, "code": core.SecErrStore, "msg": err.Error()}
}

func csInvalid(field, msg string) map[string]any {
	return map[string]any{"ok": false, "code": core.SecErrInvalid, "field": field, "msg": msg}
}

// secView : vue d'un profil effectif (projectSettings.containerSecurity, §8) : préréglage, capacités, seccomp, apparmor, niveau PSA.
func secView(p core.SecProfile) map[string]any {
	c := p.Canon()
	return map[string]any{"preset": core.SecPresetID(c), "caps": c.Caps, "seccomp": c.Seccomp, "apparmor": c.AppArmor, "psa": c.PSA()}
}

func csOverrideView(id string, e core.SecEntry, def core.SecProfile, logins map[string]string) map[string]any {
	eff := core.SecUnion(def, e.SecProfile)
	o := map[string]any{"id": id, "profile": e.SecProfile.Canon(), "effective": eff, "psa": eff.PSA(), "updatedAt": e.UpdatedAt, "updatedBy": e.UpdatedBy}
	if l := logins[id]; l != "" {
		o["login"] = l
	}
	if l := logins[e.UpdatedBy]; l != "" {
		o["updatedByLogin"] = l
	}
	return o
}

// nsChecks : niveau PodSecurity du namespace de chaque backend k8s de la plateforme (lecture en parallèle, bornée par commande).
func nsChecks(bs []core.BackendConf) []map[string]any {
	var ks []core.BackendConf
	for _, b := range bs {
		if b.K8s() {
			ks = append(ks, b)
		}
	}
	out := make([]map[string]any, len(ks))
	var wg sync.WaitGroup
	for i, b := range ks {
		wg.Add(1)
		go func(i int, b core.BackendConf) {
			defer wg.Done()
			lvl, ok := core.NamespaceEnforce(b)
			out[i] = map[string]any{"backend": b.Name, "namespace": b.Namespace, "enforce": lvl, "readable": ok}
		}(i, b)
	}
	wg.Wait()
	return out
}

func containerSecurityCall(env csEnv, method string, raw json.RawMessage) any {
	mode := "poste"
	if env.server {
		mode = "server"
	}
	switch method {
	case "containerSecurityGet":
		st := core.LoadContainerSecurity()
		def := st.Default.SecProfile.Canon()
		var logins map[string]string
		if env.logins != nil {
			logins = env.logins()
		}
		overrides := []map[string]any{}
		ids := make([]string, 0, len(st.Identities))
		for id := range st.Identities {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			overrides = append(overrides, csOverrideView(id, st.Identities[id], def, logins))
		}
		presets := []map[string]any{}
		for _, p := range core.SecPresets() {
			presets = append(presets, map[string]any{"id": p.ID, "label": p.Label, "profile": p.Profile, "psa": p.PSA})
		}
		out := map[string]any{"ok": true, "mode": mode, "rev": st.Rev,
			"allowed":    map[string]any{"caps": core.SecAllowedCaps(), "seccomp": []string{core.SecRuntimeDefault, core.SecUnconfined}, "apparmor": []string{core.SecRuntimeDefault, core.SecUnconfined}},
			"base":       map[string]any{"caps": core.SecBaseCaps()},
			"presets":    presets,
			"default":    def,
			"defaultPSA": def.PSA(),
			"overrides":  overrides,
		}
		if env.backend != nil {
			if ns := nsChecks(env.backend()); len(ns) > 0 {
				out["namespaces"] = ns
			}
		}
		if st.Err != nil {
			out["error"] = st.Err.Error()
		}
		return out
	case "containerSecuritySetDefault":
		var in struct {
			Profile json.RawMessage `json:"profile"`
			Rev     *int            `json:"rev"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return csInvalid("", "arguments illisibles")
		}
		if in.Rev == nil {
			return csInvalid("rev", "rev manquant")
		}
		if len(in.Profile) == 0 || strings.TrimSpace(string(in.Profile)) == "null" {
			return csInvalid("profile", "profil absent")
		}
		p, err := core.DecodeSecProfile(in.Profile)
		if err != nil {
			return csFailure(err)
		}
		w, err := core.SetContainerSecurityDefault(p, *in.Rev, env.actor)
		if err != nil {
			return csFailure(err)
		}
		if w.Changed && env.audit != nil {
			env.audit(core.AuditEntry{User: env.user, Role: env.role, Src: env.src, Method: "containersecurity.default", OK: true,
				Extra: map[string]string{"from": w.From, "to": w.To, "rev": strconv.Itoa(w.Rev)}})
		}
		return map[string]any{"ok": true, "rev": w.Rev, "default": core.LoadContainerSecurity().Default.SecProfile.Canon(), "defaultPSA": core.LoadContainerSecurity().Default.SecProfile.PSA()}
	case "containerSecuritySetIdentity":
		var in struct {
			ID      string          `json:"id"`
			Profile json.RawMessage `json:"profile"`
			Rev     *int            `json:"rev"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return csInvalid("", "arguments illisibles")
		}
		if !env.server {
			return map[string]any{"ok": false, "code": core.SecErrMode, "msg": "réservé au mode serveur : en mode poste, seul le défaut est réglable"}
		}
		if !core.SecIdentityOK(in.ID) {
			return csInvalid("id", "identité invalide")
		}
		if in.Rev == nil {
			return csInvalid("rev", "rev manquant")
		}
		var p *core.SecProfile
		if s := strings.TrimSpace(string(in.Profile)); s != "" && s != "null" {
			dp, err := core.DecodeSecProfile(in.Profile)
			if err != nil {
				return csFailure(err)
			}
			p = &dp
		}
		if env.known != nil && !env.known(in.ID) {
			return map[string]any{"ok": false, "code": core.SecErrUnknown, "msg": "compte inconnu, rejeté ou révoqué"}
		}
		w, err := core.SetContainerSecurityIdentity(in.ID, p, *in.Rev, env.actor)
		if err != nil {
			return csFailure(err)
		}
		if w.Changed && env.audit != nil {
			env.audit(core.AuditEntry{User: env.user, Role: env.role, Src: env.src, Method: "containersecurity.identity", Target: in.ID, OK: true,
				Extra: map[string]string{"from": w.From, "to": w.To, "rev": strconv.Itoa(w.Rev)}})
		}
		out := map[string]any{"ok": true, "rev": w.Rev}
		st := core.LoadContainerSecurity()
		if o, has := st.Identities[in.ID]; has {
			var logins map[string]string
			if env.logins != nil {
				logins = env.logins()
			}
			out["override"] = csOverrideView(in.ID, o, st.Default.SecProfile.Canon(), logins)
		}
		return out
	}
	return map[string]any{"ok": false, "code": core.SecErrInvalid, "msg": "méthode inconnue"}
}

// ── mode serveur (pont web) ─────────────────────────────────────────────────────────────────────

// serveContainerSecurityCall : /api/call d'une méthode containerSecurity* — refus R1 pour un non-administrateur, intention puis résultat au journal.
func (w *webBridge) serveContainerSecurityCall(rw http.ResponseWriter, r *http.Request, id *core.Principal, method string, args json.RawMessage) {
	reply := func(res any) {
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(map[string]any{"result": res})
	}
	target := accountTarget(args)
	if !core.R1Allowed(w.access, id) {
		res := map[string]any{"ok": false, "forbidden": core.RoleAdmin, "msg": msgR1}
		w.auditCall(r, id, method, args, res, nil, target, true)
		reply(res)
		return
	}
	if w.audit != nil && id != nil {
		if aerr := w.audit.Record(core.AuditEntry{User: id.Login, Role: id.Role, Src: requestSource(r), Method: auditClientMethod(method), Target: target, OK: true, Phase: "intent"}); aerr != nil {
			reply(map[string]any{"ok": false, "msg": aerr.Error()})
			return
		}
	}
	env := csEnv{server: w.access == core.AccessProxy, actor: actorUID(id)}
	if id != nil {
		env.user, env.role = id.Login, id.Role
	}
	env.src = requestSource(r)
	if w.audit != nil {
		env.audit = func(e core.AuditEntry) { _ = w.audit.Record(e) }
	}
	if env.server && w.accounts != nil {
		env.known = func(uid string) bool {
			all, _, _ := w.accountViews()
			for _, a := range all {
				if a.ID == uid {
					return a.State != core.AccountRejected && a.State != core.AccountRevoked
				}
			}
			return false
		}
		env.logins = func() map[string]string {
			snap, err := w.accounts.Snapshot()
			if err != nil {
				snap = map[string]core.AccountEntry{}
			}
			return loginsByUID(snap)
		}
	}
	env.backend = func() []core.BackendConf { bs, _ := core.LoadBackends(); return bs }
	if env.actor == "" { // identité de l'administrateur non résolue (mode jeton : propriétaire du poste)
		env.actor = core.StationIdentity().ID
	}
	res := containerSecurityCall(env, method, args)
	w.auditCall(r, id, method, args, res, nil, target, true)
	reply(res)
}

// ── mode poste (fenêtre native et web local) ────────────────────────────────────────────────────

func (a *App) containerSecurityPoste(method string, raw json.RawMessage) any {
	env := csEnv{server: false, actor: core.StationIdentity().ID, user: core.StationIdentity().ID, role: core.RoleAdmin}
	env.backend = func() []core.BackendConf { bs, _ := core.LoadBackends(); return bs }
	return containerSecurityCall(env, method, raw)
}

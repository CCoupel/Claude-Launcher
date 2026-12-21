package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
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
func (u *userSpace) claudeForOpen() (token string, notes []string) { return u.claudeForOpenOn("") }

// claudeForOpenOn : claudeForOpen pour le backend donné. Coffre sans jeton : la note « claude sans jeton » n'est posée que si la connexion /login de claude est AUSSI absente
// (constatée par le compagnon, #416) ; connexion présente ou état inconnu (compagnon indisponible) : aucune note — jamais une fausse alerte.
func (u *userSpace) claudeForOpenOn(backend string) (token string, notes []string) {
	tok, err := u.sp.ReadClaudeToken()
	if err != nil {
		return "", []string{core.ScrubMessage(err.Error())}
	}
	if tok == "" {
		if u.claudeLogin(backend) == loginAbsent {
			return "", []string{"claude sans jeton : colle un jeton (claude setup-token) dans Réglages › Launcher › Consommation"}
		}
		return "", nil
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
func (u *userSpace) propagateClaudeToken(_ string) {
	type target struct{ backend, cat, name, obj, srv string }
	var ts []target
	u.proj.mu.Lock()
	for b, d := range u.proj.disc {
		if d == nil || d.err != nil {
			continue
		}
		for _, p := range d.projects {
			if p.Running && p.Object != "" {
				ts = append(ts, target{b, p.Category, p.Project, p.Object, p.Server})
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
			// PAR projet : le jeton effectif (projet > utilisateur) — un projet à jeton propre n'est jamais ni écrasé ni privé du sien par un changement du jeton de l'utilisateur
			tok := u.effectiveClaudeToken(t.backend, t.cat, t.name)
			if rel, gerr := u.gateOf().AcquireExec(u.sp.ID); gerr == nil {
				_ = eng.SetSessionClaudeToken(t.obj, tok)
				rel()
			}
		}
	}()
}

// ── jeton claude PROPRE à un projet (#287, contracts/user-backends.md §8 « Jeton claude propre à un projet ») ─────────────────────────────────────────────────

// claudeForOpenProject : le jeton claude de l'ouverture d'un projet — celui du projet s'il existe et se lit, sinon celui de l'utilisateur (claudeForOpen). Un jeton
// de projet illisible (clé changée) n'est pas remplacé en silence : note nommée, puis repli sur l'utilisateur.
func (u *userSpace) claudeForOpenProject(backend, cat, nm string) (token string, notes []string) {
	ps := u.sp.ClaudeProjectStore(backend, cat, nm)
	if ps.NoToken() { // réglage du projet « aucun jeton » (hotfix v8.2.3) : ni le sien ni celui de l'utilisateur ; claude demandera /login — voulu, donc aucune note
		return "", nil
	}
	tok, err := ps.ReadClaudeToken()
	if err == nil && tok != "" {
		if info, _ := ps.ClaudeTokenStatus(); !info.Since.IsZero() && time.Since(info.Since) > core.ClaudeTokenOld {
			notes = append(notes, claudeOldMsg)
		}
		return tok, notes
	}
	tok, notes = u.claudeForOpenOn(backend)
	if err != nil {
		notes = append([]string{"jeton du projet illisible : ressaisis-le"}, notes...)
	}
	return tok, notes
}

// projectClaudeStatus : {set, source: project|user|hub|none, sha256?, since?, unreadable?} — la source EFFECTIVE à la prochaine ouverture ; jamais la valeur.
func (u *userSpace) projectClaudeStatus(backend, cat, nm string) map[string]any { // login:true = coffre vide mais connexion /login présente
	info, err := u.sp.ClaudeProjectStore(backend, cat, nm).ClaudeTokenStatus()
	out := map[string]any{"set": info.Set, "source": "none", "noToken": false}
	if u.sp.ClaudeProjectStore(backend, cat, nm).NoToken() { // aucun jeton transmis à ce projet : /login (la connexion éventuelle du compagnon n'est pas sondée)
		out["noToken"] = true
		return out
	}
	switch {
	case info.Set:
		out["source"], out["sha256"] = "project", info.SHA256
		if !info.Since.IsZero() {
			out["since"] = info.Since.UTC().Format(time.RFC3339)
		}
		return out
	case err != nil && errors.Is(err, core.ErrVaultUnreadable):
		out["unreadable"] = true // repli sur le jeton de l'utilisateur, dit à l'interface
	case err != nil:
		out["error"] = core.ScrubMessage(err.Error())
	}
	if t, uerr := u.sp.ReadClaudeToken(); uerr == nil && t != "" {
		out["source"] = "user"
	} else if core.HubClaudeLogin() {
		out["source"] = "hub"
	} else if u.claudeLogin(backend) == loginPresent { // coffre vide mais connexion /login présente (compagnon, #416) : pas « aucun jeton »
		out["login"] = true
	}
	return out
}

// État de la connexion /login de claude (.credentials.json de l'identité) vue par le compagnon : jamais son contenu.
type loginState int

const (
	loginUnknown loginState = iota // compagnon indisponible ou backend inconnu : aucune alerte
	loginPresent
	loginAbsent
)

const claudeLoginTTL = 60 * time.Second

type claudeLoginEntry struct {
	st loginState
	at time.Time
}

// claudeLoginUnknownTTL : un état « inconnu » (compagnon injoignable) est gardé plus court, pour ne pas payer le délai (jusqu'à 20 s) à chaque ouverture ; une réussite le remplace.
const claudeLoginUnknownTTL = 30 * time.Second

// claudeLogin : ClaudeCredPresent du compagnon du backend, en cache par backend (60 s ; 30 s pour « inconnu »). Backend vide ou sans compagnon utilisable : inconnu.
func (u *userSpace) claudeLogin(backend string) loginState {
	if backend == "" {
		return loginUnknown
	}
	u.loginMu.Lock()
	if e, ok := u.credLogin[backend]; ok {
		ttl := claudeLoginTTL
		if e.st == loginUnknown {
			ttl = claudeLoginUnknownTTL
		}
		if time.Since(e.at) < ttl {
			u.loginMu.Unlock()
			return e.st
		}
	}
	u.loginMu.Unlock()
	st := u.probeClaudeLogin(backend)
	u.loginMu.Lock()
	if u.credLogin == nil {
		u.credLogin = map[string]claudeLoginEntry{}
	}
	u.credLogin[backend] = claudeLoginEntry{st, time.Now()}
	u.loginMu.Unlock()
	return st
}

func (u *userSpace) probeClaudeLogin(backend string) loginState {
	es, _, err := u.enginesRead()
	if err != nil {
		return loginUnknown
	}
	eng, ok := es[backend]
	if !ok {
		return loginUnknown
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	present, perr := eng.ClaudeCredPresent(ctx)
	switch {
	case perr != nil:
		return loginUnknown
	case present:
		return loginPresent
	}
	return loginAbsent
}

// effectiveClaudeToken : le jeton que recevrait une session du projet maintenant ("" : aucun).
func (u *userSpace) effectiveClaudeToken(backend, cat, nm string) string {
	tok, _ := u.claudeForOpenProject(backend, cat, nm)
	return tok
}

// propagateProjectClaude : pose (ou retire, tok vide) CLAUDE_CODE_OAUTH_TOKEN dans la session tmux du SEUL projet s'il est en marche (p : sa ligne de découverte relue par
// owned, e : le moteur de sa machine), en tâche de fond sous le plafond d'exec (jamais de démarrage). Le claude déjà lancé garde l'ancienne valeur ; la relance prend
// la nouvelle.
func (u *userSpace) propagateProjectClaude(e core.Engine, p core.UserProject, tok string) {
	if !p.Running || p.Object == "" || e.B.Name == "" {
		return
	}
	// synchrone (un seul exec, sous le plafond) : au retour, la session du projet porte déjà le nouveau jeton — jamais une pose tardive qui croiserait l'ouverture d'un autre projet
	if rel, gerr := u.gateOf().AcquireExec(u.sp.ID); gerr == nil {
		defer rel()
		_ = e.SetSessionClaudeToken(p.Object, tok)
	}
}

// projectClaudeCall : projectClaudeTokenStatus | projectClaudeTokenSet | projectClaudeTokenDelete.
func (u *userSpace) projectClaudeCall(c webCall, method string, raw json.RawMessage) (any, error) {
	var in struct {
		Path  string `json:"path"`
		Token string `json:"token"`
		On    *bool  `json:"on"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("%s : arguments invalides", method)
	}
	token := in.Token
	in.Token = ""
	bn, cat, nm, err := core.ParseUserProjectID(in.Path)
	if err != nil || core.CheckUserBackendName(bn) != nil || core.ValidUserProjectName(cat) != "" || core.ValidUserProjectName(nm) != "" {
		return refusal("path", "invalid", "identifiant de projet invalide"), nil
	}
	var eng core.Engine
	var proj core.UserProject
	if dir, isHost := u.hostProjectDir(bn, cat, nm); isHost {
		if fi, serr := os.Stat(dir); serr != nil || !fi.IsDir() { // un projet de l'hôte qui existe : pas de dossier de coffre pour un nom inventé
			return refusal("path", "invalid", "projet introuvable"), nil
		}
	} else { // un projet de SON espace seulement
		var ok bool
		if eng, proj, ok = u.owned(in.Path); !ok {
			return refusal("path", "invalid", "projet introuvable"), nil
		}
	}
	fail := func(msg string) (any, error) { return map[string]any{"ok": false, "msg": core.ScrubMessage(msg)}, nil }
	st := u.sp.ClaudeProjectStore(bn, cat, nm)
	switch method {
	case "projectClaudeTokenStatus":
		return u.projectClaudeStatus(bn, cat, nm), nil
	case "projectClaudeTokenSet":
		if msg := core.ClaudeTokenForm(token); msg != "" { // forme refusée AVANT tout réseau et sans compter dans le plafond des vérifications
			return fail(msg)
		}
		if msg := u.admitVerify(time.Now()); msg != "" {
			return map[string]any{"ok": false, "code": "rate", "status": 429, "msg": msg}, nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		since, serr := st.ClaudeTokenSet(ctx, token, core.SecretWrite{Source: "navigateur", User: c.userLabel()})
		token = ""
		if serr != nil {
			return fail(serr.Error())
		}
		u.propagateProjectClaude(eng, proj, u.effectiveClaudeToken(bn, cat, nm))
		u.projectClaudeAudit(c, "set", cat+"/"+nm)
		u.pushState()
		return map[string]any{"ok": true, "since": since.Format(time.RFC3339)}, nil
	case "projectClaudeNoTokenSet": // hotfix v8.2.3 : aucun jeton claude transmis au projet (forcer /login) ; coché = jeton propre supprimé, décoché = retour à la résolution ordinaire
		if in.On == nil {
			return nil, fmt.Errorf("%s : arguments invalides", method)
		}
		if serr := st.SetNoToken(*in.On, core.SecretWrite{Source: "navigateur", User: c.userLabel()}); serr != nil {
			return fail(serr.Error())
		}
		u.propagateProjectClaude(eng, proj, u.effectiveClaudeToken(bn, cat, nm)) // « » : retiré des sessions ouvertes (-r) ; décoché : jeton effectif reposé
		u.projectClaudeAudit(c, map[bool]string{true: "notoken-set", false: "notoken-unset"}[*in.On], cat+"/"+nm)
		u.pushState()
		return map[string]any{"ok": true, "noToken": *in.On}, nil
	case "projectClaudeTokenDelete":
		if derr := st.ClaudeTokenDelete(core.SecretWrite{Source: "navigateur", User: c.userLabel()}); derr != nil {
			return fail(derr.Error())
		}
		u.propagateProjectClaude(eng, proj, u.effectiveClaudeToken(bn, cat, nm)) // retour au jeton de l'utilisateur (ou aucun)
		u.projectClaudeAudit(c, "delete", cat+"/"+nm)
		u.pushState()
		return map[string]any{"ok": true}, nil
	}
	return nil, fmt.Errorf("%s : %s", method, msgNoSpaceMethod)
}

// projectClaudeAudit : user.vault.set | user.vault.delete {kind: claude-project, project} — jamais la valeur (§8).
func (u *userSpace) projectClaudeAudit(c webCall, action, project string) {
	if u.audit == nil {
		return
	}
	role := ""
	if c.User != nil {
		role = c.User.Role
	}
	u.audit(core.AuditEntry{User: u.login, Role: role, Method: "user.vault." + action, Kind: "claude-project", Project: project, OK: true})
}

// claudeFollowErr : le suivi du jeton claude d'un projet (suppression, purge, déplacement) a échoué — dit, sans valeur : un jeton resté sous l'ancien identifiant serait
// réhérité par un projet recréé au même nom.
func claudeFollowErr(action string, err error) {
	if err != nil {
		log.Printf("jeton claude du projet non suivi (%s) : %s — à ressaisir ou supprimer dans les réglages du projet", action, core.ScrubMessage(err.Error()))
	}
}

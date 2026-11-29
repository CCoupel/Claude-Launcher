package desktop

import (
	"errors"
	"fmt"

	"claude-launcher-ng2/core"
)

// Parité admin / utilisateur (#275, audit de parité) : mêmes questions, mêmes arrêts gracieux, mêmes méthodes que l'admin ; seul le périmètre
// (projets de l'utilisateur, conteneur de son backend) change.

// userClosePlan : plan de fermeture en attente de confirmation (équivalent de closePlan).
type userClosePlan struct {
	id, name, cat, nm string
	e                 core.Engine
	session, tab      bool
}

// userNoSpaceMethods : méthodes du JS qui n'ont légitimement AUCUN équivalent dans l'espace d'un utilisateur (état du serveur ou du hub, compte
// Claude de l'administrateur, annonces de mise à jour, fenêtre native). Le test de parité exige que toute méthode appelée par app.js figure ici ou
// dans userMethods.
var userNoSpaceMethods = map[string]bool{
	"quit": true, "relaunch": true, "login": true, "dismiss": true, "alert": true, "diag": true, "launcherInfo": true,
	"webUIOpen": true, "webUIRegen": true, "secretReveal": true, "clipboardRead": true, "clipboardWrite": true,
	"userList": true, "execApply": true, "teamToggle": true, "teamAgentSet": true,
}

// askCloseUser : « Fermer » — comme askClose de l'admin : une question (claude + teammates · conteneur arrêté), jamais d'arrêt avant le « o ».
func (u *userSpace) askCloseUser(id string) (any, error) {
	_, cat, name, err := core.ParseUserProjectID(id)
	if err != nil {
		return refusal("path", "invalid", err.Error()), nil
	}
	e, p, ok := u.owned(id)
	if !ok {
		return refusal("path", "invalid", "projet introuvable"), nil
	}
	u.tabs.mu.Lock()
	_, busy := u.tabs.closing[id]
	u.tabs.mu.Unlock()
	if busy {
		return map[string]any{"msg": name + " : fermeture déjà en cours"}, nil
	}
	t := u.term(id)
	obj := e.ObjectName(cat, name)
	pl := userClosePlan{id: id, name: name, cat: cat, nm: name, e: e, tab: t != nil}
	if !p.Running && t == nil {
		return map[string]any{"msg": name + " : rien ne tourne, rien à fermer"}, nil
	}
	pl.session = t != nil || (p.Running && e.HasSession(obj))
	if !pl.session { // conteneur sans claude : arrêté sans question (comme l'admin)
		u.startCloseUser(pl)
		return map[string]any{"msg": "⏻ " + name + " : arrêt du conteneur vide"}, nil
	}
	what := "claude"
	if t != nil {
		if l := t.lastLayout(); l != nil {
			if n := len(l.Panes) + t.hiddenCount() - 1; n > 0 {
				what += fmt.Sprintf(" + %d teammate(s)", n)
			}
		}
	}
	stop := "conteneur arrêté"
	if e.B.K8s() {
		stop = "pod k8s arrêté"
	}
	u.tabs.mu.Lock()
	if u.tabs.plans == nil {
		u.tabs.plans = map[string]userClosePlan{}
	}
	u.tabs.plans[id] = pl
	u.tabs.mu.Unlock()
	return map[string]any{"question": "Fermer " + name + " ? " + what + " · " + stop + " (rien n'est perdu) · o/N"}, nil
}

// confirmCloseUser : « o » à la question de fermeture.
func (u *userSpace) confirmCloseUser(id string) (any, error) {
	u.tabs.mu.Lock()
	pl, ok := u.tabs.plans[id]
	delete(u.tabs.plans, id)
	u.tabs.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("aucune fermeture en attente pour %s", id)
	}
	u.startCloseUser(pl)
	return map[string]any{"ok": true}, nil
}

func (u *userSpace) setClosing(id, s string) {
	u.tabs.mu.Lock()
	if s == "" {
		delete(u.tabs.closing, id)
	} else {
		if u.tabs.closing == nil {
			u.tabs.closing = map[string]string{}
		}
		u.tabs.closing[id] = s
	}
	u.tabs.mu.Unlock()
}

func (u *userSpace) startCloseUser(pl userClosePlan) {
	h := userHost{u}
	u.setClosing(pl.id, "fermeture…")
	h.setMsg("⏻ " + pl.name + " : fermeture…")
	go func() {
		err := u.runCloseUser(pl, func(s string) { u.setClosing(pl.id, s); h.setMsg("⏻ " + pl.name + " : " + s) })
		u.setClosing(pl.id, "")
		u.invalidate()
		if err != nil {
			h.setMsg("⚠ " + pl.name + " : " + err.Error())
		} else {
			h.setMsg("✓ " + pl.name + " fermé")
		}
		u.pushState()
	}()
}

// runCloseUser : arrêt gracieux de la session claude (core.StopSession, comme runClose), onglet détaché, puis conteneur arrêté.
func (u *userSpace) runCloseUser(pl userClosePlan, step func(string)) error {
	obj := pl.e.ObjectName(pl.cat, pl.nm)
	if pl.session {
		t := func(args ...string) (string, error) { return pl.e.Output(obj, core.TmuxIn(args...)...) }
		if err := core.StopSession(t, "="+core.CtrSession+":", true, closeWait, step); err != nil {
			return err
		}
	}
	if t := u.term(pl.id); t != nil {
		t.detach()
		userHost{u}.removeTab(pl.id, t)
	}
	step("arrêt du conteneur…")
	if err := pl.e.StopUserProject(pl.cat, pl.nm); err != nil {
		return err
	}
	if pl.e.B.K8s() {
		step("pod arrêté (0 réplique)")
	} else {
		step("conteneur arrêté")
	}
	return nil
}

// toolsUser : réponse de « tools » (appelée à chaque chargement) : aucun outil local n'est requis dans l'espace d'un utilisateur (les outils vivent
// dans le conteneur) — jamais l'état des outils du serveur.
func toolsUser() map[string]any {
	return map[string]any{"tools": []any{}, "missing": 0, "os": goos}
}

// ── déplacement : même dialogue que l'admin, périmètre = les projets de l'utilisateur ─────────────────────

func (u *userSpace) projectMoveInfo(a userProjArgs) (any, error) {
	_, cat, name, err := core.ParseUserProjectID(a.Path)
	if err != nil {
		return refusal("path", "invalid", err.Error()), nil
	}
	if _, _, ok := u.owned(a.Path); !ok {
		return map[string]any{"ok": false, "msg": "projet introuvable"}, nil
	}
	open := u.term(a.Path) != nil
	info := map[string]any{"ok": true, "base": userRootPath, "category": cat, "name": name, "key": name, "open": open, "blockers": []string{}}
	if open {
		info["blockers"] = []string{"le projet est ouvert : fermez-le d'abord"}
	}
	if a.Name != "" || a.Category != "" {
		nc, nn := a.Category, a.Name
		if nc == "" {
			nc = cat
		}
		if nn == "" {
			nn = name
		}
		dest := map[string]any{"ok": true, "key": nn, "keyChanged": nn != name, "crossDevice": false, "exists": false, "impacts": []core.MoveImpact{
			{What: "dir", From: cat + "/" + name, To: nc + "/" + nn}}}
		if msg := core.ValidUserProjectName(nc); msg != "" {
			dest = map[string]any{"ok": false, "field": "category", "msg": msg}
		} else if msg := core.ValidUserProjectName(nn); msg != "" {
			dest = map[string]any{"ok": false, "field": "name", "msg": msg}
		} else if nc == cat && nn == name {
			dest = map[string]any{"ok": false, "field": "name", "msg": "même emplacement"}
		}
		info["dest"] = dest
	}
	return info, nil
}

// aucun journal de déplacement (le déplacement d'un utilisateur est un « mv » unique avec remise en place) : rien à reprendre ni à annuler.
func (u *userSpace) projectMoveJournal() (any, error) {
	return map[string]any{"ok": false, "msg": "aucun déplacement inachevé"}, nil
}

// ── reprise des onglets, rescan, relayout ────────────────────────────────────────────────────────────────

// reattachUser : rattache l'onglet à la session vivante du conteneur, sans rien créer (reattachPath de l'admin).
func (u *userSpace) reattachUser(id string) (any, error) {
	if _, _, _, err := core.ParseUserProjectID(id); err != nil {
		return map[string]any{"ok": false}, nil
	}
	if t := u.term(id); t != nil {
		if !t.isReadOnly() && t.info().State != "error" {
			return map[string]any{"ok": true, "tab": id}, nil
		}
		return map[string]any{"ok": false}, nil
	}
	e, p, ok := u.owned(id)
	if !ok || !p.Running || !e.HasSession(p.Object) {
		return map[string]any{"ok": false}, nil
	}
	if r, err := u.openUserProject(id); err != nil || r == nil {
		return map[string]any{"ok": false}, nil
	}
	return map[string]any{"ok": true, "tab": id}, nil
}

// rescanUser (Ctrl+R) : relecture de la découverte.
func (u *userSpace) rescanUser() {
	u.invalidate()
	go u.pushState()
}

func (u *userSpace) relayoutUser(id string) {
	if t := u.term(id); t != nil {
		go t.relayout(true)
	}
}

// envTrustInfoUser : rechargement de la boîte d'approbation (même forme que l'évènement envTrust poussé à l'ouverture).
func (u *userSpace) envTrustInfoUser(id string) (any, error) {
	_, cat, name, err := core.ParseUserProjectID(id)
	if err != nil {
		return refusal("path", "invalid", err.Error()), nil
	}
	e, _, ok := u.owned(id)
	if !ok {
		return map[string]any{"ok": false, "msg": "projet introuvable"}, nil
	}
	files, ferr := e.UserEnvFiles(cat, name)
	if ferr != nil {
		return map[string]any{"ok": false, "msg": ferr.Error()}, nil
	}
	changed := false
	if key, kerr := u.sp.ApprovalKey(); kerr == nil {
		var na core.ErrUserEnvNotApproved
		changed = errors.As(e.CheckUserEnvApproved(key, cat, name, files), &na) && na.Changed
	}
	return core.UserEnvTrustInfo(id, files, changed), nil
}

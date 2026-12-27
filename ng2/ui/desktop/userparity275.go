package desktop

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"claude-launcher-ng2/core"
)

// Parité admin / utilisateur (#275, audit de parité) : mêmes questions, mêmes arrêts gracieux, mêmes méthodes que l'admin ; seul le périmètre
// (projets de l'utilisateur, conteneur de son backend) change.

// userClosePlan : plan de fermeture en attente de confirmation (équivalent de closePlan).
type userClosePlan struct {
	id, name, cat, nm string
	e                 core.Engine
	session, tab      bool
	opening           bool   // projet du poste fermé PENDANT son ouverture : annulée, session créée entre-temps supprimée
	hostDir           string // projet de l'HÔTE du poste : session tmux locale, pas de conteneur (e vide)
}

// userNoSpaceMethods : méthodes du JS qui n'ont légitimement AUCUN équivalent dans l'espace d'un utilisateur (état du serveur ou du hub, compte
// Claude de l'administrateur, annonces de mise à jour, fenêtre native). Le test de parité exige que toute méthode appelée par app.js figure ici ou
// dans userMethods.
var userNoSpaceMethods = map[string]bool{
	"quit": true, "relaunch": true, "login": true, "dismiss": true, "alert": true, "diag": true, "launcherInfo": true,
	"webUIOpen": true, "webUIRegen": true, "secretReveal": true, "clipboardRead": true, "clipboardWrite": true,
	"execApply":            true,
	"containerSecurityGet": true, "containerSecuritySetDefault": true, "containerSecuritySetIdentity": true, // page Comptes / Plateforme (R1, plateforme) : aucun équivalent dans l'espace d'un utilisateur
}

// askCloseUser : « Fermer » — comme askClose de l'admin : une question (claude + teammates · conteneur arrêté), jamais d'arrêt avant le « o ».
func (u *userSpace) askCloseUser(id string) (any, error) {
	bn, cat, name, err := core.ParseUserProjectID(id)
	if err != nil {
		return refusal("path", "invalid", err.Error()), nil
	}
	if dir, ok := u.hostProjectDir(bn, cat, name); ok {
		return u.askCloseHost(id, name, dir)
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
	// « rien ne tourne » d'après l'état d'À L'INSTANT, jamais d'après le cache de découverte (#367) : un cache pris avant le démarrage du conteneur
	// annonçait « rien à fermer » alors qu'il tournait. État illisible : repli sur le cache.
	running := p.Running
	if live, ok := e.LiveState(obj); ok {
		running = live == "running"
	}
	if !running && t == nil {
		return map[string]any{"msg": name + " : rien ne tourne, rien à fermer"}, nil
	}
	pl.session = t != nil || (running && e.HasSession(obj))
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
		if err == nil {
			stopped := false
			u.invalidateSoft(pl.id, &stopped)
		} else {
			u.invalidateSoft(pl.id, nil)
		}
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
	if pl.hostDir != "" {
		return u.runCloseHost(pl, step)
	}
	obj := pl.e.ObjectName(pl.cat, pl.nm)
	if pl.session {
		t := func(args ...string) (string, error) { return pl.e.Output(obj, core.TmuxIn(args...)...) }
		if err := core.StopSession(t, "="+core.CtrSession+":", true, closeWait, step); err != nil {
			return err
		}
	}
	if t := u.term(pl.id); t != nil {
		userHost{u}.removeTab(pl.id, t) // l'onglet quitte l'état poussé AVANT l'attente (bornée) de la fin du terminal (#275)
		t.detach()
		// l'ouverture encore en cours (création juste terminée) redémarrerait le conteneur APRÈS l'arrêt : elle est annulée par le détachement, on attend sa fin (#367)
		if !t.waitRun(30 * time.Second) {
			return errors.New("l'ouverture du projet n'est pas terminée : réessaie dans un instant")
		}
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
	bn, cat, name, err := core.ParseUserProjectID(a.Path)
	if err != nil {
		return refusal("path", "invalid", err.Error()), nil
	}
	host := false
	if dir, isHost := u.hostProjectDir(bn, cat, name); isHost { // projet du poste : dossier réel, « ouvert » = onglet ou session tmux locale
		if st, serr := os.Stat(dir); serr != nil || !st.IsDir() {
			return map[string]any{"ok": false, "msg": "projet introuvable"}, nil
		}
		host = true
	} else if _, _, ok := u.owned(a.Path); !ok {
		return map[string]any{"ok": false, "msg": "projet introuvable"}, nil
	}
	open := u.term(a.Path) != nil
	if host {
		d, _ := u.hostProjectDir(bn, cat, name)
		open = u.hostOpen(a.Path, d)
	}
	info := map[string]any{"ok": true, "base": userRootPath, "category": cat, "name": name, "key": name, "open": open, "blockers": []string{}}
	if open {
		info["blockers"] = []string{"le projet est ouvert : fermez-le d'abord"}
	}
	if p := u.sp.PendingMoveOf(bn, cat, name); p != nil { // déplacement inachevé : Reprendre / Annuler (même journal pour toute identité)
		info["pending"] = p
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
		validate := core.ValidUserProjectName
		if host { // noms de dossiers du poste (règle lâche du backend local, §5.3)
			validate = func(n string) string {
				if validHostName(n) {
					return ""
				}
				return "nom de dossier invalide"
			}
		}
		if msg := validate(nc); msg != "" {
			dest = map[string]any{"ok": false, "field": "category", "msg": msg}
		} else if msg := validate(nn); msg != "" {
			dest = map[string]any{"ok": false, "field": "name", "msg": msg}
		} else if nc == cat && nn == name {
			dest = map[string]any{"ok": false, "field": "name", "msg": "même emplacement"}
		}
		info["dest"] = dest
	}
	return info, nil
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
	if bn, cat, name, err := core.ParseUserProjectID(id); err == nil {
		if dir, isHost := u.hostProjectDir(bn, cat, name); isHost { // hôte : la session tmux locale doit exister
			if !hostSessionAlive(deskSocket(), hostSession(dir)) {
				return map[string]any{"ok": false}, nil
			}
			if r, err := u.openUserProject(id); err != nil || r == nil {
				return map[string]any{"ok": false}, nil
			}
			return map[string]any{"ok": true, "tab": id}, nil
		}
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

// ── Refreshing / CanForce (jalon 4) ─────────────────────────────────────────────────────────────────────

// userForceInput : l'entrée de core.ForceCloseable (la même décision que l'admin) pour un projet de l'utilisateur. Une session « vivante » = onglet prêt.
func userForceInput(pi core.ProjInfo, t *projTerm, k8s bool, unreliable string) core.ForceInput {
	if t != nil && t.info().State == "ready" && pi.Ctr.Running { // session vivante : onglet prêt ET conteneur en marche
		pi.HasLive = true
	}
	return core.ForceInput{P: pi, Tab: t != nil, K8s: k8s, Unreliable: unreliable}
}

func (u *userSpace) isRefreshing(id string) bool {
	u.tabs.mu.Lock()
	defer u.tabs.mu.Unlock()
	return u.tabs.refreshing[id]
}

// beginRefresh : faux si un rafraîchissement du projet est déjà en cours.
func (u *userSpace) beginRefresh(id string) bool {
	u.tabs.mu.Lock()
	defer u.tabs.mu.Unlock()
	if u.tabs.refreshing[id] {
		return false
	}
	if u.tabs.refreshing == nil {
		u.tabs.refreshing = map[string]bool{}
	}
	u.tabs.refreshing[id] = true
	return true
}

func (u *userSpace) endRefresh(id string) {
	u.tabs.mu.Lock()
	delete(u.tabs.refreshing, id)
	u.tabs.mu.Unlock()
}

// forceState : l'état courant du projet pour la fermeture forcée.
func (u *userSpace) forceState(id string) (name string, in core.ForceInput, ok bool) {
	e, p, b, found, err := u.findProject(id)
	if err != nil || b == nil {
		return "", core.ForceInput{}, false
	}
	unreliable := ""
	if !found { // backend injoignable : « absent » n'est pas prouvé — fermeture forcée proposée avec avertissement (état local seulement), jamais « projet introuvable »
		disc, _ := u.discover(false)
		d := disc[b.Name]
		if d == nil || d.err == nil || d.paused {
			return "", core.ForceInput{}, false
		}
		unreliable = "backend " + b.Name + " injoignable"
	}
	pi := u.userProjInfo(b.Name, p, u.term(id) != nil)
	return p.Project, userForceInput(pi, u.term(id), e.B.K8s(), unreliable), true
}

var userForceAskTTL = 2 * time.Minute // var : réduit par les tests

// forceCloseUser : la question de la fermeture forcée, sa raison et ce qui sera nettoyé (forceClose de l'admin).
func (u *userSpace) forceCloseUser(id string) (any, error) {
	_, _, _, err := core.ParseUserProjectID(id)
	if err != nil {
		return refusal("path", "invalid", err.Error()), nil
	}
	if bn, cat, name, perr := core.ParseUserProjectID(id); perr == nil {
		if dir, isHost := u.hostProjectDir(bn, cat, name); isHost { // hôte : pas de conteneur à forcer, « Fermer » suffit
			if st, serr := os.Stat(dir); serr != nil || !st.IsDir() {
				return refusal("path", "invalid", "projet introuvable"), nil
			}
			return map[string]any{"msg": name + " : rien à forcer (projet de l'hôte : Fermer)"}, nil
		}
	}
	name, in, ok := u.forceState(id)
	if !ok {
		return refusal("path", "invalid", "projet introuvable"), nil
	}
	if u.closingOf(id) != "" {
		return map[string]any{"msg": name + " : fermeture déjà en cours"}, nil
	}
	can, why, refused := core.ForceCloseable(in)
	switch {
	case refused != "":
		return map[string]any{"msg": name + " : " + refused}, nil
	case !can:
		return map[string]any{"msg": name + " : rien à forcer (rafraîchir d'abord)"}, nil
	}
	u.tabs.mu.Lock()
	if u.tabs.forceAsked == nil {
		u.tabs.forceAsked = map[string]time.Time{}
	}
	u.tabs.forceAsked[id] = time.Now()
	u.tabs.mu.Unlock()
	items := []any{}
	for _, it := range core.ForceItems(in) {
		items = append(items, it)
	}
	return map[string]any{"question": "Forcer la fermeture de " + name + " ? " + why + " · o/N", "why": why, "items": items}, nil
}

// forceCloseConfirmUser : l'état est relu juste avant d'agir ; le projet a pu revivre depuis la question : rien n'est alors fermé.
func (u *userSpace) forceCloseConfirmUser(id string) (any, error) {
	_, cat, nm, err := core.ParseUserProjectID(id)
	if err != nil {
		return refusal("path", "invalid", err.Error()), nil
	}
	u.tabs.mu.Lock()
	at, asked := u.tabs.forceAsked[id]
	delete(u.tabs.forceAsked, id)
	u.tabs.mu.Unlock()
	if !asked || time.Since(at) > userForceAskTTL {
		return map[string]any{"ok": false, "msg": nm + " : aucune fermeture forcée en attente de confirmation"}, nil
	}
	u.invalidate()
	_, in, ok := u.forceState(id)
	if !ok {
		return map[string]any{"ok": false, "msg": nm + " : projet introuvable — rien n'a été fermé"}, nil
	}
	if can, _, _ := core.ForceCloseable(in); !can {
		return map[string]any{"ok": false, "msg": nm + " : le projet a changé depuis la question — rien n'a été fermé"}, nil
	}
	if t := u.term(id); t != nil {
		userHost{u}.removeTab(id, t) // l'onglet quitte l'état poussé AVANT l'attente (bornée) de la fin du terminal (#275)
		t.detach()
	}
	if in.P.CtrKnown && in.P.Ctr.Running { // un conteneur encore en marche sans session vivante : arrêté (jamais sur lecture douteuse : Unreliable est vide ici)
		if fe, fok := u.engineFor(id); fok {
			if err := fe.StopUserProject(cat, nm); err != nil {
				return map[string]any{"ok": false, "msg": nm + " : arrêt impossible : " + err.Error()}, nil
			}
		}
	}
	stopped := false
	u.invalidateSoft(id, &stopped)
	u.pushState()
	return map[string]any{"ok": true, "msg": "✓ " + nm + " : fermeture forcée"}, nil
}

// pushTeamSoon : la carte Team du projet sélectionné est renvoyée à l'interface quand un pane change (pushTeam de l'admin), regroupée par 500 ms.
func (u *userSpace) pushTeamSoon(path string) {
	if (u.emit == nil && u.emitClient == nil) || !u.tabs.teamPush.CompareAndSwap(false, true) {
		return
	}
	time.AfterFunc(500*time.Millisecond, func() {
		u.tabs.teamPush.Store(false)
		if t := u.term(path); t != nil && t.cl() != nil && len(u.cardClients(path)) > 0 {
			u.emitCards(path, u.cardFor(path))
		}
	})
}

// ── réglages d'affichage par projet (couleur, organisation, masquage) ───────────────────────────────────

// config : la configuration NEUTRE de l'utilisateur (userConfig) complétée des réglages d'affichage de SES projets (état rangé sur le backend, dernière
// découverte connue) ; jamais le config.conf de l'administrateur. Clés = identifiant complet backend/catégorie/projet (core.UserProjectID) : deux projets de même nom sur deux backends ou catégories ne se partagent pas leurs réglages (#275).
func (u *userSpace) config() core.Config {
	cfg := u.baseConfig() // défauts de la plateforme + SA conf (config.json › conf) ; jamais le config.conf de l'admin (§7 bis)
	cfg.ProjectColors, cfg.ProjectLayouts, cfg.ProjectHideIdle = map[string]string{}, map[string]string{}, map[string]string{}
	cfg.ProjectModels, cfg.ProjectEfforts = map[string]string{}, map[string]string{} // modèle et effort du projet : ProjectMeta (#451)
	u.proj.mu.Lock()
	defer u.proj.mu.Unlock()
	for k, v := range u.proj.last { // derniers réglages connus (réglage changé à l'instant, découverte invalidée) ; la découverte, plus récente, les remplace
		if v[0] != "" {
			cfg.ProjectColors[k] = v[0]
		}
		if v[1] != "" {
			cfg.ProjectLayouts[k] = v[1]
		}
		if v[2] != "" {
			cfg.ProjectHideIdle[k] = v[2]
		}
	}
	var station *core.Config // config.conf du poste, lu au plus une fois (exception §7 bis : projets de l'hôte et masquage global de l'identité du poste)
	loadStation := func() *core.Config {
		if station == nil {
			c := core.LoadConfig()
			station = &c
		}
		return station
	}
	if st, serr := core.ResolveStation(); serr == nil && st.Identity.ID == u.sp.ID { // l'identité du poste EST l'administrateur de l'hôte : le masquage global de son config.conf s'applique à ses projets
		c := loadStation()
		cfg.TeamHideIdle, cfg.TeamHideIdleDisabled = c.TeamHideIdle, c.TeamHideIdleDisabled
	}
	// projets de l'hôte du poste : réglages d'affichage du config.conf du poste, par nom de projet (comme avant)
	for _, d := range u.proj.disc {
		if d == nil {
			continue
		}
		for _, p := range d.projects {
			if p.Backend == core.HostBackendName {
				station = loadStation()
				hid := core.UserProjectID(p.Backend, p.Category, p.Project)
				if v, ok := station.ProjectColors[p.Project]; ok {
					cfg.ProjectColors[hid] = v
				}
				if v, ok := station.ProjectLayouts[p.Project]; ok {
					cfg.ProjectLayouts[hid] = v
				}
				if v, ok := station.ProjectHideIdle[p.Project]; ok {
					cfg.ProjectHideIdle[hid] = v
				}
				if v, ok := station.ProjectModels[p.Project]; ok { // modèle et effort du projet du poste : config.conf du poste (PROJECT_MODELS / PROJECT_EFFORTS), pas ProjectMeta (#451)
					cfg.ProjectModels[hid] = v
				}
				if v, ok := station.ProjectEfforts[p.Project]; ok {
					cfg.ProjectEfforts[hid] = v
				}
				continue
			}
			if p.Color != "" {
				cfg.ProjectColors[core.UserProjectID(p.Backend, p.Category, p.Project)] = p.Color
			}
			if p.Layout != "" {
				cfg.ProjectLayouts[core.UserProjectID(p.Backend, p.Category, p.Project)] = p.Layout
			}
			if p.HideIdle != "" {
				cfg.ProjectHideIdle[core.UserProjectID(p.Backend, p.Category, p.Project)] = p.HideIdle
			}
			if p.Meta != nil {
				if p.Meta.Model != "" {
					cfg.ProjectModels[core.UserProjectID(p.Backend, p.Category, p.Project)] = p.Meta.Model
				}
				if p.Meta.Effort != "" {
					cfg.ProjectEfforts[core.UserProjectID(p.Backend, p.Category, p.Project)] = p.Meta.Effort
				}
			}
		}
	}
	for id, l := range u.proj.layoutAsk { // organisation demandée mais pas encore écrite : elle prime (la mise en page n'attend pas le partage)
		cfg.ProjectLayouts[id] = l
	}
	return cfg
}

// colorOf : couleur tmux (indice 256) du projet : son réglage, sinon la couleur automatique (hash du nom) — comme l'admin.
func (u *userSpace) colorOf(p core.UserProject) string {
	return u.colorFor(core.UserProjectID(p.Backend, p.Category, p.Project), p.Project)
}

// colorFor : réglage enregistré sous l'identifiant du projet, sinon couleur automatique (hash du NOM, comme l'admin).
func (u *userSpace) colorFor(id, name string) string {
	cfg := u.config()
	if v, ok := cfg.ProjectColors[id]; ok {
		return v
	}
	return cfg.ProjectColor(name)
}

// applyDisplay : projectApply color / layout / hideIdle (mêmes valeurs que l'admin ; « » = par défaut).
func (u *userSpace) applyDisplay(e core.Engine, p core.UserProject, color, layout, hideIdle *string) map[string]any {
	if color != nil && *color != "" {
		if n, err := strconv.Atoi(*color); err != nil || n < 0 || n > 255 || strconv.Itoa(n) != *color {
			return map[string]any{"ok": false, "field": "color", "msg": "couleur « " + *color + " » : un indice de 0 à 255 est attendu"}
		}
	}
	if layout != nil && *layout != "" && !core.ValidLayout(*layout) {
		return map[string]any{"ok": false, "field": "layout", "msg": "organisation « " + *layout + " » : top ou left attendu"}
	}
	if hideIdle != nil && *hideIdle != "" && *hideIdle != core.HideIdleDefault && !core.ValidHideIdle(*hideIdle) {
		return map[string]any{"ok": false, "field": "hideIdle", "msg": "masquage « " + *hideIdle + " » : auto, none ou default attendu"}
	}
	if err := e.SetUserDisplay(p.Category, p.Project, color, layout, hideIdle, time.Now()); err != nil {
		return map[string]any{"ok": false, "msg": core.ScrubMessage(err.Error())}
	}
	u.proj.mu.Lock()
	delete(u.proj.disp, p.Object) // relu au prochain sondage
	u.proj.mu.Unlock()
	u.rememberDisplay(core.UserProjectID(p.Backend, p.Category, p.Project), color, layout, hideIdle) // la configuration des terminaux ne dépend pas du cache de découverte (invalidé juste après)
	u.invalidate()
	if t := u.term(core.UserProjectID(p.Backend, p.Category, p.Project)); t != nil { // onglet OUVERT : couleur, organisation et masquage appliqués tout de suite
		if color != nil {
			t.setColor(u.colorOf(p))
		}
		t.applyNow()
		userHost{u}.changed()
	}
	u.pushState()
	u.kickCard()
	return map[string]any{"ok": true}
}

// rememberDisplay : réglages d'affichage connus d'un projet (nil = inchangé), gardés hors du cache de découverte.
func (u *userSpace) rememberDisplay(id string, color, layout, hideIdle *string) {
	u.proj.mu.Lock()
	defer u.proj.mu.Unlock()
	if u.proj.last == nil {
		u.proj.last = map[string][3]string{}
	}
	v := u.proj.last[id]
	for i, x := range []*string{color, layout, hideIdle} {
		if x != nil {
			v[i] = *x
			if i == 2 && v[i] == core.HideIdleDefault {
				v[i] = ""
			}
		}
	}
	u.proj.last[id] = v
}

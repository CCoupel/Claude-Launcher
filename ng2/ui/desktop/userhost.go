package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"claude-launcher-ng2/core"
	"claude-launcher-ng2/platform"
)

// LOT-1.4b E3b — opérations de l'instance sur un projet de l'HÔTE du poste (backend local) : la session vit dans le tmux local dédié, aucun conteneur à arrêter.

// hostTmux : commande tmux sur le socket dédié du poste (hors toute session tmux courante).
func hostTmux(args ...string) *exec.Cmd {
	c := platform.NoWindow(exec.Command("tmux", append([]string{"-L", deskSocket()}, args...)...))
	c.Env = core.EnvWithout("TMUX", "TMUX_PANE")
	return c
}

// askCloseHost : « Fermer » d'un projet de l'hôte — une question (claude + teammates · session fermée), jamais d'arrêt avant le « o ».
func (u *userSpace) askCloseHost(id, name, dir string) (any, error) {
	u.tabs.mu.Lock()
	_, busy := u.tabs.closing[id]
	u.tabs.mu.Unlock()
	if busy {
		return map[string]any{"msg": name + " : fermeture déjà en cours"}, nil
	}
	t := u.term(id)
	opening := t != nil && t.info().State == "opening" // l'ouverture crée encore la session : fermer = l'annuler (détachement), attendre sa fin, puis supprimer la session créée entre-temps
	alive := hostSessionAlive(deskSocket(), hostSession(dir))
	pl := userClosePlan{id: id, name: name, hostDir: dir, session: alive, tab: t != nil, opening: opening}
	switch {
	case !alive && t == nil:
		return map[string]any{"msg": name + " : rien ne tourne, rien à fermer"}, nil
	case !alive: // onglet sans session : simplement retiré
		u.startCloseUser(pl)
		return map[string]any{"msg": "⏻ " + name + " : onglet fermé"}, nil
	}
	what := "claude"
	if t != nil {
		if l := t.lastLayout(); l != nil {
			if n := len(l.Panes) + t.hiddenCount() - 1; n > 0 {
				what += fmt.Sprintf(" + %d teammate(s)", n)
			}
		}
	}
	u.tabs.mu.Lock()
	if u.tabs.plans == nil {
		u.tabs.plans = map[string]userClosePlan{}
	}
	u.tabs.plans[id] = pl
	u.tabs.mu.Unlock()
	return map[string]any{"question": "Fermer " + name + " ? " + what + " · session de l'hôte fermée (rien n'est perdu) · o/N"}, nil
}

// runCloseHost : arrêt gracieux de la session claude (core.StopSession, comme runClose du natif), session tmux supprimée, onglet détaché.
func (u *userSpace) runCloseHost(pl userClosePlan, step func(string)) error {
	if pl.session {
		sess := hostSession(pl.hostDir)
		t := func(args ...string) (string, error) {
			b, err := hostTmux(args...).Output()
			return strings.TrimSpace(string(b)), err
		}
		if err := core.StopSession(t, "="+sess+":", false, closeWait, step); err != nil {
			return err
		}
		_ = hostTmux("kill-session", "-t", "="+sess).Run()
	}
	if t := u.term(pl.id); t != nil {
		userHost{u}.removeTab(pl.id, t)
		t.detach()
		if pl.opening { // l'ouverture annulée finit de créer sa session : attendue (bornée), puis la session orpheline est supprimée (jamais une session vivante sans onglet)
			if !t.waitRun(30 * time.Second) {
				return errors.New("l'ouverture du projet n'est pas terminée : réessaie dans un instant")
			}
			if hostSessionAlive(deskSocket(), hostSession(pl.hostDir)) {
				_ = hostTmux("kill-session", "-t", "="+hostSession(pl.hostDir)).Run()
			}
		}
	}
	return nil
}

// hostSessions : sessions tmux vivantes du socket dédié du poste (nom → vrai) ; aucune si le serveur tmux n'existe pas.
func hostSessions() map[string]bool {
	out, err := hostTmux("list-sessions", "-F", "#{session_name}").Output()
	m := map[string]bool{}
	if err != nil {
		return m
	}
	for _, l := range strings.Fields(string(out)) {
		m[l] = true
	}
	return m
}

// hostOpen : le projet de l'hôte est ouvert ici (onglet de l'instance) ou vivant (session tmux locale).
func (u *userSpace) hostOpen(id, dir string) bool {
	return u.term(id) != nil || hostSessionAlive(deskSocket(), hostSession(dir))
}

// hostOpenDir : le projet du poste de dossier dir est ouvert (onglet de l'instance ou session tmux locale) — gardes de la coque (éditeur YAML, déplacement) qui ne connaissent que le dossier.
func (u *userSpace) hostOpenDir(dir string) bool {
	u.tabs.mu.Lock()
	for _, t := range u.tabs.terms {
		if t.fsPath() == dir {
			u.tabs.mu.Unlock()
			return true
		}
	}
	u.tabs.mu.Unlock()
	return hostSessionAlive(deskSocket(), hostSession(dir))
}

// hostMoveEnv : l'environnement des gardes (écriture de l'env.yaml, déplacement) pour l'hôte du poste — « ouvert » = onglet ou session locale ; propriétaire d'un autre launcher
// et conteneur actif : mêmes vérifications que partout (core).
func (u *userSpace) hostMoveEnv(id string) core.MoveEnv {
	st, _ := core.ResolveStation()
	// projet du poste : ni conteneur (backend local « host ») ni autre launcher qui le pilote — les vérifications par chemin (listing des moteurs, propriétaire) n'ont pas d'objet
	// (et sans docker/podman elles rendraient « non vérifiable » = refus à tort)
	return core.MoveEnv{Roots: []string{filepath.Join(st.Root, "PROJETS")}, OpenHere: func(path string) bool { return u.hostOpen(id, path) },
		Running: func(p string) string { return u.hostLegacyGuard(p) }, Foreign: func(string) string { return "" }}
}

// hostProjectSettings : réglages d'un projet de l'hôte — mêmes champs que l'admin (core.ReadProjectSettings), formulaire verrouillé (envLocked) tant que le projet est ouvert
// ou actif ailleurs (#216, pour toute identité).
func (u *userSpace) hostProjectSettings(id, dir string, raw json.RawMessage) (any, error) {
	var in struct {
		Changes []core.ConfigChange `json:"changes"`
	}
	_ = json.Unmarshal(raw, &in)
	cfg := core.LoadConfig()
	u.proj.mu.Lock()
	if l, ok := u.proj.layoutAsk[id]; ok { // organisation demandée, pas encore écrite : c'est celle que le formulaire montre
		if cfg.ProjectLayouts == nil {
			cfg.ProjectLayouts = map[string]string{}
		}
		cfg.ProjectLayouts[filepath.Base(dir)] = l
	}
	u.proj.mu.Unlock()
	s := core.ReadProjectSettings(dir, cfg, in.Changes)
	s.Assigned, s.Backend = true, core.HostBackendName
	s.Backends = []string{core.HostBackendName}
	b, _ := json.Marshal(s)
	out := map[string]any{}
	_ = json.Unmarshal(b, &out)
	open := u.hostOpen(id, dir)
	why := ""
	if blockers := core.EnvEditBlockers(u.hostMoveEnv(id), dir); len(blockers) > 0 {
		why = core.EnvEditMessage(blockers)
	}
	out["open"], out["envLocked"], out["envLockReason"] = open, why != "", why
	return out, nil
}

// hostProjectApply : applique les réglages d'un projet de l'hôte (core.ApplyProjectSettings, comme l'admin) ; le backend d'un projet existant ne change pas.
func (u *userSpace) hostProjectApply(id, dir string, raw json.RawMessage) (any, error) {
	var in core.ProjectChange
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("projectApply : arguments invalides : %v", err)
	}
	if in.Backend != nil && *in.Backend != core.HostBackendName {
		return map[string]any{"ok": false, "field": "backend", "msg": msgBackendFixed}, nil
	}
	// organisation : la mise en page part AVANT la persistance (config.conf peut être sur un partage lent) — demande gardée en mémoire (le dernier clic gagne), puis écriture sérialisée par projet (#153)
	var layoutSeq uint64
	if in.Layout != nil {
		if _, lerr := core.SetProjectLayout("", filepath.Base(dir), *in.Layout); lerr != nil { // valeur inconnue : refusée avant toute écriture
			return map[string]any{"ok": false, "msg": lerr.Error()}, nil
		}
		layoutSeq = u.layoutAsk(id, *in.Layout)
		if t := u.term(id); t != nil {
			t.relayoutNow()
		}
		userHost{u}.changed()
		u.kickCard()
		mu := u.layoutWriteMu(id)
		mu.Lock()
		defer mu.Unlock()
		if !u.layoutCurrent(id, layoutSeq) { // un clic plus récent écrira la valeur finale
			return map[string]any{"ok": true}, nil
		}
	}
	env := u.hostMoveEnv(id)
	var envWarns []string
	in.EnvGuard = func() []string {
		b, w := core.EnvEditCheck(env, dir)
		envWarns = w
		if (in.Backend != nil || in.Image != nil) && len(w) > 0 {
			b = append(b, core.EnvBlockUnknown)
		}
		return b
	}
	in.EnvRecheck = func() []string { return core.EnvEditBlockers(core.MoveEnv{OpenHere: env.OpenHere}, dir) } // revérification rapide sous verrou : l'état local seulement
	r := core.ApplyProjectSettings(dir, u.hostOpen(id, dir), in)
	if in.Layout != nil {
		u.layoutDone(id, layoutSeq) // écrit (ou refusé : retour à l'organisation du fichier) : la demande en mémoire n'a plus lieu d'être
		if !r.OK || !r.Color {
			if t := u.term(id); t != nil {
				t.relayoutNow()
			}
		}
	}
	if r.Color {
		u.rememberDisplay(id, in.Color, in.Layout, in.HideIdle) // réglage connu AVANT la relecture de la découverte (le terminal ouvert le lit tout de suite)
		u.cfgForget()
		u.invalidate()
		if t := u.term(id); t != nil {
			t.setColor(u.colorOfID(id))
			t.applyNow()
		}
		userHost{u}.changed()
		u.kickCard() // la carte du projet sélectionné est renvoyée tout de suite (mode de masquage, couleur…)
	}
	b, _ := json.Marshal(r)
	out := map[string]any{}
	_ = json.Unmarshal(b, &out)
	if len(envWarns) > 0 && r.OK {
		out["warn"] = envWarns[0]
	}
	return out, nil
}

// hostDeleteTarget : ce que la suppression (core.Delete, commune à toutes les identités) sait d'un projet de l'hôte — dossier local (adaptateur local), aucun objet d'exécution.
func (u *userSpace) hostDeleteTarget(id, bn, cat, name, dir string) (core.DeleteTarget, string, string, string, bool) {
	pf, ok := u.hostFiles()
	if !ok {
		return core.DeleteTarget{}, "", "", "", false
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return core.DeleteTarget{}, "", "", "", false
	}
	st, _ := core.ResolveStation()
	protect := []string{core.Ng2ConfigDir()}
	if exe, err := os.Executable(); err == nil {
		protect = append(protect, exe)
	}
	keep, remove := core.DeleteLists(false)
	t := core.DeleteTarget{
		ID: strings.ToLower(u.loginName()) + "|" + id, Name: name, Dir: dir, Roots: []string{filepath.Join(st.Root, "PROJETS")}, Depth: 2, Protect: protect,
		State: "host", Keep: keep, Remove: remove,
		Session:      func() bool { return u.hostOpen(id, dir) },
		Blocker:      func() string { return u.hostLegacyGuard(dir) },
		RemoveObject: func(context.Context) error { return u.hostLegacyClean(dir) },
		With: func(ctx context.Context, _ bool, fn func(context.Context, core.DeleteFS) error) error {
			return fn(ctx, pf.DeleteFS(cat, name))
		},
		Ready:        func(ctx context.Context) error { return pf.DeleteReady(ctx) },
		Lock:         func() (func(), error) { return lockDelete(pf.LockKey(cat, name)) },
		PurgeEntries: func() error { return core.PurgeLocalProjectEntries([]string{filepath.Join(st.Root, "PROJETS")}, dir) },
	}
	return t, bn, cat, name, true
}

// hostProjectMove : déplace / renomme un projet FERMÉ de l'hôte (core.MoveProject, journalisé, comme l'admin) ; l'approbation suit le dossier.
func (u *userSpace) hostProjectMove(a userProjArgs, cat, name, dir string) (any, error) {
	nc, nn := a.Category, a.Name
	if nc == "" {
		nc = cat
	}
	if nn == "" {
		nn = name
	}
	if !validHostName(nc) {
		return refusal("category", "invalid", "catégorie : nom de dossier invalide"), nil
	}
	if !validHostName(nn) {
		return refusal("name", "invalid", "nom : nom de dossier invalide"), nil
	}
	env := u.hostMoveEnv(a.Path)
	root := env.Roots[0]
	if _, err := core.ResolveProjectPathIn(env.Roots, root, nc, nn); err != nil {
		if pe, ok := core.AsPathError(err); ok {
			return refusal(pe.Field, "invalid", pe.Msg), nil
		}
		return refusal("", "invalid", err.Error()), nil
	}
	if u.hostOpen(a.Path, dir) {
		return refusal("", "invalid", "le projet est ouvert : fermez-le d'abord"), nil
	}
	if err := u.hostLegacyClean(dir); err != nil { // action confirmée : l'ancien conteneur arrêté est nettoyé
		return refusal("", "invalid", err.Error()), nil
	}
	r := core.MoveProject(env, dir, core.MoveTarget{Base: root, Category: nc, NewCategory: a.NewCategory, Name: nn})
	if r.OK { // le jeton claude du projet suit son déplacement (#287)
		claudeFollowErr("déplacement", u.sp.ClaudeProjectMove(core.HostBackendName, cat, name, core.HostBackendName, nc, nn))
		githubFollowErr("déplacement", u.sp.ProjectPatMove(core.HostBackendName, cat, name, core.HostBackendName, nc, nn))
	}
	out := u.moveResult(r)
	if m, ok := out.(map[string]any); ok && r.OK {
		m["path"] = core.UserProjectID(core.HostBackendName, nc, nn) // l'interface suit l'identifiant, pas le chemin du disque
	}
	return out, nil
}

// validHostName : un nom de dossier de l'hôte (catégorie ou projet) acceptable.
func validHostName(s string) bool {
	_, _, _, err := core.ParseUserProjectID(core.HostBackendName + "/" + s + "/x")
	return err == nil
}

// findProjectAny : findProject, mais le backend local « host » est aussi trouvé (moteur vide : il n'en a pas — ses opérations passent par filesOf et les branches hôte).
func (u *userSpace) findProjectAny(id string) (core.Engine, core.UserProject, *core.BackendConf, bool, error) {
	bn, cat, name, err := core.ParseUserProjectID(id)
	if err != nil || bn != core.HostBackendName {
		return u.findProject(id)
	}
	if _, isHost := u.hostProjectDir(bn, cat, name); !isHost {
		return core.Engine{}, core.UserProject{}, nil, false, fmt.Errorf("backend inconnu")
	}
	_, bs, lerr := u.engines()
	if lerr != nil {
		return core.Engine{}, core.UserProject{}, nil, false, lerr
	}
	var b *core.BackendConf
	for i := range bs {
		if bs[i].Name == bn {
			b = &bs[i]
		}
	}
	disc, _ := u.discover(false)
	if d := disc[bn]; d != nil && d.err == nil {
		for _, p := range d.projects {
			if p.Category == cat && p.Project == name {
				return core.Engine{}, p, b, true, nil
			}
		}
	}
	return core.Engine{}, core.UserProject{Backend: bn, Category: cat, Project: name}, b, false, nil
}

// filesOf : l'interface fichiers du projet — adaptateur local pour l'hôte du poste, compagnon du moteur sinon.
func (u *userSpace) filesOf(backend string, e core.Engine) core.ProjectFiles {
	if backend == core.HostBackendName {
		if pf, ok := u.hostFiles(); ok {
			return pf
		}
	}
	return e.Files()
}

// hostCreate : crée un projet sur l'hôte du poste (empty, template, git) — mêmes étapes et mêmes fonctions core que l'admin (CreateProjectDir, CloneProject, ApplyExec, InitProject), place réservée
// avant toute écriture (une création à la fois), tâche de fond annulable, nettoyage complet d'un échec ; le projet créé est ouvert.
func (u *userSpace) hostCreate(a userProjArgs, source string) (any, error) {
	st, _ := core.ResolveStation()
	root := filepath.Join(st.Root, "PROJETS")
	a.Category, a.Name = strings.TrimSpace(a.Category), strings.TrimSpace(a.Name) // blancs de bord rognés, comme l'admin v7
	if !validHostName(a.Category) {
		return refusal("category", "invalid", "catégorie : nom de dossier invalide"), nil
	}
	if !validHostName(a.Name) {
		return refusal("name", "invalid", "nom : nom de dossier invalide"), nil
	}
	switch source {
	case "empty", "template":
		if why := core.ValidateRemote(a.Remote); why != "" {
			return refusal("remote", "invalid", why), nil
		}
	case "git":
		if _, err := core.ValidateCloneURL(a.URL); err != nil {
			return refusal("url", "invalid", err.Error()), nil
		}
	default:
		return nil, fmt.Errorf("source inconnue : %q", a.Source)
	}
	relLim, lm := u.reserveStart(core.UserProjectID(core.HostBackendName, a.Category, a.Name), true) // projets créés (tous backends, hôte compris) et en marche
	if lm != nil {
		return lm, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	steps := jobSteps(source, false, false)
	job := &createJob{NewJob: NewJob{ID: newToken(), Name: strings.TrimSpace(a.Name), Source: source, Step: steps[0], State: "running", Steps: newSteps(steps...)}, cancel: cancel, ctx: ctx}
	job.stepTo(steps[0])
	u.jobMu.Lock()
	if u.job != nil && u.job.State == "running" {
		u.jobMu.Unlock()
		cancel()
		relLim()
		return map[string]any{"ok": false, "code": "busy", "msg": "création en cours : attends sa fin ou annule-la"}, nil
	}
	u.job = job
	u.jobMu.Unlock()
	userHost{u}.changed()
	release := func() {
		cancel()
		relLim()
		u.jobMu.Lock()
		if u.job == job {
			u.job = nil
		}
		u.jobMu.Unlock()
		userHost{u}.changed()
	}
	dir, undo, err := core.CreateProjectDir([]string{root}, root, a.Category, a.NewCategory, a.Name)
	if err != nil {
		release()
		if pe, ok := core.AsPathError(err); ok {
			return refusal(pe.Field, "invalid", pe.Msg), nil
		}
		return nil, err
	}
	id := core.UserProjectID(core.HostBackendName, a.Category, a.Name)
	u.setJob(job.ID, func(j *createJob) { j.Name, j.Path = a.Name, id })
	go func() {
		defer cancel()
		defer relLim()
		fail := func(msg string) {
			note := undo()
			u.setJob(job.ID, func(j *createJob) { j.State, j.Msg = "failed", msg+" — "+note; j.endSteps(false) })
			u.holdJob(job.ID)
		}
		step := func(name string) { u.setJob(job.ID, func(j *createJob) { j.Step = name; j.stepTo(name) }) }
		if source == "git" {
			if err := core.RegisterClone(dir, a.URL, a.Image); err != nil { // approbation posée AVANT le clonage : un clone interrompu ne devient jamais de confiance
				fail("registre d'approbation : " + err.Error())
				return
			}
			err := core.CloneProject(ctx, a.URL, dir, core.CloneAuth{Token: core.StationGithubToken()}, func(name string, pct int) {
				u.setJob(job.ID, func(j *createJob) { j.Step, j.Pct = name, pct; j.stepTo(name) })
			})
			switch {
			case errors.Is(err, context.Canceled):
				fail("annulée")
				return
			case err != nil:
				fail(err.Error())
				return
			}
			if _, err := core.MarkEnvPending(dir, a.URL, a.Image); err != nil {
				fail("registre d'approbation : " + err.Error())
				return
			}
			if err := core.ApplyExec(dir, a.Image, ""); err != nil {
				fail("env.yaml : " + err.Error())
				return
			}
		} else {
			if err := core.ApplyExec(dir, a.Image, ""); err != nil {
				fail("env.yaml : " + err.Error())
				return
			}
			step("git init")
			if err := core.InitProject(dir, false, a.Remote); err != nil {
				fail(err.Error())
				return
			}
			if source == "template" {
				if err := core.MarkInitProposed(dir); err != nil {
					fail("marqueur /init-project : " + err.Error())
					return
				}
			}
			if ctx.Err() != nil {
				fail("annulée")
				return
			}
		}
		r, err := u.finishCreate(id)
		if err != nil {
			u.setJob(job.ID, func(j *createJob) {
				j.State, j.Msg, j.Kept = "failed", "créé, mais ouverture impossible : "+err.Error(), true
				j.endSteps(false)
			})
		} else {
			tab := id
			if m, ok := r.(map[string]any); ok && m["tab"] != nil {
				tab, _ = m["tab"].(string)
			}
			u.setJob(job.ID, func(j *createJob) {
				j.State, j.Step, j.Pct, j.Msg, j.Tab = "done", "terminé", 100, "", tab
				j.endSteps(true)
			})
		}
		u.holdJob(job.ID)
	}()
	return map[string]any{"ok": true, "job": job.ID}, nil
}

// hostCloneToken : un jeton de clonage existe pour le backend local (coffre de l'identité du poste) — présence seulement, jamais la valeur.
func (u *userSpace) hostCloneToken() bool {
	if _, ok := u.hostFiles(); !ok {
		return false
	}
	return core.StationGithubToken() != ""
}

// initPending / clearInitProposal : la proposition /init-project (projet créé depuis le template) — marqueur du dossier pour l'hôte, du conteneur sinon.
func (t *projTerm) initPending() bool {
	if t.user.host {
		return core.InitProposalPending(t.user.dir)
	}
	return t.user.e.InitProposalPending(t.user.cat, t.user.nm)
}

func (t *projTerm) clearInitProposal() {
	if t.user.host {
		core.ClearInitProposal(t.user.dir)
		return
	}
	t.user.e.ClearInitProposal(t.user.cat, t.user.nm)
}

// legacyAssignmentMsg : voir core.LegacyAssignmentMsg.
func legacyAssignmentMsg(bn string) string { return core.LegacyAssignmentMsg(bn) }

// legacyAssignment : le NOM du backend d'une affectation v7 (projects.json, `prefer` d'env.yaml) d'un projet du poste, "" si aucune. Lue sans être modifiée.
func (u *userSpace) legacyAssignment(backend, cat, name string) string {
	if backend != core.HostBackendName {
		return ""
	}
	dir, ok := u.hostProjectDir(backend, cat, name)
	if !ok {
		return ""
	}
	bn := core.AssignedBackendName(dir)
	if bn == core.HostBackendName {
		return ""
	}
	return bn
}

// hostAssignment : un dossier du poste AFFECTÉ (projects.json) ou préférant (env.yaml `prefer`) un backend conteneur est REFUSÉ à l'ouverture, nommément :
// jamais d'exécution sur l'hôte d'un projet que son propriétaire avait confiné en conteneur (contrat §8.4). Nil : projet de l'hôte.
func (u *userSpace) hostAssignment(dir, cat, name string) any {
	if bn := core.AssignedBackendName(dir); bn != "" && bn != core.HostBackendName {
		return refusal("backend", "assigned", legacyAssignmentMsg(bn))
	}
	return nil
}

// legacyContainer : à la 1re ouverture d'un projet dont l'ancien conteneur path-based v7 existe encore (contracts §8.4) — arrêté ou sans session
// vivante : supprimé proprement (volumes gardés), l'objet nommé d'après l'identité est ensuite créé ; en marche avec une session vivante : message de
// refus, rien n'est cassé. "" : rien à faire.
func (u *userSpace) legacyContainer(e core.Engine, cat, name string) string {
	st, serr := core.ResolveStation() // le dossier du projet sous la racine de l'identité — mode poste ET mode serveur (hub du pod : les conteneurs path-based de la racine partagée)
	if serr != nil || st.Identity.ID != u.sp.ID {
		return ""
	}
	dir := filepath.Join(st.Root, "PROJETS", cat, name)
	f, found, err := e.LegacyPathObject(dir)
	if err != nil { // moteur illisible : on ne sait pas s'il reste un ancien conteneur en marche — jamais d'ouverture à l'aveugle (deux claude dans le même dossier)
		return "ancien conteneur v7 : lecture des conteneurs du backend impossible (" + core.ScrubMessage(err.Error()) + ")"
	}
	if !found {
		return ""
	}
	if e.HasLiveSession(f) {
		return "ancien conteneur v7 en cours d'exécution : fermez le projet puis rouvrez"
	}
	if err := e.RemoveLegacyPathObject(f); err != nil {
		return "ancien conteneur v7 : suppression impossible (" + core.ScrubMessage(err.Error()) + ")"
	}
	return ""
}

// hostCategoriesRoot : <racine d'identité du poste>/PROJETS — là où vivent les catégories du backend LOCAL (mode poste seulement).
func (u *userSpace) hostCategoriesRoot() (string, bool) {
	if _, ok := u.hostFiles(); !ok {
		return "", false
	}
	st, err := core.ResolveStation()
	if err != nil || st.Identity.ID != u.sp.ID || core.InCluster() {
		return "", false
	}
	return filepath.Join(st.Root, "PROJETS"), true
}

// userOpenIO : ce qui est commun à toute ouverture d'un projet d'identité dans un conteneur — fenêtre, web et hub tmux (UNE règle) : commande de démarrage, environnement
// de session, reprise, jetons GitHub / Claude de l'identité. io porte déjà le contexte, la sortie, l'entrée, la taille et le choix du propriétaire. notes : avertissements
// à montrer à l'utilisateur (jamais de valeur secrète).
func (u *userSpace) userOpenIO(backend, cat, nm string, io core.CtrOpenIO) (core.CtrOpenIO, []string) {
	gh, ghNotes := u.githubForOpenProject(backend, cat, nm)
	ct, ctNotes := u.claudeForOpenProject(backend, cat, nm)
	ghNotes = append(ghNotes, ctNotes...)
	ucfg := u.config() // la configuration de SON espace, jamais celle de l'admin (§7 bis)
	// modèle et effort (#451) : la priorité (options > projet > settings.json > compte) est calculée à l'ouverture, settings.json lu par le compagnon ; --model / --effort seulement pour les sources projet et compte
	id := core.UserProjectID(backend, cat, nm)
	io.LaunchArgs = func() string {
		c := u.config()
		var sj []byte
		if e, p, _, found, err := u.findProjectAny(id); err == nil && found {
			sj = u.settingsJSONOf(p.Backend, e, cat, nm)
		}
		c.ClaudeOptions = ucfg.ClaudeOptions
		return c.LaunchArgsWith(id, sj)
	}
	io.Start = func() []byte { return []byte(core.UserStartCommandWith(cat, nm, ucfg.ClaudeOptions+io.LaunchArgs())) }
	io.SessionEnv = append(ucfg.UserSessionEnv(), core.UserBrowserSessionEnv(u.loginName(), cat, nm)...) // + où lire les fichiers du projet (#284, parité avec l'admin)
	io.Resume = &ucfg
	io.GithubToken, io.ClaudeToken = gh, ct
	// un jeton posé pendant l'ouverture est appliqué à la session (#287)
	io.ClaudeTokenFn = func() string { return u.effectiveClaudeToken(backend, cat, nm) }
	if _, skipped := ucfg.UserSessionEnvReport(); len(skipped) > 0 { // jamais écartées en silence
		ghNotes = append(ghNotes, "variables d'environnement ignorées (nom réservé ou valeur invalide) : "+strings.Join(skipped, ", "))
	}
	return io, ghNotes
}

// hostRefresh : ⟳ d'un projet de l'hôte — l'onglet dont la session tmux a disparu est retiré, puis les mêmes étapes que pour un conteneur (start et ctr « ok » : rien à démarrer sur l'hôte ;
// git relu borné ; github, resume, claude, display relus), évènements `refresh` au même format ; done:true à la fin (#448).
func (u *userSpace) hostRefresh(id, cat, name string) (any, error) {
	dir, ok := u.hostProjectDir(core.HostBackendName, cat, name)
	if !ok {
		return refusal("path", "invalid", "projet introuvable"), nil
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		u.invalidate()
		return refusal("", "invalid", "projet introuvable sur le backend"), nil
	}
	tr := u.newRefreshTrack(id)
	tr.ok(stepStart, "")
	tr.ok(stepCtr, "")
	if t := u.term(id); t != nil && !hostSessionAlive(deskSocket(), hostSession(dir)) { // session tuée : l'onglet n'a plus d'objet
		userHost{u}.removeTab(id, t)
		t.detach()
	}
	ctx, cancel := context.WithTimeout(context.Background(), refreshTimeout.Get())
	defer cancel()
	tr.run(stepGit)
	origin := ""
	gitFailed := false
	if f, ok := u.hostFiles(); ok {
		rctx, rcancel := context.WithTimeout(ctx, 8*time.Second)
		card, err := f.ReadCard(rctx, cat, name)
		rcancel()
		if err != nil {
			gitFailed = true
			tr.err(stepGit, "état git non relu")
		} else {
			origin = card.Origin
		}
	}
	if !gitFailed {
		tr.ok(stepGit, "")
	}
	// hôte : pas de réglages d'affichage rangés (state.json) — étape « ok »
	u.metaSteps(ctx, tr, id, core.HostBackendName, origin, func() (time.Time, error) { return time.Time{}, nil })
	errs := tr.finish("")
	u.invalidate()
	u.pushState()
	res := map[string]any{"ok": true, "started": false, "steps": []string{"state"}}
	if gitFailed {
		res["warning"] = "état git non relu"
	} else if errs > 0 {
		res["warning"] = "certaines méta-données n'ont pas pu être relues"
	}
	return res, nil
}

// layoutAsk : organisation demandée pour le projet (en mémoire jusqu'à son écriture) ; rend le numéro du clic.
func (u *userSpace) layoutAsk(id, layout string) uint64 {
	u.proj.mu.Lock()
	defer u.proj.mu.Unlock()
	if u.proj.layoutAsk == nil {
		u.proj.layoutAsk, u.proj.layoutSeq = map[string]string{}, map[string]uint64{}
	}
	u.proj.layoutSeq[id]++
	u.proj.layoutAsk[id] = layout
	return u.proj.layoutSeq[id]
}

func (u *userSpace) layoutCurrent(id string, seq uint64) bool {
	u.proj.mu.Lock()
	defer u.proj.mu.Unlock()
	return u.proj.layoutSeq[id] == seq
}

// layoutDone : la demande seq est écrite (ou abandonnée) ; une demande plus récente reste.
func (u *userSpace) layoutDone(id string, seq uint64) {
	u.proj.mu.Lock()
	defer u.proj.mu.Unlock()
	if u.proj.layoutSeq[id] == seq {
		delete(u.proj.layoutAsk, id)
	}
}

// layoutWriteMu : une seule écriture de config.conf à la fois par projet.
func (u *userSpace) layoutWriteMu(id string) *sync.Mutex {
	u.proj.mu.Lock()
	defer u.proj.mu.Unlock()
	if u.proj.layoutMu == nil {
		u.proj.layoutMu = map[string]*sync.Mutex{}
	}
	if u.proj.layoutMu[id] == nil {
		u.proj.layoutMu[id] = &sync.Mutex{}
	}
	return u.proj.layoutMu[id]
}

// legacyEngines : les moteurs conteneur de l'identité dont le client (docker, podman, ssh, kubectl) est installé sur ce poste. Sans client, aucun conteneur ne peut exister là : aucun
// refus (« binaire introuvable » ≠ « moteur présent mais illisible »).
func (u *userSpace) legacyEngines() map[string]core.Engine {
	es, _, err := u.engines()
	out := map[string]core.Engine{}
	if err != nil {
		return out
	}
	for name, e := range es {
		if name == core.HostBackendName {
			continue
		}
		bin := e.ClientBinary()
		if bin == "" {
			continue
		}
		if _, lerr := exec.LookPath(bin); lerr == nil {
			out[name] = e
		}
	}
	return out
}

// hostLegacyGuard : garde de déplacement / suppression d'un projet du poste contre un ANCIEN conteneur v7 path-based sur le dossier. LECTURE SEULE (aperçus compris) : en marche → refus
// nommé ; moteur présent mais illisible → refus nommé, comme l'ouverture (on ne sait pas s'il tourne : échec fermé) ; client absent → rien à garder (autorisé) ; arrêté → autorisé,
// nettoyé seulement à l'action confirmée (hostLegacyClean).
func (u *userSpace) hostLegacyGuard(dir string) string {
	for _, e := range u.legacyEngines() {
		f, found, err := e.LegacyPathObject(dir)
		if err != nil {
			return "ancien conteneur v7 : lecture des conteneurs du backend impossible (" + core.ScrubMessage(err.Error()) + ")"
		}
		if found && f.Running {
			return "ancien conteneur v7 en cours d'exécution : fermez le projet"
		}
	}
	return ""
}

// hostLegacyClean : à l'ACTION confirmée (déplacement, suppression) : supprime l'ancien conteneur v7 ARRÊTÉ du dossier (volumes gardés). Jamais appelée depuis un aperçu.
func (u *userSpace) hostLegacyClean(dir string) error {
	for _, e := range u.legacyEngines() {
		f, found, err := e.LegacyPathObject(dir)
		if err != nil || !found || f.Running {
			continue // illisible / en marche : la garde l'a déjà refusé ; ici rien n'est supprimé à l'aveugle
		}
		if rerr := e.RemoveLegacyPathObject(f); rerr != nil {
			return errors.New("ancien conteneur v7 : suppression impossible (" + core.ScrubMessage(rerr.Error()) + ")")
		}
	}
	return nil
}

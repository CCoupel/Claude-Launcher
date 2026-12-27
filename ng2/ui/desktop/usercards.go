package desktop

import (
	"context"
	"sync"
	"time"

	"claude-launcher-ng2/core"
)

// userCard : la carte « État » de l'ADMIN (Cards, mêmes champs) + ce qui est propre à un projet sur un backend : stopped, stateAt, found, backend, image.
type userCard struct {
	Cards
	Stopped  bool   `json:"stopped,omitempty"`
	StateAt  string `json:"stateAt,omitempty"`
	Found    bool   `json:"found"`
	Backend  string `json:"backend,omitempty"`
	Image    string `json:"image,omitempty"`
	FailKind string `json:"failKind,omitempty"` // cause du dernier arrêt sur échec d'environnement (#309)
	FailMsg  string `json:"failMsg,omitempty"`
	FailAt   string `json:"failAt,omitempty"`
	// MilestoneMsg : pourquoi la carte Milestone est absente (« milestones : jeton GitHub absent », jeton refusé, lecture en cours…) ; vide si rien à dire (#281)
	MilestoneMsg string `json:"milestoneMsg,omitempty"`
}

// cardFor : carte d'un projet de l'utilisateur. En marche : lue par UN exec borné dans le conteneur. Arrêté : dernier état connu (cl.meta, state.json), sans
// démarrer ; l'état et l'âge sont dits (stopped, stateAt). Introuvable : found:false.
func (u *userSpace) cardFor(id string) userCard {
	empty := Cards{Path: id, Legend: []core.Indicator{}, Team: []TeamRow{}, Files: []FileRow{}}
	e, p, b, found, err := u.findProjectAny(id)
	if err != nil {
		return userCard{Cards: empty}
	}
	files := func() core.ProjectFiles { return u.filesOf(p.Backend, e) }
	empty.Name = p.Project
	if !found {
		return userCard{Cards: empty, Backend: p.Backend}
	}
	pi := u.userProjInfo(p.Backend, p, u.term(id) != nil)
	c := empty
	c.Open = pi.Open
	out := userCard{Cards: c, Found: true, Backend: p.Backend, Image: p.Image, Stopped: !p.Running}
	// œil du masquage des teammates inactifs (#188, #209) : l'état est celui du PROJET de l'utilisateur (config() = ses réglages, jamais ceux de l'admin) — sans cet en-tête la carte n'a pas d'œil
	out.TeamHead = &core.TeamHead{HideIdle: u.config().HideIdleOf(id), ModelEfforts: core.ModelEffortsTable(), Launch: u.launchFor(id, p, e)} // table complète y compris projet du poste ouvert (#451 T15)
	switch {
	case p.Running:
		rctx, rcancel := context.WithTimeout(context.Background(), 20*time.Second)
		snap, cstale, cerr := u.snapshotOf(rctx, p.Backend, files, p.Category, p.Project) // instantané regroupé (UN exec compagnon, cache 60 s, #398) : carte git, teammates, fichiers du template
		rcancel()
		card := snap.Card
		if cerr == nil {
			pi.Tpl, pi.TplTag = core.SnapshotTemplate(snap) // géré par template : registre d'agents ; version : .template-source.json (#419)
			if pi.Tpl == core.TplOutdated {
				pi.TplLatest = core.ReadTrim(core.TplVersionPath())
			}
			out.Image = envImageOf(snap.EnvJSON, p.Image) // image d'env.json (instantané), repli sur l'objet si le fichier n'en dit pas (#419)
			out.Loaded, out.IsRepo, out.Branch, out.VerLocal, out.LastMsg = true, card.IsRepo, card.Branch, card.VerLocal, card.LastMsg
			if cstale { // instantané ancien (compagnon indisponible) : l'état est dit périmé, jamais présenté comme courant (#398)
				out.StaleUpd = true
			} else {
				out.Updated = ageText(time.Now())
			}
			pi.GitOK = true
			pi.Git = core.GitInfo{IsRepo: card.IsRepo, Branch: card.Branch, Main: "main", Dirty: card.Dirty, Upstream: card.Upstream, Ahead: card.Ahead, Behind: card.Behind}
			for _, f := range card.Files {
				fr := FileRow{Name: f.Name, Dir: f.Dir, Change: f.Change}
				out.Files = append(out.Files, fr)
			}
			out.Milestone, out.Release, out.MilestoneMsg = u.milestonesForSnap(id, card.Origin, card.VerLocal, snap.Milestones)
		}
		out.StateAt = time.Now().UTC().Format(time.RFC3339)
	default:
		if p.Meta == nil && b != nil && !b.K8s() && p.Backend != core.HostBackendName { // docker/podman arrêté : state.json lu par cp
			if m, merr := e.ReadStoppedState(p.Category, p.Project); merr == nil {
				p.Meta = m
				pi = u.userProjInfo(p.Backend, p, pi.Open)
			}
		}
		if f := p.Fail; f == nil && p.Meta != nil {
			p.Fail = p.Meta.Fail
		}
		if f := p.Fail; f != nil {
			out.FailKind, out.FailMsg = f.Kind, f.Msg
			if !f.At.IsZero() {
				out.FailAt = f.At.UTC().Format(time.RFC3339)
			}
		}
		if m := p.Meta; m != nil {
			out.Loaded, out.IsRepo, out.Branch = true, m.Branch != "", m.Branch
			out.StateAt = m.Seen.UTC().Format(time.RFC3339)
			out.Updated = ageText(m.Seen)
			out.StaleUpd = true
		}
	}
	if t := u.term(id); t != nil && t.cl() != nil { // projet ouvert : carte Team depuis la mémoire du watcher (comme readTeamHead de l'admin), même fusion que non ouvert
		lines, head := t.teamCard()
		if t.user != nil && !t.user.host {
			head.HideIdle = u.config().HideIdleOf(id)
			head.Launch = u.launchFor(id, p, e)
			out.Team, out.TeamHead = teamRows(lines), &head
		} else {
			out.Team = teamRows(lines)
			if out.TeamHead != nil { // projet du poste ouvert : la carte garde la table des efforts et la valeur de lancement (#451)
				out.TeamHead.ModelEfforts = core.ModelEffortsTable()
			}
		}
	}
	if len(out.Team) == 0 && (p.Running || p.Backend == core.HostBackendName) { // projet non ouvert : même fusion, sans panes (lignes du registre ; « démarré d'après la team »)
		tctx, tcancel := context.WithTimeout(context.Background(), 8*time.Second)
		snap, tstale, terr := u.snapshotOf(tctx, p.Backend, files, p.Category, p.Project)
		var tc *core.TeamConfig
		if terr == nil && p.Backend != core.HostBackendName {
			tc = u.projectTeam(tctx, p.Backend, e, p.Category, p.Project)
		}
		tcancel()
		if terr == nil {
			lines := core.TeamLinesFor(snap.Teammates, nil, nil, nil, u.config().HideIdleArgOf(id), time.Now().Unix())
			lines, head := decorateTeam(lines, snap.Teammates, snap.TemplateTag(), tc, false)
			head.HideIdle = u.config().HideIdleOf(id)
			head.Launch = u.launchFor(id, p, e)
			out.Team, out.TeamHead = teamRows(lines), &head
			out.StaleUpd = out.StaleUpd || tstale
		}
	}
	d, why := core.SessionOf(pi)
	pi.Dot, pi.DotWhy = d, why
	out.Legend = core.Legend(pi)
	u.lastCards.Store(id, out)
	return out
}

// pushTeamNow : la carte Team du projet est renvoyée tout de suite aux clients qui l'ont sélectionné, depuis la mémoire du watcher (pushTeam de l'admin : ni relecture des
// fichiers ni attente de la relecture complète de la carte) ; sans carte déjà lue, repli sur le renvoi regroupé.
func (u *userSpace) pushTeamNow(path string) {
	t := u.term(path)
	base, ok := u.lastCards.Load(path)
	if u.emit == nil && u.emitClient == nil || len(u.cardClients(path)) == 0 || t == nil || t.cl() == nil || !ok {
		u.pushTeamSoon(path)
		return
	}
	c := base.(userCard)
	lines, head := t.teamCard()
	c.Team = teamRows(lines)
	if c.TeamHead != nil && t.user != nil && !t.user.host {
		head.HideIdle, head.Launch = c.TeamHead.HideIdle, c.TeamHead.Launch
		c.TeamHead = &head
	} else if c.TeamHead != nil {
		h := *c.TeamHead
		c.TeamHead = &h
	}
	u.emitCards(path, c)
}

// launchCache : settings.json par identité ET par projet (audit security M1 : la clé porte l'identité, jamais le seul chemin — deux comptes peuvent avoir le même
// identifiant de projet) ; lu par le compagnon, au plus une lecture par 30 s.
var launchCache sync.Map // id → launchEntry

type launchEntry struct {
	at time.Time
	sj []byte
}

// launchFor : EffectiveLaunch du projet id (#451) — réglages de SON espace, settings.json du projet lu par l'interface fichiers quand le projet tourne (ou sur le poste).
func (u *userSpace) launchFor(id string, p core.UserProject, e core.Engine) *core.Launch {
	cfg := u.config()
	var sj []byte
	if p.Running || p.Backend == core.HostBackendName {
		if v, ok := launchCacheGet(u.sp.ID, id); ok {
			sj = v
		} else {
			sj = u.settingsJSONOf(p.Backend, e, p.Category, p.Project)
			launchCachePut(u.sp.ID, id, sj)
		}
	}
	l := core.EffectiveLaunch(cfg, id, sj, cfg.ClaudeOptions)
	return &l
}

func launchCacheKey(uid, id string) string { return uid + "\x00" + id }

func launchCacheGet(uid, id string) ([]byte, bool) {
	v, ok := launchCache.Load(launchCacheKey(uid, id))
	if !ok || time.Since(v.(launchEntry).at) >= 30*time.Second {
		return nil, false
	}
	return v.(launchEntry).sj, true
}

func launchCachePut(uid, id string, sj []byte) {
	launchCache.Store(launchCacheKey(uid, id), launchEntry{time.Now(), sj})
}

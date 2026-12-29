package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"claude-launcher-ng2/core"
)

// Projets d'un UTILISATEUR (LOT-3.2, contrat §5, §5 bis, §6) : la liste vient du BACKEND (découverte par labels) complétée par la trace ; un projet est
// identifié par « <backend>/<catégorie>/<nom> » (jamais un chemin du serveur). Aucune lecture du stockage de l'utilisateur par le launcher.

// rowGone : projet dont l'objet a disparu du backend (trace sans objet).
type rowGone struct {
	Backend string `json:"backend"`
	Seen    string `json:"seen"`
}

// rowUnreach : projet d'un backend injoignable (trace seulement).
type rowUnreach struct {
	Backend string `json:"backend"`
	State   string `json:"state,omitempty"` // unreachable | forbidden | degraded | refused | paused (§10)
	Reason  string `json:"reason"`
	Since   string `json:"since,omitempty"`
}

// userRow : ligne de l'arbre d'un utilisateur. « missing » (objet) masque le booléen de Row du même nom.
type userRow struct {
	Row
	Missing *rowGone `json:"missing,omitempty"`
	Stopped bool     `json:"stopped,omitempty"`
	// Running : le projet compte « en marche » — MÊME définition que limits.running (#463) : démarré (conteneur / pod découvert en marche), onglet ouvert ou démarrage réservé.
	// `open` (onglet ouvert dans ce launcher) n'en est qu'un sous-ensemble : les décomptes par catégorie se font sur `running`, jamais sur `open`.
	Running     bool                `json:"running"`
	StateAt     string              `json:"stateAt,omitempty"`
	FailKind    string              `json:"failKind,omitempty"` // cause du dernier arrêt sur échec d'environnement (#309) : nature, message complet, date
	FailMsg     string              `json:"failMsg,omitempty"`
	FailAt      string              `json:"failAt,omitempty"`
	Unreachable *rowUnreach         `json:"unreachable,omitempty"`
	Backend     string              `json:"backend,omitempty"`
	Restart     *core.RestartNotice `json:"restart,omitempty"` // « à redémarrer » (#438) : projet en marche dont les valeurs appliquées diffèrent des valeurs effectives
}

// userSnapshot : état d'interface d'un utilisateur (rows de projets).
type userSnapshot struct {
	Snapshot
	Rows   []userRow   `json:"rows"`
	Limits *LimitsView `json:"limits,omitempty"` // compteurs (#246), mode serveur seulement
}

// découverte : cache de 10 s par backend (la cadence du sondage), jamais plusieurs lectures simultanées d'un même backend.
type userDisc struct {
	at       time.Time
	projects []core.UserProject
	err      error
	loaded   bool
	paused   bool     // backend en pause : jamais lu (#259)
	down     []string // pool (#285) : machines qui n'ont pas répondu (triées) ; les projets des autres sont listés
}

type userProjects struct {
	probing         probeCount               // lectures de backend (probeOnce) en cours
	flight          map[string]chan struct{} // lectures synchrones en cours, par backend
	layoutAsk       map[string]string        // projets du poste : organisation demandée, pas encore écrite (la mise en page ne l'attend pas)
	layoutSeq       map[string]uint64
	layoutMu        map[string]*sync.Mutex
	gen             int // invalidate() l'incrémente : un résultat de sondage lancé avant n'écrase jamais une relecture plus récente
	pr              *core.Prober
	mu              sync.Mutex
	disc            map[string]*userDisc
	last            map[string][3]string // identifiant backend/catégorie/projet → couleur, organisation, masquage : derniers réglages connus (voir config())
	soft, softAgain bool                 // invalidateSoft : une relecture de fond tourne / une autre est demandée
	disp            map[string]dispEntry // réglages d'affichage lus (docker / podman), par objet
	// filet des traces (#388) : jamais de ligne qui disparaît parce que traces.json ne s'écrit ou ne se lit plus
	trFailed map[string]core.Trace // traces vues par une sonde dont l'écriture sur disque a ÉCHOUÉ (retirées dès qu'une écriture réussit)
	trLast   []core.Trace          // dernière liste lue sans erreur (reprise quand la lecture échoue)
	trAudit  map[string]time.Time  // dernier audit « trace.error » / « backends.error » par (opération, catégorie)
	bsLast   []core.BackendConf    // dernière liste de backends lue sans erreur (reprise de la découverte quand backends.yaml est illisible)
	bsLastAt time.Time             // instant de cette lecture : la reprise est bornée (backendsStaleMax)
}

// undoneAt : (uid, backend, catégorie, projet) → instant où la création a été défaite. Commun à toutes les instances de l'espace d'un uid (elles peuvent être recréées pendant la durée d'une création) : une lecture commencée avant cet instant n'en range pas la trace.
var undoneAt sync.Map

// undoneMu : rend atomiques (marque « défait » + purge de la trace) côté création et (lecture de la marque + rangement de la trace) côté découverte. Sans lui, une
// découverte qui a lu la marque absente puis ne range la trace qu'APRÈS la marque et la purge la ressuscite (ligne « introuvable » fantôme, #351, CI 8.1.0.7).
var undoneMu sync.Mutex

func undoneKey(uid, b, c, p string) string { return uid + "\x00" + b + "\x00" + c + "\x00" + p }

// markUndone : pose la marque et élague celles de plus de 10 min (aucune lecture ne dure autant).
func markUndone(key string) {
	now := time.Now()
	undoneAt.Range(func(k, v any) bool {
		if now.Sub(v.(time.Time)) > 10*time.Minute {
			undoneAt.Delete(k)
		}
		return true
	})
	undoneAt.Store(key, now)
}

const userDiscTTL = 10 * time.Second

func (u *userSpace) engines() (map[string]core.Engine, []core.BackendConf, error) {
	m, bs, _, err := u.enginesDetailed()
	return m, bs, err
}

// enginesDetailed : engines + la cause du refus en bloc des backends propres (#445), nil sinon.
func (u *userSpace) enginesDetailed() (m map[string]core.Engine, bs []core.BackendConf, ownErr, err error) {
	bs, _, ownErr, err = u.loadBackendsRes()
	if err != nil {
		return nil, nil, ownErr, err
	}
	m = map[string]core.Engine{}
	for i := range bs {
		bs[i] = bs[i].WithGate(u.gateOf()) // appels de pool sous le plafond d'exec de l'utilisateur (#285)
		if e, ok := core.EngineOf(bs[i]); ok {
			m[bs[i].Name] = e
		}
	}
	return m, bs, ownErr, nil
}

// discover : projets découverts par backend (cache), trace mise à jour pour chaque découverte réussie. force : relecture immédiate.
func (u *userSpace) discover(force bool) (map[string]*userDisc, []core.BackendConf) {
	es, bs, err := u.enginesRead()
	if err != nil {
		return map[string]*userDisc{}, nil
	}
	u.syncPause(bs) // pause déclarée appliquée au sondeur AVANT toute lecture (#259)
	// Le verrou ne protège QUE la table : jamais tenu pendant un appel au backend (un backend qui ne répond pas ne bloque ni la liste, ni /files, ni F5).
	// Première lecture ou demande explicite : synchrone, en parallèle d'un backend à l'autre, bornée par le délai des commandes ; un seul vol par backend.
	var wg sync.WaitGroup
	for _, b := range bs {
		u.proj.mu.Lock()
		if u.proj.disc == nil {
			u.proj.disc = map[string]*userDisc{}
		}
		if u.proj.flight == nil {
			u.proj.flight = map[string]chan struct{}{}
		}
		if b.Paused { // en pause (#259) : aucune découverte, aucune commande vers le backend ; la fiche et l'arbre le disent
			u.proj.disc[b.Name] = &userDisc{at: time.Now(), err: errBackendPaused, loaded: true, paused: true}
			u.proj.mu.Unlock()
			continue
		}
		d, fl := u.proj.disc[b.Name], u.proj.flight[b.Name]
		syncRead := d == nil || force || d.paused
		if syncRead && fl == nil {
			fl = make(chan struct{})
			u.proj.flight[b.Name] = fl
			gen := u.proj.gen
			u.proj.mu.Unlock()
			wg.Add(1)
			go func(b core.BackendConf, e core.Engine, fl chan struct{}) {
				defer wg.Done()
				nd := u.probeOnce(b, e)
				u.observeHealth(b.Name, nd.err) // première lecture : même classement et même audit qu'un sondage
				u.proj.mu.Lock()
				if u.proj.disc == nil {
					u.proj.disc = map[string]*userDisc{}
				}
				if gen == u.proj.gen { // lecture lancée AVANT une invalidation (création, suppression, purge, déplacement) : périmée, jamais gardée
					u.proj.disc[b.Name] = nd
				}
				if u.proj.flight[b.Name] == fl { // jamais le vol d'une lecture plus récente
					delete(u.proj.flight, b.Name)
				}
				u.proj.mu.Unlock()
				close(fl)
			}(b, es[b.Name], fl)
			continue
		}
		u.proj.mu.Unlock()
		if syncRead { // un autre appel lit déjà ce backend : attendre son résultat (borné)
			wg.Add(1)
			go func(fl chan struct{}) { defer wg.Done(); <-fl }(fl)
			continue
		}
		if time.Since(d.at) > userDiscTTL { // rafraîchissement : sondeur (10 s → 5 min d'attente en cas d'échec, 16 en vol au plus), hors de l'appel
			b, e := b, es[b.Name]
			u.proj.mu.Lock()
			gen := u.proj.gen
			u.proj.mu.Unlock()
			u.proj.probing.inc() // compté AVANT la mise en file du sondeur (16 en vol au plus : un sondage en attente compte déjà, #361)
			if !u.sondeur().Run(b.Name, func() error {
				defer u.proj.probing.dec()
				nd := u.probeOnce(b, e)
				u.proj.mu.Lock()
				if u.proj.disc != nil && gen == u.proj.gen {
					u.proj.disc[b.Name] = nd
				}
				u.proj.mu.Unlock()
				u.pushState()
				return nd.err
			}) {
				u.proj.probing.dec() // pas lancé (en vol, en pause, pas dû)
			}
		}
	}
	wg.Wait()
	out := map[string]*userDisc{}
	var stale []core.BackendConf
	u.proj.mu.Lock()
	for _, b := range bs {
		out[b.Name] = u.proj.disc[b.Name]
		if out[b.Name] == nil {
			stale = append(stale, b)
		}
	}
	u.proj.mu.Unlock()
	for _, b := range stale { // lecture écartée (invalidée en cours de route) : relue maintenant, jamais rendue périmée ni absente
		d := u.probeOnce(b, es[b.Name])
		u.proj.mu.Lock()
		if u.proj.disc == nil {
			u.proj.disc = map[string]*userDisc{}
		}
		if cur := u.proj.disc[b.Name]; cur != nil {
			d = cur
		} else {
			u.proj.disc[b.Name] = d
		}
		u.proj.mu.Unlock()
		out[b.Name] = d
	}
	return out, bs
}

// probeOnce : une lecture du backend (découverte) et mise à jour de la trace.
func (u *userSpace) probeOnce(b core.BackendConf, e core.Engine) *userDisc {
	u.proj.probing.inc() // attendu à l'arrêt du serveur (spaceHub.releaseAll) : aucune lecture de backend ni trace rangée après lui
	defer u.proj.probing.dec()
	if b.Type == "host" { // backend LOCAL du poste (v8 §5.3) : l'arbre de l'identité par l'adaptateur local, pas de moteur ni de trace de conteneur
		return u.probeHost(b)
	}
	began := time.Now()
	var ps []core.UserProject
	var derr error
	var down []string
	if e.B.IsPool() { // pool : toutes les machines en parallèle ; une machine injoignable ne cache pas les autres
		var dm map[string]error
		ps, dm, derr = e.DiscoverUserProjectsPool()
		for m := range dm {
			down = append(down, m)
		}
		sort.Strings(down)
	} else {
		ps, derr = e.DiscoverUserProjects()
	}
	if derr == nil && !e.B.IsPool() { // notice « à redémarrer » (#438) : une lecture groupée par backend, projets en marche seulement ; jamais sur un doute
		e.AttachRestartNotices(ps)
	}
	if derr == nil && !b.K8s() { // docker / podman : réglages d'affichage lus dans state.json (une lecture par projet et par 5 min, bornée)
		for i := range ps {
			ps[i].Color, ps[i].Layout, ps[i].HideIdle = u.displayOf(e, ps[i])
			ps[i].Fail = u.failOf(ps[i])
		}
	}
	if derr == nil && b.K8s() { // k8s : l'annotation est dans la découverte, donc toujours fraîche
		for _, p := range ps {
			c, l, h := p.Color, p.Layout, p.HideIdle
			u.rememberDisplay(core.UserProjectID(p.Backend, p.Category, p.Project), &c, &l, &h)
		}
	}
	if derr == nil {
		for _, p := range ps {
			undoneMu.Lock()
			v, undone := undoneAt.Load(undoneKey(u.sp.ID, b.Name, p.Category, p.Project))
			if undone && v.(time.Time).After(began) { // lecture commencée avant que la création soit défaite : l'objet vu est déjà retiré, sa trace ne doit pas revenir (QA 6.2 sc.52.3)
				undoneMu.Unlock()
				continue
			}
			u.recordTrace(core.Trace{Backend: b.Name, Kind: b.Type, Object: p.Object, Project: p.Project, Category: p.Category})
			undoneMu.Unlock()
		}
	}
	if derr != nil { // erreur TYPÉE (code ou type, jamais le texte) pour le classement des états (#259)
		derr = e.ProbeBackendError(derr)
	}
	return &userDisc{at: time.Now(), projects: ps, err: derr, loaded: true, down: down}
}

// hostFiles : l'interface fichiers du backend LOCAL « host » de cette identité (racine d'identité du poste) ; faux si l'instance n'est pas celle du poste.
func (u *userSpace) hostFiles() (core.ProjectFiles, bool) {
	st, err := core.ResolveStation()
	if err != nil || st.Identity.ID != u.sp.ID || core.InCluster() {
		return nil, false
	}
	return core.NewLocalFiles(st.Root), true
}

// probeHost : projets du backend « host » (ListProjects de l'adaptateur local) ; lecture seule, aucune trace.
func (u *userSpace) probeHost(b core.BackendConf) *userDisc {
	pf, ok := u.hostFiles()
	if !ok {
		return &userDisc{at: time.Now(), err: errors.New("backend local indisponible"), loaded: true}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	refs, err := pf.ListProjects(ctx)
	if err != nil {
		return &userDisc{at: time.Now(), err: err, loaded: true}
	}
	ps := make([]core.UserProject, len(refs))
	live := hostSessions() // une seule interrogation de tmux pour tous les projets
	st, _ := core.ResolveStation()
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8) // lectures git bornées : un projet lent ne retient pas les autres
	for i, r := range refs {
		p := core.UserProject{Backend: b.Name, Kind: "host", Category: r.Cat, Project: r.Proj}
		p.Running = live[hostSession(filepath.Join(st.Root, "PROJETS", r.Cat, r.Proj))]
		ps[i] = p
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			cctx, ccancel := context.WithTimeout(ctx, 8*time.Second)
			defer ccancel()
			if card, err := pf.ReadCard(cctx, r.Cat, r.Proj); err == nil && card.IsRepo {
				ps[i].Meta = &core.UserMeta{Branch: card.Branch, Dirty: card.Dirty, Ahead: card.Ahead, Behind: card.Behind, Head: card.VerLocal, Seen: time.Now()}
			}
		}()
	}
	wg.Wait()
	return &userDisc{at: time.Now(), projects: ps, loaded: true}
}

func (u *userSpace) invalidate() {
	u.proj.mu.Lock()
	u.proj.gen++
	u.proj.disc = nil
	u.proj.flight = nil // un vol commencé avant n'est ni réutilisé ni attendu : la prochaine lecture repart d'une lecture neuve
	u.proj.mu.Unlock()
	u.snapInvalidate("", "", "") // ouverture, fermeture, création, suppression… : l'instantané des fichiers est relu (#398)
}

// pushWarm : renvoie l'état tout de suite SANS provoquer de lecture du backend — seulement si la découverte est déjà en cache (quelqu'un regarde l'arbre) ; sinon le prochain état la lira.
func (u *userSpace) pushWarm() {
	u.proj.mu.Lock()
	warm := u.proj.disc != nil
	u.proj.mu.Unlock()
	if warm {
		u.pushState()
	}
}

func (u *userSpace) pushState() {
	if u.emit != nil {
		u.tabs.pushMu.Lock()
		defer u.tabs.pushMu.Unlock()
		u.emit("state", u.snapshot())
	}
}

// invalidateSoft : la découverte en cache reste servie (l'arbre et les onglets ne attendent jamais une relecture de backend, qui peut durer des
// secondes) ; elle est relue en arrière-plan puis l'état est renvoyé. running (non nil) corrige tout de suite l'état en marche du projet id dans le cache.
func (u *userSpace) invalidateSoft(id string, running *bool) {
	u.proj.mu.Lock()
	u.proj.gen++
	if running != nil {
		for _, d := range u.proj.disc {
			if d == nil {
				continue
			}
			for i, p := range d.projects {
				if core.UserProjectID(p.Backend, p.Category, p.Project) == id && p.Running != *running {
					nd := *d
					nd.projects = append([]core.UserProject(nil), d.projects...)
					nd.projects[i].Running = *running // sondé : ouvert ou arrêté
					u.proj.disc[p.Backend] = &nd
					break
				}
			}
		}
	}
	u.proj.flight = nil
	empty := u.proj.disc == nil
	if u.proj.soft {
		u.proj.softAgain = true
		u.proj.mu.Unlock()
		return
	}
	u.proj.soft = true
	u.proj.mu.Unlock()
	if empty {
		u.proj.mu.Lock()
		u.proj.soft = false
		u.proj.mu.Unlock()
		return // rien en cache : la prochaine lecture est de toute façon neuve
	}
	go func() {
		for {
			u.proj.mu.Lock()
			u.proj.softAgain = false
			gen := u.proj.gen
			u.proj.mu.Unlock()
			es, bs, err := u.engines()
			if err == nil {
				for _, b := range bs {
					nd := u.probeOnce(b, es[b.Name])
					u.proj.mu.Lock()
					if u.proj.disc != nil && gen == u.proj.gen {
						u.proj.disc[b.Name] = nd
					}
					u.proj.mu.Unlock()
				}
			}
			u.pushState()
			u.kickCard()
			u.proj.mu.Lock()
			if !u.proj.softAgain {
				u.proj.soft = false
				u.proj.mu.Unlock()
				return
			}
			u.proj.mu.Unlock()
		}
	}()
}

// userRootPath : chemin de l'UNIQUE racine virtuelle de l'arbre d'un utilisateur (équivalent de la base d'un administrateur) ; userRootName : son nom affiché.
const (
	userRootPath = "PROJETS"
	userRootName = "Mes projets"
)

// userProjInfo : ProjInfo (mêmes indicateurs que l'admin : point de session, pastilles git et conteneur) d'un projet de l'utilisateur.
func (u *userSpace) userProjInfo(bn string, p core.UserProject, open bool) core.ProjInfo {
	pi := core.ProjInfo{Open: open, Backend: bn, CtrKnown: true, Ctr: core.Found{Backend: bn, Name: p.Object, Project: p.Project, Running: p.Running}}
	if m := p.Meta; m != nil {
		pi.GitOK = true
		pi.Git = core.GitInfo{IsRepo: m.Branch != "", Branch: m.Branch, Main: "main", Dirty: m.Dirty, Upstream: true, Ahead: m.Ahead, Behind: m.Behind}
		if m.Branch == "master" {
			pi.Git.Main = "master"
		}
	}
	if !open { // ↺ comme l'admin : conversation en suspens d'un projet fermé
		pi.Sess, pi.HasSess = u.pendingSession(core.UserProjectID(bn, p.Category, p.Project))
	}
	d, why := core.SessionOf(pi)
	pi.Dot, pi.DotWhy = d, why
	return pi
}

// rows : arbre de l'utilisateur, MÊME FORME que celui de l'administrateur — racine virtuelle → catégories (union de celles de tous ses backends) →
// projets ; le backend n'est qu'un attribut du projet (jamais un niveau). Découverte + trace.
func (u *userSpace) rows() []userRow {
	disc, bs := u.discover(false)
	traces := u.loadTraces()
	_, runList := u.usageOf(false, false, true) // même ensemble que limits.running (#463) : le total et les décomptes par catégorie ne peuvent plus diverger
	runSet := make(map[string]bool, len(runList))
	for _, r := range runList {
		runSet[r.Project] = true
	}
	type item struct {
		cat, name, bn string
		row           userRow
	}
	var items []item
	seen := map[string]bool{}
	reach := map[string]bool{}
	downOf := map[string][]string{} // pool : machines injoignables par backend
	for _, b := range bs {
		d := disc[b.Name]
		reach[b.Name] = d != nil && d.err == nil
		if d != nil && len(d.down) > 0 {
			downOf[b.Name] = d.down
		}
		if !reach[b.Name] {
			continue
		}
		for _, p := range d.projects {
			id := core.UserProjectID(b.Name, p.Category, p.Project)
			seen[id] = true
			pi := u.userProjInfo(b.Name, p, u.term(id) != nil)
			dot := core.DotIndicator(pi)
			r := userRow{Row: Row{Kind: "project", Name: p.Project, Path: id, Depth: 1, Dot: &dot, Badges: core.BadgeIndicators(pi), GitOK: pi.GitOK, Open: pi.Open,
				Color: core.Colour256Hex(u.colorOf(p))}, Backend: b.Name, Stopped: !p.Running}
			r.Running = runSet[id]
			r.Closing = u.closingOf(id)
			if at, ok := u.attnOf(id); ok {
				r.Attention = attentionInfo(at)
			}
			r.Refreshing = u.isRefreshing(id)
			if at := u.refreshedAt(id); !at.IsZero() {
				r.RefreshedAt = at.Unix()
				r.RetryIn, _, _ = u.recentRefresh(id, time.Now())
			}
			if bn := u.legacyAssignment(b.Name, p.Category, p.Project); bn != "" { // affectation v7 : ligne marquée (même composant que les autres états), ouverture refusée
				msg := legacyAssignmentMsg(bn)
				r.FailKind, r.FailMsg = "legacy-assignment", msg
				r.Dot = &core.Indicator{Icon: "⚠", Tone: core.ToneYellow, Text: msg}
			}
			r.CanForce, _, _ = core.ForceCloseable(userForceInput(pi, u.term(id), b.K8s(), ""))
			if p.Meta != nil {
				r.StateAt = p.Meta.Seen.UTC().Format(time.RFC3339)
			}
			if p.Running {
				r.StateAt = time.Now().UTC().Format(time.RFC3339)
				r.Restart = p.Restart
			} else if f := p.Fail; f != nil {
				r.FailKind, r.FailMsg = f.Kind, f.Msg
				if !f.At.IsZero() {
					r.FailAt = f.At.UTC().Format(time.RFC3339)
				}
			}
			items = append(items, item{p.Category, p.Project, b.Name, r})
		}
	}
	known := map[string]bool{}
	for _, b := range bs {
		known[b.Name] = true
	}
	for _, t := range traces {
		id := core.UserProjectID(t.Backend, t.Category, t.Project)
		if !known[t.Backend] || seen[id] {
			continue
		}
		r := userRow{Row: Row{Kind: "project", Name: t.Project, Path: id, Depth: 1}, Backend: t.Backend}
		if !reach[t.Backend] { // backend injoignable : la trace seule
			h := u.healthOf(t.Backend)
			state := string(h.State)
			if h.State == core.StateOK { // l'erreur de la lecture est là mais la série de 3 échecs n'est pas complète : « injoignable » sans date
				state = string(core.StateUnreachable)
			}
			reason := stateText(h)
			if m := u.secretMessages()[t.Backend]; m != "" {
				reason = m
			}
			ru := &rowUnreach{Backend: t.Backend, State: state, Reason: reason}
			if !h.Since.IsZero() {
				ru.Since = h.Since.UTC().Format(time.RFC3339)
			}
			r.Unreachable = ru
			tone, icon := core.ToneRed, "✕"
			if h.State == core.StatePaused {
				tone, icon = core.ToneDim, "⏸"
			}
			r.Dot = &core.Indicator{Icon: icon, Tone: tone, Text: reason}
		} else if dm := downOf[t.Backend]; len(dm) > 0 { // pool (#285) : une machine ne répond pas — le projet y est peut-être, ce n'est pas une erreur (§5)
			r.Unreachable = &rowUnreach{Backend: t.Backend, State: string(core.StateUnreachable), Reason: "injoignable (peut-être sur " + strings.Join(dm, ", ") + ")"}
			r.Dot = &core.Indicator{Icon: "✕", Tone: core.ToneRed, Text: "injoignable (peut-être sur " + strings.Join(dm, ", ") + ")"}
		} else { // objet disparu d'un backend joignable
			r.Missing = &rowGone{Backend: t.Backend, Seen: t.LastSeen.UTC().Format(time.RFC3339)}
			r.Dot = &core.Indicator{Icon: "✕", Tone: core.ToneRed, Text: "projet disparu du backend (Purger pour effacer la trace)"}
		}
		items = append(items, item{t.Category, t.Project, t.Backend, r})
	}
	rows := []userRow{}
	if len(items) == 0 { // comme l'admin : une racine sans projet n'est pas affichée
		return rows
	}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.cat != b.cat {
			return a.cat < b.cat
		}
		if a.name != b.name {
			return a.name < b.name
		}
		return a.bn < b.bn
	})
	count := map[string]int{}
	for _, it := range items {
		count[it.name]++
	}
	rows = append(rows, userRow{Row: Row{Kind: "root", Name: userRootName, Path: userRootPath}})
	cat := ""
	catAt := -1
	for k, it := range items {
		if it.cat != cat || catAt < 0 {
			cat = it.cat
			rows = append(rows, userRow{Row: Row{Kind: "cat", Name: cat, Path: cat}})
			catAt = len(rows) - 1
		}
		r := it.row
		r.Key = it.name
		if count[it.name] > 1 {
			r.Key = it.cat + "-" + it.name
		}
		r.Last = k+1 == len(items) || items[k+1].cat != it.cat
		rows = append(rows, r)
	}
	// dernier enfant de chaque niveau (catégories) : comme ScanTree
	for i := range rows {
		if rows[i].Kind != "cat" {
			continue
		}
		rows[i].Last = true
		for j := i + 1; j < len(rows); j++ {
			if rows[j].Kind == "cat" {
				rows[i].Last = false
				break
			}
		}
	}
	return rows
}

// projectCount : projets de l'utilisateur, tous backends confondus (limite users.maxProjects).
func (u *userSpace) projectCount() int {
	disc, _ := u.discover(false)
	n := 0
	for _, d := range disc {
		if d != nil && d.err == nil {
			n += len(d.projects)
		}
	}
	return n
}

func (u *userSpace) findProject(id string) (core.Engine, core.UserProject, *core.BackendConf, bool, error) {
	bn, cat, name, err := core.ParseUserProjectID(id)
	if err != nil {
		return core.Engine{}, core.UserProject{}, nil, false, err
	}
	es, bs, lerr := u.engines()
	e, ok := es[bn]
	if lerr != nil || !ok {
		return core.Engine{}, core.UserProject{}, nil, false, fmt.Errorf("backend inconnu")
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
				return e.ForProject(p), p, b, true, nil // pool : le moteur de la machine où le conteneur est trouvé
			}
		}
	}
	return e, core.UserProject{Backend: bn, Category: cat, Project: name}, b, false, nil
}

// refusal : refus nommé {ok:false, field?, code, msg}.
func refusal(field, code, msg string) map[string]any {
	m := map[string]any{"ok": false, "code": code, "msg": core.ScrubMessage(msg)}
	if field != "" {
		m["field"] = field
	}
	return m
}

type userProjArgs struct {
	Path, Backend, Project, Category, Name, Image, Repo string
	Confirm, ID                                         string
	Pane, Data, Kind, Choice, SHA, Base                 string
	NewCategory                                         bool
	Binary                                              bool
	Cols, Rows                                          int
	Source, URL, Remote, Job                            string
	Run                                                 bool
	Token, ConfirmName                                  string
	DeleteStorage, AcceptUnverified                     bool
	DryRun                                              bool
	Options                                             json.RawMessage
}

// projectCall : méthodes projets de l'instance utilisateur.
func (u *userSpace) projectCall(c webCall, method string, raw json.RawMessage) (any, error) {
	var a userProjArgs
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, fmt.Errorf("%s : arguments invalides", method)
		}
	}
	switch method {
	case "select":
		if c.ClientFresh { // aucun cookie de client lisible : la sélection ne peut pas être suivie ; refus nommé plutôt qu'une entrée perdue à chaque appel (#260)
			return refusal("", "client", "cookie du navigateur refusé : la sélection est suivie par navigateur, autorise le cookie cl_client du launcher"), nil
		}
		u.selectCard(c.Client, a.Path)
		return u.cardFor(a.Path), nil
	case "cardsFor":
		return u.cardFor(a.Path), nil
	case "refresh", "refreshProject":
		if method == "refresh" && a.Path == "" { // F5 : rafraîchissement global, l'état se recompose au prochain relevé
			u.pushState()
			return nil, nil
		}
		return u.refreshProject(a.Path)
	case "projectPurge":
		return u.projectPurge(a)
	case "projectMove":
		return u.projectMove(a)
	case "projectDelete":
		return u.projectDelete(a)
	case "projectDeleteInfo":
		return u.projectDeleteInfo(a)
	case "open":
		return u.openUserProject(a.Path)
	case "close":
		return u.askCloseUser(a.Path)
	case "closeConfirm":
		return u.confirmCloseUser(a.Path)
	case "forceClose":
		return u.forceCloseUser(a.Path)
	case "forceCloseConfirm":
		return u.forceCloseConfirmUser(a.Path)
	case "teamToggle": // double-clic sur un teammate de la carte Team : même effet que chez l'admin, sur l'onglet de l'utilisateur
		t := u.term(a.Path)
		if t == nil {
			return map[string]any{"ok": false, "msg": "projet fermé"}, nil
		}
		if ok, msg := t.teamToggle(a.Pane); !ok {
			return map[string]any{"ok": false, "msg": msg}, nil
		}
		return map[string]any{"ok": true}, nil
	case "teamAgentSet": // #250 : méthode COMMUNE (contrat v8 §11) — fichiers agents et settings.json du projet par l'interface fichiers, pour toute identité
		return u.teamAgentSetUser(c.Client, a, raw)
	case "envTrustInfo":
		return u.envTrustInfoUser(a.Path)
	case "tools":
		return toolsUser(), nil
	case "projectMoveInfo":
		return u.projectMoveInfo(a)
	case "projectMoveResume", "projectMoveAbort":
		return u.projectMoveJournal(method, a)
	case "reattach":
		return u.reattachUser(a.Path)
	case "rescan":
		u.rescanUser()
		return nil, nil
	case "relayout":
		u.relayoutUser(a.Path)
		return nil, nil
	case "detach": // × de l'onglet : comme chez l'admin (detachTab), l'onglet est retiré et la session continue dans le conteneur
		return u.detachUserTab(a.Path)
	case "envTrustAnswer":
		return u.envTrustAnswer(a)
	case "termInput", "termResize", "termFocus", "termZoom", "resizePane", "launchInput", "termSync":
		return u.termCall(method, a)
	case "newInfo":
		return u.newInfo(a.Path), nil
	case "projectBases":
		return u.projectBases(), nil
	case "projectCategories":
		return u.projectCategories(a)
	case "categoryCreate":
		return u.categoryCreate(a)
	case "create":
		return u.createProject(c, a)
	case "createCancel":
		return u.createCancel(a.Job)
	case "initProposalAnswer":
		return u.initProposalAnswer(a)
	case "projectSettings":
		return u.projectSettings(a, raw)
	case "projectApply":
		return u.projectApply(a, raw)
	}
	return nil, fmt.Errorf("%s : %s", method, msgNoSpaceMethod)
}

// imageList : socles proposés à l'utilisateur (le premier : l'image par défaut) et l'index de celle qui est présélectionnée.
func (u *userSpace) imageList() (images []string, def int) {
	images, def, _ = u.sp.ImageChoices()
	return images, def
}

// newInfo : MÊME FORME que celle de l'administrateur (actions.go newInfo) — roots, bases, default, auth, template, exec, images, labels, backends, backend —
// complétée de maxProjects et count. exec : 0 = « hôte » (n'existe pas pour un utilisateur), k+1 = images[k].
func (u *userSpace) newInfo(path string) map[string]any {
	_, bs, _ := u.engines()
	names := make([]string, 0, len(bs))
	keys := map[string]bool{}
	for _, b := range bs {
		names = append(names, b.Name)
		keys[b.Name] = false // pas de clé SSH de clonage pour un utilisateur (jeton GitHub : LOT-3.3)
	}
	out := map[string]any{"roots": []string{userRootPath}, "bases": []BaseInfo{{Path: userRootPath}}, "default": userRootPath,
		"auth": map[string]any{"token": u.hostCloneToken(), "sshKey": keys}, "template": core.OrQ(core.ReadTrim(core.TplVersionPath())), "maxProjects": core.UserMaxProjects(), "count": u.projectCount()}
	images, idx := u.imageList()
	_, _, defBe := u.sp.ImageChoices()
	be := ""
	if len(names) > 0 {
		be = names[0]
	}
	for _, n := range names {
		if n == defBe {
			be = defBe // defaults.backend de l'utilisateur
		}
	}
	exec := idx + 1
	if path != "" { // F2 d'un projet existant : son backend et son socle
		if _, p, _, found, err := u.findProject(path); err == nil && found {
			be = p.Backend
			if p.Image != "" {
				k := -1
				for i, im := range images {
					if im == p.Image {
						k = i
					}
				}
				if k < 0 {
					images, k = append([]string{p.Image}, images...), 0
				}
				exec = k + 1
			}
			out["path"], out["name"] = path, p.Project
		}
	}
	labels := make([]string, len(images))
	for i, im := range images {
		labels[i] = core.ImageLabel(im)
	}
	out["exec"], out["images"], out["labels"], out["backends"], out["backend"] = exec, images, labels, names, be
	return out
}

// projectBases : la base virtuelle unique (forme de l'admin : {bases:[{path,missing}], default}).
func (u *userSpace) projectBases() map[string]any {
	return map[string]any{"bases": []BaseInfo{{Path: userRootPath}}, "default": userRootPath}
}

// categories : union des catégories des projets découverts (cache) et tracés, tous backends (ou le seul backend donné), triée ; chacune avec son nombre
// de projets (forme core.Category de l'admin : {path, projects}).
func (u *userSpace) categories(backend string) []core.Category {
	disc, _ := u.discover(false)
	count := map[string]int{}
	seen := map[string]bool{}
	for bn, d := range disc {
		if backend != "" && bn != backend || d == nil || d.err != nil {
			continue
		}
		for _, p := range d.projects {
			id := core.UserProjectID(bn, p.Category, p.Project)
			seen[id] = true
			count[p.Category]++
		}
	}
	if backend == "" || backend == core.HostBackendName { // dossiers de catégorie du poste, même vides
		if root, ok := u.hostCategoriesRoot(); ok {
			ents, _ := os.ReadDir(root)
			for _, e := range ents {
				if _, has := count[e.Name()]; !has && e.IsDir() && validHostName(e.Name()) {
					count[e.Name()] = 0
				}
			}
		}
	}
	if traces, err := u.sp.LoadTraces(); err == nil {
		for _, t := range traces {
			id := core.UserProjectID(t.Backend, t.Category, t.Project)
			if (backend == "" || t.Backend == backend) && !seen[id] {
				seen[id] = true
				count[t.Category]++
			}
		}
	}
	out := make([]core.Category, 0, len(count))
	for c, n := range count {
		out = append(out, core.Category{Path: c, Projects: n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// projectCategories : {categories:[…]} comme l'admin ; base : la racine virtuelle seulement.
func (u *userSpace) projectCategories(a userProjArgs) (any, error) {
	if a.Base != "" && a.Base != userRootPath {
		return map[string]any{"ok": false, "field": "base", "msg": "base inconnue"}, nil
	}
	return map[string]any{"categories": u.categories(a.Backend)}, nil
}

// categoryCreate : une catégorie n'est qu'un label des projets (aucun objet, aucun dossier) : « création » virtuelle — nom validé, existed vrai si un
// projet la porte déjà ; elle n'existe réellement qu'avec son premier projet.
func (u *userSpace) categoryCreate(a userProjArgs) (any, error) {
	if a.Base != "" && a.Base != userRootPath {
		return map[string]any{"ok": false, "field": "base", "msg": "base inconnue"}, nil
	}
	if a.Backend == core.HostBackendName && !core.InCluster() { // dossiers du poste : leur nom réel
		if !validHostName(a.Category) {
			return map[string]any{"ok": false, "field": "category", "msg": "catégorie : nom de dossier invalide"}, nil
		}
	} else if msg := core.ValidUserProjectName(a.Category); msg != "" {
		return map[string]any{"ok": false, "field": "category", "msg": msg}, nil
	}
	existed := false
	for _, c := range u.categories(a.Backend) {
		existed = existed || c.Path == a.Category
	}
	if a.Backend == core.HostBackendName && !existed { // dossiers du poste : la catégorie est un dossier réel (listée vide jusqu'à son 1er projet)
		if root, ok := u.hostCategoriesRoot(); ok {
			if err := os.MkdirAll(filepath.Join(root, a.Category), 0o755); err != nil {
				return map[string]any{"ok": false, "field": "category", "msg": core.ScrubMessage(err.Error())}, nil
			}
		}
	}
	return map[string]any{"ok": true, "path": a.Category, "existed": existed}, nil
}

// createProject : MÊMES arguments et réponses que `create` de l'admin (newproject.go) — source empty | template | git, remote, url, image, backend,
// category/newCategory, name. empty/template : synchrone, le projet créé est OUVERT (comme l'admin) ; git : asynchrone ({job}), progression dans le
// snapshot (newJob), annulable (createCancel), UNE création à la fois par utilisateur. Refus : {ok:false, field, code, msg}.
func (u *userSpace) createProject(c webCall, a userProjArgs) (any, error) {
	if msg := u.admitCfg(time.Now()); msg != "" {
		return map[string]any{"ok": false, "code": "rate", "status": 429, "msg": msg}, nil
	}
	source := a.Source
	if source == "" {
		source = "empty"
	}
	if a.Backend == core.HostBackendName {
		if _, ok := u.hostFiles(); ok {
			return u.hostCreate(a, source)
		}
	}
	if a.Base != "" && a.Base != userRootPath {
		return refusal("base", "invalid", "base inconnue"), nil
	}
	es, _, _ := u.engines()
	e, ok := es[a.Backend]
	if !ok {
		return refusal("backend", "invalid", "backend inconnu dans vos réglages"), nil
	}
	if g := u.secretGate(a.Backend); g != nil {
		return g, nil
	}
	if msg := core.ValidUserProjectName(a.Category); msg != "" {
		return refusal("category", "invalid", msg), nil
	}
	if msg := core.ValidUserProjectName(a.Name); msg != "" {
		return refusal("name", "invalid", msg), nil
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
	image := a.Image
	if image == "" {
		image = u.sp.UserDefaultImageOf()
	}
	if err := core.CheckUserImage(image); err != nil {
		return refusal("image", "invalid", err.Error()), nil
	}
	if !u.sp.ImageAllowed(image) { // liste blanche de l'utilisateur (Réglages → Défauts) : jamais une image libre (m7)
		return refusal("image", "forbidden", "image hors de ta liste de socles : ajoute-la dans Réglages → Défauts"), nil
	}
	opts := core.CreateOpts{Source: source, URL: a.URL, Remote: a.Remote, Image: image}
	id := core.UserProjectID(a.Backend, a.Category, a.Name)
	if m := u.precheckCreate(a, id); m != nil { // nom pris, limite : refus SYNCHRONES d'après la dernière découverte ; la vérification définitive reste celle du job
		return m, nil
	}
	release, m := u.reserveStart(id, true) // limites de projets créés (tous backends) et en marche (la création démarre un conteneur) ; tenue jusqu'à la fin du job
	if m != nil {
		return m, nil
	}
	return u.startCreateJob(e, a, opts, id, release)
}

// precheckCreate : refus sans appel au backend, d'après la découverte en cache de CE backend (nom déjà pris, limite de projets). nil : rien à refuser ici.
func (u *userSpace) precheckCreate(a userProjArgs, id string) map[string]any {
	disc, _ := u.discover(false)
	d := disc[a.Backend]
	if d == nil || d.err != nil {
		return nil
	}
	for _, p := range d.projects {
		if core.UserProjectID(p.Backend, p.Category, p.Project) == id {
			return refusal("name", "conflict", "un projet porte déjà ce nom")
		}
	}
	return nil // limites (projets créés sur tous les backends, projets en marche) : reserveStart, sous le verrou de l'identité
}

// finishCreate : arbre relu, projet ouvert (comme l'admin : le projet créé est lancé aussitôt).
func (u *userSpace) finishCreate(id string) (any, error) {
	u.traceCreated(id)
	u.invalidate()
	r, err := u.openUserProject(id)
	u.pushState()
	if err != nil {
		return nil, err
	}
	if m, ok := r.(map[string]any); ok && m["tab"] != nil {
		m["ok"], m["path"] = true, id
		return m, nil
	}
	return map[string]any{"ok": true, "path": id}, nil
}

// traceCreated : le projet vient d'être CRÉÉ (l'objet existe) — sa trace est rangée tout de suite. Sans elle, une sonde en échec juste après (lecture des objets
// du backend en erreur intermittente) ne rend aucune ligne pour un projet neuf, qui disparaît de l'arbre puis revient ; avec elle, il reste visible
// (✕ « injoignable ») jusqu'à la sonde suivante.
func (u *userSpace) traceCreated(id string) {
	bn, cat, name, err := core.ParseUserProjectID(id)
	if err != nil {
		return
	}
	es, _, _ := u.engines()
	e, ok := es[bn]
	if !ok || e.B.Type == "host" {
		return // backend local : pas de trace de conteneur
	}
	undoneMu.Lock()
	defer undoneMu.Unlock()
	if _, undone := undoneAt.Load(undoneKey(u.sp.ID, bn, cat, name)); undone {
		return // création défaite entre-temps : sa trace ne revient pas
	}
	u.recordTrace(core.Trace{Backend: bn, Kind: e.B.Type, Object: e.ObjectName(cat, name), Project: name, Category: cat})
}

// ── création asynchrone (source git) ────────────────────────────────────────

// jobSnap : copie de l'état de la création de CETTE identité (jamais celle d'un autre).
func (u *userSpace) jobSnap() *NewJob {
	u.jobMu.Lock()
	defer u.jobMu.Unlock()
	if u.job == nil {
		return nil
	}
	j := u.job.NewJob.frozen()
	return &j
}

func (u *userSpace) setJob(id string, fn func(j *createJob)) {
	u.jobMu.Lock()
	if u.job != nil && u.job.ID == id {
		fn(u.job)
	}
	u.jobMu.Unlock()
	userHost{u}.changed()
}

func (u *userSpace) holdJob(id string) {
	time.AfterFunc(newJobHold.Get(), func() {
		u.jobMu.Lock()
		if u.job != nil && u.job.ID == id && u.job.State != "running" {
			u.job = nil
		}
		u.jobMu.Unlock()
		userHost{u}.changed()
	})
}

// startCreateJob : TOUTES les sources (empty, template, git) — place réservée AVANT toute écriture (une création à la fois par utilisateur), création DANS le conteneur
// en tâche de fond (30 min au plus), progression par étapes dans l'instantané (newJob). L'appel rend {job} aussitôt (jamais un 504 de proxy, #351).
func (u *userSpace) startCreateJob(e core.Engine, a userProjArgs, o core.CreateOpts, id string, release func()) (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	steps := jobSteps(o.Source, true, true)
	job := &createJob{NewJob: NewJob{ID: newToken(), Name: strings.TrimSpace(a.Name), Path: id, Source: o.Source, Step: steps[0], State: "running", Steps: newSteps(steps...)}, cancel: cancel, ctx: ctx}
	job.stepTo(steps[0])
	u.jobMu.Lock()
	if u.job != nil && u.job.State == "running" {
		u.jobMu.Unlock()
		cancel()
		release()
		return refusal("", "busy", "création en cours : attends sa fin ou annule-la"), nil
	}
	u.job = job
	u.jobMu.Unlock()
	userHost{u}.changed()
	jid := job.ID
	o.Progress = func(step string, pct int) {
		u.setJob(jid, func(j *createJob) { j.Step, j.Pct = step, pct; j.stepTo(step) })
	}
	o.Items = func(items []core.PhaseItem) { u.setJob(jid, func(j *createJob) { j.setItems(items) }) } // liste à coches (#466)
	o.Phase = func(phase string) { u.setJob(jid, func(j *createJob) { j.setPhase(phase) }) }           // même texte que la ligne du terminal d'ouverture (#335)
	go func() {
		defer cancel()
		defer release()
		err := u.sp.CreateProjectFull(ctx, e, a.Category, a.Name, o)
		if err != nil {
			var kept *core.ProjectKeptError
			var limit core.ErrProjectLimit
			// refus de nom pris / de limite : l'objet et la trace existants sont ceux d'un AUTRE projet — jamais purgés. Les deux gestes ci-dessous ne sont pas atomiques avec une lecture en vol (marque « défait » puis purge) : une lecture qui rend l'objet avant son retrait peut ranger la trace, la prochaine lecture la reclasse « disparu » (Purger) — fenêtre de quelques ms, acceptée.
			if !errors.As(err, &kept) && !errors.As(err, &limit) && !core.IsNameTaken(err) { // tout est défait (échec, annulation) : la trace rangée par une découverte pendant la création est effacée — sinon « introuvable » reste dans l'arbre (QA 6.2 sc.52.3)
				undoneMu.Lock()
				markUndone(undoneKey(u.sp.ID, e.B.Name, a.Category, a.Name))
				_, _ = u.sp.PurgeProjectTrace(e.B.Name, a.Category, a.Name)
				u.forgetTrace(e.B.Name, a.Category, a.Name)
				undoneMu.Unlock()
			}
			u.invalidate()
		}
		switch {
		case errors.Is(err, context.Canceled):
			u.setJob(jid, func(j *createJob) { j.State, j.Msg = "failed", "annulée — projet défait"; j.endSteps(false) })
		case err != nil:
			msg := core.ScrubMessage(err.Error())
			var kept *core.ProjectKeptError
			isKept := errors.As(err, &kept)
			u.setJob(jid, func(j *createJob) {
				j.State, j.Msg, j.Kept = "failed", msg, isKept // règle #302 : le projet est gardé arrêté (type d'erreur, pas le texte)
				j.endSteps(false)
			})
		default:
			// « terminé » seulement si le projet s'ouvre ; sinon échec visible (le projet créé reste en place)
			r, oerr := u.finishCreate(id)
			if oerr != nil {
				u.setJob(jid, func(j *createJob) {
					j.State, j.Msg, j.Kept = "failed", "créé, mais ouverture impossible : "+core.ScrubMessage(oerr.Error()), true
					j.endSteps(false)
				})
			} else {
				tab := ""
				if m, ok := r.(map[string]any); ok {
					tab, _ = m["tab"].(string)
				}
				if tab == "" {
					tab = id
				}
				u.setJob(jid, func(j *createJob) {
					j.State, j.Step, j.Pct, j.Msg, j.Tab = "done", "terminé", 100, "", tab
					j.endSteps(true)
				})
			}
		}
		u.holdJob(jid)
	}()
	return map[string]any{"ok": true, "job": jid}, nil
}

// createCancel : arrête le clonage (nettoyage = celui d'un échec) ; sur une création terminée : retire son état.
func (u *userSpace) createCancel(id string) (any, error) {
	u.jobMu.Lock() // l'état est lu SOUS le verrou : une création qui finit en même temps n'est ni annulée ni retirée à tort
	j := u.job
	if j == nil || j.ID != id {
		u.jobMu.Unlock()
		return map[string]any{"ok": false, "msg": "aucune création"}, nil
	}
	if j.State == "running" {
		cancel := j.cancel
		u.jobMu.Unlock()
		cancel()
		return map[string]any{"ok": true}, nil
	}
	u.job = nil
	u.jobMu.Unlock()
	userHost{u}.changed()
	return map[string]any{"ok": true}, nil
}

// ── proposition /init-project d'un projet créé depuis le template ───────────

// proposeInit : à l'ouverture (état « ready »), évènement initProposal une fois par projet et par instance.
func (u *userSpace) proposeInit(path string) {
	t := u.term(path)
	if t == nil || t.user == nil {
		return
	}
	u.proposedMu.Lock()
	if u.proposed == nil {
		u.proposed = map[string]bool{}
	}
	done := u.proposed[path]
	u.proposedMu.Unlock()
	if done || !t.initPending() {
		return
	}
	u.proposedMu.Lock()
	u.proposed[path] = true
	u.proposedMu.Unlock()
	if u.emit != nil {
		u.emit("initProposal", map[string]any{"path": path})
	}
}

// initProposalAnswer : run → « /init-project » est tapé dans le leader et le marqueur retiré ; sinon plus de proposition avant le prochain lancement.
func (u *userSpace) initProposalAnswer(a userProjArgs) (any, error) {
	t := u.term(a.Path)
	if t == nil || t.user == nil || !t.initPending() {
		return map[string]any{"ok": false, "msg": "aucune proposition en attente"}, nil
	}
	u.proposedMu.Lock()
	if u.proposed == nil {
		u.proposed = map[string]bool{}
	}
	u.proposed[a.Path] = true
	u.proposedMu.Unlock()
	if !a.Run {
		return map[string]any{"ok": true}, nil
	}
	leader := ""
	if l := t.lastLayout(); l != nil {
		leader = l.Leader
	}
	if leader == "" {
		return map[string]any{"ok": false, "msg": "le leader n'est pas encore prêt : réessayer dans un instant"}, nil
	}
	if why := t.input(leader, "/init-project\r"); why != "" {
		return map[string]any{"ok": false, "msg": "saisie refusée : " + why}, nil
	}
	t.clearInitProposal()
	return map[string]any{"ok": true}, nil
}

// userRefreshHook : point d'arrêt des tests (rafraîchissement lent) ; vide en production.
var userRefreshHook = func() {}

// refreshProject (⟳) : un projet arrêté est démarré (sans session claude), puis TOUTES ses méta-données sont relues, chaque source par sa lecture forcée (#448) ; jamais par le sondage.
// Moins de userRefreshMin après la fin du précédent : refus {code:"recent"} sans aucune lecture. Étapes : start, ctr, git, puis github, resume, claude, display en parallèle.
func (u *userSpace) refreshProject(id string) (any, error) {
	if msg := u.admitCfg(time.Now()); msg != "" {
		return map[string]any{"ok": false, "code": "rate", "status": 429, "msg": msg}, nil
	}
	if bn, _, _, perr := core.ParseUserProjectID(id); perr == nil {
		if g := u.secretGate(bn); g != nil {
			return g, nil
		}
	}
	if !u.beginRefresh(id) {
		return map[string]any{"ok": false, "msg": "rafraîchissement déjà en cours"}, nil
	}
	ran := false
	defer func() {
		if ran {
			u.markRefreshed(id, time.Now())
		}
		u.endRefresh(id)
		u.pushState()
	}()
	if retry, at, recent := u.recentRefresh(id, time.Now()); recent {
		return recentReply(retry, at, time.Now()), nil
	}
	u.pushState() // la ligne passe en « rafraîchissement » (⟳ désactivé)
	userRefreshHook()
	if bn, cat, name, perr := core.ParseUserProjectID(id); perr == nil && bn == core.HostBackendName {
		if _, ok := u.hostFiles(); ok {
			res, herr := u.hostRefresh(id, cat, name)
			if m, ok := res.(map[string]any); ok && m["ok"] == true { // un refus (projet introuvable) n'a rien relu : pas de verrou de 30 s
				ran = true
			}
			return res, herr
		}
	}
	e, p, bk, found, err := u.findProject(id)
	if err != nil {
		tr := u.newRefreshTrack(id) // la lecture du backend a échoué : l'étape ctr le dit (avec la date de la dernière lecture réussie), les suivantes ne sont pas lues
		msg := "backend injoignable : le projet n'a pas pu être relu"
		tr.err(stepCtr, msg)
		tr.finish(msg)
		return refusal("path", "invalid", err.Error()), nil
	}
	if !found {
		if bn, _, _, perr := core.ParseUserProjectID(id); perr == nil { // lecture du backend en échec (≠ projet absent) : l'étape ctr le dit, daté
			if ds, _ := u.discoverCached(); ds[bn] != nil && ds[bn].err != nil {
				tr := u.newRefreshTrack(id)
				msg := "backend injoignable : le projet n'a pas pu être relu"
				tr.err(stepCtr, msg)
				tr.finish(msg)
				return refusal("", "invalid", msg), nil
			}
		}
		u.invalidate()
		u.pushState()
		return refusal("", "invalid", "projet introuvable sur le backend"), nil
	}
	tr := u.newRefreshTrack(id)
	if !p.Running { // ⟳ qui démarre : même contrôle que l'ouverture, tenu jusqu'à la fin du démarrage
		rel, lm := u.reserveStart(id, false)
		if lm != nil {
			tr.err(stepStart, lm["msg"].(string))
			tr.finish(lm["msg"].(string))
			return lm, nil
		}
		defer rel()
	}
	ran = true
	started := false
	steps := []string{}
	fail := func(step, phase, msg string) (any, error) {
		if step == stepCtr && !started {
			ran = false // rien n'a pu être relu : pas de verrou de 30 s, l'utilisateur réessaie au retour du backend
		}
		tr.err(step, msg)
		tr.finish(msg)
		u.invalidate()
		u.pushState()
		return map[string]any{"ok": false, "started": started, "steps": steps, "phase": phase, "msg": msg}, nil
	}
	if !p.Running {
		tr.run(stepStart)
		if err := e.StartUserProject(p.Category, p.Project); err != nil {
			tr.err(stepStart, err.Error())
			tr.finish(err.Error())
			return refusal("", "invalid", err.Error()), nil
		}
		started = true
	}
	if started {
		steps = append(steps, "start")
		tr.ok(stepStart, "")
		tr.run(stepCtr)
		// le démarrage rend la main dès `docker start` / `scale 1` : le conteneur est attendu (un exec doit aboutir) avant de relire l'état, sinon la relecture échoue en silence sur un pod en création
		if werr := e.WaitUserExec(p.Category, p.Project); werr != nil {
			log.Printf("rafraîchissement %s : conteneur non joignable : %v", id, core.ScrubMessage(werr.Error())) // cause détaillée dans le journal du launcher seulement
			return fail(stepCtr, "ctr", "le conteneur du projet ne répond pas encore : réessaie dans un instant")
		}
		steps = append(steps, "wait")
	} else {
		tr.ok(stepStart, "")
	}
	if started {
		u.invalidateDisc() // l'état du projet a changé : la découverte est relue
	}
	// ctr : lecture DIRECTE de l'objet du projet (sonde immédiate du backend, sans relire les projets voisins) ; le résultat nourrit le sondeur
	gone, known := e.ObjectGone(p.Object)
	switch {
	case !known:
		u.observeHealth(p.Backend, errors.New("backend injoignable"))
		return fail(stepCtr, "ctr", "backend injoignable : le projet n'a pas pu être relu")
	case gone:
		u.observeHealth(p.Backend, nil)
		return fail(stepCtr, "ctr", "le conteneur ou le pod du projet n'existe plus")
	}
	u.observeHealth(p.Backend, nil)
	tr.ok(stepCtr, "")
	ctx, cancel := context.WithTimeout(context.Background(), refreshTimeout.Get())
	defer cancel()
	files := func() core.ProjectFiles { return u.filesOf(p.Backend, e) }
	tr.run(stepGit)
	origin := ""
	gitMsg := ""
	if merr := e.RefreshUserMeta(p.Category, p.Project, time.Now()); merr != nil { // état rangé sur le backend
		log.Printf("rafraîchissement %s : état non relu : %v", id, core.ScrubMessage(merr.Error()))
		gitMsg = "état du projet non relu (voir le journal du launcher)"
	}
	snap, serr := u.snapForce(ctx, p.Backend, files, p.Category, p.Project)
	switch {
	case serr != nil:
		gitMsg = "non relu : " + errText(serr)
		tr.err(stepGit, gitMsg)
	case gitMsg != "":
		tr.err(stepGit, gitMsg)
	default:
		tr.ok(stepGit, "")
	}
	if serr == nil {
		origin = snap.Card.Origin
	}
	steps = append(steps, "state")
	k8s := bk != nil && bk.K8s()
	display := func() (time.Time, error) {
		if k8s {
			return time.Time{}, nil
		}
		return u.displayForce(e, p)
	}
	u.metaSteps(ctx, tr, id, p.Backend, origin, display)
	errs := tr.finish("")
	u.pushState()
	res := map[string]any{"ok": true, "started": started, "steps": steps}
	if errs > 0 {
		res["warning"] = "certaines méta-données n'ont pas pu être relues"
	}
	return res, nil
}

// projectPurge : efface la TRACE d'un projet dont l'objet a disparu ; jamais une commande vers le backend ni une suppression chez l'utilisateur.
func (u *userSpace) projectPurge(a userProjArgs) (any, error) {
	bn, cat, name := a.Backend, "", a.Project
	if a.Path != "" {
		var err error
		if bn, cat, name, err = core.ParseUserProjectID(a.Path); err != nil {
			return refusal("path", "invalid", err.Error()), nil
		}
	}
	if core.CheckUserBackendName(bn) != nil || core.ValidUserProjectName(name) != "" || (cat != "" && core.ValidUserProjectName(cat) != "") {
		return refusal("path", "invalid", "identifiant de projet invalide"), nil
	}
	// trace seulement : AUCUNE commande vers le backend (ni découverte ni suppression)
	var n int
	var perr error
	var cats []string
	if cat != "" {
		n, perr = u.sp.PurgeProjectTrace(bn, cat, name)
		cats = []string{cat}
	} else {
		n, cats, perr = u.sp.PurgeTraceCategories(bn, name) // forme {backend, projet} : les catégories viennent des traces effacées
	}
	u.forgetTrace(bn, cat, name) // le filet mémoire (#388) n'en garde rien : la ligne purgée ne revient pas
	if perr != nil {             // une erreur de lecture ou d'écriture des traces n'est PAS « rien à purger » : elle est dite
		return refusal("", "io", "traces illisibles ou non inscriptibles : "+core.ScrubMessage(perr.Error())), nil
	}
	for _, c := range cats { // trace purgée : le jeton claude de CE projet (backend, catégorie, nom) aussi (#287)
		claudeFollowErr("purge", u.sp.ClaudeProjectDelete(bn, c, name, core.SecretWrite{Source: "navigateur"}))
		githubFollowErr("purge", u.sp.ProjectPatDelete(bn, c, name, core.SecretWrite{Source: "navigateur"}))
	}
	if n == 0 { // la ligne affichée n'a plus de trace (déjà purgée, ou liste périmée) : succès idempotent, la liste est relue — jamais un refus muet
		u.pushWarm() // la ligne disparaît tout de suite (les traces sont relues sur disque à chaque état) ; sans lecture ni commande vers le backend
		return map[string]any{"ok": true, "msg": "aucune trace à purger (déjà purgée) ; la liste est relue"}, nil
	}
	where := "le stockage de ton backend"
	if bs, err := u.loadBackends(); err == nil {
		for _, b := range bs {
			if b.Name == bn && b.PVC != "" {
				where = "le PVC " + b.PVC
			} else if b.Name == bn && b.Volume != "" {
				where = "le volume " + b.Volume
			}
		}
	}
	u.pushWarm() // la ligne disparaît tout de suite : l'état est renvoyé (traces relues sur disque, découverte en cache) — sans lecture ni commande vers le backend
	return map[string]any{"ok": true, "msg": "trace purgée ; les fichiers éventuels restent dans " + where}, nil
}

// options d'un projet : formes échangées avec l'interface (champs simples + zone JSON « Spécification du pod »).
type userOptionsIn struct {
	Values  map[string]string `json:"values"`
	PodJSON string            `json:"podJson"`
	RunAs   struct {
		UID string `json:"uid"`
		GID string `json:"gid"`
	} `json:"runAs"`
}

func problemMaps(ps []core.OptionProblem) []map[string]any {
	out := make([]map[string]any, 0, len(ps))
	for _, p := range ps {
		m := map[string]any{"field": p.Field, "code": p.Code, "msg": p.Msg}
		if p.Path != "" {
			m["path"] = p.Path
		}
		out = append(out, m)
	}
	return out
}

func (u *userSpace) optionsSettings(a userProjArgs) (map[string]any, error) {
	e, p, b, found, err := u.findProject(a.Path)
	if err != nil || b == nil {
		return refusal("path", "invalid", "projet inconnu"), nil
	}
	if !found {
		return refusal("", "invalid", "projet introuvable sur le backend"), nil
	}
	values, verr := e.UserProjectValues(p.Category, p.Project)
	if verr != nil {
		values = map[string]string{}
	}
	uid, gid := b.RunAsValues()
	// #438 : « runAs » en lecture seule avec son origine ; valeurs propres (override), valeur d'un champ vidé (inherited), notice « à redémarrer » (restart)
	ra := map[string]any{"uid": uid, "gid": gid, "from": b.RunAsSource()}
	opts := map[string]any{"backend": p.Backend, "image": p.Image, "shared": true, "values": values, "runAs": ra, "inherited": b.ResInherited(), "override": []string{}}
	if own, _, ok := e.ProjectResView(p.Category, p.Project); ok {
		ov := []string{}
		for k := range own.UIValues() {
			ov = append(ov, k)
		}
		sort.Strings(ov)
		opts["override"] = ov
	}
	if p.Running {
		pp := []core.UserProject{p}
		e.AttachRestartNotices(pp)
		if r := pp[0].Restart; r != nil {
			rs := map[string]any{"causes": r.Causes, "changes": r.Changes}
			for _, c := range r.Causes {
				if c == "owner" {
					rs["blocks"] = u.otherProjectsOf(b.Name, p)
				}
			}
			opts["restart"] = rs
		}
	}
	if b.K8s() {
		d := core.DefaultPodSimple()
		opts["kind"] = "k8s"
		opts["defaults"] = map[string]string{"cpuRequest": d.CPURequest, "memRequest": d.MemRequest, "cpuLimit": d.CPULimit, "memLimit": d.MemLimit, "ephemeral": d.Ephemeral}
		opts["podJson"], opts["podJsonDefault"] = "{}", "{}"
	} else {
		d := core.DefaultContainerRaw()
		opts["kind"] = "container"
		opts["defaults"] = map[string]string{"cpus": d.Cpus, "memory": d.Memory, "pids_limit": d.PidsLimit, "shm_size": d.ShmSize, "gpus": d.Gpus}
	}
	out := map[string]any{"options": opts, "warnings": []string{core.SharedBackendWarning}}
	if r := opts["restart"]; r != nil {
		delete(opts, "restart")
		out["restart"] = r
	}
	return out, nil
}

// otherProjectsOf : les autres projets de l'identité sur ce backend (d'après la dernière découverte) — ceux que la cause « owner » empêche de démarrer.
func (u *userSpace) otherProjectsOf(backend string, self core.UserProject) []string {
	disc, _ := u.discover(false)
	var out []string
	if d := disc[backend]; d != nil {
		for _, q := range d.projects {
			if q.Category != self.Category || q.Project != self.Project {
				out = append(out, q.Category+"/"+q.Project)
			}
		}
	}
	sort.Strings(out)
	return out
}

// projectApply : valide les options (même code que la saisie en direct : dryRun), puis les applique — k8s : patch du StatefulSet (au prochain
// démarrage) ; docker/podman : cpus, memory, pids_limit à chaud ; shm_size et gpus : recréation après confirmation (jeton lié au projet et aux options).
func (u *userSpace) optionsApply(a userProjArgs) (any, error) {
	var in struct {
		Options userOptionsIn `json:"options"`
	}
	if len(a.Options) > 0 {
		var o userOptionsIn
		if err := json.Unmarshal(a.Options, &o); err != nil {
			return refusal("options", "invalid", "options illisibles"), nil
		}
		in.Options = o
	}
	e, p, b, found, err := u.findProject(a.Path)
	if err != nil || b == nil || !found {
		return refusal("path", "invalid", "projet introuvable sur le backend"), nil
	}
	o := in.Options
	var problems []core.OptionProblem
	if o.RunAs.UID != "" || o.RunAs.GID != "" { // #438 (P2) : l'utilisateur ne se règle jamais par projet
		problems = append(problems, core.OptionProblem{Field: "pod.run_as", Code: "forbidden", Msg: "l'utilisateur se règle dans Mes paramètres › Défauts ou dans la fiche du backend"})
	}
	// valeurs propres du projet (niveau J) : une valeur vide retire la valeur propre (il hérite), une clé absente est inchangée ; la valeur effective = J, B, U, P champ par champ
	cur, _, rok := e.ProjectResView(p.Category, p.Project)
	if !rok && !a.DryRun {
		return refusal("", "invalid", "état du projet illisible : réessaie dans un instant"), nil
	}
	own := cur.ApplyUI(o.Values)
	eff := b.EffectiveSet(own)
	if b.K8s() {
		var spec map[string]any
		if strings.TrimSpace(o.PodJSON) != "" {
			var sps []core.OptionProblem
			if spec, sps = core.ParsePodSpecJSON([]byte(o.PodJSON)); len(sps) > 0 {
				problems = append(problems, sps...)
				spec = nil
			}
		}
		po, ps := core.ParsePodOptions(eff.Pod, spec)
		problems = append(problems, ps...)
		if len(problems) > 0 {
			return map[string]any{"ok": false, "problems": problemMaps(problems)}, nil
		}
		if a.DryRun {
			return map[string]any{"ok": true, "dryRun": true}, nil
		}
		if err := e.SaveProjectRes(p.Category, p.Project, own); err != nil { // d'abord : la valeur propre est celle de l'utilisateur, jamais déduite après coup
			return refusal("", "invalid", err.Error()), nil
		}
		if err := e.ApplyPodOptions(p.Category, p.Project, po); err != nil {
			return refusal("", "invalid", err.Error()), nil
		}
		u.invalidate()
		return map[string]any{"ok": true, "applied": "next-start"}, nil
	}
	co, ps := core.ParseContainerOptionsFor(b.Type, eff.Ctr)
	problems = append(problems, ps...)
	if len(problems) > 0 {
		return map[string]any{"ok": false, "problems": problemMaps(problems)}, nil
	}
	if a.DryRun {
		return map[string]any{"ok": true, "dryRun": true}, nil
	}
	curv, _ := e.UserProjectValues(p.Category, p.Project)
	var changes []map[string]string
	for k, nv := range map[string]string{"shm_size": co.ShmSize, "gpus": co.Gpus} {
		if nv != "" && nv != curv[k] {
			changes = append(changes, map[string]string{"key": k, "from": curv[k], "to": nv})
		}
	}
	if len(changes) == 0 { // cpus, memory, pids_limit : à chaud, sans recréer
		if err := e.SaveProjectRes(p.Category, p.Project, own); err != nil {
			return refusal("", "invalid", err.Error()), nil
		}
		if err := e.UpdateContainerHot(p.Category, p.Project, co); err != nil {
			return refusal("", "invalid", err.Error()), nil
		}
		u.invalidate()
		return map[string]any{"ok": true, "applied": "hot"}, nil
	}
	args, aerr := e.RecreateArgs(p.Category, p.Project, p.Image, co)
	if aerr != nil {
		return refusal("", "invalid", aerr.Error()), nil
	}
	open := p.Running // arrêté avant le renommage (jamais renommé en marche)
	if a.Confirm == "" {
		sort.Slice(changes, func(i, j int) bool { return changes[i]["key"] < changes[j]["key"] })
		return map[string]any{"ok": false, "recreate": map[string]any{"token": e.RecreateToken(e.ObjectName(p.Category, p.Project), args),
			"lost": []string{"les paquets et fichiers installés dans le conteneur hors du volume"}, "kept": []string{"le dossier du projet", ".claude", "l'état et l'approbation sous .claude-launcher/"},
			"sessionOpen": p.Running, "changes": changes}}, nil
	}
	if err := e.SaveProjectRes(p.Category, p.Project, own); err != nil { // confirmé : la valeur propre est rangée avant la recréation
		return refusal("", "invalid", err.Error()), nil
	}
	if err := e.RecreateContainer(e.ObjectName(p.Category, p.Project), args, a.Confirm, open, time.Now()); err != nil {
		return refusal("", "invalid", err.Error()), nil
	}
	u.invalidate()
	u.pushState()
	return map[string]any{"ok": true, "applied": "recreated"}, nil
}

// gate : plafonds par utilisateur (40 exec, 4 flux /files).

// serveFiles : /files/<login>/<catégorie>/<projet>/… d'un projet de l'utilisateur (#284). Résolution dans SON espace seulement (core.ResolveFiles :
// exact puis sans casse, anciennes formes refusées (404, retirées en v7.2.0), autre espace 403, forme courte supprimée). Décision d'après la
// DERNIÈRE découverte connue (jamais de commande vers le backend pour décider) : projet inconnu ou arrêté → 404 « projet arrêté » sans lecture ni démarrage.
func (u *userSpace) serveFiles(rw http.ResponseWriter, r *http.Request) {
	id := core.FilesSegment(u.sp, u.loginName())
	entries := func(disc map[string]*userDisc) []core.FilesEntry {
		var es []core.FilesEntry
		for b, d := range disc {
			if d == nil || d.err != nil {
				continue
			}
			for i := range d.projects {
				p := d.projects[i]
				es = append(es, core.FilesEntry{Cat: p.Category, Proj: p.Project, Tag: filesTag{backend: b, running: p.Running}})
			}
		}
		return es
	}
	u.proj.mu.Lock()
	es := entries(u.proj.disc)
	u.proj.mu.Unlock()
	if len(es) == 0 { // cache de découverte vide (démarrage, relecture forcée) : les traces locales (fichier du launcher, AUCUNE commande vers le backend) disent quels projets existent ; jamais « en marche »
		if ts, err := u.sp.LoadTraces(); err == nil {
			for _, tr := range ts {
				es = append(es, core.FilesEntry{Cat: tr.Category, Proj: tr.Project, Tag: filesTag{backend: tr.Backend}})
			}
		}
	}
	t := core.ResolveFiles(r.URL.Path, id, es)
	switch t.Status {
	case 301:
		http.Redirect(rw, r, core.FilesLocation(t, r), http.StatusMovedPermanently)
		return
	case 403:
		http.Error(rw, t.Msg, http.StatusForbidden)
		return
	case 0:
	default:
		http.NotFound(rw, r)
		return
	}
	tag, _ := t.Entry.Tag.(filesTag) // projet ouvert OU fermé : le compagnon lit le stockage, pas le conteneur du projet
	e, ok := u.engineFor(core.UserProjectID(tag.backend, t.Entry.Cat, t.Entry.Proj))
	if !ok {
		http.NotFound(rw, r)
		return
	}
	core.ServeProjectFile(rw, r, e.Files(), t.Entry.Cat, t.Entry.Proj, t.Sub, u.gateOf(), u.sp.ID)
}

// filesTag : ce que la découverte sait d'un projet pour /files.
type filesTag struct {
	backend string
	running bool
}

// projectMove : renomme / déplace un projet du MÊME backend (dossier déplacé dans le conteneur, objet recréé aux nouveaux labels).
func (u *userSpace) projectMove(a userProjArgs) (any, error) {
	_, cat, name, err := core.ParseUserProjectID(a.Path)
	if err != nil {
		return refusal("path", "invalid", err.Error()), nil
	}
	if dir, isHost := u.hostProjectDir(a.Path[:strings.Index(a.Path, "/")], cat, name); isHost {
		return u.hostProjectMove(a, cat, name, dir)
	}
	if _, _, ok := u.owned(a.Path); !ok {
		return refusal("path", "invalid", "projet introuvable"), nil
	}
	e, ok := u.engineFor(a.Path)
	if !ok {
		return refusal("backend", "invalid", "backend inconnu"), nil
	}
	nc, nn := a.Category, a.Name
	if nc == "" {
		nc = cat
	}
	if nn == "" {
		nn = name
	}
	if msg := core.ValidUserProjectName(nc); msg != "" {
		return refusal("category", "invalid", msg), nil
	}
	if msg := core.ValidUserProjectName(nn); msg != "" {
		return refusal("name", "invalid", msg), nil
	}
	if u.term(a.Path) != nil {
		return refusal("", "invalid", "le projet est ouvert : fermez-le d'abord"), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	return u.moveResult(u.sp.MoveProjectJournaled(ctx, e, cat, name, nc, nn)), nil // le jeton claude suit (core, aussi à la reprise : #287)
}

// moveResult : réponse de projectMove / projectMoveResume / projectMoveAbort (même forme que le déplacement de l'admin).
func (u *userSpace) moveResult(r core.MoveResult) any {
	u.invalidate()
	u.pushState()
	if r.OK {
		out := map[string]any{"ok": true, "path": r.Path}
		if r.Msg != "" { // déplacement réussi, mais avertissement (ex. le jeton claude du projet n'a pas suivi) : jamais silencieux
			out["warning"] = r.Msg
		}
		return out
	}
	out := refusal("", "invalid", r.Msg)
	out["rolledBack"], out["step"], out["state"] = r.RolledBack, r.Step, r.State
	return out
}

// projectMoveJournal : « Reprendre » / « Annuler » un déplacement inachevé du journal de l'identité (même journal et même reprise pour toute identité).
func (u *userSpace) projectMoveJournal(method string, a userProjArgs) (any, error) {
	id := a.ID
	if id == "" {
		id = a.Path
	}
	engines := func(backend string) (core.Engine, bool) {
		es, _, err := u.engines()
		e, ok := es[backend]
		return e, ok && err == nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if method == "projectMoveAbort" {
		return u.moveResult(u.sp.AbortMove(ctx, engines, id)), nil
	}
	return u.moveResult(u.sp.ResumeMove(ctx, engines, id)), nil
}

// lockDelete : verrou d'opération de fichiers du projet (le MÊME que les écritures par le compagnon, core.ProjectFileKey) : la suppression le prend en TryLock — refus immédiat nommé, jamais d'attente ;
// une écriture arrivée pendant la suppression est refusée de même.
func lockDelete(key string) (func(), error) {
	return core.TryLockProjectFiles(key) // refus nommé : « une opération sur les fichiers de ce projet est déjà en cours »
}

// deleteTarget : ce que la suppression (core.Delete, commune à l'admin et à l'utilisateur) sait d'un projet de CE conteneur.
func (u *userSpace) deleteTarget(id string) (core.DeleteTarget, string, string, string, bool) {
	bn, cat, name, err := core.ParseUserProjectID(id)
	if err != nil {
		return core.DeleteTarget{}, "", "", "", false
	}
	if dir, isHost := u.hostProjectDir(bn, cat, name); isHost {
		return u.hostDeleteTarget(id, bn, cat, name, dir)
	}
	e, p, ok := u.owned(id)
	hasObject := ok
	if ok { // la découverte est un cache : l'objet a pu disparaître HORS du launcher — réponse définitive de l'API (reprise, donc preuve de propriété exigée)
		if gone, known := e.ObjectGone(e.ObjectName(cat, name)); known && gone {
			hasObject = false
		}
	}
	if !ok { // objet disparu (suppression interrompue après l'objet) : le projet reste dans la TRACE — la relance reprend au dossier
		var found bool
		if e, found = u.traced(bn, cat, name); !found {
			return core.DeleteTarget{}, "", "", "", false
		}
		p = core.UserProject{Backend: bn, Category: cat, Project: name}
	}
	obj := e.ObjectName(cat, name)
	state := "stopped"
	live, liveOK := "", false
	if hasObject {
		if p.Running {
			state = "running"
		}
		if live, liveOK = e.LiveState(obj); liveOK { // l'état affiché dans la zone « Supprimer » est celui d'À L'INSTANT
			state = live
		}
	}
	keep, remove := core.DeleteLists(hasObject)
	t := core.DeleteTarget{
		ID: strings.ToLower(u.loginName()) + "|" + id, Name: name, Dir: core.UserProjectDir(cat, name),
		Roots: []string{"/space/PROJETS"}, Depth: 2, State: state, Keep: keep, Remove: remove,
		Session: func() bool {
			if u.term(id) != nil {
				return true
			}
			if !hasObject {
				return false
			}
			if liveOK { // déjà lu en direct pour cet appel : une seule lecture (6 requêtes kubectl en k8s)
				return live == "running"
			}
			return e.OpenNow(obj, p.Running) // état illisible : repli sur le cache
		},
		With: func(ctx context.Context, _ bool, fn func(context.Context, core.DeleteFS) error) error {
			return fn(ctx, e.Files().DeleteFS(cat, name))
		},
		Ready:     func(ctx context.Context) error { return e.Files().DeleteReady(ctx) },
		Resumed:   !hasObject,
		LoadDirID: func() string { return u.sp.TraceDirID(bn, cat, name) },
		SaveDirID: func(id string) error {
			return u.sp.SetTraceDirID(bn, e.B.Type, e.ObjectName(cat, name), cat, name, id)
		},
		ValidName:    core.ValidUserProjectName,
		Lock:         func() (func(), error) { return lockDelete(e.Files().LockKey(cat, name)) },
		RemoveObject: func(context.Context) error { return u.sp.DeleteProjectObject(e, cat, name) },
		PurgeEntries: func() error {
			_, err := u.sp.PurgeProjectTrace(bn, cat, name)
			u.forgetTrace(bn, cat, name)
			return err
		},
	}
	return t, bn, cat, name, true
}

// traced : le projet n'a plus d'objet mais une trace (suppression interrompue) — le moteur de son backend.
func (u *userSpace) traced(bn, cat, name string) (core.Engine, bool) {
	es, _, lerr := u.engines()
	e, ok := es[bn]
	if lerr != nil || !ok {
		return core.Engine{}, false
	}
	ts, err := u.sp.LoadTraces()
	if err != nil {
		return core.Engine{}, false
	}
	for _, t := range ts {
		if t.Backend == bn && t.Category == cat && t.Project == name {
			return e, true
		}
	}
	return core.Engine{}, false
}

// projectDeleteInfo : état, session, vérification git (dernier état connu, sans réseau), listes « supprimé / conservé » et jeton à usage unique.
func (u *userSpace) projectDeleteInfo(a userProjArgs) (any, error) {
	t, _, _, _, ok := u.deleteTarget(a.Path)
	if !ok {
		return refusal("path", "invalid", "projet introuvable"), nil
	}
	info, err := core.DeleteInfo(context.Background(), t)
	if err != nil {
		r := refusal("", "invalid", err.Error())
		var blk core.DeleteBlocked
		if errors.As(err, &blk) { // blocage structuré (M2 A) : l'interface ne déduit plus la cause du texte
			r["blockKind"] = blk.Kind
		}
		return r, nil
	}
	return map[string]any{"ok": true, "state": info.State, "session": info.Session, "storage": info.Storage, "git": info.Git,
		"keep": info.Keep, "remove": info.Remove, "token": info.Token, "note": info.Note}, nil
}

// projectDelete : suppression vérifiée (contracts/project-delete.md) ; jamais le PVC ni le volume, jamais de démarrage complet.
func (u *userSpace) projectDelete(a userProjArgs) (any, error) {
	t, _, _, _, ok := u.deleteTarget(a.Path)
	if !ok {
		return refusal("path", "invalid", "projet introuvable"), nil
	}
	res := core.Delete(context.Background(), t, core.DeleteRequest{Token: a.Token, DeleteStorage: a.DeleteStorage, AcceptUnverified: a.AcceptUnverified, ConfirmName: a.ConfirmName})
	if res.OK { // le jeton claude du projet part avec lui (#287) ; idempotent, jamais un échec de la suppression
		if bn, cat, name, err := core.ParseUserProjectID(a.Path); err == nil {
			claudeFollowErr("suppression", u.sp.ClaudeProjectDelete(bn, cat, name, core.SecretWrite{Source: "navigateur"}))
			githubFollowErr("suppression", u.sp.ProjectPatDelete(bn, cat, name, core.SecretWrite{Source: "navigateur"}))
		}
	}
	u.invalidate()
	u.pushState()
	return res, nil
}

// owned : le projet figure dans la découverte (objets cl.user=<uid>) de CE utilisateur — relue si le cache ne le connaît pas. Contrôle d'appartenance
// commun à tout point d'entrée par chemin, AVANT toute commande de création, de démarrage, d'arrêt ou de lecture : jamais de création par un chemin
// qui n'est pas « create » (noms, motif réservé, limite et options y sont validés).
func (u *userSpace) owned(id string) (core.Engine, core.UserProject, bool) {
	e, p, _, found, err := u.findProject(id)
	if err == nil && !found {
		u.invalidate()
		e, p, _, found, err = u.findProject(id)
	}
	return e, p, err == nil && found
}

// secretMessages : nom du backend → message « secret manquant » (kubeconfig, certificats TLS) des backends déclarés.
func (u *userSpace) secretMessages() map[string]string {
	out := map[string]string{}
	if bs, err := u.loadBackends(); err == nil {
		for _, b := range bs {
			if m := b.MissingSecret(); m != "" {
				out[b.Name] = m
			}
		}
	}
	return out
}

// secretGate : refus nommé si un secret du backend manque (aucune commande vers lui) ; nil sinon.
func (u *userSpace) secretGate(backend string) map[string]any {
	if m := u.secretMessages()[backend]; m != "" {
		return refusal("backend", core.SecretMissingCode, m)
	}
	return u.stateGate(backend) // hors ligne ou en pause : aucune commande vers lui
}

type dispEntry struct {
	color, layout, hideIdle string
	fail                    *core.ProjectFail // cause du dernier échec (#309) : état rangé, sinon refus relu au journal du conteneur arrêté
	at                      time.Time
}

const userDispTTL = 5 * time.Minute

// displayOf : réglages d'affichage d'un projet docker / podman (state.json), mis en cache ; une lecture échouée garde les valeurs par défaut.
func (u *userSpace) displayOf(e core.Engine, p core.UserProject) (color, layout, hideIdle string) {
	u.proj.mu.Lock()
	d, ok := u.proj.disp[p.Object]
	u.proj.mu.Unlock()
	if ok && time.Since(d.at) < userDispTTL {
		return d.color, d.layout, d.hideIdle
	}
	d = dispEntry{at: time.Now()}
	if m, err := e.ReadStoppedState(p.Category, p.Project); err == nil && m != nil {
		d.color, d.layout, d.hideIdle = m.Color, m.Layout, m.HideIdle
		d.fail = m.Fail
		u.rememberDisplay(core.UserProjectID(p.Backend, p.Category, p.Project), &d.color, &d.layout, &d.hideIdle) // lecture réussie : les derniers réglages connus (config()) la suivent, vides compris
	} else if err != nil {
		d.at = time.Now().Add(-(userDispTTL - time.Minute)) // lecture ratée : réessayée dans 1 min (la couleur ne « saute » pas 5 min)
	}
	if !p.Running && d.fail == nil && d.at.After(time.Now().Add(-userDispTTL)) { // conteneur sorti sur un refus du bootstrap : rien rangé, la raison est au journal (même cache de 5 min)
		d.fail = e.StoppedFail(p.Object)
	}
	u.proj.mu.Lock()
	if u.proj.disp == nil {
		u.proj.disp = map[string]dispEntry{}
	}
	u.proj.disp[p.Object] = d
	u.proj.mu.Unlock()
	return d.color, d.layout, d.hideIdle
}

// engineFor : moteur d'un projet connu — sur un pool, celui de la machine où son conteneur est trouvé (jamais le moteur du pool, qui refuse tout appel : hôte vide).
func (u *userSpace) engineFor(id string) (core.Engine, bool) {
	e, _, _, _, err := u.findProject(id)
	return e, err == nil && e.B.Name != ""
}

// failOf : cause du dernier échec d'un projet docker / podman arrêté, lue par displayOf (en cache) ; nil si le projet tourne.
func (u *userSpace) failOf(p core.UserProject) *core.ProjectFail {
	if p.Running {
		return nil
	}
	u.proj.mu.Lock()
	defer u.proj.mu.Unlock()
	return u.proj.disp[p.Object].fail
}

// probeCount : lectures en cours. Un compteur sous verrou, pas un WaitGroup : une lecture peut démarrer pendant l'attente de l'arrêt (Add concurrent d'un Wait = course).
type probeCount struct {
	mu sync.Mutex
	n  int
}

func (c *probeCount) inc() { c.mu.Lock(); c.n++; c.mu.Unlock() }
func (c *probeCount) dec() { c.mu.Lock(); c.n--; c.mu.Unlock() }

// waitIdle : attend qu'aucune lecture ne soit en cours, jusqu'à l'échéance end.
func (c *probeCount) waitIdle(end time.Time) {
	for ; time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		c.mu.Lock()
		n := c.n
		c.mu.Unlock()
		if n == 0 {
			return
		}
	}
}

// teamAgentSetUser : réglage du modèle et de l'effort d'un teammate depuis la carte TEAM, par l'interface fichiers (core.SetAgentOverrideVia).
func (u *userSpace) teamAgentSetUser(client string, a userProjArgs, raw json.RawMessage) (any, error) {
	var in struct {
		Agent         string
		Model, Effort json.RawMessage
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("teamAgentSet : arguments invalides : %v", err)
	}
	_, cat, name, err := core.ParseUserProjectID(a.Path)
	if err != nil {
		return refusal("path", "invalid", err.Error()), nil
	}
	e, p, _, found, ferr := u.findProjectAny(a.Path)                // backend local « host » compris : méthode commune à tous les backends
	if ferr == nil && !found && p.Backend == core.HostBackendName { // projet du poste : le dossier fait foi, pas la découverte en cache (fenêtre d'invalidation → « projet introuvable » intermittent)
		if dir, isHost := u.hostProjectDir(p.Backend, cat, name); isHost {
			if st, serr := os.Stat(dir); serr == nil && st.IsDir() {
				found = true
			}
		}
	}
	if ferr != nil || !found {
		return refusal("path", "invalid", "projet introuvable"), nil
	}
	pf := u.filesOf(p.Backend, e)
	model, err := optString(in.Model)
	if err != nil {
		return map[string]any{"ok": false, "msg": "modèle invalide"}, nil
	}
	effort, err := optString(in.Effort)
	if err != nil {
		return map[string]any{"ok": false, "msg": "effort invalide"}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, _ := core.SetAgentOverrideVia(ctx, pf, cat, name, in.Agent, model, effort)
	if res.OK && in.Agent == "teamleader" { // #451 P7 : le choix écrit dans settings.json peut être masqué par une source prioritaire au lancement (options de claude, surcharge du projet)
		cfg := u.config()
		pid := core.UserProjectID(p.Backend, cat, name)
		l := core.EffectiveLaunch(cfg, pid, u.settingsJSONOf(p.Backend, e, cat, name), cfg.ClaudeOptions)
		if mm, me := l.Masked(); mm != "" || me != "" {
			m := core.LaunchMasked{Model: mm, Effort: me}
			res.Masked = &m
			res.Note = strings.TrimSpace(res.Note + " — " + m.MaskNote())
		} else {
			res.Masked = &core.LaunchMasked{}
		}
		launchCache.Delete(launchCacheKey(u.sp.ID, pid))
	}
	if t := u.term(a.Path); t != nil {
		t.resetRegistry()
	}
	u.snapInvalidate("", cat, name)                       // compagnon d'agent écrit : l'instantané est relu (#398)
	if res.OK && (u.emit != nil || u.emitClient != nil) { // la carte TEAM est renvoyée tout de suite après l'écriture (comme teamToggle), aux clients qui l'ont sélectionnée
		go u.emitCardsAlso(clientKey(client), a.Path, u.cardFor(a.Path))
	}
	return res, nil
}

// memFiletMax : plafond de chaque filet mémoire (traces en échec, dernière liste de traces, dernière liste de backends) — jamais de croissance sans borne.
const memFiletMax = 1000

// backendsStaleMax : durée maximale de la reprise de la dernière liste de backends valide quand backends.yaml reste illisible (au-delà : liste vide, comme sans reprise).
var backendsStaleMax = 10 * time.Minute

// traceAuditWindow : au plus un audit « trace.error » par (opération, catégorie) et par fenêtre.
var traceAuditWindow = 10 * time.Minute

// traceErrKind : catégorie d'une erreur de traces (jamais le chemin ni le texte brut).
func traceErrKind(err error) string {
	var se *json.SyntaxError
	var ue *json.UnmarshalTypeError
	switch {
	case errors.Is(err, os.ErrPermission):
		return "droits"
	case errors.As(err, &se) || errors.As(err, &ue) || strings.HasPrefix(err.Error(), "traces.json"):
		return "illisible"
	case strings.HasPrefix(err.Error(), "verrou"):
		return "verrou"
	}
	return "es"
}

// auditFailure : l'échec est dit (audit « <method> », catégorie seule, une fois par (opération, catégorie) et par fenêtre) — jamais ignoré en silence (#388).
func (u *userSpace) auditFailure(method, op, target, kind string) {
	u.proj.mu.Lock()
	if u.proj.trAudit == nil {
		u.proj.trAudit = map[string]time.Time{}
	}
	k := method + "\x00" + op + "\x00" + kind
	if at, ok := u.proj.trAudit[k]; ok && time.Since(at) < traceAuditWindow {
		u.proj.mu.Unlock()
		return
	}
	u.proj.trAudit[k] = time.Now()
	u.proj.mu.Unlock()
	if u.audit != nil {
		u.audit(core.AuditEntry{User: u.login, Role: core.RoleUser, Method: method, Target: target, Err: kind, Reason: "op=" + op})
	}
}

func (u *userSpace) traceFailed(op, backend string, err error) {
	u.auditFailure("trace.error", op, backend, traceErrKind(err))
}

// enginesRead : engines() pour la LECTURE de l'arbre (découverte). Lecture de la déclaration en erreur (E/S, fichier invalide) : la dernière liste valide sert et l'échec est audité
// (« backends.error ») — l'arbre ne se vide pas sur une lecture transitoire. Un fichier ABSENT ou vidé par l'utilisateur n'est pas une erreur (liste vide valide) : aucun fantôme.
func (u *userSpace) enginesRead() (map[string]core.Engine, []core.BackendConf, error) {
	es, bs, err := u.engines()
	if err == nil {
		u.proj.mu.Lock()
		u.proj.bsLast, u.proj.bsLastAt = append([]core.BackendConf(nil), bs[:min(len(bs), memFiletMax)]...), time.Now()
		u.proj.mu.Unlock()
		return es, bs, nil
	}
	u.proj.mu.Lock()
	last := append([]core.BackendConf(nil), u.proj.bsLast...)
	if time.Since(u.proj.bsLastAt) > backendsStaleMax { // borne : une panne qui dure n'est plus « transitoire » — liste vide (comme avant) et l'audit le dit
		last = nil
	}
	u.proj.mu.Unlock()
	kind := "invalide"
	var pe *fs.PathError
	switch {
	case errors.Is(err, os.ErrPermission):
		kind = "droits"
	case errors.As(err, &pe):
		kind = "es"
	}
	u.auditFailure("backends.error", "load", "", kind)
	if len(last) == 0 {
		return nil, nil, err
	}
	m := map[string]core.Engine{}
	for i := range last {
		last[i] = last[i].WithGate(u.gateOf())
		if e, ok := core.EngineOf(last[i]); ok {
			m[last[i].Name] = e
		}
	}
	return m, last, nil
}

// forgetTrace : le filet mémoire ne garde plus rien de ce projet (purge, suppression, création défaite). cat vide : toutes les catégories du projet.
func (u *userSpace) forgetTrace(backend, cat, name string) {
	same := func(t core.Trace) bool {
		return t.Backend == backend && t.Project == name && (cat == "" || t.Category == cat)
	}
	u.proj.mu.Lock()
	defer u.proj.mu.Unlock()
	for id, t := range u.proj.trFailed {
		if same(t) {
			delete(u.proj.trFailed, id)
		}
	}
	keep := u.proj.trLast[:0:0]
	for _, t := range u.proj.trLast {
		if !same(t) {
			keep = append(keep, t)
		}
	}
	u.proj.trLast = keep
}

// forgetBackendTraces : retrait d'un backend — le filet mémoire n'en garde plus aucune trace.
func (u *userSpace) forgetBackendTraces(backend string) {
	u.proj.mu.Lock()
	defer u.proj.mu.Unlock()
	for id, t := range u.proj.trFailed {
		if t.Backend == backend {
			delete(u.proj.trFailed, id)
		}
	}
	keep := u.proj.trLast[:0:0]
	for _, t := range u.proj.trLast {
		if t.Backend != backend {
			keep = append(keep, t)
		}
	}
	u.proj.trLast = keep
}

// recordTrace : range la trace d'un projet vu. Écriture en échec : l'échec est audité et la trace est gardée EN MÉMOIRE (rows la montre tant que le disque ne répond pas).
func (u *userSpace) recordTrace(t core.Trace) {
	id := core.UserProjectID(t.Backend, t.Category, t.Project)
	err := u.sp.RecordTrace(t)
	u.proj.mu.Lock()
	if err == nil {
		delete(u.proj.trFailed, id)
		u.proj.mu.Unlock()
		return
	}
	if u.proj.trFailed == nil {
		u.proj.trFailed = map[string]core.Trace{}
	}
	t.LastSeen = time.Now().UTC()
	if _, known := u.proj.trFailed[id]; known || len(u.proj.trFailed) < memFiletMax {
		u.proj.trFailed[id] = t
	}
	u.proj.mu.Unlock()
	u.traceFailed("record", t.Backend, err)
}

// loadTraces : traces de l'espace pour l'arbre. Lecture en échec : audit, dernière liste valide ; les traces dont l'écriture a échoué s'y ajoutent.
func (u *userSpace) loadTraces() []core.Trace {
	ts, err := u.sp.LoadTraces()
	u.proj.mu.Lock()
	if err != nil {
		ts = append([]core.Trace(nil), u.proj.trLast...)
	} else {
		u.proj.trLast = append([]core.Trace(nil), ts[:min(len(ts), memFiletMax)]...)
	}
	have := map[string]bool{}
	for _, t := range ts {
		have[core.UserProjectID(t.Backend, t.Category, t.Project)] = true
	}
	for id, t := range u.proj.trFailed {
		if !have[id] {
			ts = append(ts, t)
		}
	}
	u.proj.mu.Unlock()
	if err != nil {
		u.traceFailed("load", "", err)
	}
	return ts
}

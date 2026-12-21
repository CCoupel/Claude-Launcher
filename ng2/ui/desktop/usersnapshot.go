package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"claude-launcher-ng2/core"
)

// Cache de l'instantané d'un projet (v8.2.1, #398 ; contracts/companion-snapshot.md) : la carte et le détail lisaient 4 à 5 fichiers par exec compagnon toutes les 3 s ; un instantané regroupé (UN exec)
// est gardé 60 s par projet. Écriture d'un compagnon d'agent, de Réglages, ouverture ou fermeture : invalidation. Échec : le dernier instantané, marqué obsolète ; jamais lu : l'erreur.

const (
	snapFilesTTL  = 60 * time.Second
	snapNoTeamTTL = 30 * time.Second // projet sans team : pas de rescan de teams/ avant ce délai
	snapTeamTTL   = 5 * time.Second  // config de team : change à chaque démarrage ou arrêt d'un teammate (#419)
	// snapMaxStale : âge maximal du dernier instantané rendu en repli d'un échec (`stale`) ; au-delà : l'erreur, jamais un état ancien qui paraît courant.
	snapMaxStale = 5 * time.Minute
	// snapFailTTL : un échec de relecture est mémorisé (hors dernier bon instantané) : les lecteurs concurrents ne retentent pas chacun un exec quand le compagnon est HS.
	snapFailTTL  = 12 * time.Second
	snapMaxEntry = 256 // au-delà, les entrées plus vieilles que snapMaxStale sont purgées
)

type snapEntry struct {
	fm      sync.Mutex // un seul fetch à la fois pour ce projet : les lectures concurrentes attendent le résultat
	sm      sync.Mutex // état ci-dessous ; jamais tenu pendant un fetch (Invalidate ne bloque jamais)
	snap    core.ProjectSnapshot
	have    bool
	at      time.Time // fin du dernier fetch réussi
	failAt  time.Time // dernier échec de relecture (zéro : aucun)
	failErr error
	gen     uint64 // incrémenté par chaque invalidation : un fetch commencé avant n'est jamais publié
}

type snapCache struct {
	ttl   time.Duration // durée de validité (snapFilesTTL pour les fichiers, snapTeamTTL pour la team)
	fetch func(ctx context.Context, cat, proj string) (core.ProjectSnapshot, error)
	now   func() time.Time
	onInv func(cat, proj string) // appelé par Invalidate ("", "" : tous) — oublie ce qui est mémorisé hors du cache
	mu    sync.Mutex
	m     map[string]*snapEntry
}

func newSnapCache(fetch func(ctx context.Context, cat, proj string) (core.ProjectSnapshot, error), now func() time.Time) *snapCache {
	return &snapCache{ttl: snapFilesTTL, fetch: fetch, now: now, m: map[string]*snapEntry{}}
}

func (c *snapCache) entry(cat, proj string) *snapEntry {
	k := cat + "\x00" + proj
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.m[k]
	if e == nil {
		if len(c.m) >= snapMaxEntry { // projets disparus : purge des entrées trop vieilles pour servir de repli
			for kk, o := range c.m {
				o.sm.Lock()
				old := !o.have || c.now().Sub(o.at) > snapMaxStale
				o.sm.Unlock()
				if old {
					delete(c.m, kk)
				}
			}
		}
		e = &snapEntry{}
		c.m[k] = e
	}
	return e
}

// cloneSnap : copie défensive — l'appelant peut modifier les tranches rendues sans toucher au cache.
func cloneSnap(s core.ProjectSnapshot) core.ProjectSnapshot {
	s.Teammates = append([]core.Teammate(nil), s.Teammates...)
	s.Card.Files = append([]core.UserCardFile(nil), s.Card.Files...)
	if s.Team != nil {
		tc := *s.Team
		tc.Members = append([]core.TeamMember(nil), tc.Members...)
		s.Team = &tc
	}
	s.Config, s.TemplateSource, s.EnvJSON = append([]byte(nil), s.Config...), append([]byte(nil), s.TemplateSource...), append([]byte(nil), s.EnvJSON...)
	return s
}

// Get : l'instantané du projet. stale vrai : relecture en échec, dernier instantané (de moins de snapMaxStale, et postérieur à la dernière invalidation) rendu. Jamais un instantané
// antérieur à une invalidation : après une écriture, un échec rend l'erreur.
func (c *snapCache) Get(ctx context.Context, cat, proj string) (core.ProjectSnapshot, bool, error) {
	e := c.entry(cat, proj)
	e.fm.Lock()
	defer e.fm.Unlock()
	var lastErr error
	for try := 0; try < 2; try++ {
		e.sm.Lock()
		if e.have && c.now().Sub(e.at) < c.ttl {
			s := cloneSnap(e.snap)
			e.sm.Unlock()
			return s, false, nil
		}
		if !e.failAt.IsZero() && c.now().Sub(e.failAt) < snapFailTTL { // échec récent : pas de nouvelle tentative, même repli qu'à l'échec
			defer e.sm.Unlock()
			if e.have && c.now().Sub(e.at) < snapMaxStale {
				return cloneSnap(e.snap), true, nil
			}
			return core.ProjectSnapshot{}, false, e.failErr
		}
		gen := e.gen
		e.sm.Unlock()
		s, err := c.fetch(ctx, cat, proj)
		e.sm.Lock()
		if err != nil {
			defer e.sm.Unlock()
			if e.gen == gen && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) { // échec propre au compagnon seulement : l'échéance ou l'annulation d'UN appelant ne bloque pas les suivants
				e.failAt, e.failErr = c.now(), err
			}
			if e.have && e.gen == gen && c.now().Sub(e.at) < snapMaxStale {
				return cloneSnap(e.snap), true, nil
			}
			return core.ProjectSnapshot{}, false, err
		}
		if e.gen != gen { // invalidé pendant la lecture : cette lecture peut précéder l'écriture, elle n'est ni publiée ni rendue ; on relit
			e.sm.Unlock()
			lastErr = errors.New("projet modifié pendant la lecture")
			continue
		}
		e.snap, e.have, e.at = s, true, c.now()
		e.failAt, e.failErr = time.Time{}, nil
		out := cloneSnap(s)
		e.sm.Unlock()
		return out, false, nil
	}
	return core.ProjectSnapshot{}, false, lastErr
}

// Invalidate : le prochain Get relit ; l'ancien instantané n'est plus jamais rendu, même en repli. Ne bloque jamais (aucun verrou de fetch).
func (c *snapCache) Invalidate(cat, proj string) {
	if c.onInv != nil {
		c.onInv(cat, proj)
	}
	e := c.entry(cat, proj)
	e.sm.Lock()
	e.gen++
	e.have, e.snap = false, core.ProjectSnapshot{}
	e.failAt, e.failErr = time.Time{}, nil
	e.sm.Unlock()
}

// InvalidateAll : tous les projets (ouverture, fermeture, création, suppression…). Les entrées au repos sont purgées (un projet disparu n'y reste pas) ; une entrée dont une lecture est en cours est gardée
// (invalidée) : deux lectures concurrentes du même projet ne coexistent jamais (même verrou de lecture).
func (c *snapCache) InvalidateAll() {
	if c.onInv != nil {
		c.onInv("", "")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.m {
		e.sm.Lock()
		e.gen++
		e.have, e.snap = false, core.ProjectSnapshot{}
		e.failAt, e.failErr = time.Time{}, nil
		e.sm.Unlock()
		if e.fm.TryLock() { // au repos : purgée
			delete(c.m, k)
			e.fm.Unlock()
		}
	}
}

// snapCacheOf : le cache de l'instantané des projets d'UN backend de l'utilisateur.
func (u *userSpace) snapCacheOf(backend string, files func() core.ProjectFiles) *snapCache {
	u.snapMu.Lock()
	defer u.snapMu.Unlock()
	if u.snaps == nil {
		u.snaps = map[string]*snapCache{}
	}
	c := u.snaps[backend]
	if c == nil {
		c = newSnapCache(func(ctx context.Context, cat, proj string) (core.ProjectSnapshot, error) {
			return files().Snapshot(ctx, cat, proj)
		}, time.Now)
		u.snaps[backend] = c
	}
	return c
}

// snapshotOf : l'instantané d'un projet du backend (cache 60 s).
func (u *userSpace) snapshotOf(ctx context.Context, backend string, files func() core.ProjectFiles, cat, proj string) (core.ProjectSnapshot, bool, error) {
	return u.snapCacheOf(backend, files).Get(ctx, cat, proj)
}

// snapInvalidate : relecture au prochain Get — un projet (backend, cat, proj) ou tous (cat vide).
func (u *userSpace) snapInvalidate(backend, cat, proj string) {
	u.snapMu.Lock()
	cs := make([]*snapCache, 0, len(u.snaps)+len(u.teams))
	for b, c := range u.snaps {
		if backend == "" || b == backend {
			cs = append(cs, c)
		}
	}
	for b, c := range u.teams {
		if backend == "" || b == backend {
			cs = append(cs, c)
		}
	}
	u.snapMu.Unlock()
	for _, c := range cs {
		if cat == "" {
			c.InvalidateAll()
		} else {
			c.Invalidate(cat, proj)
		}
	}
}

// teamCacheOf : le cache (5 s) de la config de team des projets d'UN backend ; la config est rendue dans ProjectSnapshot.Team.
func (u *userSpace) teamCacheOf(backend string, e core.Engine) *snapCache {
	u.snapMu.Lock()
	defer u.snapMu.Unlock()
	if u.teams == nil {
		u.teams = map[string]*snapCache{}
	}
	c := u.teams[backend]
	if c == nil {
		fetch, forget := newTeamFetch(time.Now, e.FindProjectTeamNamed, func(ctx context.Context, team string) (*core.TeamConfig, error) {
			b, err := e.ReadTeamConfig(ctx, team)
			if err != nil {
				return nil, err
			}
			var tc core.TeamConfig
			if json.Unmarshal(b, &tc) != nil {
				return nil, errors.New("config de team illisible")
			}
			return &tc, nil
		})
		c = newSnapCache(fetch, time.Now)
		c.onInv = forget
		c.ttl = snapTeamTTL
		u.teams[backend] = c
	}
	return c
}

// projectTeam : la config de team d'un projet de conteneur (compagnon, cache 5 s) ; nil : aucune team ou illisible (jamais d'erreur affichée : les lignes viennent alors du registre).
func (u *userSpace) projectTeam(ctx context.Context, backend string, e core.Engine, cat, nm string) *core.TeamConfig {
	s, _, err := u.teamCacheOf(backend, e).Get(ctx, cat, nm)
	if err != nil {
		return nil
	}
	return s.Team
}

// teamBase : le registre des teammates et la version du template d'un projet de conteneur, depuis l'instantané (compagnon, cache 60 s).
func (u *userSpace) teamBase(ctx context.Context, backend string, e core.Engine, cat, nm string) ([]core.Teammate, string, bool) {
	s, stale, err := u.snapshotOf(ctx, backend, func() core.ProjectFiles { return u.filesOf(backend, e) }, cat, nm)
	if err != nil {
		return nil, "", false
	}
	return s.Teammates, s.TemplateTag(), stale
}

// decorateTeam : la fin UNIQUE de la fusion de la carte Team d'un projet de conteneur (ouvert ou non) : fichiers compagnons, lignes « démarrées d'après la team » si aucun pane n'est lisible
// (projet non ouvert, tc ≠ nil), puis en-tête (version du template, écarts). Les lignes viennent de TeamLinesFor(registre, LiveMembers(team, panes), panes, …).
func decorateTeam(lines []core.TeamLine, tm []core.Teammate, tpl string, tc *core.TeamConfig, open bool) ([]core.TeamLine, core.TeamHead) {
	comp := map[string]string{}
	for _, t := range tm {
		if t.Companion {
			comp[t.Name] = t.CompFile
		}
	}
	for i := range lines {
		if f := comp[lines[i].Agent]; f != "" {
			lines[i].CompanionFile = f
		}
	}
	if !open {
		lines = core.MarkStartedFromTeam(lines, tc)
	} else {
		lines = core.MarkStartedInProcess(lines, tc) // teammates in-process : spawnés sans pane tmux
	}
	return core.ApplyTeamHead(lines, tpl)
}

// newTeamFetch : la lecture de la team d'un projet. Le dossier de team trouvé est MÉMORISÉ par projet : les relectures suivantes lisent ce seul fichier (un exec court) au lieu de rescanner
// tout teams/ (coût que l'instantané #398 supprime) ; introuvable, changé de projet ou invalidé → nouveau scan. scan : FindProjectTeamNamed ; read : ReadTeamConfig décodé.
func newTeamFetch(now func() time.Time, scan func(ctx context.Context, cat, proj string) (*core.TeamConfig, string, error), read func(ctx context.Context, team string) (*core.TeamConfig, error)) (fetch func(ctx context.Context, cat, proj string) (core.ProjectSnapshot, error), forget func(cat, proj string)) {
	var mu sync.Mutex
	names := map[string]string{}
	none := map[string]time.Time{} // projets sans team : pas de rescan avant snapNoTeamTTL (un changement de panes ou une invalidation l'oublie)
	key := func(cat, proj string) string { return cat + "/" + proj }
	fetch = func(ctx context.Context, cat, proj string) (core.ProjectSnapshot, error) {
		mu.Lock()
		team := names[key(cat, proj)]
		nt, noTeam := none[key(cat, proj)]
		mu.Unlock()
		if noTeam && now().Sub(nt) < snapNoTeamTTL {
			return core.ProjectSnapshot{}, nil
		}
		if team != "" {
			if tc, err := read(ctx, team); err == nil && tc.LeaderCwd() == core.UserProjectDir(cat, proj) {
				return core.ProjectSnapshot{Team: tc}, nil
			}
			mu.Lock()
			delete(names, key(cat, proj))
			mu.Unlock()
		}
		tc, found, err := scan(ctx, cat, proj)
		if err == nil && found == "" {
			mu.Lock()
			if len(none) >= snapMaxEntry {
				none = map[string]time.Time{}
			}
			none[key(cat, proj)] = now()
			mu.Unlock()
		}
		if err == nil && found != "" {
			mu.Lock()
			delete(none, key(cat, proj))
			if len(names) >= snapMaxEntry {
				names = map[string]string{}
			}
			names[key(cat, proj)] = found
			mu.Unlock()
		}
		return core.ProjectSnapshot{Team: tc}, err
	}
	forget = func(cat, proj string) {
		mu.Lock()
		defer mu.Unlock()
		if cat == "" && proj == "" {
			names, none = map[string]string{}, map[string]time.Time{}
			return
		}
		delete(names, key(cat, proj))
		delete(none, key(cat, proj))
	}
	return fetch, forget
}

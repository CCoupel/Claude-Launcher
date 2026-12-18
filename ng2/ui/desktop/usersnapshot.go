package desktop

import (
	"context"
	"errors"
	"sync"
	"time"

	"claude-launcher-ng2/core"
)

// Cache de l'instantané d'un projet (v8.2.1, #398 ; contracts/companion-snapshot.md) : la carte et le détail lisaient 4 à 5 fichiers par exec compagnon toutes les 3 s ; un instantané regroupé (UN exec)
// est gardé 60 s par projet. Écriture d'un compagnon d'agent, de Réglages, ouverture ou fermeture : invalidation. Échec : le dernier instantané, marqué obsolète ; jamais lu : l'erreur.

const (
	snapFilesTTL = 60 * time.Second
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
	fetch func(ctx context.Context, cat, proj string) (core.ProjectSnapshot, error)
	now   func() time.Time
	mu    sync.Mutex
	m     map[string]*snapEntry
}

func newSnapCache(fetch func(ctx context.Context, cat, proj string) (core.ProjectSnapshot, error), now func() time.Time) *snapCache {
	return &snapCache{fetch: fetch, now: now, m: map[string]*snapEntry{}}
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
		if e.have && c.now().Sub(e.at) < snapFilesTTL {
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
			if e.gen == gen {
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
	e := c.entry(cat, proj)
	e.sm.Lock()
	e.gen++
	e.have, e.snap = false, core.ProjectSnapshot{}
	e.failAt, e.failErr = time.Time{}, nil
	e.sm.Unlock()
}

// InvalidateAll : tous les projets (ouverture, fermeture, création, suppression…) ; les entrées sont purgées (un projet disparu n'y reste pas).
func (c *snapCache) InvalidateAll() {
	c.mu.Lock()
	old := c.m
	c.m = map[string]*snapEntry{}
	c.mu.Unlock()
	for _, e := range old {
		e.sm.Lock()
		e.gen++
		e.have, e.snap = false, core.ProjectSnapshot{}
		e.failAt, e.failErr = time.Time{}, nil
		e.sm.Unlock()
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
	cs := make([]*snapCache, 0, len(u.snaps))
	for b, c := range u.snaps {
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

package desktop

import (
	"context"
	"sync"
	"time"

	"claude-launcher-ng2/core"
)

// Cache de l'instantané d'un projet (v8.2.1, #398 ; contracts/companion-snapshot.md) : la carte et le détail lisaient 4 à 5 fichiers par exec compagnon toutes les 3 s ; un instantané regroupé (UN exec)
// est gardé 60 s par projet. Écriture d'un compagnon d'agent, de Réglages, ouverture ou fermeture : invalidation. Échec : le dernier instantané, marqué obsolète ; jamais lu : l'erreur.

const snapFilesTTL = 60 * time.Second

type snapEntry struct {
	mu   sync.Mutex // un seul fetch à la fois pour ce projet : les lectures concurrentes attendent le résultat
	snap core.ProjectSnapshot
	have bool
	at   time.Time // zéro : invalidé (le dernier instantané reste le repli d'un échec)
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
		e = &snapEntry{}
		c.m[k] = e
	}
	return e
}

// Get : l'instantané du projet (stale vrai : relecture en échec, dernier instantané rendu).
func (c *snapCache) Get(ctx context.Context, cat, proj string) (core.ProjectSnapshot, bool, error) {
	e := c.entry(cat, proj)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.have && !e.at.IsZero() && c.now().Sub(e.at) < snapFilesTTL {
		return e.snap, false, nil
	}
	s, err := c.fetch(ctx, cat, proj)
	if err != nil {
		if e.have {
			return e.snap, true, nil
		}
		return core.ProjectSnapshot{}, false, err
	}
	e.snap, e.have, e.at = s, true, c.now()
	return s, false, nil
}

// Invalidate : le prochain Get relit.
func (c *snapCache) Invalidate(cat, proj string) {
	e := c.entry(cat, proj)
	e.mu.Lock()
	e.at = time.Time{}
	e.mu.Unlock()
}

// InvalidateAll : tous les projets (ouverture, fermeture, création, suppression…).
func (c *snapCache) InvalidateAll() {
	c.mu.Lock()
	es := make([]*snapEntry, 0, len(c.m))
	for _, e := range c.m {
		es = append(es, e)
	}
	c.mu.Unlock()
	for _, e := range es {
		e.mu.Lock()
		e.at = time.Time{}
		e.mu.Unlock()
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

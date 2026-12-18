package desktop

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// v8.2.1 LOT-2.1 (#398) — cache de l'instantané par projet. API ATTENDUE (adaptateur cache821, à ajuster ICI seulement) : voir _work/handoff/test-writer-lot2-1-api.md
//
//	newSnapCache(fetch func(ctx, cat, proj string) (core.ProjectSnapshot, error), now func() time.Time) *snapCache
//	(*snapCache).Get(ctx, cat, proj) (snap core.ProjectSnapshot, stale bool, err error)
//	(*snapCache).Invalidate(cat, proj)
//
// TTL fichiers 60 s (snapFilesTTL) ; horloge injectée : aucun sommeil.

type clock821 struct{ t time.Time }

func (c *clock821) now() time.Time          { return c.t }
func (c *clock821) advance(d time.Duration) { c.t = c.t.Add(d) }

func cache821(fetch func(ctx context.Context, cat, proj string) (core.ProjectSnapshot, error), c *clock821) (get func(cat, proj string) (core.ProjectSnapshot, bool, error), inv func(cat, proj string)) {
	sc := newSnapCache(fetch, c.now)
	return func(cat, proj string) (core.ProjectSnapshot, bool, error) {
		return sc.Get(context.Background(), cat, proj)
	}, sc.Invalidate
}

func TestV821CacheUnExecParTTL398(t *testing.T) {
	var n atomic.Int32
	c := &clock821{time.Unix(1_800_000_000, 0)}
	get, _ := cache821(func(context.Context, string, string) (core.ProjectSnapshot, error) {
		n.Add(1)
		return core.ProjectSnapshot{Config: []byte("x")}, nil
	}, c)
	// un détail rafraîchi toutes les 3 s pendant 59 s : UN seul exec
	for i := 0; i < 20; i++ {
		if _, stale, err := get("perso", "p"); err != nil || stale {
			t.Fatalf("lecture %d : stale=%v err=%v", i, stale, err)
		}
		c.advance(3 * time.Second)
	}
	if n.Load() != 1 {
		t.Fatalf("%d exec en 60 s (1 attendu)", n.Load())
	}
	c.advance(2 * time.Second) // > 60 s : nouvelle lecture
	get("perso", "p")
	if n.Load() != 2 {
		t.Errorf("après le TTL : %d exec (2 attendus)", n.Load())
	}
	// un autre projet a son propre cache
	get("perso", "autre")
	if n.Load() != 3 {
		t.Errorf("autre projet : %d exec (3 attendus)", n.Load())
	}
}

func TestV821CacheInvalidation398(t *testing.T) {
	var n atomic.Int32
	c := &clock821{time.Unix(1_800_000_000, 0)}
	get, inv := cache821(func(context.Context, string, string) (core.ProjectSnapshot, error) {
		n.Add(1)
		return core.ProjectSnapshot{}, nil
	}, c)
	get("perso", "p")
	get("perso", "autre")
	inv("perso", "p") // écriture d'un compagnon d'agent, de Réglages, fermeture ou réouverture
	get("perso", "p")
	get("perso", "autre")
	if n.Load() != 3 {
		t.Errorf("%d exec : invalidation de p seulement (3 attendus)", n.Load())
	}
}

func TestV821CacheEchecDernierInstantaneObsolete398(t *testing.T) {
	var fail atomic.Bool
	c := &clock821{time.Unix(1_800_000_000, 0)}
	get, _ := cache821(func(context.Context, string, string) (core.ProjectSnapshot, error) {
		if fail.Load() {
			return core.ProjectSnapshot{}, errors.New("compagnon indisponible")
		}
		return core.ProjectSnapshot{Config: []byte("v1")}, nil
	}, c)
	if _, _, err := get("perso", "p"); err != nil {
		t.Fatal(err)
	}
	fail.Store(true)
	c.advance(61 * time.Second)
	s, stale, err := get("perso", "p")
	if err != nil || !stale || string(s.Config) != "v1" {
		t.Fatalf("échec : (%q, stale=%v, %v), dernier instantané marqué obsolète attendu", s.Config, stale, err)
	}
	// jamais lu et en échec : l'erreur, pas un instantané vide
	if _, _, err := get("perso", "neuf"); err == nil {
		t.Error("aucun instantané et échec : erreur attendue")
	}
}

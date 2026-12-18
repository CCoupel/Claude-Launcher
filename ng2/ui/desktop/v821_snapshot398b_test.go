package desktop

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// v8.2.1 LOT-2.1 (revue) — le cache ne ressert jamais un état faux : âge maximal du repli, jamais un instantané antérieur à une écriture, Invalidate non bloquant, purge, copies.

func newCache398(fetch func(ctx context.Context, cat, proj string) (core.ProjectSnapshot, error)) (*snapCache, *clock821) {
	c := &clock821{time.Unix(1_800_000_000, 0)}
	return newSnapCache(fetch, c.now), c
}

func TestV821CacheRepliAgeMax398(t *testing.T) {
	var fail atomic.Bool
	sc, clk := newCache398(func(context.Context, string, string) (core.ProjectSnapshot, error) {
		if fail.Load() {
			return core.ProjectSnapshot{}, errors.New("compagnon HS")
		}
		return core.ProjectSnapshot{Config: []byte("v1")}, nil
	})
	ctx := context.Background()
	if _, _, err := sc.Get(ctx, "c", "p"); err != nil {
		t.Fatal(err)
	}
	fail.Store(true)
	clk.advance(snapMaxStale - time.Second)
	if s, stale, err := sc.Get(ctx, "c", "p"); err != nil || !stale || string(s.Config) != "v1" {
		t.Fatalf("repli sous l'âge max : (%q, %v, %v)", s.Config, stale, err)
	}
	clk.advance(2 * time.Second)
	if _, _, err := sc.Get(ctx, "c", "p"); err == nil {
		t.Fatal("au-delà de l'âge max : l'erreur est attendue, pas l'ancien état")
	}
}

func TestV821CacheJamaisAvantEcriture398(t *testing.T) {
	var fail atomic.Bool
	sc, _ := newCache398(func(context.Context, string, string) (core.ProjectSnapshot, error) {
		if fail.Load() {
			return core.ProjectSnapshot{}, errors.New("compagnon HS")
		}
		return core.ProjectSnapshot{Config: []byte("avant")}, nil
	})
	ctx := context.Background()
	sc.Get(ctx, "c", "p")
	sc.Invalidate("c", "p") // écriture de Réglages
	fail.Store(true)
	if s, stale, err := sc.Get(ctx, "c", "p"); err == nil {
		t.Fatalf("instantané antérieur à l'écriture resservi : (%q, stale=%v)", s.Config, stale)
	}
	sc.Get(ctx, "c", "q")
	fail.Store(false)
	sc.Get(ctx, "c", "q")
	sc.InvalidateAll()
	fail.Store(true)
	if _, _, err := sc.Get(ctx, "c", "q"); err == nil {
		t.Fatal("InvalidateAll : ancien instantané resservi")
	}
}

func TestV821CacheInvalidateNeBloquePas398(t *testing.T) {
	var calls atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	sc, _ := newCache398(func(context.Context, string, string) (core.ProjectSnapshot, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-release // lecture lente (jusqu'à 20 s en vrai)
			return core.ProjectSnapshot{Config: []byte("avant-ecriture")}, nil
		}
		return core.ProjectSnapshot{Config: []byte("apres-ecriture")}, nil
	})
	res := make(chan string, 1)
	go func() {
		s, _, _ := sc.Get(context.Background(), "c", "p")
		res <- string(s.Config)
	}()
	<-started
	done := make(chan struct{})
	go func() { sc.Invalidate("c", "p"); sc.InvalidateAll(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Invalidate bloqué par un fetch lent")
	}
	close(release)
	select {
	case got := <-res:
		if got != "apres-ecriture" {
			t.Errorf("le fetch commencé avant l'écriture est rendu ou publié : %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Get ne termine pas")
	}
	if s, _, err := sc.Get(context.Background(), "c", "p"); err != nil || string(s.Config) == "avant-ecriture" {
		t.Errorf("l'ancien fetch a été publié : (%q, %v)", s.Config, err)
	}
}

func TestV821CachePurgeInvalidateAll398(t *testing.T) {
	sc, _ := newCache398(func(context.Context, string, string) (core.ProjectSnapshot, error) {
		return core.ProjectSnapshot{}, nil
	})
	for _, p := range []string{"a", "b", "c"} {
		sc.Get(context.Background(), "x", p)
	}
	sc.InvalidateAll()
	sc.mu.Lock()
	n := len(sc.m)
	sc.mu.Unlock()
	if n != 0 {
		t.Errorf("%d entrée(s) gardée(s) après InvalidateAll (projets fermés ou supprimés)", n)
	}
}

func TestV821CacheCopieDefensive398(t *testing.T) {
	sc, _ := newCache398(func(context.Context, string, string) (core.ProjectSnapshot, error) {
		return core.ProjectSnapshot{Config: []byte("conf"), Teammates: []core.Teammate{{Name: "qa"}}, Card: core.UserCard{Files: []core.UserCardFile{{Name: "f"}}}}, nil
	})
	a, _, _ := sc.Get(context.Background(), "c", "p")
	a.Config[0], a.Teammates[0].Name, a.Card.Files[0].Name = 'X', "pirate", "pirate"
	b, _, _ := sc.Get(context.Background(), "c", "p")
	if string(b.Config) != "conf" || b.Teammates[0].Name != "qa" || b.Card.Files[0].Name != "f" {
		t.Errorf("le cache a été modifié par l'appelant : %+v", b)
	}
}

// Un échec de relecture est mémorisé : N lectures concurrentes d'un compagnon HS = UNE tentative d'exec par fenêtre ; ensuite, nouvelle tentative ; une invalidation l'efface.
func TestV821CacheEchecMemoriseUneTentative398(t *testing.T) {
	var calls atomic.Int32
	var fail atomic.Bool
	fail.Store(true)
	sc, clk := newCache398(func(context.Context, string, string) (core.ProjectSnapshot, error) {
		calls.Add(1)
		time.Sleep(20 * time.Millisecond) // lecture lente : les autres lecteurs attendent le verrou
		if fail.Load() {
			return core.ProjectSnapshot{}, errors.New("compagnon HS")
		}
		return core.ProjectSnapshot{Config: []byte("ok")}, nil
	})
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := sc.Get(context.Background(), "c", "p"); err == nil {
				t.Error("erreur attendue")
			}
		}()
	}
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Fatalf("%d tentatives d'exec pour 12 lectures concurrentes (1 attendue)", n)
	}
	clk.advance(snapFailTTL - time.Second)
	sc.Get(context.Background(), "c", "p")
	if calls.Load() != 1 {
		t.Error("nouvelle tentative avant la fin de la fenêtre d'échec")
	}
	clk.advance(2 * time.Second)
	fail.Store(false)
	if s, _, err := sc.Get(context.Background(), "c", "p"); err != nil || string(s.Config) != "ok" || calls.Load() != 2 {
		t.Errorf("après la fenêtre : (%q, %v), %d tentatives (2 attendues)", s.Config, err, calls.Load())
	}
	// une invalidation efface l'échec mémorisé
	fail.Store(true)
	sc.Invalidate("c", "p")
	sc.Get(context.Background(), "c", "p")
	fail.Store(false)
	sc.Invalidate("c", "p")
	if _, _, err := sc.Get(context.Background(), "c", "p"); err != nil {
		t.Errorf("invalidation : l'échec mémorisé aurait dû être effacé : %v", err)
	}
}

// Une échéance ou une annulation d'UN appelant n'est pas un échec du compagnon : rien n'est mémorisé, le suivant retente.
func TestV821CacheEcheanceNonMemorisee398(t *testing.T) {
	var calls atomic.Int32
	sc, _ := newCache398(func(ctx context.Context, _, _ string) (core.ProjectSnapshot, error) {
		if calls.Add(1) == 1 {
			return core.ProjectSnapshot{}, context.DeadlineExceeded
		}
		return core.ProjectSnapshot{Config: []byte("ok")}, nil
	})
	if _, _, err := sc.Get(context.Background(), "c", "p"); err == nil {
		t.Fatal("erreur attendue")
	}
	if s, _, err := sc.Get(context.Background(), "c", "p"); err != nil || string(s.Config) != "ok" || calls.Load() != 2 {
		t.Errorf("l'échéance a été mémorisée : (%q, %v), %d tentatives", s.Config, err, calls.Load())
	}
}

// InvalidateAll pendant une lecture lente : la lecture suivante du même projet attend la première (jamais deux lectures concurrentes).
func TestV821CacheInvalidateAllUneSeuleLecture398(t *testing.T) {
	var cur, peak atomic.Int32
	enter := make(chan struct{}, 4)
	release := make(chan struct{})
	sc, _ := newCache398(func(context.Context, string, string) (core.ProjectSnapshot, error) {
		n := cur.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		enter <- struct{}{}
		<-release
		cur.Add(-1)
		return core.ProjectSnapshot{Config: []byte("x")}, nil
	})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); sc.Get(context.Background(), "c", "p") }()
	<-enter // la première lecture est en cours
	sc.InvalidateAll()
	wg.Add(1)
	go func() { defer wg.Done(); sc.Get(context.Background(), "c", "p") }()
	select {
	case <-enter:
		t.Fatal("deux lectures concurrentes du même projet après InvalidateAll")
	case <-time.After(150 * time.Millisecond): // attente d'absence d'évènement, bornée
	}
	close(release)
	wg.Wait()
	if peak.Load() != 1 {
		t.Errorf("%d lectures simultanées", peak.Load())
	}
}

// Le cache de team a une validité de 5 s (horloge injectée) : relue après, pas avant ; une invalidation force la relecture.
func TestV821CacheTeamTTL5s419(t *testing.T) {
	var calls atomic.Int32
	sc, clk := newCache398(func(context.Context, string, string) (core.ProjectSnapshot, error) {
		calls.Add(1)
		return core.ProjectSnapshot{Team: &core.TeamConfig{}}, nil
	})
	sc.ttl = snapTeamTTL
	sc.Get(context.Background(), "c", "p")
	clk.advance(4 * time.Second)
	sc.Get(context.Background(), "c", "p")
	if calls.Load() != 1 {
		t.Fatalf("relue avant 5 s : %d", calls.Load())
	}
	clk.advance(2 * time.Second)
	sc.Get(context.Background(), "c", "p")
	if calls.Load() != 2 {
		t.Fatalf("pas relue après 5 s : %d", calls.Load())
	}
	sc.Invalidate("c", "p")
	sc.Get(context.Background(), "c", "p")
	if calls.Load() != 3 {
		t.Errorf("invalidation sans relecture : %d", calls.Load())
	}
}

// Le dossier de team trouvé est mémorisé par projet : N rafraîchissements = 1 scan ; invalidation → nouveau scan ; projet sans team : pas de rescan avant le délai.
func TestV821TeamMemoriseUnSeulScan419(t *testing.T) {
	var scans, reads atomic.Int32
	dir := core.UserProjectDir("c", "p")
	tc := &core.TeamConfig{Members: []core.TeamMember{{Name: "team-lead", Cwd: dir}}}
	clk := &clock821{time.Unix(1_800_000_000, 0)}
	fetch, forget := newTeamFetch(clk.now, func(context.Context, string, string) (*core.TeamConfig, string, error) {
		scans.Add(1)
		return tc, "equipe", nil
	}, func(context.Context, string) (*core.TeamConfig, error) { reads.Add(1); return tc, nil })
	sc := newSnapCache(fetch, clk.now)
	sc.ttl, sc.onInv = snapTeamTTL, forget
	for i := 0; i < 6; i++ {
		if s, _, err := sc.Get(context.Background(), "c", "p"); err != nil || s.Team == nil {
			t.Fatalf("lecture %d : %v", i, err)
		}
		clk.advance(snapTeamTTL + time.Second) // le cache de team expire : relecture
	}
	if scans.Load() != 1 || reads.Load() != 5 {
		t.Fatalf("%d scans (1 attendu), %d lectures de la team mémorisée (5 attendues)", scans.Load(), reads.Load())
	}
	sc.Invalidate("c", "p")
	sc.Get(context.Background(), "c", "p")
	if scans.Load() != 2 {
		t.Errorf("invalidation sans nouveau scan : %d", scans.Load())
	}
	// sans team : un seul scan pendant le délai
	var n2 atomic.Int32
	fetch2, forget2 := newTeamFetch(clk.now, func(context.Context, string, string) (*core.TeamConfig, string, error) {
		n2.Add(1)
		return nil, "", nil
	},
		func(context.Context, string) (*core.TeamConfig, error) { return nil, errors.New("absente") })
	sc2 := newSnapCache(fetch2, clk.now)
	sc2.ttl, sc2.onInv = snapTeamTTL, forget2
	for i := 0; i < 4; i++ {
		sc2.Get(context.Background(), "c", "q")
		clk.advance(snapTeamTTL + time.Second)
	}
	if n2.Load() != 1 {
		t.Errorf("projet sans team : %d scans en %d s (1 attendu)", n2.Load(), 4*int(snapTeamTTL/time.Second+1))
	}
}

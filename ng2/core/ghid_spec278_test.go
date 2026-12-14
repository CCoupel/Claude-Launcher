package core

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// #278 (v8.1.0, test-writer) — résolution d'un login NON LISTÉ sous inscription ouverte (revue LOT-1.1, mineur à traiter avant
// l'ouverture) : appel GitHub avec le jeton de connexion, limiteur global des appels non authentifiés, aucune trace sur le volume,
// mémoire et table des échecs bornées. Écrits depuis la revue (_work/reports/code-review-lot1.1.md) et accounts.md §4 ; l'API de
// test suit les noms de ghid.go (ResolveUIDTransient, ghidGlobalMax, ghidRetryAt). API GitHub factice, horloge figée, aucun réseau.

type gh278 struct {
	hits   atomic.Int64
	mu     sync.Mutex
	auth   []string
	status int              // 0 : 200
	ids    map[string]int64 // identifiant stable par login
	nextID atomic.Int64
}

func gh278Start(t *testing.T) *gh278 {
	t.Helper()
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	g := &gh278{ids: map[string]int64{}}
	g.nextID.Store(500000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.hits.Add(1)
		g.mu.Lock()
		g.auth = append(g.auth, r.Header.Get("Authorization"))
		st := g.status
		g.mu.Unlock()
		if st != 0 {
			http.Error(w, "boom", st)
			return
		}
		login := strings.TrimPrefix(r.URL.Path, "/")
		g.mu.Lock()
		id, ok := g.ids[login]
		if !ok {
			id = g.nextID.Add(1)
			g.ids[login] = id
		}
		g.mu.Unlock()
		fmt.Fprintf(w, `{"id":%d,"login":%q}`, id, login)
	}))
	t.Cleanup(srv.Close)
	old := GithubUsersURL
	GithubUsersURL = srv.URL + "/"
	t.Cleanup(func() { GithubUsersURL = old })
	// horloge figée dans une minute neuve (fenêtre du limiteur global réinitialisée), tables de mémoire vidées
	base := time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(time.Now().UnixNano()%1_000_000) * time.Hour)
	prev := ghidNow.Set(func() time.Time { return base })
	t.Cleanup(func() { ghidNow.Set(prev) })
	ghidMu.Lock()
	ghidRetryAt = map[string]time.Time{}
	ghidMu.Unlock()
	ghidTr.Lock()
	ghidTr.m = map[string]ghidTrEntry{}
	ghidTr.Unlock()
	return g
}

func (g *gh278) lastAuth() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.auth) == 0 {
		return "<aucun appel>"
	}
	return g.auth[len(g.auth)-1]
}

// Aucune trace sur le volume : un login non listé résolu n'entre pas dans users/index.json ; deuxième appel servi sans l'API.
func TestGhID278TransientLeavesNoTraceOnDisk(t *testing.T) {
	g := gh278Start(t)
	uid, err := ResolveUIDTransient("tr-alice", "")
	if err != nil || !strings.HasPrefix(uid, "github-") {
		t.Fatalf("%q %v", uid, err)
	}
	if b, err := os.ReadFile(UserIndexPath()); err == nil && strings.Contains(string(b), "tr-alice") {
		t.Errorf("login non listé écrit dans users/index.json : %s", b)
	}
	if uid2, err := ResolveUIDTransient("TR-Alice", ""); err != nil || uid2 != uid {
		t.Errorf("second appel : %q %v", uid2, err)
	}
	if g.hits.Load() != 1 {
		t.Errorf("%d appels API pour 2 résolutions du même login", g.hits.Load())
	}
	// devenu actif : la résolution persistante (ResolveUID) écrit l'index et rend le même identifiant
	if p, err := ResolveUID("tr-alice"); err != nil || p != uid {
		t.Errorf("ResolveUID après coup : %q %v (attendu %q)", p, err, uid)
	}
}

// Le jeton de connexion est utilisé pour l'appel (quota propre au compte) ; sans jeton, aucun en-tête d'autorisation.
func TestGhID278TransientUsesLoginToken(t *testing.T) {
	g := gh278Start(t)
	if _, err := ResolveUIDTransient("tr-bob", "gho_jeton-de-test"); err != nil {
		t.Fatal(err)
	}
	if got := g.lastAuth(); got != "Bearer gho_jeton-de-test" {
		t.Errorf("Authorization = %q", got)
	}
	if _, err := ResolveUIDTransient("tr-carl", ""); err != nil {
		t.Fatal(err)
	}
	if got := g.lastAuth(); got != "" {
		t.Errorf("sans jeton, Authorization = %q", got)
	}
}

// Limiteur global : 100 comptes distincts sans jeton dans la même minute → au plus ghidGlobalMax appels API, les autres refusés
// proprement (ErrLoginUnresolved) ; avec jeton, pas de plafond global (quota par compte).
func TestGhID278GlobalLimiterForAnonymousCalls(t *testing.T) {
	g := gh278Start(t)
	max := ghidGlobalMax.Get()
	var refused int
	for i := 0; i < 100; i++ {
		if _, err := ResolveUIDTransient(fmt.Sprintf("an-%03d", i), ""); err != nil {
			if !errors.Is(err, ErrLoginUnresolved) {
				t.Fatalf("erreur inattendue : %v", err)
			}
			refused++
		}
	}
	if g.hits.Load() > int64(max) {
		t.Errorf("%d appels API anonymes dans la minute, plafond %d", g.hits.Load(), max)
	}
	if refused != 100-max {
		t.Errorf("%d refus, %d attendus", refused, 100-max)
	}
	before := g.hits.Load()
	for i := 0; i < 30; i++ {
		if _, err := ResolveUIDTransient(fmt.Sprintf("tk-%03d", i), "gho_x"); err != nil {
			t.Fatalf("appel avec jeton refusé par le limiteur global : %v", err)
		}
	}
	if g.hits.Load()-before != 30 {
		t.Errorf("appels avec jeton : %d, 30 attendus", g.hits.Load()-before)
	}
}

// Nouvelle minute : le limiteur se renouvelle (horloge avancée, sans attente).
func TestGhID278GlobalLimiterRenewsEachMinute(t *testing.T) {
	g := gh278Start(t)
	now := ghidNow.Get()()
	max := ghidGlobalMax.Get()
	for i := 0; i < max+5; i++ {
		ResolveUIDTransient(fmt.Sprintf("mn-%03d", i), "")
	}
	if g.hits.Load() != int64(max) {
		t.Fatalf("première minute : %d appels, %d attendus", g.hits.Load(), max)
	}
	ghidNow.Set(func() time.Time { return now.Add(61 * time.Second) })
	if _, err := ResolveUIDTransient("mn-next", ""); err != nil {
		t.Errorf("minute suivante : %v", err)
	}
}

// Un échec de l'API n'est pas retenté avant ghidRetry (pas de rafale sur GitHub), sans erreur de forme inattendue.
func TestGhID278FailureNotRetriedImmediately(t *testing.T) {
	g := gh278Start(t)
	g.mu.Lock()
	g.status = 500
	g.mu.Unlock()
	for i := 0; i < 5; i++ {
		_, err := ResolveUIDTransient("tr-fail", "gho_x")
		if !errors.Is(err, ErrLoginUnresolved) {
			t.Fatalf("essai %d : %v", i, err)
		}
	}
	if g.hits.Load() != 1 {
		t.Errorf("%d appels pour 5 essais dans la fenêtre de retry, 1 attendu", g.hits.Load())
	}
}

// Mémoire bornée : table des échecs (ghidRetryAt) et mémoire des logins résolus plafonnées, quel que soit le nombre de logins.
func TestGhID278TablesAreBounded(t *testing.T) {
	g := gh278Start(t)
	g.mu.Lock()
	g.status = 500
	g.mu.Unlock()
	for i := 0; i < 2500; i++ {
		ResolveUIDTransient(fmt.Sprintf("fl-%05d", i), "gho_x")
	}
	ghidMu.Lock()
	n := len(ghidRetryAt)
	ghidMu.Unlock()
	if n > ghidRetryMax {
		t.Errorf("ghidRetryAt = %d entrées après 2500 échecs, plafond %d", n, ghidRetryMax)
	}
	g.mu.Lock()
	g.status = 0
	g.mu.Unlock()
	for i := 0; i < 1500; i++ {
		if _, err := ResolveUIDTransient(fmt.Sprintf("ok-%05d", i), "gho_x"); err != nil {
			t.Fatal(err)
		}
	}
	ghidTr.Lock()
	m := len(ghidTr.m)
	ghidTr.Unlock()
	if m > ghidTransientMax {
		t.Errorf("mémoire transitoire = %d logins, plafond %d", m, ghidTransientMax)
	}
	if b, err := os.ReadFile(UserIndexPath()); err == nil && strings.Contains(string(b), "ok-0000") {
		t.Error("logins non listés écrits dans users/index.json")
	}
}

// Appels concurrents d'un même login non listé : un seul appel API.
func TestGhID278SingleFlightPerLogin(t *testing.T) {
	g := gh278Start(t)
	var wg sync.WaitGroup
	uids := make(chan string, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			u, _ := ResolveUIDTransient("tr-same", "gho_x")
			uids <- u
		}()
	}
	wg.Wait()
	close(uids)
	first := ""
	for u := range uids {
		if u == "" {
			continue
		}
		if first == "" {
			first = u
		} else if u != first {
			t.Errorf("identifiants différents : %q et %q", first, u)
		}
	}
	if g.hits.Load() != 1 {
		t.Errorf("%d appels API pour 20 résolutions concurrentes", g.hits.Load())
	}
}

// Logins invalides : refusés sans appel.
func TestGhID278InvalidLoginsNoCall(t *testing.T) {
	g := gh278Start(t)
	for _, bad := range []string{"", "..", "a/b", "a b", "-x", strings.Repeat("a", 40)} {
		if uid, err := ResolveUIDTransient(bad, "gho_x"); err == nil || uid != "" {
			t.Errorf("%q accepté : %q", bad, uid)
		}
	}
	if g.hits.Load() != 0 {
		t.Errorf("%d appels API", g.hits.Load())
	}
}

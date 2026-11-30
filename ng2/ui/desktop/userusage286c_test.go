package desktop

// LOT-4 (#286), D5 — consommation PAR UTILISATEUR lue par le launcher (contracts/user-backends.md §4) : cache en mémoire, un seul lecteur, recul 429 (5 à 30 min),
// lecture lancée avec un ancien jeton ignorée, bandeaux « refusé » et « 11 mois », canaris, plafond des dépôts. Complète userusage286_dev_test.go (dev-backend).

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

type usageSrv286 struct {
	code    atomic.Int32
	retry   atomic.Value // string
	hits    atomic.Int32
	gate    chan struct{} // non nil : chaque requête attend sa fermeture
	mu      sync.Mutex
	tokens  []string
	started chan struct{}
}

func newUsageSrv286(t *testing.T) *usageSrv286 {
	t.Helper()
	s := &usageSrv286{started: make(chan struct{}, 64)}
	s.code.Store(200)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.hits.Add(1)
		s.mu.Lock()
		s.tokens = append(s.tokens, r.Header.Get("Authorization"))
		g := s.gate
		s.mu.Unlock()
		select {
		case s.started <- struct{}{}:
		default:
		}
		if g != nil {
			<-g
		}
		if c := int(s.code.Load()); c != 200 {
			if rt, _ := s.retry.Load().(string); rt != "" {
				w.Header().Set("Retry-After", rt)
			}
			w.WriteHeader(c)
			return
		}
		_, _ = w.Write([]byte(`{"limits":[{"kind":"session","percent":42,"severity":"ok"}]}`))
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(core.SetClaudeUsageURLForTest(srv.URL))
	return s
}

func (s *usageSrv286) tokenSeen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.tokens...)
}

// usageSpace286 : espace d'utilisateur isolé (sans projet, sans backend), jeton du coffre déposé si tok != "".
func usageSpace286(t *testing.T, tok string) *userSpace {
	t.Helper()
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	t.Setenv("CL_CACHE_DIR", t.TempDir())
	sp, err := core.UserSpace("github-286")
	if err != nil {
		t.Fatal(err)
	}
	if err := sp.Ensure(); err != nil {
		t.Fatal(err)
	}
	if tok != "" {
		claudeVault286(t, "github-286", tok)
	}
	return &userSpace{sp: sp, login: "alice"}
}

func fill286(u *userSpace) Snapshot { var s Snapshot; u.fillUserUsage(&s); return s }

func waitUsage286(t *testing.T, u *userSpace, ok func(Snapshot) bool) Snapshot {
	t.Helper()
	var s Snapshot
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if s = fill286(u); ok(s) {
			return s
		}
	}
	t.Fatalf("état non atteint : %+v", s)
	return s
}

// Sans AUCUN projet ni conteneur : la consommation de l'utilisateur est lue et affichée ; elle reste affichée (cache) tant que la lecture suivante n'a pas abouti.
func TestUserUsage286cNoProjectCached(t *testing.T) {
	defer userUsageEvery.set(30 * time.Millisecond)()
	srv := newUsageSrv286(t)
	u := usageSpace286(t, claudeCanary286)
	s := waitUsage286(t, u, func(s Snapshot) bool { return len(s.Usage) > 0 })
	if s.Login != "" || s.LoginBad {
		t.Errorf("connexion = %q/%v avec un jeton valide", s.Login, s.LoginBad)
	}
	if tk := srv.tokenSeen(); len(tk) == 0 || tk[0] != "Bearer "+claudeCanary286 {
		t.Errorf("jeton présenté = %v", tk)
	}
	// le point de consommation tombe en panne : les derniers taux restent affichés, avec la mention de péremption
	srv.code.Store(500)
	time.Sleep(200 * time.Millisecond)
	s = waitUsage286(t, u, func(s Snapshot) bool { return len(s.Usage) > 0 && s.Stale != "" })
	if len(s.Usage) == 0 {
		t.Errorf("taux perdus après une erreur : %+v", s)
	}
}

// UN SEUL lecteur : des états demandés en parallèle pendant une lecture en cours ne déclenchent qu'UN appel.
func TestUserUsage286cSingleReader(t *testing.T) {
	defer userUsageEvery.set(10 * time.Millisecond)()
	srv := newUsageSrv286(t)
	srv.gate = make(chan struct{})
	u := usageSpace286(t, claudeCanary286)
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); fill286(u) }()
	}
	wg.Wait()
	select {
	case <-srv.started:
	case <-time.After(5 * time.Second):
		t.Fatal("aucune lecture lancée")
	}
	time.Sleep(150 * time.Millisecond)
	for i := 0; i < 30; i++ {
		fill286(u)
	}
	if n := srv.hits.Load(); n != 1 {
		t.Errorf("%d lectures simultanées, attendu 1", n)
	}
	close(srv.gate)
}

// 429 : l'attente est celle de Retry-After bornée à [5 min, 30 min] ; aucune relecture pendant l'attente ; message nommé.
func TestUserUsage286cBackoffBounded(t *testing.T) {
	defer userUsageEvery.set(10 * time.Millisecond)()
	for retry, wantMin := range map[string]time.Duration{"60": 5 * time.Minute, "3600": 29 * time.Minute, "": 5 * time.Minute} {
		srv := newUsageSrv286(t)
		srv.code.Store(429)
		srv.retry.Store(retry)
		u := usageSpace286(t, claudeCanary286)
		// la lecture 429 est faite en tâche de fond : on attend que l'attente soit posée (l'état peut rester « chargement… » tant qu'aucun taux n'est connu)
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			fill286(u)
			u.usageCache.mu.Lock()
			set := !u.usageCache.until.IsZero()
			u.usageCache.mu.Unlock()
			if set {
				break
			}
		}
		c := &u.usageCache
		c.mu.Lock()
		wait := time.Until(c.until)
		c.mu.Unlock()
		if wait < wantMin-10*time.Second || wait > 30*time.Minute+10*time.Second {
			t.Errorf("Retry-After %q : attente %v, attendu entre %v et 30 min", retry, wait, wantMin)
		}
		n := srv.hits.Load()
		for i := 0; i < 20; i++ {
			fill286(u)
			time.Sleep(10 * time.Millisecond)
		}
		if srv.hits.Load() != n {
			t.Errorf("Retry-After %q : relecture pendant l'attente", retry)
		}
	}
}

// Jeton changé PENDANT une lecture : le résultat obtenu avec l'ancien jeton est ignoré, puis une lecture est faite avec le nouveau.
func TestUserUsage286cOldTokenReadIgnored(t *testing.T) {
	defer userUsageEvery.set(10 * time.Millisecond)()
	srv := newUsageSrv286(t)
	srv.gate = make(chan struct{})
	u := usageSpace286(t, claudeCanary286)
	fill286(u)
	select {
	case <-srv.started:
	case <-time.After(5 * time.Second):
		t.Fatal("lecture non lancée")
	}
	// le jeton change : nouvelle valeur au coffre + oubli (comme claudeTokenSet)
	const newTok = "sk-ant-oat01-NOUVEAUJETON286-zzzz"
	claudeVault286(t, "github-286", newTok)
	u.claudeUsageForget()
	srv.code.Store(401) // l'ancienne lecture, tardive, répond 401 : ne doit pas marquer le NOUVEAU jeton comme refusé
	srv.mu.Lock()
	g := srv.gate
	srv.gate = nil
	srv.mu.Unlock()
	close(g)
	time.Sleep(200 * time.Millisecond)
	srv.code.Store(200)
	s := waitUsage286(t, u, func(s Snapshot) bool { return len(s.Usage) > 0 })
	if s.LoginBad {
		t.Errorf("le résultat de l'ancien jeton a marqué le nouveau comme refusé : %+v", s)
	}
	tk := srv.tokenSeen()
	if len(tk) < 2 || tk[len(tk)-1] != "Bearer "+newTok {
		t.Errorf("le nouveau jeton n'a pas été utilisé : %v", tk)
	}
}

// Jeton absent : message nommé, AUCUN appel ; supprimé après lecture : retour au message nommé.
func TestUserUsage286cAbsentThenDeleted(t *testing.T) {
	defer userUsageEvery.set(10 * time.Millisecond)()
	srv := newUsageSrv286(t)
	u := usageSpace286(t, "")
	if s := fill286(u); !strings.Contains(s.UsageMsg, "jeton claude absent") || s.Login != "" {
		t.Errorf("sans jeton : usageMsg %q login %q", s.UsageMsg, s.Login)
	}
	time.Sleep(100 * time.Millisecond)
	if srv.hits.Load() != 0 {
		t.Error("point de consommation appelé sans jeton")
	}
	claudeVault286(t, "github-286", claudeCanary286)
	u.claudeUsageForget()
	waitUsage286(t, u, func(s Snapshot) bool { return len(s.Usage) > 0 })
	if err := u.sp.ClaudeTokenDelete(core.SecretWrite{Source: "test"}); err != nil {
		t.Fatal(err)
	}
	u.claudeUsageForget()
	u.usageCache.mu.Lock()
	u.usageCache.tokAt = time.Time{}
	u.usageCache.mu.Unlock()
	if s := fill286(u); !strings.Contains(s.UsageMsg, "jeton claude absent") || len(s.Usage) != 0 {
		t.Errorf("après suppression : %+v", s)
	}
}

// Bandeaux : 401 → « refusé ou expiré » (rouge) ; jeton de 11 mois → « à renouveler » ; aucune valeur de jeton dans l'état sérialisé ni dans les fichiers hors coffre.
func TestUserUsage286cBannersAndCanary(t *testing.T) {
	defer userUsageEvery.set(10 * time.Millisecond)()
	srv := newUsageSrv286(t)
	srv.code.Store(401)
	u := usageSpace286(t, claudeCanary286)
	s := waitUsage286(t, u, func(s Snapshot) bool { return s.LoginBad })
	if !strings.Contains(s.Login, "jeton claude refusé ou expiré") {
		t.Errorf("401 : login = %q", s.Login)
	}
	raw, _ := json.Marshal(s)
	if strings.Contains(string(raw), "CANARYCLAUDE286") {
		t.Errorf("jeton dans l'état envoyé au navigateur : %s", raw)
	}
	// 11 mois (jeton valide)
	srv.code.Store(200)
	d := filepath.Join(u.sp.VaultDir(), "_claude")
	old := time.Now().AddDate(0, -11, -2).UTC().Format(time.RFC3339)
	_ = os.WriteFile(filepath.Join(d, "meta.json"), []byte(`{"since":"`+old+`","sha256":"abcd1234ef56"}`), 0o600)
	u.claudeUsageForget()
	u.usageCache.mu.Lock()
	u.usageCache.tokAt = time.Time{}
	u.usageCache.mu.Unlock()
	s = waitUsage286(t, u, func(s Snapshot) bool { return len(s.Usage) > 0 && strings.Contains(s.Login, "11 mois") })
	if !strings.Contains(s.Login, "renouveler") || s.LoginBad {
		t.Errorf("11 mois : login %q bad %v (avertissement non rouge attendu)", s.Login, s.LoginBad)
	}
	_ = filepath.Walk(u.sp.Dir(), func(p string, i os.FileInfo, err error) error {
		if err == nil && !i.IsDir() && !strings.Contains(p, filepath.Join("vault", "_claude")) {
			if b, _ := os.ReadFile(p); strings.Contains(string(b), "CANARYCLAUDE286") {
				t.Errorf("jeton claude écrit dans %s", p)
			}
		}
		return nil
	})
}

// Plafond des dépôts de secret : au-delà de 60 par minute, claudeTokenSet est refusé en HTTP 429 sans appel au point de consommation.
func TestClaudeToken286cDepositRateLimit(t *testing.T) {
	srv := newUsageSrv286(t)
	srv.code.Store(401)
	u := ub257Start(t)
	limited := false
	for i := 0; i < 75; i++ {
		_, st := u.s.call("alice", px172Ext, `{"method":"claudeTokenSet","args":{"token":"tok-`+strings.Repeat("a", 5)+string(rune('a'+i%26))+`"}}`)
		if st == 429 {
			limited = true
			break
		}
	}
	if !limited {
		t.Error("aucun plafond de dépôts appliqué à claudeTokenSet (75 essais en une minute)")
	}
	if n := srv.hits.Load(); n > 61 {
		t.Errorf("%d appels au point de consommation, attendu au plus 60", n)
	}
}

func toStr286(m map[string]any) string { b, _ := json.Marshal(m); return string(b) }

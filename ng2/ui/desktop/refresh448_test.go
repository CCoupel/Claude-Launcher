package desktop

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// #448 (LOT-3 v8.3.0) — ⟳ d'un projet : « relit toutes les méta-données ». Contrat : contracts/desktop-dispatch.md §refreshProject (réaligné #448).
// Tests de spécification, boîte noire sur le dispatch de l'instance (faux docker ut4). Seul symbole interne : userRefreshMin (délai de 30 s, réglable).

// waitGapElapsed448 : ramène le délai de 30 s à quelques ms (restauré en fin de test) puis l'attend.
func waitGapElapsed448(t *testing.T) {
	t.Helper()
	t.Cleanup(userRefreshMin.set(30 * time.Millisecond))
	time.Sleep(60 * time.Millisecond)
}

// unixSec448 : readAt (secondes Unix, nombre JSON) strictement positif et plausible.
func unixSec448(v any) bool {
	n, ok := v.(float64)
	return ok && n > 1.5e9 && n < float64(time.Now().Add(time.Hour).Unix())
}

// Après le délai : nouvelle relecture complète (appels backend), pas un refus.
func TestRefresh448RelectureApresLeDelai(t *testing.T) {
	u := ready448(t)
	if r := refresh448(t, u, p4); r["ok"] != true {
		t.Fatalf("1er ⟳ : %v", r)
	}
	before := u.calls()
	waitGapElapsed448(t)
	r := refresh448(t, u, p4)
	if r["ok"] != true || r["code"] == "recent" {
		t.Fatalf("⟳ après le délai : %v, attendu {ok:true}", r)
	}
	if u.calls() == before {
		t.Error("⟳ après le délai sans aucune lecture du backend")
	}
}

var refresh448Ids = []string{"start", "ctr", "git", "github", "resume", "claude", "display"}

// steps448 : dernier évènement `refresh` du chemin : ids dans l'ordre + objets d'étape.
func lastRefresh448(t *testing.T, s *sse, path string) (ids []string, steps map[string]map[string]any, last map[string]any) {
	t.Helper()
	var evs []map[string]any
	for _, e := range s.named("refresh") {
		if d, _ := e["data"].(map[string]any); d != nil && d["path"] == path {
			evs = append(evs, d)
		}
	}
	if len(evs) == 0 {
		t.Fatal("aucun évènement refresh")
	}
	last = evs[len(evs)-1]
	steps = map[string]map[string]any{}
	arr, _ := last["steps"].([]any)
	for _, x := range arr {
		m := x.(map[string]any)
		id := fmt.Sprint(m["id"])
		ids = append(ids, id)
		steps[id] = m
	}
	return
}

func ready448(t *testing.T) *ut4 {
	t.Helper()
	u := ut4Start(t)
	u.create(t)
	openReady328(t, u)
	return u
}

func refresh448(t *testing.T, u *ut4, path string) map[string]any {
	t.Helper()
	return u.do(t, "alice", "refreshProject", map[string]any{"path": path})
}

// Ids et ordre des étapes conformes au contrat ; `session`, `tpl`, `usage` retirés ; jamais d'étape restée wait/run au dernier évènement.
func TestRefresh448IdsEtOrdreDesEtapes(t *testing.T) {
	u := ready448(t)
	s, cancel := u.stream(t, "alice")
	defer cancel()
	if r := refresh448(t, u, p4); r["ok"] != true {
		t.Fatalf("refreshProject : %v", r)
	}
	ids, steps, last := lastRefresh448(t, s, p4)
	if fmt.Sprint(ids) != fmt.Sprint(refresh448Ids) {
		t.Errorf("étapes = %v, attendu %v", ids, refresh448Ids)
	}
	for _, bad := range []string{"session", "tpl", "usage"} {
		if _, ok := steps[bad]; ok {
			t.Errorf("étape %q encore présente (retirée par #448/P7)", bad)
		}
	}
	if last["done"] != true {
		t.Errorf("dernier évènement sans done:true : %v", last)
	}
	for id, m := range steps {
		if st := m["state"]; st != "ok" && st != "err" {
			t.Errorf("étape %s restée %v au dernier évènement (ok ou err attendu)", id, st)
		}
	}
}

// P6 : un second ⟳ du même projet moins de 30 s après le précédent est refusé SANS AUCUNE lecture ; code recent, retryIn, readAt, message daté ; la ligne porte refreshedAt.
func TestRefresh448DelaiDe30sRefusSansLecture(t *testing.T) {
	u := ready448(t)
	if r := refresh448(t, u, p4); r["ok"] != true {
		t.Fatalf("1er refreshProject : %v", r)
	}
	if row := u.rowOf(t, "alice", p4); row["refreshedAt"] == nil || row["refreshedAt"] == "" {
		t.Errorf("la ligne ne porte pas refreshedAt (fin du dernier ⟳) : %v", row)
	}
	before := u.calls()
	r := refresh448(t, u, p4)
	if r["ok"] != false || r["code"] != "recent" {
		t.Fatalf("2e ⟳ immédiat : %v, attendu {ok:false, code:\"recent\"}", r)
	}
	if n, ok := r["retryIn"].(float64); !ok || n <= 0 || n > 30 {
		t.Errorf("retryIn = %v, attendu un nombre de secondes dans ]0 ; 30]", r["retryIn"])
	}
	if !unixSec448(r["readAt"]) {
		t.Errorf("readAt = %v, attendu les secondes Unix de la dernière lecture", r["readAt"])
	}
	msg, _ := r["msg"].(string)
	if !strings.Contains(msg, "relu il y a") || !strings.Contains(msg, "à nouveau dans") {
		t.Errorf("msg = %q, attendu « relu il y a N s — à nouveau dans M s »", msg)
	}
	if after := u.calls(); after != before {
		t.Errorf("le ⟳ refusé a lu quelque chose (appels backend) :\n%s", strings.TrimPrefix(after, before))
	}
}

// P6 : le délai est PAR PROJET — le ⟳ d'un autre projet n'est pas bloqué.
func TestRefresh448AutreProjetNonBloque(t *testing.T) {
	u := ready448(t)
	if r := u.do(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": "proj2"}); r["ok"] != true {
		t.Fatalf("create proj2 : %v", r)
	}
	if r := refresh448(t, u, p4); r["ok"] != true {
		t.Fatalf("refreshProject p4 : %v", r)
	}
	if r := refresh448(t, u, "d/cat/proj2"); r["ok"] != true || r["code"] == "recent" {
		t.Errorf("⟳ d'un AUTRE projet refusé par le délai du premier : %v", r)
	}
}

// ⟳ concurrent du même projet : refusé « déjà en cours », sans lecture (règle existante conservée), et le délai de 30 s ne s'y substitue pas.
func TestRefresh448ConcurrentRefuse(t *testing.T) {
	u := ready448(t)
	hold, release := make(chan struct{}), make(chan struct{})
	old := userRefreshHook
	userRefreshHook = func() { close(hold); <-release }
	first := make(chan map[string]any, 1)
	go func() { first <- refresh448(t, u, p4) }()
	select {
	case <-hold:
	case <-time.After(20 * time.Second):
		userRefreshHook = old
		t.Fatal("le 1er ⟳ n'a pas démarré")
	}
	userRefreshHook = func() {} // le 2e appel ne doit pas bloquer
	second := refresh448(t, u, p4)
	close(release)
	userRefreshHook = old
	if second["ok"] != false || second["msg"] != "rafraîchissement déjà en cours" {
		t.Errorf("2e ⟳ pendant le 1er : %v, attendu {ok:false, msg:\"rafraîchissement déjà en cours\"}", second)
	}
	if r := <-first; r["ok"] != true {
		t.Errorf("1er ⟳ : %v", r)
	}
}

// Source 2/3 (git) : lecture de l'état rangé en échec (crochet `readfail`, existant #337) → étape git `err` avec cause et readAt.
func TestRefresh448EtatGitNonReluEtapeErrAvecReadAt(t *testing.T) {
	u := ready448(t)
	if r := refresh448(t, u, p4); r["ok"] != true {
		t.Fatalf("1er ⟳ : %v", r)
	}
	if err := os.WriteFile(u.state+".readfail", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	waitGapElapsed448(t)
	s, cancel := u.stream(t, "alice")
	defer cancel()
	refresh448(t, u, p4)
	_, steps, _ := lastRefresh448(t, s, p4)
	g := steps["git"]
	if g == nil || g["state"] != "err" {
		t.Fatalf("étape git = %v, attendu err", g)
	}
	if m, _ := g["msg"].(string); m == "" {
		t.Errorf("étape git en err sans cause : %v", g)
	}
	if !unixSec448(g["readAt"]) {
		t.Errorf("étape git en err sans readAt : %v", g)
	}
}

// Source 8 (état du backend) : backend injoignable → étape ctr `err` datée (readAt), aucun appel destructif ; jamais ok.
func TestRefresh448BackendInjoignableEtapeCtrErr(t *testing.T) {
	u := ready448(t)
	if r := refresh448(t, u, p4); r["ok"] != true {
		t.Fatalf("1er ⟳ : %v", r)
	}
	u.psDown14(t, true)
	waitGapElapsed448(t)
	s, cancel := u.stream(t, "alice")
	defer cancel()
	refresh448(t, u, p4)
	_, steps, _ := lastRefresh448(t, s, p4)
	c := steps["ctr"]
	if c == nil || c["state"] != "err" {
		t.Fatalf("étape ctr = %v, attendu err (backend injoignable)", c)
	}
	if !unixSec448(c["readAt"]) {
		t.Errorf("étape ctr en err sans readAt : %v", c)
	}
}

// Invalidation ciblée de l'instantané (contrat : « instantané invalidé pour le seul projet rafraîchi ») : snapInvalidate(backend, cat, proj), utilisé par le ⟳, ne force
// que la relecture de CE projet. Test unitaire déterministe (les boucles de fond relisent les projets voisins à leur cadence : une mesure par le faux docker serait instable).
func TestRefresh448InvalidationCibleeDeLInstantane(t *testing.T) {
	reads := map[string]*atomic.Int32{"proj": {}, "proj2": {}}
	clk := &clock821{time.Unix(1_800_000_000, 0)}
	sc := newSnapCache(func(_ context.Context, _, proj string) (core.ProjectSnapshot, error) {
		reads[proj].Add(1)
		return core.ProjectSnapshot{Config: []byte("v")}, nil
	}, clk.now)
	u := &userSpace{snaps: map[string]*snapCache{"d": sc}}
	ctx := context.Background()
	for _, p := range []string{"proj", "proj2"} {
		if _, _, err := sc.Get(ctx, "cat", p); err != nil {
			t.Fatal(err)
		}
	}
	u.snapInvalidate("d", "cat", "proj") // ce que fait le ⟳ de proj
	for _, p := range []string{"proj", "proj2"} {
		if _, _, err := sc.Get(ctx, "cat", p); err != nil {
			t.Fatal(err)
		}
	}
	if got := reads["proj"].Load(); got != 2 {
		t.Errorf("proj relu %d fois, attendu 2 (invalidé par son ⟳)", got)
	}
	if got := reads["proj2"].Load(); got != 1 {
		t.Errorf("proj2 relu %d fois, attendu 1 : le ⟳ de proj ne doit pas invalider le voisin", got)
	}
}

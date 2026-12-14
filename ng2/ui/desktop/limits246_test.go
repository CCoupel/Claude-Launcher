package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// #246 (v8.1.0, test-writer) — limites par compte (contracts/accounts.md §9, desktop-dispatch.md « Compteurs limits », P4) écrites
// depuis les contrats avant le code : projets créés comptés sur TOUS les backends, projets en marche (conteneur démarré), refus
// `limit-projects` / `limit-running` avec `limit:{used,max}` et la liste des projets en marche, surcharge par compte, admin limité,
// limite abaissée sans arrêt, course de deux ouvertures. Harnais : serveur en mode proxy + faux docker à état PAR HÔTE (un fichier
// d'état par backend). Hypothèses : voir _work/handoff/test-writer-lot2.md.

type lim246 struct {
	u    *ub257
	call func(user, m string, a map[string]any) map[string]any
}

// up246Docker : faux docker de up275Docker dont l'état est propre à chaque hôte (-H tcp://…) — deux backends = deux moteurs distincts.
func up246Docker(t *testing.T, dir string) {
	t.Helper()
	up275Docker(t, dir)
	p := filepath.Join(dir, "docker")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	s = strings.Replace(s, `[ "$1" = "-H" ] && shift 2`, `H=""; [ "$1" = "-H" ] && { H=$(echo "$2" | tr -c 'a-z0-9\n' _); shift 2; }`, 1)
	s = strings.Replace(s, `S="`+filepath.Join(dir, "state")+`"`, `S="`+filepath.Join(dir, "state")+`$H"`, 1)
	if !strings.Contains(s, `$H"`) {
		t.Fatal("faux docker non adapté")
	}
	if err := os.WriteFile(p, []byte(s), 0o755); err != nil {
		t.Fatal(err)
	}
}

// newLim246 : alice (github-1111) déclare nb backends docker (d, e, f…), env des défauts posée.
func newLim246(t *testing.T, maxProjects, maxRunning string, backends ...string) *lim246 {
	t.Helper()
	u := ub257Start(t)
	up246Docker(t, u.dir)
	t.Setenv("CL_USERS_MAX_PROJECTS", maxProjects)
	t.Setenv("CL_USERS_MAX_RUNNING_PROJECTS", maxRunning)
	sp, err := core.NewIdentity("github-1111")
	if err != nil {
		t.Fatal(err)
	}
	if err := sp.Ensure(); err != nil {
		t.Fatal(err)
	}
	y := "backends:\n"
	for i, b := range backends {
		y += fmt.Sprintf("  %s:\n    type: docker\n    host: tcp://93.184.216.%d:2376\n    volume: v\n", b, 34+i)
	}
	if err := os.WriteFile(sp.BackendsPath(), []byte(y), 0o600); err != nil {
		t.Fatal(err)
	}
	ub257Companion(t, u.dir, "github-1111")
	l := &lim246{u: u}
	l.call = func(user, m string, a map[string]any) map[string]any {
		t.Helper()
		_, res, e := u.call(t, user, m, a)
		if e != "" {
			return map[string]any{"error": e}
		}
		return res
	}
	return l
}

func (l *lim246) create(backend, name string) map[string]any {
	return l.call("alice", "create", map[string]any{"backend": backend, "category": "cat", "name": name})
}

func (l *lim246) limits(user string) map[string]any {
	res := l.call(user, "init", map[string]any{})
	st, _ := res["state"].(map[string]any)
	m, _ := st["limits"].(map[string]any)
	return m
}

// closeIt : ferme le projet de alice (le conteneur s'arrête : il ne compte plus parmi les projets en marche).
func (l *lim246) closeIt(t *testing.T, id string) {
	t.Helper()
	// close est idempotent : sur un runner lent, il peut attendre le verrou d'une ouverture encore en cours au-delà du délai du client de
	// test (10 s, statut 0) ; on rejoue alors à ÉCHÉANCE (jamais un nombre fixe de tours) au lieu d'échouer sur le seul délai du banc.
	call := func(m string, a map[string]any) map[string]any {
		b, _ := json.Marshal(a)
		for dl := time.Now().Add(90 * time.Second); ; {
			v, st := l.u.s.call("alice", px172Ext, `{"method":"`+m+`","args":`+string(b)+`}`)
			if st != 0 || time.Now().After(dl) {
				if st != 200 || v == nil {
					t.Fatalf("alice %s : statut HTTP %d", m, st)
				}
				r, _ := v["result"].(map[string]any)
				return r
			}
		}
	}
	if r := stopProject(call, id); r["ok"] != true {
		t.Fatalf("fermeture de %s : %v", id, r)
	}
}

func (l *lim246) open(id string) map[string]any {
	return l.call("alice", "open", map[string]any{"path": id})
}

func refusedWith(t *testing.T, what string, r map[string]any, code string, used, max float64) {
	t.Helper()
	if r["ok"] != false || r["code"] != code {
		t.Errorf("%s : %v, refus %q attendu", what, r, code)
		return
	}
	lim, _ := r["limit"].(map[string]any)
	if lim == nil || lim["used"] != used || lim["max"] != max {
		t.Errorf("%s : limit = %v, {used:%v,max:%v} attendu", what, r["limit"], used, max)
	}
	if m, _ := r["msg"].(string); m == "" {
		t.Errorf("%s : message vide", what)
	}
}

func runningNames(r map[string]any) []string {
	var out []string
	l, _ := r["running"].([]any)
	for _, x := range l {
		if m, ok := x.(map[string]any); ok {
			out = append(out, fmt.Sprint(m["project"]))
		}
	}
	return out
}

// Projets créés : bornes n-1 / n / n+1 ; le refus porte code limit-projects et {used,max} ; rien n'est créé au refus.
func TestLimits246ProjectsBounds(t *testing.T) {
	l := newLim246(t, "3", "100", "d")
	for i, n := range []string{"p1", "p2", "p3"} { // n-1 puis n
		if r := l.create("d", n); r["ok"] != true {
			t.Fatalf("projet %d (limite 3) : %v", i+1, r)
		}
	}
	refusedWith(t, "4e projet", l.create("d", "p4"), "limit-projects", 3, 3)
	if m := l.limits("alice"); m["projects"] != float64(3) || m["maxProjects"] != float64(3) {
		t.Errorf("compteurs : %v", m)
	}
	if r := l.call("alice", "init", map[string]any{}); strings.Contains(fmt.Sprint(r), "cat/p4") {
		t.Error("le projet refusé existe dans l'arbre")
	}
}

// Correctif : la limite compte les projets de TOUS les backends de l'identité, pas ceux du backend visé.
func TestLimits246ProjectsCountedAcrossBackends(t *testing.T) {
	l := newLim246(t, "3", "100", "d", "e")
	for _, c := range [][2]string{{"d", "a"}, {"d", "b"}, {"e", "c"}} {
		if r := l.create(c[0], c[1]); r["ok"] != true {
			t.Fatalf("création %v : %v", c, r)
		}
	}
	refusedWith(t, "4e projet sur e", l.create("e", "x"), "limit-projects", 3, 3)
	refusedWith(t, "4e projet sur d", l.create("d", "y"), "limit-projects", 3, 3)
}

// Projets en marche : n-1 / n / n+1 ; le refus liste les projets en marche ; rien n'est créé ; un arrêt libère une place.
func TestLimits246RunningBoundsAndList(t *testing.T) {
	l := newLim246(t, "30", "2", "d")
	for _, n := range []string{"a", "b"} { // création = démarrage d'un conteneur
		if r := l.create("d", n); r["ok"] != true {
			t.Fatalf("%s : %v", n, r)
		}
	}
	r := l.create("d", "c")
	refusedWith(t, "création de c", r, "limit-running", 2, 2)
	got := strings.Join(runningNames(r), " ")
	if !strings.Contains(got, "a") || !strings.Contains(got, "b") || len(runningNames(r)) != 2 {
		t.Errorf("running = %v, les projets a et b attendus", r["running"])
	}
	if m := l.limits("alice"); m["projects"] != float64(2) || m["running"] != float64(2) {
		t.Errorf("le projet refusé a été créé : %v", m)
	}
	l.closeIt(t, "d/cat/a")
	if r := l.create("d", "c"); r["ok"] != true {
		t.Errorf("après un arrêt : %v", r)
	}
}

// Ouverture : un projet arrêté est refusé à la limite ; un projet DÉJÀ en marche ne compte pas deux fois et s'ouvre sans contrôle.
func TestLimits246OpenAndAlreadyRunning(t *testing.T) {
	l := newLim246(t, "30", "2", "d")
	l.create("d", "a")
	l.create("d", "b")
	l.closeIt(t, "d/cat/b")
	if r := l.create("d", "c"); r["ok"] != true { // a et c en marche
		t.Fatal(r)
	}
	refusedWith(t, "ouverture de b (arrêté)", l.open("d/cat/b"), "limit-running", 2, 2)
	if r := l.open("d/cat/a"); r["ok"] == false {
		t.Errorf("ouverture d'un projet déjà en marche refusée : %v", r)
	}
	if m := l.limits("alice"); m["running"] != float64(2) {
		t.Errorf("running = %v après réouverture, 2 attendu (pas de double compte)", m["running"])
	}
}

// F5 d'un projet arrêté qui le démarre : même contrôle.
func TestLimits246RefreshStartsCounts(t *testing.T) {
	l := newLim246(t, "30", "1", "d")
	l.create("d", "a")
	l.closeIt(t, "d/cat/a")
	l.create("d", "b") // b en marche
	r := l.call("alice", "refreshProject", map[string]any{"path": "d/cat/a"})
	if r["code"] != "limit-running" {
		t.Errorf("F5 d'un projet arrêté à la limite : %v", r)
	}
}

// Limite abaissée sous l'usage : rien n'est arrêté ; les nouveaux démarrages sont refusés jusqu'au retour sous la limite.
func TestLimits246LoweredLimitStopsNothing(t *testing.T) {
	l := newLim246(t, "30", "5", "d")
	l.create("d", "a")
	l.create("d", "b")
	l.create("d", "c")
	r := l.call("ccoupel", "accountSetLimits", map[string]any{"id": "github-1111", "maxRunning": 1})
	if r["ok"] != true {
		t.Fatalf("accountSetLimits : %v", r)
	}
	// le compteur vient de la découverte (instantané borné : sous charge, la lecture peut rendre les lignes précédentes) : attendu À ÉCHÉANCE, jamais lu une seule fois (#385)
	var m map[string]any
	until353(t, "compteurs après l'abaissement (3 en marche, limite 1)", func() bool {
		m = l.limits("alice")
		return m["running"] == float64(3) && m["maxRunning"] == float64(1)
	})
	if m["running"] != float64(3) || m["maxRunning"] != float64(1) {
		t.Errorf("projets arrêtés par l'abaissement : %v", m)
	}
	refusedWith(t, "démarrage au-dessus de la limite abaissée", l.create("d", "d"), "limit-running", 3, 1)
	for _, n := range []string{"a", "b", "c"} {
		l.closeIt(t, "d/cat/"+n)
	}
	if r := l.create("d", "d"); r["ok"] != true {
		t.Errorf("retour sous la limite : %v", r)
	}
}

// Surcharge par compte : accountSetLimits prime sur le défaut global ; null rend le défaut ; les deux limites sont indépendantes.
func TestLimits246PerAccountOverrideAndDefaults(t *testing.T) {
	l := newLim246(t, "10", "5", "d")
	if m := l.limits("alice"); m["maxProjects"] != float64(10) || m["maxRunning"] != float64(5) {
		t.Fatalf("défauts : %v", m)
	}
	if r := l.call("ccoupel", "accountSetLimits", map[string]any{"id": "github-1111", "maxProjects": 1}); r["ok"] != true {
		t.Fatal(r)
	}
	if m := l.limits("alice"); m["maxProjects"] != float64(1) || m["maxRunning"] != float64(5) {
		t.Errorf("surcharge : %v", m)
	}
	l.create("d", "a")
	refusedWith(t, "2e projet (limite du compte 1)", l.create("d", "b"), "limit-projects", 1, 1)
	if r := l.call("ccoupel", "accountSetLimits", map[string]any{"id": "github-1111", "maxProjects": nil}); r["ok"] != true {
		t.Fatal(r)
	}
	if m := l.limits("alice"); m["maxProjects"] != float64(10) {
		t.Errorf("retour au défaut : %v", m)
	}
	if r := l.create("d", "b"); r["ok"] != true {
		t.Errorf("après retour au défaut : %v", r)
	}
	// une surcharge ne touche pas un autre compte
	if m := l.limits("bob"); m["maxProjects"] != float64(10) {
		t.Errorf("bob : %v", m)
	}
}

// Admin limité comme tout compte (P4) : les compteurs existent pour l'admin et pour admin@local, la surcharge est lue.
func TestLimits246AdminsAreLimitedToo(t *testing.T) {
	l := newLim246(t, "7", "3", "d")
	for _, user := range []string{"ccoupel"} {
		m := l.limits(user)
		if m == nil || m["maxProjects"] != float64(7) || m["maxRunning"] != float64(3) {
			t.Errorf("%s : limits = %v (admin limité attendu)", user, m)
		}
	}
	if r := l.call("ccoupel", "accountSetLimits", map[string]any{"id": "local-admin", "maxProjects": 4, "maxRunning": 2}); r["ok"] != true {
		t.Fatalf("limites de local-admin : %v", r)
	}
	v, st := l.u.s.call(core.LocalAdminLogin, px172Int, `{"method":"init","args":{}}`)
	if st != 200 {
		t.Fatalf("admin@local : %d", st)
	}
	res, _ := v["result"].(map[string]any)
	state, _ := res["state"].(map[string]any)
	if m, _ := state["limits"].(map[string]any); m == nil || m["maxProjects"] != float64(4) || m["maxRunning"] != float64(2) {
		t.Errorf("admin@local : limits = %v", state["limits"])
	}
	// self : un admin règle ses propres limites
	if r := l.call("ccoupel", "accountSetLimits", map[string]any{"id": l.uidOf("ccoupel"), "maxProjects": 9}); r["ok"] != true {
		t.Errorf("limites de soi-même : %v", r)
	}
	if m := l.limits("ccoupel"); m["maxProjects"] != float64(9) {
		t.Errorf("limite de l'admin : %v", m)
	}
}

func (l *lim246) uidOf(login string) string {
	uid, err := core.ResolveUID(login)
	if err != nil {
		panic(err)
	}
	return uid
}

// Instantané : compteurs relus avec l'arbre ; aucun champ ailleurs que dans le mode serveur (ici : présent).
func TestLimits246SnapshotFields(t *testing.T) {
	l := newLim246(t, "30", "5", "d")
	m := l.limits("alice")
	for _, k := range []string{"projects", "maxProjects", "running", "maxRunning"} {
		if _, ok := m[k]; !ok {
			t.Errorf("champ %s absent de limits : %v", k, m)
		}
	}
	if m["projects"] != float64(0) || m["running"] != float64(0) {
		t.Errorf("compte vide : %v", m)
	}
	l.create("d", "a")
	l.create("d", "b")
	l.closeIt(t, "d/cat/b")
	if m = l.limits("alice"); m["projects"] != float64(2) || m["running"] != float64(1) {
		t.Errorf("après 2 créations et 1 arrêt : %v", m)
	}
}

// Course : deux ouvertures simultanées pour une seule place → une seule réussit (verrou de démarrage par identité), à chaque tour.
func TestLimits246ConcurrentOpensOnlyOneWins(t *testing.T) {
	l := newLim246(t, "30", "3", "d")
	for _, n := range []string{"a", "b", "c"} {
		l.create("d", n)
	}
	l.closeIt(t, "d/cat/b")
	l.closeIt(t, "d/cat/c")
	if r := l.call("ccoupel", "accountSetLimits", map[string]any{"id": "github-1111", "maxRunning": 2}); r["ok"] != true {
		t.Fatal(r)
	}
	for round := 0; round < 4; round++ { // a en marche, b et c arrêtés, une place
		start := make(chan struct{})
		res := make([]map[string]any, 2)
		var wg sync.WaitGroup
		for i, id := range []string{"d/cat/b", "d/cat/c"} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				res[i] = l.open(id)
			}()
		}
		close(start)
		wg.Wait()
		ok, refused := 0, 0
		for _, r := range res {
			switch {
			case r["code"] == "limit-running":
				refused++
			case r["ok"] != false:
				ok++
			}
		}
		if ok != 1 || refused != 1 {
			t.Fatalf("tour %d : %d ouverture(s) acceptée(s), %d refusée(s) ; résultats %v", round, ok, refused, res)
		}
		if m := l.limits("alice"); m["running"] != float64(2) {
			t.Fatalf("tour %d : running = %v, 2 attendu", round, m["running"])
		}
		for _, id := range []string{"d/cat/b", "d/cat/c"} { // retour à « a seul en marche »
			l.closeIt(t, id)
		}
	}
}

// Deux comptes : la limite d'un compte ne compte jamais les projets d'un autre.
func TestLimits246AccountsAreIndependent(t *testing.T) {
	l := newLim246(t, "30", "1", "d")
	l.create("d", "a")
	refusedWith(t, "alice au plafond", l.create("d", "b"), "limit-running", 1, 1)
	if m := l.limits("bob"); m["running"] != float64(0) || m["projects"] != float64(0) {
		t.Errorf("bob compte les projets d'alice : %v", m)
	}
}

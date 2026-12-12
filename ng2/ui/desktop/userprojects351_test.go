package desktop

import (
	"claude-launcher-ng2/core"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// #351 (espace utilisateur) : create est asynchrone pour TOUTES les sources — réponse {ok, job} immédiate, étapes dans newJob, une création à la fois, refus synchrones inchangés.

// up351Hook : insère une commande de shell au début d'une sous-commande du faux docker (old → old + inj).
func up351Hook(t *testing.T, dir, old, inj string) {
	t.Helper()
	p := filepath.Join(dir, "docker")
	if _, err := os.Stat(filepath.Join(dir, "docker.base")); err == nil { // enveloppe du compagnon : le faux d'origine est docker.base
		p = filepath.Join(dir, "docker.base")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), old, old+inj, 1)
	if s == string(b) {
		t.Fatalf("faux docker : %q introuvable", old)
	}
	if err := os.WriteFile(p, []byte(s), 0o755); err != nil {
		t.Fatal(err)
	}
}

func up351Slow(t *testing.T, dir, cmd string) {
	t.Helper()
	up351Hook(t, dir, "\n  create)\n", "    "+cmd+"\n")
}

func up351Job(t *testing.T, u *ub257, user string) map[string]any {
	t.Helper()
	_, res, _ := u.call(t, user, "init", map[string]any{})
	st, _ := res["state"].(map[string]any)
	j, _ := st["newJob"].(map[string]any)
	return j
}

func up351Wait(t *testing.T, u *ub257, user, state string) map[string]any {
	t.Helper()
	var j map[string]any
	for dl := time.Now().Add(40 * time.Second); time.Now().Before(dl); time.Sleep(100 * time.Millisecond) {
		if j = up351Job(t, u, user); j != nil && (j["state"] == state || j["state"] == "failed") { // « failed » est terminal : inutile d'attendre 40 s
			if j["state"] != state {
				t.Fatalf("le job a échoué au lieu d'atteindre %q : %v", state, j)
			}
			return j
		}
	}
	t.Fatalf("le job n'atteint pas %q : %v", state, j)
	return nil
}

func up351Steps(j map[string]any) (names, states []string) {
	arr, _ := j["steps"].([]any)
	for _, x := range arr {
		m := x.(map[string]any)
		names, states = append(names, m["name"].(string)), append(states, m["state"].(string))
	}
	return
}

func up351Start(t *testing.T) *ub257 {
	t.Helper()
	u := ub257Start(t)
	u.raw = true // ces tests vérifient la forme asynchrone elle-même
	up275Docker(t, u.dir)
	ub257DeclareDocker(t, "github-1111", "d", "tcp://93.184.216.34:2376", "")
	ub257Companion(t, u.dir, "github-1111")
	return u
}

// create empty/template : {ok, job} aussitôt, jamais {tab} ; étapes annoncées dès le début ; fin « done » avec onglet et chemin.
func TestUserCreateAsynchrone351(t *testing.T) {
	for _, src := range []string{"empty", "template"} {
		t.Run(src, func(t *testing.T) {
			u := up351Start(t)
			up351Slow(t, u.dir, "sleep 1")
			t0 := time.Now()
			_, res, e := u.call(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": "p" + src, "source": src})
			if e != "" || res["ok"] != true || res["job"] == nil || res["tab"] != nil || time.Since(t0) > 800*time.Millisecond {
				t.Fatalf("%v (%v) %s — attendu {ok, job} en moins d'une seconde", res, time.Since(t0), e)
			}
			j := up351Job(t, u, "alice")
			names, _ := up351Steps(j)
			if j == nil || j["source"] != src || j["path"] != "d/cat/p"+src || strings.Join(names, ",") != "préparation,création du conteneur,démarrage,git init" {
				t.Errorf("newJob = %v", j)
			}
			done := up351Wait(t, u, "alice", "done")
			if _, states := up351Steps(done); strings.Join(states, ",") != "done,done,done,done" || done["tab"] == nil || done["kept"] == true {
				t.Errorf("job terminé = %v", done)
			}
		})
	}
}

// Une création à la fois par identité, toutes sources confondues ; le refus ne crée rien ; createCancel défait le job en cours.
func TestUserCreateBusyEtCancel351(t *testing.T) {
	u := up351Start(t)
	up351Slow(t, u.dir, "sleep 3")
	_, r1, _ := u.call(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": "un", "source": "empty"})
	if r1["job"] == nil {
		t.Fatalf("1re création : %v", r1)
	}
	_, r2, _ := u.call(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": "deux", "source": "template"})
	if r2["ok"] != false || r2["code"] != "busy" || !strings.Contains(r2["msg"].(string), "création en cours") || r2["job"] != nil {
		t.Errorf("2e création = %v, attendu {ok:false, code:busy}", r2)
	}
	sp, _ := core.NewIdentity("github-1111") // QA 6.2 sc.52.3 : une découverte pendant la création a rangé la trace du projet
	if err := sp.RecordTrace(core.Trace{Backend: "d", Kind: "docker", Object: "cl-un", Project: "un", Category: "cat"}); err != nil {
		t.Fatal(err)
	}
	// le compagnon est vérifié AVANT toute création : l'annulation visée ici est celle d'un objet déjà créé (appel `create` du faux, en cours) — on l'attend, jamais un délai fixe
	for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if cl, _ := os.ReadFile(filepath.Join(u.dir, "calls.log")); strings.Contains(string(cl), "\ncreate ") || strings.HasPrefix(string(cl), "create ") {
			break
		}
	}
	if _, rc, _ := u.call(t, "alice", "createCancel", map[string]any{"job": r1["job"]}); rc["ok"] != true {
		t.Fatalf("createCancel : %v", rc)
	}
	failed := up351Wait(t, u, "alice", "failed")
	if ts, _ := sp.LoadTraces(); len(ts) != 0 {
		cl, _ := os.ReadFile(filepath.Join(u.dir, "calls.log"))
		var short []string
		for _, l := range strings.Split(string(cl), "\n") {
			if strings.HasPrefix(l, "ps ") || strings.HasPrefix(l, "create ") || strings.HasPrefix(l, "rm ") || strings.HasPrefix(l, "stop ") || strings.HasPrefix(l, "start ") {
				short = append(short, l[:min(len(l), 60)])
			}
		}
		t.Errorf("trace du projet défait restée (ligne « introuvable » fantôme dans l'arbre) : %v\nappels : %s", ts, strings.Join(short, " | "))
	}
	if failed["kept"] == true || !strings.Contains(failed["msg"].(string), "annulée") {
		t.Errorf("job annulé = %v", failed)
	}
	if cl, _ := os.ReadFile(filepath.Join(u.dir, "calls.log")); !strings.Contains(string(cl), "rm -f cl-") {
		t.Errorf("l'objet créé n'a pas été retiré après l'annulation :\n%s", cl)
	}
}

// Refus synchrones : nom déjà pris (découverte en cache), nom invalide — sans job ni newJob.
func TestUserCreateRefusSynchrones351(t *testing.T) {
	u := up351Start(t)
	_, r1, _ := u.call(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": "pris", "source": "empty"})
	if r1["job"] == nil {
		t.Fatalf("création : %v", r1)
	}
	up351Wait(t, u, "alice", "done")
	u.call(t, "alice", "init", map[string]any{}) // découverte relue
	for _, a := range []map[string]any{
		{"backend": "d", "category": "cat", "name": "pris", "source": "empty"},
		{"backend": "d", "category": "cat", "name": "a/b", "source": "template"},
	} {
		_, r, _ := u.call(t, "alice", "create", a)
		if r["ok"] != false || r["job"] != nil || r["msg"] == nil {
			t.Errorf("create %v = %v, attendu un refus synchrone sans job", a, r)
		}
	}
}

// Échec d'environnement : le projet est CONSERVÉ arrêté (règle #302) — job failed, kept:true, étape en échec, le message le dit.
func TestUserCreateEchecConserve351(t *testing.T) {
	u := up351Start(t)
	up351Hook(t, u.dir, "\n  start) ", "exit 1; ")
	_, r, _ := u.call(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": "garde", "source": "empty"})
	if r["job"] == nil {
		t.Fatalf("create : %v", r)
	}
	f := up351Wait(t, u, "alice", "failed")
	names, states := up351Steps(f)
	if f["kept"] != true || !strings.Contains(f["msg"].(string), "conservé") {
		t.Errorf("job en échec d'environnement = %v, attendu kept:true", f)
	}
	for i, n := range names {
		if n == "démarrage" && states[i] != "failed" {
			t.Errorf("étape démarrage = %q, attendu failed (%v)", states[i], states)
		}
	}
}

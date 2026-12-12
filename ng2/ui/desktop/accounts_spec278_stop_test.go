package desktop

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// #278 (v8.1.0, test-writer) — arrêt des projets à la suspension et à la révocation par les méthodes (accounts.md §5 et §7, P2) :
// l'état du compte est écrit AVANT l'arrêt (accès coupé quoi qu'il arrive), résultat par projet, échec partiel sans effet sur l'état,
// nouvel essai par accountStopProjects, une ligne d'audit account.stop par projet. Faux moteurs : core.SetStopHooksForTest.

type stop278 struct {
	mu      sync.Mutex
	states  map[string]string // projet → état du compte constaté AU MOMENT de l'arrêt
	failing map[string]bool
	tried   []string
}

func (f *stop278) setFailing(name string, v bool) { f.mu.Lock(); f.failing[name] = v; f.mu.Unlock() }

// newStop278 : un compte actif « carol » avec deux backends et trois projets en marche dont un dont l'arrêt échoue.
func newStop278(t *testing.T) (*s261web, *stop278, string) {
	t.Helper()
	s := newS261Web(t, "boss", "")
	uid := s.active("carol", core.RoleUser)
	sp, err := core.NewIdentity(uid)
	if err != nil {
		t.Fatal(err)
	}
	yaml := "backends:\n  d1:\n    type: docker\n    host: tcp://93.184.216.34:2376\n    volume: v\n  d2:\n    type: podman\n    host: tcp://93.184.216.35:2376\n    volume: v\n"
	if ps, err := sp.SaveBackends([]byte(yaml), time.Time{}); err != nil {
		t.Fatalf("backends : %v %+v", err, ps)
	}
	f := &stop278{states: map[string]string{}, failing: map[string]bool{"c/ko": true}}
	proj := map[string][]core.UserProject{
		"d1": {{Backend: "d1", Category: "c", Project: "a", Running: true}, {Backend: "d1", Category: "c", Project: "ko", Running: true}},
		"d2": {{Backend: "d2", Category: "c", Project: "b", Running: true}, {Backend: "d2", Category: "c", Project: "off", Running: false}},
	}
	t.Cleanup(core.SetStopHooksForTest(
		func(e core.Engine) ([]core.UserProject, error) { return proj[e.B.Name], nil },
		func(e core.Engine, p core.UserProject) error {
			name := p.Category + "/" + p.Project
			e0, _, _ := s.reg.Lookup(uid) // l'état du compte tel que le voit le registre pendant l'arrêt
			f.mu.Lock()
			defer f.mu.Unlock()
			f.states[name] = e0.State
			f.tried = append(f.tried, name)
			if f.failing[name] {
				return errors.New("refus du moteur : secret-moteur-xyz")
			}
			return nil
		}))
	return s, f, uid
}

func s278Stopped(t *testing.T, r map[string]any) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	l, _ := r["stopped"].([]any)
	for _, x := range l {
		m, _ := x.(map[string]any)
		out[m["project"].(string)] = m
	}
	return out
}

// Suspension : état `suspended` déjà écrit quand chaque arrêt s'exécute ; un résultat par projet en marche ; l'échec n'annule rien.
func TestAccountsStop278SuspendOrderAndPartialFailure(t *testing.T) {
	s, f, uid := newStop278(t)
	r := s.ok("boss", "accountSetState", `{"id":"`+uid+`","state":"suspended","reason":"pause"}`)
	res := s278Stopped(t, r)
	if len(res) != 3 {
		t.Fatalf("%d résultats, 3 attendus (projets en marche seulement) : %v", len(res), r["stopped"])
	}
	for _, n := range []string{"c/a", "c/b"} {
		if res[n] == nil || res[n]["ok"] != true {
			t.Errorf("%s : %v", n, res[n])
		}
	}
	ko := res["c/ko"]
	if ko == nil || ko["ok"] != false || ko["err"] == "" || strings.Contains(asJSON(ko), "secret-moteur-xyz") {
		t.Errorf("projet en échec : %v", ko)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for n, st := range f.states {
		if st != core.AccountSuspended {
			t.Errorf("%s arrêté alors que l'état du compte était %q : l'état doit être écrit AVANT l'arrêt", n, st)
		}
	}
	if len(f.tried) != 3 {
		t.Errorf("arrêts tentés : %v (un échec ne doit pas bloquer les autres)", f.tried)
	}
	if v, _ := s.reg.Decide(uid, ""); v.State != core.AccountSuspended {
		t.Errorf("état final : %s (l'échec d'un arrêt ne doit pas l'annuler)", v.State)
	}
	if c, h := s.state("carol"); c != 403 || h != "account-suspended" {
		t.Errorf("accès après suspension : %d %q", c, h)
	}
}

// Révocation : même ordre, même résultat ; données et trace conservées (entrée présente, état revoked).
func TestAccountsStop278RevokeOrder(t *testing.T) {
	s, f, uid := newStop278(t)
	f.setFailing("c/ko", false)
	r := s.ok("boss", "accountRevoke", `{"id":"`+uid+`","reason":"départ"}`)
	res := s278Stopped(t, r)
	if len(res) != 3 {
		t.Fatalf("résultats : %v", r["stopped"])
	}
	for n, m := range res {
		if m["ok"] != true {
			t.Errorf("%s : %v", n, m)
		}
	}
	f.mu.Lock()
	for n, st := range f.states {
		if st != core.AccountRevoked {
			t.Errorf("%s arrêté alors que l'état était %q", n, st)
		}
	}
	f.mu.Unlock()
	if e, ok, _ := s.reg.Lookup(uid); !ok || e.State != core.AccountRevoked {
		t.Errorf("trace : %+v %v", e, ok)
	}
}

// Nouvel essai : accountStopProjects sur un compte suspendu relance les arrêts en échec ; refusé pour un compte actif.
func TestAccountsStop278Retry(t *testing.T) {
	s, f, uid := newStop278(t)
	if got := s.code("boss", "accountStopProjects", `{"id":"`+uid+`"}`); got != "transition" {
		t.Errorf("accountStopProjects d'un compte actif : code %q, transition attendue", got)
	}
	f.mu.Lock()
	n := len(f.tried)
	f.mu.Unlock()
	if n != 0 {
		t.Fatalf("%d arrêts pour un compte actif", n)
	}
	s.ok("boss", "accountSetState", `{"id":"`+uid+`","state":"suspended"}`)
	f.setFailing("c/ko", false)
	r := s.ok("boss", "accountStopProjects", `{"id":"`+uid+`"}`)
	res := s278Stopped(t, r)
	if res["c/ko"] == nil || res["c/ko"]["ok"] != true {
		t.Errorf("nouvel essai : %v", r["stopped"])
	}
	if v, _ := s.reg.Decide(uid, ""); v.State != core.AccountSuspended {
		t.Errorf("l'état a changé : %s", v.State)
	}
}

// Réactivation : aucun projet n'est redémarré ni arrêté ; rien n'est supprimé.
func TestAccountsStop278ReactivateTouchesNothing(t *testing.T) {
	s, f, uid := newStop278(t)
	s.ok("boss", "accountSetState", `{"id":"`+uid+`","state":"suspended"}`)
	f.mu.Lock()
	before := len(f.tried)
	f.mu.Unlock()
	s.ok("boss", "accountSetState", `{"id":"`+uid+`","state":"active"}`)
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.tried) != before {
		t.Errorf("la réactivation a lancé des arrêts : %v", f.tried[before:])
	}
}

// Audit : une ligne account.stop par projet (ok, err courte), sans texte du moteur.
func TestAccountsStop278AuditPerProject(t *testing.T) {
	s, _, uid := newStop278(t)
	s.ok("boss", "accountSetState", `{"id":"`+uid+`","state":"suspended"}`)
	seen := map[string]map[string]any{}
	for _, l := range s.auditRows() {
		if l["method"] == "account.stop" {
			p, _ := l["project"].(string)
			seen[p] = l
			if l["user"] != "boss" || l["target"] != uid {
				t.Errorf("auteur/cible : %v", l)
			}
		}
		if strings.Contains(asJSON(l), "secret-moteur-xyz") {
			t.Errorf("texte du moteur dans le journal : %v", l)
		}
	}
	if len(seen) != 3 {
		t.Errorf("%d lignes account.stop, 3 attendues : %v", len(seen), seen)
	}
	if seen["c/ko"] == nil || seen["c/ko"]["ok"] != false || seen["c/a"]["ok"] != true {
		t.Errorf("ok/err : ko=%v a=%v", seen["c/ko"], seen["c/a"])
	}
}

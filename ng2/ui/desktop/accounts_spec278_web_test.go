package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

// #278 (v8.1.0, test-writer) — méthodes R1 account* et page /access-request, écrits depuis contracts/accounts.md §5–§8 et
// auth.md §10 avant le code (le LOT-1.2 n'était pas livré). Passe par le vrai gestionnaire HTTP du mode proxy (helpers de
// accounts_spec261_web_test.go). Hypothèses signalées dans _work/handoff/test-writer-lot1.2.md.

// call : POST /api/call ; rend le résultat décodé (map) et le corps brut.
func (s *s261web) call(user, method, args string) (map[string]any, string) {
	s.t.Helper()
	_, body := s.req("POST", "/api/call", s.host, user, `{"method":"`+method+`","args":`+args+`}`)
	var v struct {
		Result map[string]any `json:"result"`
	}
	_ = json.Unmarshal([]byte(body), &v)
	return v.Result, body
}

func (s *s261web) ok(user, method, args string) map[string]any {
	s.t.Helper()
	r, body := s.call(user, method, args)
	if r == nil || r["ok"] != true {
		s.t.Fatalf("%s %s : %.300s", method, args, body)
	}
	return r
}

func (s *s261web) code(user, method, args string) string {
	s.t.Helper()
	r, body := s.call(user, method, args)
	if r == nil || r["ok"] == true {
		s.t.Fatalf("%s %s : refus attendu, reçu %.300s", method, args, body)
	}
	c, _ := r["code"].(string)
	return c
}

// pending : dépose une demande par le registre (la page est testée à part).
func (s *s261web) pending(login string) string {
	s.t.Helper()
	uid := s.uid(login)
	if _, err := s.reg.Request(uid, login, "", 0); err != nil {
		s.t.Fatal(err)
	}
	return uid
}

func (s *s261web) active(login, role string) string {
	s.t.Helper()
	uid := s.pending(login)
	if _, err := s.reg.DecideRequest("local-admin", uid, true, role, nil, ""); err != nil {
		s.t.Fatal(err)
	}
	return uid
}

func (s *s261web) auditRows() []map[string]any {
	b, _ := os.ReadFile(filepath.Join(s.auditDir, "audit.jsonl"))
	var out []map[string]any
	for _, l := range strings.Split(string(b), "\n") {
		var m map[string]any
		if json.Unmarshal([]byte(l), &m) == nil {
			out = append(out, m)
		}
	}
	return out
}

var s278Methods = map[string]string{
	"accountList":         `{}`,
	"accountDecide":       `{"id":"github-1","decision":"accept"}`,
	"accountSetRole":      `{"id":"github-1","role":"admin"}`,
	"accountSetState":     `{"id":"github-1","state":"suspended"}`,
	"accountRevoke":       `{"id":"github-1"}`,
	"accountStopProjects": `{"id":"github-1"}`,
	"accountForget":       `{"id":"github-1"}`,
	"accountSetLimits":    `{"id":"github-1","maxProjects":3}`,
}

// Un `user` (liste Helm ou registre) n'appelle aucune méthode account* : refus R1, rien ne change (auth.md §10).
func TestAccountsWeb278MethodsRefusedToUser(t *testing.T) {
	s := newS261Web(t, "boss", "bob")
	carol := s.active("carol", core.RoleUser)
	victim := s.pending("dave")
	for who, login := range map[string]string{"user Helm": "bob", "user du registre": "carol"} {
		for m, args := range s278Methods {
			t.Run(who+"/"+m, func(t *testing.T) {
				r, body := s.call(login, m, strings.ReplaceAll(args, "github-1", victim))
				if r != nil && r["ok"] == true {
					t.Fatalf("%s admis à un user : %.200s", m, body)
				}
				if !strings.Contains(body, "forbidden") {
					t.Errorf("%s : refus R1 « forbidden » attendu, reçu %.200s", m, body)
				}
			})
		}
	}
	if v, _ := s.reg.Decide(victim, ""); v.State != core.AccountPending {
		t.Errorf("la cible a changé d'état : %s", v.State)
	}
	if v, _ := s.reg.Decide(carol, ""); v.State != core.AccountActive {
		t.Errorf("carol a changé d'état : %s", v.State)
	}
}

// Les refus R1 sont journalisés (ok false, err forbidden) et jamais agrégés.
func TestAccountsWeb278RefusalIsAudited(t *testing.T) {
	s := newS261Web(t, "boss", "bob")
	s.call("bob", "accountRevoke", `{"id":"github-1"}`)
	found := false
	for _, l := range s.auditRows() {
		if l["method"] == "accountRevoke" && l["user"] == "bob" && l["ok"] == false {
			found = true
		}
	}
	if !found {
		t.Error("refus de accountRevoke absent du journal")
	}
}

// userList est retirée (remplacée par accountList) : plus appelable, même par un admin.
func TestAccountsWeb278UserListRemoved(t *testing.T) {
	s := newS261Web(t, "boss", "")
	r, body := s.call("boss", "userList", `{}`)
	if r != nil && r["ok"] == true {
		t.Errorf("userList encore servie : %.200s", body)
	}
	if _, known := core.ClassOf("userList"); known {
		t.Error("userList toujours classée")
	}
	for _, m := range []string{"accountList", "accountDecide", "accountSetRole", "accountSetState", "accountRevoke", "accountStopProjects", "accountForget", "accountSetLimits"} {
		if c, known := core.ClassOf(m); !known || c != core.ClassR1 {
			t.Errorf("%s : classe %v (connue %v), R1 attendue", m, c, known)
		}
	}
}

func s278List(t *testing.T, s *s261web, state string) map[string]any {
	t.Helper()
	args := `{}`
	if state != "" {
		args = `{"state":"` + state + `"}`
	}
	return s.ok("boss", "accountList", args)
}

func s278Accounts(r map[string]any) []map[string]any {
	var out []map[string]any
	if l, _ := r["accounts"].([]any); l != nil {
		for _, a := range l {
			if m, ok := a.(map[string]any); ok {
				out = append(out, m)
			}
		}
	}
	return out
}

// accountList : compteurs, filtre par état, marque Helm, plafond et inscription.
func TestAccountsWeb278List(t *testing.T) {
	s := newS261Web(t, "boss", "bob")
	s.pending("p1")
	s.pending("p2")
	s.active("a1", core.RoleUser)
	su := s.active("a2", core.RoleUser)
	s.reg.SetState("local-admin", su, core.AccountSuspended, "")
	r := s278List(t, s, "")
	counts, _ := r["counts"].(map[string]any)
	for k, want := range map[string]float64{"pending": 2, "active": 1, "suspended": 1, "rejected": 0, "revoked": 0} {
		if got, _ := counts[k].(float64); got != want {
			t.Errorf("counts.%s = %v, attendu %v", k, counts[k], want)
		}
	}
	if _, has := r["registration"]; !has {
		t.Error("champ registration absent")
	}
	if _, has := r["maxPending"]; !has {
		t.Error("champ maxPending absent")
	}
	if d, _ := r["defaults"].(map[string]any); d == nil || d["maxProjects"] == nil || d["maxRunning"] == nil {
		t.Errorf("defaults absents : %v", r["defaults"])
	}
	for _, f := range []struct {
		state string
		want  int
	}{{"pending", 2}, {"active", 1}, {"suspended", 1}, {"rejected", 0}} {
		got := s278Accounts(s278List(t, s, f.state))
		if len(got) != f.want {
			t.Errorf("filtre %s : %d comptes, attendu %d", f.state, len(got), f.want)
		}
		for _, a := range got {
			if f.state != "all" && a["state"] != f.state {
				t.Errorf("filtre %s : compte %v", f.state, a["state"])
			}
		}
	}
	// les comptes Helm sont marqués et filtrables
	helm := s278Accounts(s278List(t, s, "helm"))
	for _, a := range helm {
		if a["managed"] == nil || a["managed"] == "" {
			t.Errorf("filtre helm : compte non marqué %v", a)
		}
	}
	for _, a := range s278Accounts(s278List(t, s, "")) {
		if a["login"] == "bob" && a["managed"] != "helm-user" {
			t.Errorf("bob : managed = %v, helm-user attendu", a["managed"])
		}
		if a["login"] == "boss" && a["managed"] != "helm-admin" {
			t.Errorf("boss : managed = %v, helm-admin attendu", a["managed"])
		}
	}
}

// Décision (accept / reject) : états, rôle, limites, motif ; codes d'erreur du contrat.
func TestAccountsWeb278Decide(t *testing.T) {
	s := newS261Web(t, "boss", "")
	a, b := s.pending("alice"), s.pending("bruno")
	r := s.ok("boss", "accountDecide", `{"id":"`+a+`","decision":"accept","role":"admin","limits":{"maxProjects":7}}`)
	if acc, _ := r["account"].(map[string]any); acc == nil || acc["state"] != "active" || acc["role"] != "admin" {
		t.Errorf("acceptation : %v", r["account"])
	}
	if e, _, _ := s.reg.Lookup(a); e.Limits.MaxProjects == nil || *e.Limits.MaxProjects != 7 {
		t.Errorf("limites non enregistrées : %+v", e.Limits)
	}
	s.ok("boss", "accountDecide", `{"id":"`+b+`","decision":"reject","reason":"réservé à l'équipe infra"}`)
	if e, _, _ := s.reg.Lookup(b); e.State != core.AccountRejected || e.Reason != "réservé à l'équipe infra" {
		t.Errorf("refus : %+v", e)
	}
	for _, c := range []struct{ args, want string }{
		{`{"id":"` + a + `","decision":"accept"}`, "transition"},
		{`{"id":"github-404","decision":"accept"}`, "unknown"},
		{`{"id":"` + s.pending("carl") + `","decision":"accept","role":"root"}`, "invalid"},
		{`{"id":"` + s.pending("dora") + `","decision":"peut-etre"}`, "invalid"},
		{`{"id":"` + s.pending("emil") + `","decision":"accept","limits":{"maxProjects":0}}`, "invalid"},
		{`{"id":"` + s.pending("fred") + `","decision":"accept","limits":{"maxRunning":1001}}`, "invalid"},
	} {
		if got := s.code("boss", "accountDecide", c.args); got != c.want {
			t.Errorf("accountDecide %s : code %q, attendu %q", c.args, got, c.want)
		}
	}
}

// Rôle, suspension, réactivation, révocation, oubli : codes et réponses ; `stopped` à la suspension et à la révocation.
func TestAccountsWeb278StateMethods(t *testing.T) {
	s := newS261Web(t, "boss", "")
	a := s.active("alice", core.RoleUser)
	s.ok("boss", "accountSetRole", `{"id":"`+a+`","role":"admin"}`)
	if r := s.ok("boss", "accountSetState", `{"id":"`+a+`","state":"suspended","reason":"pause"}`); r["stopped"] == nil {
		t.Errorf("suspension sans « stopped » : %v", r)
	}
	if v, _ := s.reg.Decide(a, ""); v.State != core.AccountSuspended {
		t.Errorf("état après suspension : %s", v.State)
	}
	if r := s.ok("boss", "accountSetState", `{"id":"`+a+`","state":"active"}`); r["ok"] != true {
		t.Error("réactivation")
	}
	if r := s.ok("boss", "accountRevoke", `{"id":"`+a+`","reason":"départ"}`); r["stopped"] == nil {
		t.Errorf("révocation sans « stopped » : %v", r)
	}
	if got := s.code("boss", "accountSetRole", `{"id":"`+a+`","role":"user"}`); got != "transition" {
		t.Errorf("rôle d'un révoqué : %q", got)
	}
	s.ok("boss", "accountForget", `{"id":"`+a+`"}`)
	if v, _ := s.reg.Decide(a, ""); v.State != core.AccountUnknown {
		t.Errorf("après oubli : %s", v.State)
	}
	if got := s.code("boss", "accountForget", `{"id":"`+a+`"}`); got != "unknown" {
		t.Errorf("oubli d'un inconnu : %q", got)
	}
	if got := s.code("boss", "accountSetState", `{"id":"`+s.active("zed", core.RoleUser)+`","state":"revoked"}`); got != "invalid" {
		t.Errorf("état revoked par accountSetState : %q", got)
	}
}

// Garde-fous par la méthode : self, helm, last-admin (admin Helm « boss » : ses entrées de registre n'y changent rien).
func TestAccountsWeb278Guards(t *testing.T) {
	s := newS261Web(t, "boss", "bob")
	boss, bob := s.uid("boss"), s.uid("bob")
	for _, c := range []struct{ m, args, want string }{
		{"accountSetState", `{"id":"` + boss + `","state":"suspended"}`, "self"},
		{"accountRevoke", `{"id":"` + boss + `"}`, "self"},
		{"accountSetRole", `{"id":"` + boss + `","role":"user"}`, "self"},
		{"accountSetState", `{"id":"` + bob + `","state":"suspended"}`, "helm"},
		{"accountSetRole", `{"id":"` + bob + `","role":"admin"}`, "helm"},
		{"accountRevoke", `{"id":"` + bob + `"}`, "helm"},
		{"accountSetState", `{"id":"github-404","state":"suspended"}`, "unknown"},
	} {
		if got := s.code("boss", c.m, c.args); got != c.want {
			t.Errorf("%s %s : code %q, attendu %q", c.m, c.args, got, c.want)
		}
	}
	// les limites restent réglables : soi-même et compte Helm
	for _, id := range []string{boss, bob} {
		if r := s.ok("boss", "accountSetLimits", `{"id":"`+id+`","maxProjects":9,"maxRunning":2}`); r["ok"] != true {
			t.Errorf("limites de %s", id)
		}
	}
}

// Dernier administrateur : un admin du registre ne peut suspendre le dernier admin effectif (Helm = aucun ici).
func TestAccountsWeb278LastAdmin(t *testing.T) {
	s := newS261Web(t, "", "")
	adm := s.active("root1", core.RoleAdmin)
	// admin@local est actif (hôte admis) : il compte → un autre admin n'est pas le dernier
	if r, _ := s.call("root1", "accountList", `{}`); r == nil {
		t.Skip("registre sans administrateur Helm : accountList indisponible")
	}
	got := s.code(core.LocalAdminLogin, "accountSetState", `{"id":"`+adm+`","state":"suspended"}`)
	if got == "last-admin" {
		t.Error("admin@local activé compte comme administrateur effectif")
	}
}

// Limites par méthode : null = défaut global, valeurs hors 1–1000 refusées, compte inconnu refusé.
func TestAccountsWeb278SetLimits(t *testing.T) {
	s := newS261Web(t, "boss", "")
	a := s.active("alice", core.RoleUser)
	r := s.ok("boss", "accountSetLimits", `{"id":"`+a+`","maxProjects":5,"maxRunning":2}`)
	acc, _ := r["account"].(map[string]any)
	lim, _ := acc["limits"].(map[string]any)
	if lim["maxProjects"] != float64(5) || lim["maxRunning"] != float64(2) {
		t.Errorf("limites : %v", lim)
	}
	if cu, _ := lim["custom"].(map[string]any); cu["maxProjects"] != true || cu["maxRunning"] != true {
		t.Errorf("custom : %v", lim["custom"])
	}
	r = s.ok("boss", "accountSetLimits", `{"id":"`+a+`","maxProjects":null}`)
	acc, _ = r["account"].(map[string]any)
	lim, _ = acc["limits"].(map[string]any)
	if cu, _ := lim["custom"].(map[string]any); cu["maxProjects"] != false || cu["maxRunning"] != true {
		t.Errorf("après null : custom %v", lim["custom"])
	}
	for _, bad := range []string{`0`, `1001`, `-3`, `"x"`, `2.5`} {
		if got := s.code("boss", "accountSetLimits", `{"id":"`+a+`","maxRunning":`+bad+`}`); got != "invalid" {
			t.Errorf("maxRunning %s : code %q", bad, got)
		}
	}
	if got := s.code("boss", "accountSetLimits", `{"id":"github-404","maxProjects":2}`); got != "unknown" {
		t.Errorf("inconnu : %q", got)
	}
}

// Audit (§8) : une ligne account.* par action avec l'auteur et le motif ; le message du demandeur n'y figure jamais.
func TestAccountsWeb278Audit(t *testing.T) {
	s := newS261Web(t, "boss", "")
	uid := s.uid("alice")
	if _, err := s.reg.Request(uid, "alice", "message-secret-du-demandeur", 0); err != nil {
		t.Fatal(err)
	}
	s.ok("boss", "accountDecide", `{"id":"`+uid+`","decision":"accept","reason":"bienvenue"}`)
	s.ok("boss", "accountSetRole", `{"id":"`+uid+`","role":"admin"}`)
	s.ok("boss", "accountSetState", `{"id":"`+uid+`","state":"suspended","reason":"pause"}`)
	s.ok("boss", "accountSetState", `{"id":"`+uid+`","state":"active"}`)
	s.ok("boss", "accountSetLimits", `{"id":"`+uid+`","maxProjects":4}`)
	s.ok("boss", "accountRevoke", `{"id":"`+uid+`","reason":"départ"}`)
	s.ok("boss", "accountForget", `{"id":"`+uid+`"}`)
	seen := map[string]map[string]any{}
	for _, l := range s.auditRows() {
		if m, _ := l["method"].(string); strings.HasPrefix(m, "account.") {
			seen[m] = l
			if l["user"] != "boss" || l["role"] != "admin" || l["target"] != uid {
				t.Errorf("%s : auteur/cible incorrects %v", m, l)
			}
			if l["kind"] == "agg" {
				t.Errorf("%s agrégée", m)
			}
		}
		if strings.Contains(asJSON(l), "message-secret-du-demandeur") {
			t.Errorf("message du demandeur dans le journal : %v", l)
		}
	}
	for _, m := range []string{"account.accept", "account.role", "account.suspend", "account.reactivate", "account.limits", "account.revoke", "account.forget"} {
		if seen[m] == nil {
			t.Errorf("ligne %s absente du journal", m)
		}
	}
	if seen["account.accept"]["reason"] != "bienvenue" || seen["account.revoke"]["reason"] != "départ" {
		t.Errorf("motifs : accept=%v revoke=%v", seen["account.accept"]["reason"], seen["account.revoke"]["reason"])
	}
}

func asJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

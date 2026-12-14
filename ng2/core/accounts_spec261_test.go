package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// #261 (v8.1.0, test-writer) — registre des comptes, écrit depuis contracts/accounts.md §1–§3 et §5 (le code n'était pas
// final). Complète accounts_dev_test.go (cas nominaux) : table des transitions refusées, garde-fous, listes Helm
// prioritaires, formats, refus fermé, cache. Aucun sleep : la période de contrôle du fichier est ramenée à 0.

func s261(t *testing.T, admins, users, local string) *AccountRegistry {
	t.Helper()
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	t.Cleanup(SetRegistryStatEveryForTest(0))
	c, err := ParseAuthConf(admins, users, local)
	if err != nil {
		t.Fatal(err)
	}
	return NewAccountRegistry(c)
}

func s261Code(t *testing.T, what string, err error, want string) {
	t.Helper()
	if got := AccountErrCode(err); got != want {
		t.Errorf("%s : code %q (erreur %v), attendu %q", what, got, err, want)
	}
}

// s261State : amène un compte (github-<n>) à l'état voulu par les seules opérations publiques.
func s261State(t *testing.T, r *AccountRegistry, uid, state string) {
	t.Helper()
	if _, err := r.Request(uid, "l-"+uid, "", 0); err != nil {
		t.Fatal(err)
	}
	var err error
	adm := "github-adm"
	if uid == adm {
		adm = "github-other" // jamais soi-même
	}
	switch state {
	case AccountPending:
	case AccountRejected:
		_, err = r.DecideRequest(adm, uid, false, "", nil, "non")
	case AccountActive, AccountSuspended, AccountRevoked:
		if _, err = r.DecideRequest(adm, uid, true, RoleUser, nil, ""); err != nil {
			break
		}
		switch state {
		case AccountSuspended:
			_, err = r.SetState(adm, uid, AccountSuspended, "")
		case AccountRevoked:
			_, err = r.Revoke(adm, uid, "")
		}
	}
	if err != nil {
		t.Fatalf("préparation %s : %v", state, err)
	}
}

// Transitions du §2 : toute transition hors tableau est refusée (code transition), l'état ne bouge pas.
func TestAccounts261RefusedTransitions(t *testing.T) {
	type op struct {
		name string
		do   func(r *AccountRegistry, uid string) error
	}
	ops := []op{
		{"accept", func(r *AccountRegistry, u string) error {
			_, e := r.DecideRequest("github-adm", u, true, RoleUser, nil, "")
			return e
		}},
		{"reject", func(r *AccountRegistry, u string) error {
			_, e := r.DecideRequest("github-adm", u, false, "", nil, "")
			return e
		}},
		{"suspend", func(r *AccountRegistry, u string) error {
			_, e := r.SetState("github-adm", u, AccountSuspended, "")
			return e
		}},
		{"reactivate", func(r *AccountRegistry, u string) error {
			_, e := r.SetState("github-adm", u, AccountActive, "")
			return e
		}},
		{"revoke", func(r *AccountRegistry, u string) error { _, e := r.Revoke("github-adm", u, ""); return e }},
		{"forget", func(r *AccountRegistry, u string) error { return r.Forget("github-adm", u) }},
		{"role", func(r *AccountRegistry, u string) error { _, e := r.SetRole("github-adm", u, RoleAdmin); return e }},
	}
	allowed := map[string][]string{ // état de départ → opérations admises
		AccountPending:   {"accept", "reject"},
		AccountActive:    {"suspend", "revoke", "role"},
		AccountSuspended: {"reactivate", "revoke"},
		AccountRejected:  {"forget"},
		AccountRevoked:   {"forget"},
	}
	for from, ok := range allowed {
		for _, o := range ops {
			t.Run(from+"/"+o.name, func(t *testing.T) {
				r := s261(t, "boss", "", "")
				s261State(t, r, "github-1", from)
				err := o.do(r, "github-1")
				permitted := false
				for _, a := range ok {
					permitted = permitted || a == o.name
				}
				if permitted {
					if err != nil {
						t.Fatalf("transition admise refusée : %v", err)
					}
					return
				}
				s261Code(t, from+" → "+o.name, err, AcctErrTransition)
				if v, _ := r.Decide("github-1", ""); v.State != from {
					t.Errorf("l'état a changé malgré le refus : %s → %s", from, v.State)
				}
			})
		}
	}
}

// Compte absent du registre : unknown pour toute opération ciblée.
func TestAccounts261UnknownTarget(t *testing.T) {
	r := s261(t, "boss", "", "")
	_, e1 := r.DecideRequest("github-adm", "github-404", true, RoleUser, nil, "")
	_, e2 := r.SetRole("github-adm", "github-404", RoleUser)
	_, e3 := r.SetState("github-adm", "github-404", AccountSuspended, "")
	_, e4 := r.Revoke("github-adm", "github-404", "")
	e5 := r.Forget("github-adm", "github-404")
	for i, e := range []error{e1, e2, e3, e4, e5} {
		s261Code(t, fmt.Sprintf("opération %d", i), e, AcctErrUnknown)
	}
	if _, ok, err := r.Lookup("github-404"); ok || err != nil {
		t.Errorf("Lookup d'un inconnu : %v %v", ok, err)
	}
}

// Refusée ou révoquée : aucune nouvelle demande tant que la trace existe ; après Forget le login peut redemander.
func TestAccounts261NoNewRequestUntilForgotten(t *testing.T) {
	for _, st := range []string{AccountRejected, AccountRevoked} {
		t.Run(st, func(t *testing.T) {
			r := s261(t, "boss", "", "")
			s261State(t, r, "github-1", st)
			e, err := r.Request("github-1", "l-github-1", "je reviens", 0)
			if err != nil || e.State != st {
				t.Fatalf("nouvelle demande : état %q, erreur %v (l'état doit rester %s)", e.State, err, st)
			}
			if e.Message == "je reviens" {
				t.Error("le message de la nouvelle demande a écrasé la trace")
			}
			if err := r.Forget("github-adm", "github-1"); err != nil {
				t.Fatal(err)
			}
			if v, _ := r.Decide("github-1", ""); v.State != AccountUnknown {
				t.Fatalf("après Forget : %s", v.State)
			}
			if e, err = r.Request("github-1", "l-github-1", "", 0); err != nil || e.State != AccountPending {
				t.Fatalf("redemande après Forget : %q %v", e.State, err)
			}
		})
	}
}

// Une demande déjà en attente ou un compte actif : idempotente, rien ne change.
func TestAccounts261RequestIdempotent(t *testing.T) {
	r := s261(t, "boss", "", "")
	e1, _ := r.Request("github-1", "alice", "un", 0)
	e2, err := r.Request("github-1", "alice", "deux", 0)
	if err != nil || e2.State != AccountPending || e2.Message != "un" || !e2.RequestedAt.Equal(e1.RequestedAt) {
		t.Errorf("deuxième demande : %+v %v", e2, err)
	}
	if n := len(e2.History); n != 1 {
		t.Errorf("historique = %d lignes, 1 attendue", n)
	}
}

// Plafond de demandes en attente : au plafond, rien n'est écrit (code closed) ; une décision libère une place.
func TestAccounts261MaxPending(t *testing.T) {
	r := s261(t, "boss", "", "")
	for i := 1; i <= 2; i++ {
		if _, err := r.Request(fmt.Sprintf("github-%d", i), fmt.Sprintf("u%d", i), "", 2); err != nil {
			t.Fatal(err)
		}
	}
	_, err := r.Request("github-3", "u3", "", 2)
	s261Code(t, "3e demande, plafond 2", err, AcctErrClosed)
	if _, ok, _ := r.Lookup("github-3"); ok {
		t.Error("entrée écrite malgré le plafond")
	}
	if n := r.PendingCount(); n != 2 {
		t.Errorf("PendingCount = %d, 2 attendu", n)
	}
	if _, err := r.DecideRequest("github-adm", "github-1", false, "", nil, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Request("github-3", "u3", "", 2); err != nil {
		t.Errorf("place libérée par la décision : %v", err)
	}
}

// Garde-fou self : ni état ni rôle sur sa propre identité, pour toutes les opérations ; limites propres autorisées.
func TestAccounts261SelfGuard(t *testing.T) {
	r := s261(t, "", "", "")
	s261State(t, r, "github-adm", AccountActive)
	s261Code(t, "SetState", func() error { _, e := r.SetState("github-adm", "github-adm", AccountSuspended, ""); return e }(), AcctErrSelf)
	s261Code(t, "Revoke", func() error { _, e := r.Revoke("github-adm", "github-adm", ""); return e }(), AcctErrSelf)
	s261Code(t, "SetRole", func() error { _, e := r.SetRole("github-adm", "github-adm", RoleAdmin); return e }(), AcctErrSelf)
	five := 5
	if _, err := r.SetLimits("github-adm", LimitPatch{Set: true, Val: &five}, LimitPatch{}); err != nil {
		t.Errorf("limites de soi-même : %v", err)
	}
}

// Dernier administrateur effectif (§2) : seuls comptent les admins `active` du registre, CL_AUTH_ADMINS et admin@local.
func TestAccounts261LastAdminCounting(t *testing.T) {
	mk := func(t *testing.T, admins, local string) *AccountRegistry {
		r := s261(t, admins, "", local)
		s261State(t, r, "github-1", AccountPending)
		if _, err := r.DecideRequest("github-adm", "github-1", true, RoleAdmin, nil, ""); err != nil {
			t.Fatal(err)
		}
		return r
	}
	demote := func(r *AccountRegistry) error { _, e := r.SetRole("github-adm", "github-1", RoleUser); return e }
	t.Run("seul", func(t *testing.T) { s261Code(t, "dernier admin", demote(mk(t, "", "")), AcctErrLastAdmin) })
	t.Run("admin Helm compte", func(t *testing.T) {
		if err := demote(mk(t, "boss", "")); err != nil {
			t.Errorf("un admin Helm existe : %v", err)
		}
	})
	t.Run("admin@local actif compte", func(t *testing.T) {
		if err := demote(mk(t, "", "launcher.internal")); err != nil {
			t.Errorf("admin@local activé : %v", err)
		}
	})
	t.Run("autre admin du registre suspendu ne compte pas", func(t *testing.T) {
		r := mk(t, "", "")
		s261State(t, r, "github-2", AccountPending)
		if _, err := r.DecideRequest("github-adm", "github-2", true, RoleAdmin, nil, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := r.SetState("github-1", "github-2", AccountSuspended, ""); err != nil {
			t.Fatal(err)
		}
		s261Code(t, "dernier admin actif", demote(r), AcctErrLastAdmin)
	})
	t.Run("suspendre ou révoquer un user n'est pas limité", func(t *testing.T) {
		r := mk(t, "", "")
		s261State(t, r, "github-2", AccountActive)
		if _, err := r.SetState("github-1", "github-2", AccountSuspended, ""); err != nil {
			t.Errorf("suspension d'un user : %v", err)
		}
	})
}

// Listes Helm (§3) : prioritaires, hors registre pour l'état et le rôle, limites réglables ; retirées de la liste, elles
// retournent au registre.
func TestAccounts261HelmListsPriority(t *testing.T) {
	r := s261(t, "boss", "worker", "")
	// compte inscrit avant d'être listé, puis listé : état et rôle figés
	if _, err := r.Request("github-7", "worker2", "", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DecideRequest("github-adm", "github-7", true, RoleUser, nil, ""); err != nil {
		t.Fatal(err)
	}
	conf, _ := ParseAuthConf("boss", "worker,worker2", "")
	r2 := NewAccountRegistry(conf)
	_, e1 := r2.SetState("github-adm", "github-7", AccountSuspended, "")
	_, e2 := r2.SetRole("github-adm", "github-7", RoleAdmin)
	_, e3 := r2.Revoke("github-adm", "github-7", "")
	e4 := r2.Forget("github-adm", "github-7")
	for i, e := range []error{e1, e2, e3, e4} {
		s261Code(t, fmt.Sprintf("compte Helm, opération %d", i), e, AcctErrHelm)
	}
	if k := r2.ManagedKind("github-7", "worker2"); k != "helm-user" {
		t.Errorf("ManagedKind = %q, helm-user attendu", k)
	}
	if k := r2.ManagedKind("github-8", "boss"); k != "helm-admin" {
		t.Errorf("ManagedKind admin = %q", k)
	}
	if k := r2.ManagedKind("github-9", "inconnu"); k != "" {
		t.Errorf("ManagedKind d'un compte du registre = %q", k)
	}
	// limites réglables
	two := 2
	e, err := r2.SetLimits("github-7", LimitPatch{Set: true, Val: &two}, LimitPatch{})
	if err != nil || e.Limits.MaxProjects == nil || *e.Limits.MaxProjects != 2 {
		t.Errorf("limites d'un compte Helm : %+v %v", e.Limits, err)
	}
	// retiré de la liste : l'entrée du registre (active, user) redevient celle qui décide
	if v, _ := r.Decide("github-7", "worker2"); v.State != AccountActive || v.Role != RoleUser {
		t.Errorf("retiré des listes, retour au registre : %+v", v)
	}
	if _, err := r.SetState("github-adm", "github-7", AccountSuspended, ""); err != nil {
		t.Errorf("plus Helm, suspension : %v", err)
	}
}

// Aucun import des listes : le registre ne contient aucune entrée de compte listé tant que personne n'en règle les limites.
func TestAccounts261NoImportOfHelmLists(t *testing.T) {
	r := s261(t, "boss", "worker", "launcher.internal")
	if _, err := r.Request("github-1", "boss", "", 0); AccountErrCode(err) != AcctErrHelm {
		t.Fatalf("demande d'un admin Helm : %v", err)
	}
	if _, err := r.Request("github-2", "WORKER", "", 0); AccountErrCode(err) != AcctErrHelm {
		t.Fatalf("demande d'un user Helm (casse différente) : %v", err)
	}
	m, err := r.Snapshot()
	if err != nil || len(m) != 0 {
		t.Errorf("registre = %v %v, vide attendu", m, err)
	}
	if _, err := os.Stat(RegistryPath()); err == nil {
		t.Error("registry.json créé sans écriture utile")
	}
}

// Limites (§1, §5) : 1 à 1000, nil = défaut, entrée Helm sans limite retirée ; compte du registre inconnu : unknown.
func TestAccounts261Limits(t *testing.T) {
	r := s261(t, "boss", "", "")
	s261State(t, r, "github-1", AccountActive)
	for _, bad := range []int{0, -1, 1001} {
		v := bad
		_, err := r.SetLimits("github-1", LimitPatch{Set: true, Val: &v}, LimitPatch{})
		s261Code(t, fmt.Sprintf("maxProjects %d", bad), err, AcctErrInvalid)
		_, err = r.SetLimits("github-1", LimitPatch{}, LimitPatch{Set: true, Val: &v})
		s261Code(t, fmt.Sprintf("maxRunning %d", bad), err, AcctErrInvalid)
	}
	one, max := 1, 1000
	e, err := r.SetLimits("github-1", LimitPatch{Set: true, Val: &one}, LimitPatch{Set: true, Val: &max})
	if err != nil || *e.Limits.MaxProjects != 1 || *e.Limits.MaxRunning != 1000 {
		t.Fatalf("bornes 1 et 1000 : %+v %v", e.Limits, err)
	}
	// une limite non citée reste inchangée ; Set sans valeur = retour au défaut
	if e, err = r.SetLimits("github-1", LimitPatch{Set: true}, LimitPatch{}); err != nil || e.Limits.MaxProjects != nil || *e.Limits.MaxRunning != 1000 {
		t.Errorf("retour au défaut de maxProjects : %+v %v", e.Limits, err)
	}
	_, err = r.SetLimits("github-404", LimitPatch{Set: true, Val: &one}, LimitPatch{})
	s261Code(t, "compte inconnu", err, AcctErrUnknown)
	// compte Helm : entrée « managed » créée puis retirée quand elle n'a plus de limite
	hr := s261(t, "boss", "", "")
	e, err = hr.SetLimits(LocalAdminID, LimitPatch{Set: true, Val: &one}, LimitPatch{})
	if err != nil || e.Managed != "local" {
		t.Fatalf("limites de local-admin : %+v %v", e, err)
	}
	if _, err = hr.SetLimits(LocalAdminID, LimitPatch{Set: true}, LimitPatch{}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := hr.Lookup(LocalAdminID); ok {
		t.Error("entrée managed vide conservée")
	}
}

// Rôle et acceptation : valeurs invalides refusées sans écriture ; acceptation sans rôle = user.
func TestAccounts261RoleValidation(t *testing.T) {
	r := s261(t, "boss", "", "")
	s261State(t, r, "github-1", AccountPending)
	_, err := r.DecideRequest("github-adm", "github-1", true, "root", nil, "")
	s261Code(t, "rôle root", err, AcctErrInvalid)
	zero := 0
	_, err = r.DecideRequest("github-adm", "github-1", true, RoleUser, &AccountLimits{MaxProjects: &zero}, "")
	s261Code(t, "limites invalides à l'acceptation", err, AcctErrInvalid)
	if v, _ := r.Decide("github-1", ""); v.State != AccountPending {
		t.Fatalf("refus invalide : l'état a bougé (%s)", v.State)
	}
	if e, err := r.DecideRequest("github-adm", "github-1", true, "", nil, ""); err != nil || e.Role != RoleUser {
		t.Fatalf("acceptation sans rôle : %+v %v", e, err)
	}
	_, err = r.SetRole("github-adm", "github-1", "")
	s261Code(t, "rôle vide", err, AcctErrInvalid)
	_, err = r.SetState("github-adm", "github-1", AccountRevoked, "")
	s261Code(t, "SetState revoked", err, AcctErrInvalid)
}

// Un compte suspendu ou révoqué n'a aucun rôle (Decide) ; seul `active` en a un.
func TestAccounts261OnlyActiveHasRole(t *testing.T) {
	r := s261(t, "boss", "", "")
	for _, st := range []string{AccountPending, AccountRejected, AccountSuspended, AccountRevoked} {
		uid := "github-" + st
		s261State(t, r, uid, st)
		v, err := r.Decide(uid, "")
		if err != nil || v.Role != "" || v.State != st {
			t.Errorf("%s : %+v %v", st, v, err)
		}
	}
	if v, _ := r.Decide("github-jamais", ""); v.State != AccountUnknown || v.Role != "" {
		t.Errorf("inconnu : %+v", v)
	}
}

// Texte brut (§1) : message et motif sans caractère de contrôle, ≤ 280 caractères ; historique ≤ 20 lignes.
func TestAccounts261TextAndHistory(t *testing.T) {
	r := s261(t, "boss", "", "")
	long := strings.Repeat("é", 400) + "\x00\x07fin"
	e, err := r.Request("github-1", "a", "ligne1\r\nligne2\x1b[31m "+long, 0)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(e.Message, "\x00\x07\x1b\r\n") {
		t.Errorf("caractères de contrôle conservés : %q", e.Message)
	}
	if n := len([]rune(e.Message)); n > 280 {
		t.Errorf("message de %d caractères, 280 au plus", n)
	}
	if _, err := r.DecideRequest("github-adm", "github-1", true, RoleUser, nil, "ok\x00"+long); err != nil {
		t.Fatal(err)
	}
	var last AccountEntry
	for i := 0; i < 30; i++ { // alternance suspension / réactivation : 60 lignes d'historique générées
		st := AccountSuspended
		if i%2 == 1 {
			st = AccountActive
		}
		if last, err = r.SetState("github-adm", "github-1", st, "r"); err != nil {
			t.Fatal(err)
		}
	}
	if len(last.History) != 20 {
		t.Errorf("historique = %d lignes, 20 attendues", len(last.History))
	}
	if n := len([]rune(last.Reason)); n > 280 || strings.ContainsRune(last.Reason, 0) {
		t.Errorf("motif non normalisé (%d)", n)
	}
	if last.History[len(last.History)-1].Action != "reactivate" {
		t.Errorf("dernière action = %q, les plus anciennes sont retirées", last.History[len(last.History)-1].Action)
	}
}

// Format du fichier (§1) : version 1, clé = identité, droits 0600, .bak = version précédente, aucune écriture si rien ne change.
func TestAccounts261FileFormatAndBackup(t *testing.T) {
	r := s261(t, "boss", "", "")
	s261State(t, r, "github-1", AccountPending)
	first, _ := os.ReadFile(RegistryPath())
	if _, err := r.DecideRequest("github-adm", "github-1", true, RoleAdmin, nil, ""); err != nil {
		t.Fatal(err)
	}
	bak, err := os.ReadFile(RegistryPath() + ".bak")
	if err != nil || string(bak) != string(first) {
		t.Errorf(".bak ≠ version précédente (%v)", err)
	}
	var f struct {
		Version  int                       `json:"version"`
		Accounts map[string]map[string]any `json:"accounts"`
	}
	b, _ := os.ReadFile(RegistryPath())
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	a := f.Accounts["github-1"]
	if f.Version != 1 || a["state"] != "active" || a["role"] != "admin" || a["login"] != "l-github-1" {
		t.Errorf("format : %s", b)
	}
	if runtime.GOOS != "windows" {
		for _, p := range []string{RegistryPath(), RegistryPath() + ".bak"} {
			if st, err := os.Stat(p); err != nil || st.Mode().Perm() != 0o600 {
				t.Errorf("%s : droits %v (%v), 0600 attendu", filepath.Base(p), st.Mode().Perm(), err)
			}
		}
	}
	// SetRole vers le même rôle : aucune écriture
	before, _ := os.ReadFile(RegistryPath())
	if _, err := r.SetRole("github-adm", "github-1", RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(RegistryPath()); string(after) != string(before) {
		t.Error("écriture sans changement")
	}
}

// Registre illisible (§1) : refus fermé pour chaque cause, méthodes en code registry, réparation prise en compte.
func TestAccounts261UnreadableCauses(t *testing.T) {
	good := `{"version":1,"accounts":{"github-1":{"login":"a","state":"active","role":"user"}}}`
	causes := map[string]func(t *testing.T, p string){
		"JSON invalide":    func(t *testing.T, p string) { os.WriteFile(p, []byte("{"), 0o600) },
		"version inconnue": func(t *testing.T, p string) { os.WriteFile(p, []byte(`{"version":2,"accounts":{}}`), 0o600) },
		"trop gros": func(t *testing.T, p string) {
			os.WriteFile(p, []byte(`{"version":1,"accounts":{},"x":"`+strings.Repeat("a", 5<<20)+`"}`), 0o600)
		},
		"lien symbolique": func(t *testing.T, p string) {
			real := p + ".real"
			os.WriteFile(real, []byte(good), 0o600)
			if err := os.Symlink(real, p); err != nil {
				t.Skip("liens symboliques indisponibles")
			}
		},
		"droits trop larges": func(t *testing.T, p string) {
			if runtime.GOOS == "windows" {
				t.Skip("droits POSIX")
			}
			os.WriteFile(p, []byte(good), 0o644)
			os.Chmod(p, 0o644)
		},
	}
	for name, mk := range causes {
		t.Run(name, func(t *testing.T) {
			r := s261(t, "", "", "")
			os.MkdirAll(UsersDir(), 0o700)
			mk(t, RegistryPath())
			if _, err := r.Decide("github-1", "a"); err == nil {
				t.Fatal("refus fermé attendu (Decide sans erreur)")
			}
			if _, _, err := r.Lookup("github-1"); err == nil {
				t.Error("Lookup sans erreur")
			}
			if r.Err() == nil {
				t.Error("Err() nil")
			}
			_, err := r.Request("github-2", "b", "", 0)
			s261Code(t, "Request", err, AcctErrRegistry)
			_, err = r.SetRole("github-adm", "github-1", RoleAdmin)
			s261Code(t, "SetRole", err, AcctErrRegistry)
			if b, _ := os.ReadFile(RegistryPath()); name == "JSON invalide" && string(b) != "{" {
				t.Error("le fichier illisible a été réécrit")
			}
			// aucune restauration automatique depuis .bak
			if _, err := os.Stat(RegistryPath() + ".bak"); err == nil {
				t.Error(".bak créé sur un registre illisible")
			}
		})
	}
	t.Run("réparation", func(t *testing.T) {
		r := s261(t, "", "", "")
		os.MkdirAll(UsersDir(), 0o700)
		os.WriteFile(RegistryPath(), []byte("{"), 0o600)
		if _, err := r.Decide("github-1", "a"); err == nil {
			t.Fatal("refus attendu")
		}
		os.Remove(RegistryPath())
		os.WriteFile(RegistryPath(), []byte(good), 0o600)
		if v, err := r.Decide("github-1", "a"); err != nil || v.State != AccountActive {
			t.Fatalf("après réparation : %+v %v", v, err)
		}
	})
}

// Audit registry.unreadable : au plus une fois par minute (une seule alerte pour des lectures répétées).
func TestAccounts261UnreadableWarnsOnce(t *testing.T) {
	r := s261(t, "", "", "")
	os.MkdirAll(UsersDir(), 0o700)
	os.WriteFile(RegistryPath(), []byte("{"), 0o600)
	var n atomic.Int32
	r.OnUnreadable = func(string) { n.Add(1) }
	for i := 0; i < 20; i++ {
		r.Decide("github-1", "a")
	}
	if n.Load() != 1 {
		t.Errorf("%d alertes pour 20 lectures, 1 attendue", n.Load())
	}
}

// Registre absent : vide, aucun fichier créé par une lecture.
func TestAccounts261AbsentIsEmpty(t *testing.T) {
	r := s261(t, "", "", "")
	if v, err := r.Decide("github-1", "a"); err != nil || v.State != AccountUnknown {
		t.Fatalf("%+v %v", v, err)
	}
	if m, err := r.Snapshot(); err != nil || len(m) != 0 {
		t.Fatalf("%v %v", m, err)
	}
	if _, err := os.Stat(RegistryPath()); !os.IsNotExist(err) {
		t.Error("fichier créé par une lecture")
	}
}

// Cache (§1) : une édition du fichier par un tiers est vue (taille/date) et signalée par OnChange pour chaque identité touchée.
func TestAccounts261ExternalEditSeenAndSignalled(t *testing.T) {
	r := s261(t, "", "", "")
	s261State(t, r, "github-1", AccountActive)
	s261State(t, r, "github-2", AccountActive)
	var mu sync.Mutex
	got := map[string]int{}
	r.OnChange = func(uid string) { mu.Lock(); got[uid]++; mu.Unlock() }
	if v, _ := r.Decide("github-1", ""); v.State != AccountActive {
		t.Fatal("préparation")
	}
	b, _ := os.ReadFile(RegistryPath())
	nb := strings.Replace(string(b), `"state": "active"`, `"state": "suspended"`, 1) // premier compte dans l'ordre du fichier
	if nb == string(b) {
		t.Fatalf("remplacement impossible : %s", b)
	}
	if err := os.WriteFile(RegistryPath(), []byte(nb), 0o600); err != nil {
		t.Fatal(err)
	}
	s1, _ := r.Decide("github-1", "")
	s2, _ := r.Decide("github-2", "")
	if (s1.State == AccountSuspended) == (s2.State == AccountSuspended) {
		t.Fatalf("l'édition externe n'est pas vue : %s / %s", s1.State, s2.State)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 {
		t.Errorf("OnChange pour %v, une seule identité attendue", got)
	}
}

// OnChange à chaque changement d'état ou de rôle du launcher, jamais pour une limite seule.
func TestAccounts261OnChangeOnStateAndRoleOnly(t *testing.T) {
	r := s261(t, "boss", "", "")
	var mu sync.Mutex
	var seq []string
	r.OnChange = func(uid string) { mu.Lock(); seq = append(seq, uid); mu.Unlock() }
	s261State(t, r, "github-1", AccountActive) // request + accept
	n0 := len(seq)
	one := 1
	if _, err := r.SetLimits("github-1", LimitPatch{Set: true, Val: &one}, LimitPatch{}); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if len(seq) != n0 {
		t.Errorf("OnChange sur une limite seule (%v)", seq[n0:])
	}
	mu.Unlock()
	for i, f := range []func() error{
		func() error { _, e := r.SetRole("github-adm", "github-1", RoleAdmin); return e },
		func() error { _, e := r.SetState("github-adm", "github-1", AccountSuspended, ""); return e },
		func() error { _, e := r.SetState("github-adm", "github-1", AccountActive, ""); return e },
		func() error { _, e := r.Revoke("github-adm", "github-1", ""); return e },
		func() error { return r.Forget("github-adm", "github-1") },
	} {
		mu.Lock()
		before := len(seq)
		mu.Unlock()
		if err := f(); err != nil {
			t.Fatalf("opération %d : %v", i, err)
		}
		mu.Lock()
		if len(seq) != before+1 || seq[len(seq)-1] != "github-1" {
			t.Errorf("opération %d : OnChange = %v", i, seq[before:])
		}
		mu.Unlock()
	}
}

// Login renommé : mis à jour dans l'entrée, OnLogin appelé (audit account.login), la décision reste celle de l'id.
func TestAccounts261LoginRenamed(t *testing.T) {
	r := s261(t, "boss", "", "")
	s261State(t, r, "github-1", AccountActive)
	var old, nw string
	r.OnLogin = func(_, o, n string) { old, nw = o, n }
	if v, err := r.Decide("github-1", "Nouveau-Nom"); err != nil || v.State != AccountActive {
		t.Fatalf("%+v %v", v, err)
	}
	e, _, _ := r.Lookup("github-1")
	if e.Login != "nouveau-nom" || old != "l-github-1" || nw != "nouveau-nom" {
		t.Errorf("login %q, OnLogin(%q → %q)", e.Login, old, nw)
	}
}

// Concurrence : écritures simultanées de demandes distinctes, aucune perdue (verrou + relecture sous verrou).
func TestAccounts261ConcurrentRequestsNoLostUpdate(t *testing.T) {
	r := s261(t, "boss", "", "")
	const n = 25
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := r.Request(fmt.Sprintf("github-%d", i+1), fmt.Sprintf("u%d", i+1), "", 0)
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("demande : %v", err)
		}
	}
	// deuxième instance sur le même fichier (autre processus simulé) : tout y est
	r2 := NewAccountRegistry(r.conf)
	if got := r2.PendingCount(); got != n {
		t.Errorf("%d demandes persistées sur %d", got, n)
	}
}

// Un registre de plus de 4 Mio est illisible (refus fermé), il n'est jamais tronqué ni réécrit.
func TestAccounts261OversizedRegistryIsUnreadable(t *testing.T) {
	r := s261(t, "boss", "", "")
	os.MkdirAll(UsersDir(), 0o700)
	big := []byte(`{"version":1,"accounts":{},"pad":"` + strings.Repeat("x", 4<<20) + `"}`)
	os.WriteFile(RegistryPath(), big, 0o600)
	if _, err := r.Decide("github-1", ""); err == nil {
		t.Error("registre > 4 Mio lu")
	}
	if got, _ := os.ReadFile(RegistryPath()); len(got) != len(big) {
		t.Error("registre volumineux réécrit")
	}
}

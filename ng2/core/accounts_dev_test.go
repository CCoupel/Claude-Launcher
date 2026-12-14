package core

import (
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"claude-launcher-ng2/internal/tun"
)

// Tests du développeur (LOT-1.1) : machine d'états, garde-fous, décision, refus fermé. Horloge de cache ramenée à 0 (aucune attente).

func newDevRegistry(t *testing.T, admins, users string) *AccountRegistry {
	t.Helper()
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	c, err := ParseAuthConf(admins, users, "")
	if err != nil {
		t.Fatal(err)
	}
	old := registryStatEvery
	registryStatEvery = 0
	t.Cleanup(func() { registryStatEvery = old })
	return NewAccountRegistry(c)
}

func TestAccountsTransitions(t *testing.T) {
	r := newDevRegistry(t, "boss", "")
	var changed atomic.Int32
	r.OnChange = func(string) { changed.Add(1) }
	if _, err := r.Request("github-1", "Alice", "bonjour\x00\n", 5); err != nil {
		t.Fatal(err)
	}
	v, err := r.Decide("github-1", "alice")
	if err != nil || v.State != AccountPending || v.Role != "" {
		t.Fatalf("pending : %+v %v", v, err)
	}
	if _, err := r.SetState("github-9", "github-1", AccountSuspended, ""); AccountErrCode(err) != AcctErrTransition {
		t.Fatalf("pending → suspended doit être refusé : %v", err)
	}
	if _, err := r.DecideRequest("github-9", "github-1", true, "", nil, "ok"); err != nil {
		t.Fatal(err)
	}
	if v, _ = r.Decide("github-1", "alice"); v.Role != RoleUser || v.State != AccountActive {
		t.Fatalf("active : %+v", v)
	}
	if _, err := r.SetRole("github-1", "github-1", RoleAdmin); AccountErrCode(err) != AcctErrSelf {
		t.Fatalf("self : %v", err)
	}
	if _, err := r.SetRole("github-9", "github-1", RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SetState("github-9", "github-1", AccountSuspended, "pause"); err != nil {
		t.Fatal(err)
	}
	if v, _ = r.Decide("github-1", "alice"); v.Role != "" || v.State != AccountSuspended {
		t.Fatalf("suspended : %+v", v)
	}
	if _, err := r.Revoke("github-9", "github-1", ""); err != nil {
		t.Fatal(err)
	}
	if err := r.Forget("github-9", "github-1"); err != nil {
		t.Fatal(err)
	}
	if v, _ = r.Decide("github-1", "alice"); v.State != AccountUnknown {
		t.Fatalf("oublié : %+v", v)
	}
	if changed.Load() == 0 {
		t.Fatal("OnChange jamais appelé")
	}
	if _, err := os.Stat(RegistryPath() + ".bak"); err != nil {
		t.Fatalf(".bak : %v", err)
	}
	if st, _ := os.Stat(RegistryPath()); st.Mode().Perm() != 0o600 && !strings.Contains(os.Getenv("OS"), "Windows") {
		t.Fatalf("droits %v", st.Mode().Perm())
	}
}

func TestAccountsGuards(t *testing.T) {
	r := newDevRegistry(t, "", "")
	mustReq := func(uid, login string) {
		if _, err := r.Request(uid, login, "", 0); err != nil {
			t.Fatal(err)
		}
	}
	mustReq("github-1", "a")
	if _, err := r.DecideRequest("x", "github-1", true, RoleAdmin, nil, ""); err != nil {
		t.Fatal(err)
	}
	// seul administrateur effectif : ni rétrogradation, ni suspension, ni révocation
	if _, err := r.SetRole("x", "github-1", RoleUser); AccountErrCode(err) != AcctErrLastAdmin {
		t.Fatalf("last-admin rôle : %v", err)
	}
	if _, err := r.SetState("x", "github-1", AccountSuspended, ""); AccountErrCode(err) != AcctErrLastAdmin {
		t.Fatalf("last-admin suspension : %v", err)
	}
	if _, err := r.Revoke("x", "github-1", ""); AccountErrCode(err) != AcctErrLastAdmin {
		t.Fatalf("last-admin révocation : %v", err)
	}
	// un second admin libère le premier
	mustReq("github-2", "b")
	if _, err := r.DecideRequest("x", "github-2", true, RoleAdmin, nil, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SetRole("github-2", "github-1", RoleUser); err != nil {
		t.Fatal(err)
	}
	// plafond de demandes, limites invalides
	if _, err := r.Request("github-3", "c", "", 1); err != nil && AccountErrCode(err) != AcctErrClosed {
		t.Fatal(err)
	}
	bad := 0
	if _, err := r.SetLimits("github-1", LimitPatch{Set: true, Val: &bad}, LimitPatch{}); AccountErrCode(err) != AcctErrInvalid {
		t.Fatalf("limite 0 : %v", err)
	}
}

func TestAccountsHelmPriority(t *testing.T) {
	r := newDevRegistry(t, "boss", "worker")
	// un compte Helm : ni état ni rôle ; limites réglables, entrée « managed »
	if _, err := r.Request("github-5", "worker", "", 0); AccountErrCode(err) != AcctErrHelm {
		t.Fatalf("demande d'un compte Helm : %v", err)
	}
	three := 3
	e, err := r.SetLimits(LocalAdminID, LimitPatch{Set: true, Val: &three}, LimitPatch{})
	if err != nil || e.Managed != managedLocal {
		t.Fatalf("limites local-admin : %+v %v", e, err)
	}
	if _, err := r.Revoke("x", LocalAdminID, ""); AccountErrCode(err) != AcctErrHelm {
		t.Fatalf("local-admin : %v", err)
	}
	if r.helmRole("worker") != RoleUser || r.helmRole("BOSS") != RoleAdmin {
		t.Fatal("listes Helm mal lues")
	}
}

func TestAccountsRegistryUnreadableFailsClosed(t *testing.T) {
	r := newDevRegistry(t, "", "")
	if err := os.MkdirAll(UsersDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(RegistryPath(), []byte("{pas du json"), 0o600); err != nil {
		t.Fatal(err)
	}
	var warned atomic.Int32
	r.OnUnreadable = func(string) { warned.Add(1) }
	if _, err := r.Decide("github-1", "a"); err == nil {
		t.Fatal("registre illisible : refus fermé attendu")
	}
	if _, err := r.Request("github-1", "a", "", 0); AccountErrCode(err) != AcctErrRegistry {
		t.Fatalf("écriture sur registre illisible : %v", err)
	}
	if warned.Load() != 1 {
		t.Fatalf("audit unreadable = %d, 1 attendu (au plus une fois par minute)", warned.Load())
	}
	// droits trop larges (hors Windows)
	if err := os.WriteFile(RegistryPath(), []byte(`{"version":1,"accounts":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Decide("github-1", "a"); err != nil {
		t.Fatalf("registre réparé : %v", err)
	}
}

// Revue LOT-1.1 : un chmod ne change ni la taille ni la date, il doit pourtant invalider le cache (signature avec le mode).
func TestAccountsChmodInvalidatesCache(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("droits Unix")
	}
	r := newDevRegistry(t, "", "")
	if _, err := r.Request("github-1", "a", "", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Decide("github-1", "a"); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(RegistryPath(), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Decide("github-1", "a"); err == nil {
		t.Fatal("droits 0644 : registre illisible attendu")
	}
	if err := os.Chmod(RegistryPath(), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Decide("github-1", "a"); err != nil {
		t.Fatalf("droits rétablis : accès attendu, obtenu %v", err)
	}
}

// Revue LOT-1.1 : verrou pris → busy (erreur typée), et aucun évènement OnChange si l'écriture échoue.
func TestAccountsBusyAndNoEventOnFailedWrite(t *testing.T) {
	r := newDevRegistry(t, "", "")
	var changed atomic.Int32
	r.OnChange = func(string) { changed.Add(1) }
	if _, err := r.Request("github-1", "a", "", 0); err != nil {
		t.Fatal(err)
	}
	changed.Store(0)
	old := atomicBeforeReplace
	atomicBeforeReplace = func(tmp, dst string) error { return os.ErrInvalid }
	t.Cleanup(func() { atomicBeforeReplace = old })
	if _, err := r.DecideRequest("x", "github-1", true, "", nil, ""); AccountErrCode(err) != AcctErrRegistry {
		t.Fatalf("écriture en échec : %v", err)
	}
	if changed.Load() != 0 {
		t.Fatalf("OnChange appelé %d fois malgré l'échec de l'écriture", changed.Load())
	}
	atomicBeforeReplace = old
	oldT := fileLockTimeout
	fileLockTimeout = tun.Of(50 * time.Millisecond)
	t.Cleanup(func() { fileLockTimeout = oldT })
	err := WithFileLock(RegistryPath(), func() error {
		_, e := r.DecideRequest("x", "github-1", true, "", nil, "")
		return e
	})
	if AccountErrCode(err) != AcctErrBusy {
		t.Fatalf("verrou pris : %v", err)
	}
}

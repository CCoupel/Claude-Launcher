package core

import (
	"net"
	"testing"
)

var yes, no = true, false

// #387 : option « réseaux privés autorisés » par compte — effectif = global OU compte ; jamais les plages toujours refusées.
func TestAllowPrivate387PerAccount(t *testing.T) {
	r := newDevRegistry(t, "boss", "")
	if _, err := r.Request("github-1", "alice", "", 5); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DecideRequest("github-9", "github-1", true, "user", nil, ""); err != nil {
		t.Fatal(err)
	}
	SetAccountPrivateLookup(r.AllowPrivateOf)
	t.Cleanup(func() { SetAccountPrivateLookup(nil) })
	defer SetUserHostResolverForTest(func(string) ([]net.IP, error) { return []net.IP{net.ParseIP("10.43.1.2")}, nil })()
	t.Setenv(UsersAllowPrivateVar, "false")
	resetResolveCache()

	if AllowPrivateFor("github-1") || AllowPrivateFor("") {
		t.Fatal("option absente : suit le global (faux)")
	}
	if err := CheckUserHostP("tcp://db.example.org:2376", AllowPrivateFor("github-1")); err == nil {
		t.Error("sans option : adresse privée acceptée")
	}
	old, e, err := r.SetAllowPrivate("github-1", &yes)
	if err != nil || old != nil || e.AllowPrivate == nil || !*e.AllowPrivate {
		t.Fatalf("SetAllowPrivate : %v %v %+v", old, err, e)
	}
	if !AllowPrivateFor("github-1") || AllowPrivateFor("github-2") {
		t.Error("l'option vaut pour ce compte seulement")
	}
	if err := CheckUserHostP("tcp://db.example.org:2376", AllowPrivateFor("github-1")); err != nil {
		t.Errorf("avec option : adresse privée refusée : %v", err)
	}
	if err := CheckUserHostP("tcp://db.example.org:2376", AllowPrivateFor("github-2")); err == nil {
		t.Error("un autre compte hérite de l'option")
	}
	// les plages toujours refusées le restent, option posée
	for _, ip := range []string{"127.0.0.1", "169.254.169.254", "fd00:ec2::254"} {
		restore := SetUserHostResolverForTest(func(string) ([]net.IP, error) { return []net.IP{net.ParseIP(ip)}, nil })
		resetResolveCache()
		if err := CheckUserHostP("tcp://db.example.org:2376", AllowPrivateFor("github-1")); err == nil {
			t.Errorf("%s admis par l'option du compte", ip)
		}
		restore()
	}
	// retrait de l'option : refus au prochain contrôle ; le global vrai reste vrai pour tous
	if _, _, err := r.SetAllowPrivate("github-1", &no); err != nil || AllowPrivateFor("github-1") {
		t.Errorf("retrait : %v", err)
	}
	t.Setenv(UsersAllowPrivateVar, "true")
	if !AllowPrivateFor("github-2") {
		t.Error("global vrai : tous les comptes")
	}
	if _, _, err := r.SetAllowPrivate("github-404", &yes); AccountErrCode(err) != AcctErrUnknown {
		t.Errorf("compte inconnu : %v", err)
	}
}

// L'option survit au rechargement du registre et à une écriture de limites.
func TestAllowPrivate387Persisted(t *testing.T) {
	r := newDevRegistry(t, "boss", "")
	if _, err := r.Request("github-1", "alice", "", 5); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DecideRequest("github-9", "github-1", true, "user", nil, ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.SetAllowPrivate("github-1", &yes); err != nil {
		t.Fatal(err)
	}
	n := 3
	if _, err := r.SetLimits("github-1", LimitPatch{Set: true, Val: &n}, LimitPatch{}); err != nil {
		t.Fatal(err)
	}
	if !r.AllowPrivateOf("github-1") {
		t.Error("option perdue par une écriture de limites")
	}
}

// Bout en bout : ValidateBackends d'un compte (même fichier, deux comptes) suit l'option du compte, jamais celle de l'autre.
func TestAllowPrivate387ValidateBackendsPerIdentity(t *testing.T) {
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	t.Setenv(UsersAllowPrivateVar, "")
	defer SetUserHostResolverForTest(func(string) ([]net.IP, error) { return []net.IP{net.ParseIP("10.43.1.2")}, nil })()
	on := map[string]bool{"github-5": true}
	SetAccountPrivateLookup(func(uid string) bool { return on[uid] })
	t.Cleanup(func() { SetAccountPrivateLookup(nil) })
	for _, host := range []string{"tcp://192.168.1.211:2375", "tcp://db.example.org:2376"} {
		for uid, want := range map[string]bool{"github-5": true, "github-6": false} {
			resetResolveCache()
			sp, _ := NewIdentity(uid)
			ms := errMsgs(sp.ValidateBackends(hb(host)))
			if got := len(ms) == 0; got != want {
				t.Errorf("%s / %s : accepté=%v, attendu %v (%v)", uid, host, got, want, ms)
			}
		}
	}
	// un utilisateur ne peut se l'attribuer par son backends.yaml : champ inconnu = champ d'administrateur
	if !UserAdminFields([]byte("backends:\n  b:\n    type: docker\n    host: tcp://db.example.org:2376\n    allowPrivate: true\n")) {
		t.Error("allowPrivate dans backends.yaml d'un utilisateur : champ réservé attendu")
	}
	if !UserAdminFields([]byte("allowPrivate: true\nbackends: {}\n")) {
		t.Error("allowPrivate racine d'un backends.yaml d'utilisateur : rubrique réservée attendue")
	}
}

// Un compte retiré des listes Helm (entrée « managed » portant l'option et des limites) qui fait une demande repart sans octroi hérité.
func TestAllowPrivate387RequestDropsStaleGrant(t *testing.T) {
	r := newDevRegistry(t, "boss", "") // « ex » n'est dans aucune liste Helm : l'ancienne entrée managed est périmée
	uid, n := "github-77", 7
	if err := r.update(func(f *registryFile) error {
		f.Accounts[uid] = AccountEntry{Managed: managedHelm, Login: "ex", AllowPrivate: &yes, Limits: AccountLimits{MaxProjects: &n}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	e, err := r.Request(uid, "ex", "retour", 5)
	if err != nil {
		t.Fatal(err)
	}
	if e.AllowPrivate != nil || e.Limits != (AccountLimits{}) || e.State != AccountPending {
		t.Fatalf("la nouvelle demande hérite de l'ancien octroi : %+v", e)
	}
	if _, err := r.DecideRequest("github-9", uid, true, "user", nil, ""); err != nil {
		t.Fatal(err)
	}
	if r.AllowPrivateOf(uid) {
		t.Error("option périmée effective après acceptation")
	}
}

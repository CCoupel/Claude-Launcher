package desktop

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// Revue LOT-1.2 : acteur non résolu → refus fermé ; limiteur de la page (purge, quota global réservé aux nouvelles demandes).

func TestAccountActorUnresolvedFailsClosed(t *testing.T) {
	sandbox(t, "", "alpha")
	auth, _ := core.ParseAuthConf("boss", "", "")
	reg := core.NewAccountRegistry(auth)
	w := &webBridge{access: core.AccessProxy, accounts: reg, audit: core.NewAudit(t.TempDir())}
	down := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { http.Error(rw, "x", 500) }))
	defer down.Close()
	old := core.GithubUsersURL
	core.GithubUsersURL = down.URL + "/"
	t.Cleanup(func() { core.GithubUsersURL = old })
	id := &core.Principal{Login: "ghost-admin", Role: core.RoleAdmin}
	r := httptest.NewRequest("POST", "/api/call", nil)
	for _, m := range []string{"accountSetState", "accountRevoke", "accountSetRole", "accountForget", "accountDecide"} {
		res, _ := w.accountCall(r, id, m, []byte(`{"id":"github-5","state":"suspended","role":"user","decision":"reject"}`)).(map[string]any)
		if res["ok"] == true || res["code"] != core.AcctErrRegistry {
			t.Errorf("%s : acteur non résolu admis : %v", m, res)
		}
	}
}

func TestAccessLimiterReview(t *testing.T) {
	var l accessLimiter
	now := time.Now()
	// des comptes déjà connus saturent leurs POST sans épuiser le quota global des nouvelles demandes
	for i := 0; i < 100; i++ {
		l.allow("connu"+strconv.Itoa(i%10), now, false)
	}
	if !l.allow("nouveau", now, true) {
		t.Fatal("les POST de comptes connus ont consommé le quota global")
	}
	// 30 nouvelles demandes par minute au plus, tous logins confondus
	ok := 0
	for i := 0; i < 40; i++ {
		if l.allow("n"+strconv.Itoa(i), now, true) {
			ok++
		}
	}
	if ok != 29 { // 1 déjà admise ci-dessus
		t.Fatalf("%d admises, 29 attendues", ok)
	}
	// purge des entrées échues, jamais une remise à zéro des logins vivants
	var big accessLimiter
	for i := 0; i < 4100; i++ {
		big.allow("old"+strconv.Itoa(i), now.Add(-2*time.Hour), false)
	}
	big.allow("vivant", now, false)
	for i := 0; i < 5; i++ {
		big.allow("vivant", now, false)
	}
	if big.allow("vivant", now, false) {
		t.Fatal("la purge a remis à zéro le compteur d'un login vivant")
	}
}

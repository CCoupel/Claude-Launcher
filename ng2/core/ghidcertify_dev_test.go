package core

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// Audit sécurité LOT-1 (moyen) : un login GitHub recyclé n'hérite pas du compte de l'ancien titulaire — l'identité vient de GET /user avec le
// jeton de connexion, jamais du nom.
func TestCertifiedUIDRecycledLogin(t *testing.T) {
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.Header.Get("Authorization") {
		case "Bearer ghp_titulaire000000000000000000000000000000":
			_, _ = w.Write([]byte(`{"id":5,"login":"Ancien"}`))
		case "Bearer ghp_attaquant00000000000000000000000000000":
			_, _ = w.Write([]byte(`{"id":99,"login":"ancien"}`))
		default:
			http.Error(w, "bad credentials", http.StatusUnauthorized)
		}
	}))
	defer api.Close()
	old := GithubUserURL
	GithubUserURL = api.URL
	t.Cleanup(func() { GithubUserURL = old })
	const titulaire, attaquant = "ghp_titulaire000000000000000000000000000000", "ghp_attaquant00000000000000000000000000000"

	// le titulaire : identité certifiée (login insensible à la casse), puis servie du cache sans nouvel appel
	if uid, err := CertifiedUID("ancien", titulaire); err != nil || uid != "github-5" {
		t.Fatalf("titulaire : %q %v", uid, err)
	}
	n := calls.Load()
	if _, err := CertifiedUID("ancien", titulaire); err != nil || calls.Load() != n {
		t.Fatalf("cache : %v, %d appels de plus", err, calls.Load()-n)
	}
	// le jeton d'un autre compte ne certifie pas un login qui n'est pas le sien
	if _, err := CertifiedUID("autre", titulaire); !errors.Is(err, ErrTokenLoginMismatch) {
		t.Fatalf("jeton d'un autre login : %v", err)
	}
	// l'index connaît « ancien » = 5 : le recycleur (id 99, même login, jeton valide) est refusé et le login bloqué
	seed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"id":5,"login":"ancien"}`)) }))
	defer seed.Close()
	oldU := GithubUsersURL
	GithubUsersURL = seed.URL + "/"
	t.Cleanup(func() { GithubUsersURL = oldU })
	if uid, err := ResolveUID("ancien"); err != nil || uid != "github-5" {
		t.Fatalf("amorçage de l'index : %q %v", uid, err)
	}
	uid, err := CertifiedUID("ancien", attaquant)
	if err != nil || uid != "github-99" {
		t.Fatalf("attaquant certifié : %q %v", uid, err)
	}
	if err := CheckCachedLogin("ancien", uid); !errors.Is(err, ErrLoginReused) {
		t.Fatalf("login recyclé admis : %v", err)
	}
	if err := CheckCachedLogin("ancien", "github-5"); !errors.Is(err, ErrLoginReused) {
		t.Fatalf("login bloqué jusqu'à l'action de l'administrateur : %v", err)
	}
	// jeton refusé par GitHub : indisponible (le repli par le nom reste à l'appelant), jamais une identité
	if _, err := CertifiedUID("ancien", "ghp_expire00000000000000000000000000000000"); !errors.Is(err, ErrTokenDenied) {
		t.Fatalf("jeton refusé (401) : refus, jamais un repli : %v", err)
	}
	if !LoginInIndex("ancien") || LoginInIndex("inconnu") {
		t.Fatal("LoginInIndex : l'index connaît « ancien » et pas « inconnu »")
	}
}

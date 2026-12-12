package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const canaryPAT = "ghp_CANARYPAT0123456789abcdefABCDEF"

func ghFake281(t *testing.T, status int, login, exp string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user" || r.Header.Get("Authorization") != "Bearer "+canaryPAT {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if exp != "" {
			w.Header().Set("github-authentication-token-expiration", exp)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"login":"` + login + `"}`))
	}))
	old := githubAPIBase
	githubAPIBase = srv.URL
	t.Cleanup(func() { githubAPIBase = old; srv.Close() })
}

func ghSpace281(t *testing.T) Identity {
	t.Helper()
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	t.Setenv("CL_CACHE_DIR", t.TempDir())
	sp, err := NewIdentity("github-42")
	if err != nil {
		t.Fatal(err)
	}
	return sp
}

func TestPatSetVerifieEtEcritEn0600(t *testing.T) {
	unixOnly(t)
	ghFake281(t, 200, "alice", "2027-01-01 00:00:00 UTC")
	sp := ghSpace281(t)
	res, err := sp.PatSet(context.Background(), canaryPAT, "alice", SecretWrite{Source: "test"})
	if err != nil || res.Login != "alice" || res.Warning != "" || res.Expires == "" {
		t.Fatalf("PatSet : %+v %v", res, err)
	}
	f := filepath.Join(sp.VaultDir(), "_github", "token")
	if st, err := os.Stat(f); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("droits du PAT : %v %v", st, err)
	}
	info, err := sp.PatStatus()
	if err != nil || !info.Set || info.Login != "alice" || strings.Contains(info.SHA256, "CANARY") {
		t.Fatalf("état : %+v %v", info, err)
	}
	tok, src, err := sp.ResolveGithubToken(nil)
	if err != nil || tok != canaryPAT || src != GithubSourcePAT {
		t.Fatalf("résolution : %q %q %v", tok, src, err)
	}
	if err := sp.PatDelete(SecretWrite{Source: "test"}); err != nil {
		t.Fatal(err)
	}
	if tok, _, _ := sp.ResolveGithubToken(nil); tok != "" {
		t.Error("PAT supprimé mais résolu")
	}
}

func TestPatAutreCompteAvertit(t *testing.T) {
	ghFake281(t, 200, "bob", "")
	res, err := ghSpace281(t).PatSet(context.Background(), canaryPAT, "alice", SecretWrite{Source: "test"})
	if err != nil || !strings.Contains(res.Warning, "bob") {
		t.Fatalf("avertissement attendu : %+v %v", res, err)
	}
}

func TestPatRefuseSansEcriture(t *testing.T) {
	ghFake281(t, 200, "alice", "")
	sp := ghSpace281(t)
	for _, bad := range []string{"", "a b", strings.Repeat("a", 256), "é"} {
		if _, err := sp.PatSet(context.Background(), bad, "alice", SecretWrite{Source: "test"}); err == nil {
			t.Errorf("forme %q acceptée", bad)
		}
	}
	// 401 : jeton inconnu du faux GitHub
	if _, err := sp.PatSet(context.Background(), "ghp_autre", "alice", SecretWrite{Source: "test"}); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("401 attendu : %v", err)
	}
	if _, err := os.Stat(filepath.Join(sp.VaultDir(), "_github", "token")); err == nil {
		t.Error("PAT écrit malgré le refus")
	}
	githubAPIBase = "http://127.0.0.1:1" // injoignable
	if _, err := sp.PatSet(context.Background(), canaryPAT, "alice", SecretWrite{Source: "test"}); err == nil || !strings.Contains(err.Error(), "injoignable") {
		t.Errorf("injoignable attendu : %v", err)
	}
}

func TestPatCoffreNonConforme(t *testing.T) {
	ghFake281(t, 200, "alice", "")
	sp := ghSpace281(t)
	if _, err := sp.PatSet(context.Background(), canaryPAT, "alice", SecretWrite{Source: "test"}); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(sp.VaultDir(), "_github", "token")
	if userVaultPermsChecked { // sous Windows les droits Unix n'existent pas (ACL du dossier) : le refus n'a pas lieu d'être
		_ = os.Chmod(f, 0o644)
		if _, _, err := sp.ResolveGithubToken(nil); err == nil {
			t.Error("droits trop larges acceptés")
		}
	}
	_ = os.Remove(f)
	_ = os.Symlink("/etc/hostname", f)
	if _, _, err := sp.ResolveGithubToken(nil); err == nil {
		t.Error("lien symbolique accepté")
	}
}

func TestModeOAuthSansJetonPasDeRepliSurPAT(t *testing.T) { // P1
	ghFake281(t, 200, "alice", "")
	sp := ghSpace281(t)
	if _, err := sp.PatSet(context.Background(), canaryPAT, "alice", SecretWrite{Source: "test"}); err != nil {
		t.Fatal(err)
	}
	if err := sp.SaveSettings(UserSettings{GithubToken: GithubTokenOAuth}); err != nil {
		t.Fatal(err)
	}
	var m MemToken
	if tok, src, _ := sp.ResolveGithubToken(&m); tok != "" || src != GithubSourceNone {
		t.Fatalf("repli sur le PAT : %q %q", tok, src)
	}
	m.Offer("gho_OAUTHCANARY123", time.Now())
	if tok, src, _ := sp.ResolveGithubToken(&m); tok != "gho_OAUTHCANARY123" || src != GithubSourceOAuth {
		t.Fatalf("oauth : %q %q", tok, src)
	}
}

func TestAccessTokenFromHeader(t *testing.T) {
	cases := []struct {
		in      []string
		tok, rs string
	}{
		{nil, "", ""}, {[]string{"gho_abc"}, "gho_abc", ""}, {[]string{"a", "b"}, "", "multiple"},
		{[]string{"a b"}, "", "format"}, {[]string{strings.Repeat("x", 256)}, "", "format"}, {[]string{"  "}, "", ""},
	}
	for _, c := range cases {
		if tok, rs := AccessTokenFromHeader(c.in); tok != c.tok || rs != c.rs {
			t.Errorf("%q : (%q, %q), attendu (%q, %q)", c.in, tok, rs, c.tok, c.rs)
		}
	}
}

func TestMemTokenSinceEtMasquage(t *testing.T) {
	var m MemToken
	t0 := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	m.Offer("gho_aaa", t0)
	m.Offer("gho_aaa", t0.Add(time.Hour)) // même valeur : since inchangé
	st := m.State()
	if !st.Present || !st.Since.Equal(t0) || !st.Expires.Equal(t0.Add(OAuthTTL)) {
		t.Fatalf("état : %+v", st)
	}
	m.Offer("gho_bbb", t0.Add(2*time.Hour)) // nouvelle valeur : since repart
	if !m.State().Since.Equal(t0.Add(2 * time.Hour)) {
		t.Error("since non renouvelé")
	}
	if got := strings.Join([]string{m.String(), (&m).GoString()}, ""); strings.Contains(got, "gho_") {
		t.Error("valeur visible par String")
	}
	m.Clear()
	if m.Get() != "" || m.State().Present {
		t.Error("non effacé")
	}
	if m.Offer("é", t0) {
		t.Error("forme invalide acceptée")
	}
}

func TestScrubMessageJetonsGithub(t *testing.T) {
	for _, tok := range []string{"ghp_ABCDEFGH12345678", "github_pat_ABCDEFGH12345678", "gho_ABCDEFGH12345678", "ghu_ABCDEFGH12345678"} {
		if got := ScrubMessage("échec avec " + tok + " ici"); strings.Contains(got, tok) {
			t.Errorf("%s non masqué : %s", tok, got)
		}
	}
}

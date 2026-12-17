package core

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// v8.2.1 LOT-1 (suite) : script de ClaudeCredPresent (#416) et contrôle du jeton de connexion (#418).

// credScript821 : le script du compagnon, joué par sh sur un dossier temporaire à la place de /space/.claude.
func credScript821(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command("sh", "-c", strings.ReplaceAll(claudeCredSrc, "/space/.claude", dir)).CombinedOutput()
	if err != nil {
		t.Fatalf("script : %v %s", err, out)
	}
	return string(out)
}

func TestV821ClaudeCredScript416(t *testing.T) {
	unixOnlyV821(t)
	const secret = "CANARYCRED821"
	f := ".credentials.json"
	d := t.TempDir()
	if got := strings.TrimSpace(credScript821(t, d)); got != "non" {
		t.Errorf("absent : %q", got)
	}
	if err := os.WriteFile(filepath.Join(d, f), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(credScript821(t, d)); got != "non" {
		t.Errorf("fichier vide : %q", got)
	}
	if err := os.WriteFile(filepath.Join(d, f), []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	got := credScript821(t, d)
	if strings.TrimSpace(got) != "oui" || strings.Contains(got, secret) {
		t.Errorf("présent : %q (jamais le contenu)", got)
	}
	// lien : refusé, même vers un fichier non vide
	d2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(d2, "autre"), []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(d2, "autre"), filepath.Join(d2, f)); err != nil {
		t.Fatal(err)
	}
	if got := credScript821(t, d2); strings.TrimSpace(got) != "non" || strings.Contains(got, secret) {
		t.Errorf("lien : %q", got)
	}
	// dossier à la place du fichier : non
	d3 := t.TempDir()
	if err := os.Mkdir(filepath.Join(d3, f), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(credScript821(t, d3)); got != "non" {
		t.Errorf("dossier : %q", got)
	}
}

func unixOnlyV821(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil || os.PathSeparator != '/' {
		t.Skip("sh/unix requis")
	}
}

func ghServer821(t *testing.T, code *atomic.Int32, hits *atomic.Int32) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(int(code.Load()))
	}))
	old := githubAPIBase
	githubAPIBase = srv.URL
	t.Cleanup(func() { githubAPIBase = old; srv.Close() })
}

// #418 : 401 de GET /user → expiré ; autre réponse (200, 500) → jamais expiré.
func TestV821Jeton401ExpireSeulementSurPreuve418(t *testing.T) {
	var code, hits atomic.Int32
	ghServer821(t, &code, &hits)
	for _, c := range []int32{200, 500, 403} {
		var m MemToken
		m.Offer("gho_OAUTHCANARY", time.Now().Add(-9*time.Hour))
		code.Store(c)
		m.VerifyNow(t.Context())
		if m.State().Expired {
			t.Errorf("HTTP %d : déclaré expiré sans preuve", c)
		}
	}
	var m MemToken
	m.Offer("gho_OAUTHCANARY", time.Now().Add(-9*time.Hour))
	code.Store(401)
	m.VerifyNow(t.Context())
	if st := m.State(); !st.Expired {
		t.Errorf("401 : expiré attendu : %+v", st)
	}
	var m2 MemToken
	m2.Offer("gho_OAUTHCANARY", time.Now())
	m2.MarkExpired()
	if !m2.State().Expired {
		t.Error("MarkExpired")
	}
}

// #418 : au plus un contrôle par 30 min, rien sans jeton, rien une fois expiré.
func TestV821JetonCadenceDuControle418(t *testing.T) {
	var m MemToken
	now := time.Now()
	if m.VerifyDue(now) {
		t.Error("contrôle dû sans jeton")
	}
	m.Offer("gho_OAUTHCANARY", now)
	if !m.VerifyDue(now) {
		t.Fatal("premier contrôle attendu")
	}
	if m.VerifyDue(now.Add(29 * time.Minute)) {
		t.Error("second contrôle avant 30 min")
	}
	if !m.VerifyDue(now.Add(31 * time.Minute)) {
		t.Error("contrôle attendu après 30 min")
	}
	m.MarkExpired()
	if m.VerifyDue(now.Add(2 * time.Hour)) {
		t.Error("contrôle d'un jeton déjà expiré")
	}
}

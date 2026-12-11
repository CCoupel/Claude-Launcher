package core

// LOT-4 (#286), D5 — jeton claude de l'utilisateur (`claude setup-token`) et consommation PAR UTILISATEUR (contracts/user-backends.md §4, §8, §12) :
// vérification par le point de consommation (faux serveur), coffre 0600 sans lien, jamais réaffiché, jamais écrit hors du coffre, recul sur 429.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const claudeTok286 = "sk-ant-oat01-CANARYCLAUDE286-abcdefghijklmnopqrstuvwxyz0123456789"

// fakeClaudeUsage286 : faux point de consommation. status : code rendu ; hits/auth/beta : appels, en-têtes reçus.
type fakeClaudeUsage286 struct {
	status int
	retry  string
	hits   int32
	auth   atomic.Value
	beta   atomic.Value
	query  atomic.Value
}

func (f *fakeClaudeUsage286) serve(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&f.hits, 1)
		f.auth.Store(r.Header.Get("Authorization"))
		f.beta.Store(r.Header.Get("anthropic-beta"))
		f.query.Store(r.URL.String())
		if f.retry != "" {
			w.Header().Set("Retry-After", f.retry)
		}
		if f.status != 200 {
			w.WriteHeader(f.status)
			return
		}
		w.Header().Set("anthropic-ratelimit-unified-5h-utilization", "0.12") // LOT-5 : la consommation est lue dans les en-têtes de limites
		w.Header().Set("anthropic-ratelimit-unified-5h-reset", "1767225600")
		w.Header().Set("anthropic-ratelimit-unified-5h-status", "allowed")
		_, _ = w.Write([]byte(`{"content":[]}`))
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(SetClaudeUsageURLForTest(srv.URL))
}

func claudeSpace286(t *testing.T) Identity {
	t.Helper()
	unixOnly(t)
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	t.Setenv("CL_CACHE_DIR", t.TempDir())
	sp, err := NewIdentity("github-286")
	if err != nil {
		t.Fatal(err)
	}
	if err := sp.Ensure(); err != nil {
		t.Fatal(err)
	}
	return sp
}

func claudeSet286(sp Identity) (time.Time, error) {
	return sp.ClaudeTokenSet(context.Background(), claudeTok286, SecretWrite{Source: "test"})
}

// Formes refusées AVANT tout appel réseau : vide, > 512, espace, accent, retour ligne, « / ».
func TestClaudeToken286cFormRefusedBeforeNetwork(t *testing.T) {
	f := &fakeClaudeUsage286{status: 200}
	f.serve(t)
	sp := claudeSpace286(t)
	for name, v := range map[string]string{"vide": "", "513": strings.Repeat("a", 513), "espace": "a b", "accent": "é", "newline": "a\nb", "slash": "a/b", "dollar": "a$b"} {
		if _, err := sp.ClaudeTokenSet(context.Background(), v, SecretWrite{Source: "test"}); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
	if n := atomic.LoadInt32(&f.hits); n != 0 {
		t.Errorf("%d appel(s) réseau pour des formes invalides", n)
	}
	for _, ok := range []string{"a", strings.Repeat("A", 512), "sk-ant-oat01-ab_cd-EF"} {
		if !ValidClaudeToken(ok) {
			t.Errorf("forme valide refusée : %.20s", ok)
		}
	}
}

// Coffre : lien symbolique (dossier ET fichier) et droits trop larges → jamais lu ni écrit à travers ; le meta.json est lu avec Lstat.
func TestClaudeToken286cVaultSymlinksAndPerms(t *testing.T) {
	f := &fakeClaudeUsage286{status: 200}
	f.serve(t)
	sp := claudeSpace286(t)
	if _, err := claudeSet286(sp); err != nil {
		t.Fatal(err)
	}
	d := filepath.Join(sp.VaultDir(), "_claude")
	tf := filepath.Join(d, "token")
	if userVaultPermsChecked { // Windows : pas de droits Unix (ACL du dossier)
		_ = os.Chmod(tf, 0o644)
		if tok, _ := sp.ReadClaudeToken(); tok != "" {
			t.Error("fichier 0644 lu")
		}
	}
	_ = os.Chmod(tf, 0o600)
	// meta.json en lien symbolique : ignoré (état sans date), jamais suivi
	secret := filepath.Join(t.TempDir(), "autre")
	_ = os.WriteFile(secret, []byte(`{"since":"2020-01-01T00:00:00Z","sha256":"LIEN-SUIVI"}`), 0o600)
	_ = os.Remove(filepath.Join(d, "meta.json"))
	if err := os.Symlink(secret, filepath.Join(d, "meta.json")); err != nil {
		t.Skip("liens symboliques indisponibles")
	}
	if info, _ := sp.ClaudeTokenStatus(); strings.Contains(info.SHA256, "LIEN-SUIVI") || info.Since.Year() == 2020 {
		t.Errorf("meta.json suivi à travers un lien : %+v", info)
	}
	// fichier du jeton remplacé par un lien : jamais lu, écriture refusée sans toucher la cible
	_ = os.Remove(tf)
	target := filepath.Join(t.TempDir(), "cible")
	_ = os.WriteFile(target, []byte("avant\n"), 0o600)
	_ = os.Symlink(target, tf)
	if tok, _ := sp.ReadClaudeToken(); tok != "" {
		t.Error("lien symbolique suivi à la lecture")
	}
	_, _ = claudeSet286(sp)
	if b, _ := os.ReadFile(target); strings.Contains(string(b), "CANARYCLAUDE286") {
		t.Error("jeton écrit À TRAVERS un lien symbolique")
	}
	// dossier _claude en lien
	_ = os.RemoveAll(d)
	other := t.TempDir()
	if err := os.Symlink(other, d); err != nil {
		t.Skip("liens symboliques indisponibles")
	}
	if _, err := claudeSet286(sp); err == nil {
		t.Error("dossier _claude en lien accepté")
	}
	if es, _ := os.ReadDir(other); len(es) != 0 {
		t.Errorf("jeton écrit hors du coffre : %v", es)
	}
}

// Suppression : fichiers retirés, idempotente ; `_claude` n'est pas un nom de backend ; la valeur n'est écrite que dans le fichier du coffre.
func TestClaudeToken286cDeleteAndOnlyInVault(t *testing.T) {
	f := &fakeClaudeUsage286{status: 200}
	f.serve(t)
	sp := claudeSpace286(t)
	if err := CheckUserBackendName("_claude"); err == nil {
		t.Error("« _claude » accepté comme nom de backend")
	}
	if _, err := claudeSet286(sp); err != nil {
		t.Fatal(err)
	}
	_ = sp.SaveSettings(UserSettings{GithubToken: GithubTokenPAT})
	tf := filepath.Join(sp.VaultDir(), "_claude", "token")
	_ = filepath.Walk(sp.Dir(), func(p string, i os.FileInfo, err error) error {
		if err == nil && !i.IsDir() && p != tf {
			if b, _ := os.ReadFile(p); strings.Contains(string(b), "CANARYCLAUDE286") {
				t.Errorf("jeton claude écrit dans %s", p)
			}
		}
		return nil
	})
	for i := 0; i < 2; i++ {
		if err := sp.ClaudeTokenDelete(SecretWrite{Source: "test"}); err != nil {
			t.Fatalf("suppression n°%d : %v", i+1, err)
		}
	}
	if info, _ := sp.ClaudeTokenStatus(); info.Set {
		t.Error("état « défini » après suppression")
	}
	if tok, _ := sp.ReadClaudeToken(); tok != "" {
		t.Error("jeton relu après suppression")
	}
}

// Isolement : le jeton d'un utilisateur n'est jamais lu pour un autre espace ; l'espace de l'admin n'a pas de jeton claude (Q6).
func TestClaudeToken286cIsolationAndAdmin(t *testing.T) {
	f := &fakeClaudeUsage286{status: 200}
	f.serve(t)
	a := claudeSpace286(t)
	if _, err := claudeSet286(a); err != nil {
		t.Fatal(err)
	}
	b, _ := NewIdentity("github-287")
	if tok, _ := b.ReadClaudeToken(); tok != "" {
		t.Error("jeton d'un autre utilisateur lu")
	}
	// v8 : l'admin est une identité comme une autre, avec SON coffre (users/local-admin/vault/_claude) — jamais celui d'une autre identité
	adm := AdminIdentity()
	if _, err := adm.ClaudeTokenSet(context.Background(), claudeTok286, SecretWrite{Source: "test"}); err != nil {
		t.Errorf("jeton claude de l'admin : %v", err)
	}
	if tok, _ := b.ReadClaudeToken(); tok != "" {
		t.Error("le jeton de l'admin a fuité vers une autre identité")
	}
}

// Seuil « à renouveler » : 11 mois.
func TestClaudeToken286cOldThreshold(t *testing.T) {
	if ClaudeTokenOld < 300*24*time.Hour || ClaudeTokenOld > 365*24*time.Hour {
		t.Errorf("ClaudeTokenOld = %v, attendu environ 11 mois", ClaudeTokenOld)
	}
}

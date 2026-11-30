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
		_, _ = w.Write([]byte(`{"limits":[{"kind":"session","percent":12,"severity":"ok"}]}`))
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(SetClaudeUsageURLForTest(srv.URL))
}

func claudeSpace286(t *testing.T) Space {
	t.Helper()
	unixOnly(t)
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	t.Setenv("CL_CACHE_DIR", t.TempDir())
	sp, err := UserSpace("github-286")
	if err != nil {
		t.Fatal(err)
	}
	if err := sp.Ensure(); err != nil {
		t.Fatal(err)
	}
	return sp
}

func claudeSet286(sp Space) (time.Time, error) {
	return sp.ClaudeTokenSet(context.Background(), claudeTok286, SecretWrite{Source: "test"})
}

// 200 : vérifié (jeton dans l'en-tête Authorization, en-tête anthropic-beta, jamais dans l'URL), écrit en 0600 dans un dossier 0700, état = empreinte + date, jamais la valeur.
func TestClaudeToken286cSetVerifiedStoredNeverShown(t *testing.T) {
	f := &fakeClaudeUsage286{status: 200}
	f.serve(t)
	sp := claudeSpace286(t)
	since, err := claudeSet286(sp)
	if err != nil {
		t.Fatalf("jeton valide refusé : %v", err)
	}
	if a, _ := f.auth.Load().(string); a != "Bearer "+claudeTok286 {
		t.Errorf("Authorization = %q", a)
	}
	if b, _ := f.beta.Load().(string); b != "oauth-2025-04-20" {
		t.Errorf("anthropic-beta = %q", b)
	}
	if q, _ := f.query.Load().(string); strings.Contains(q, "CANARYCLAUDE286") {
		t.Errorf("jeton dans l'URL : %q", q)
	}
	p := filepath.Join(sp.VaultDir(), "_claude", "token")
	if st, e := os.Stat(p); e != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("fichier du jeton : %v %v, attendu 0600", st, e)
	}
	if st, e := os.Stat(filepath.Dir(p)); e != nil || st.Mode().Perm() != 0o700 {
		t.Errorf("dossier _claude : %v %v, attendu 0700", st, e)
	}
	info, err := sp.ClaudeTokenStatus()
	if err != nil || !info.Set || info.Since.Sub(since).Abs() > 2*time.Second {
		t.Errorf("état : %+v %v", info, err)
	}
	if h := strings.ReplaceAll(info.SHA256, "…", ""); strings.Contains(info.SHA256, "CANARY") || len([]rune(h)) != 12 {
		t.Errorf("empreinte = %q, attendu 8+4 caractères sans valeur", info.SHA256)
	}
	if tok, err := sp.ReadClaudeToken(); err != nil || tok != claudeTok286 {
		t.Errorf("relecture : %q %v", tok, err)
	}
}

// 401/403 : refus nommé (recrée-le avec claude setup-token), RIEN écrit, valeur absente du message ; 429/500 et injoignable : « non vérifié », rien écrit.
func TestClaudeToken286cRefusalsWriteNothing(t *testing.T) {
	for status, want := range map[int]string{401: "refusé", 403: "refusé", 429: "non vérifié", 500: "non vérifié", 503: "non vérifié"} {
		f := &fakeClaudeUsage286{status: status}
		f.serve(t)
		sp := claudeSpace286(t)
		_, err := claudeSet286(sp)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "rien n'a été enregistré") {
			t.Errorf("HTTP %d : %v, attendu un refus « %s … rien n'a été enregistré »", status, err, want)
		}
		if err != nil && strings.Contains(err.Error(), "CANARYCLAUDE286") {
			t.Errorf("HTTP %d : valeur dans le message", status)
		}
		if _, e := os.Stat(filepath.Join(sp.VaultDir(), "_claude")); e == nil {
			t.Errorf("HTTP %d : coffre créé malgré le refus", status)
		}
	}
	srv := httptest.NewServer(http.NotFoundHandler())
	restore := SetClaudeUsageURLForTest(srv.URL)
	srv.Close() // injoignable
	defer restore()
	sp := claudeSpace286(t)
	if _, err := claudeSet286(sp); err == nil || !strings.Contains(err.Error(), "non vérifié") {
		t.Errorf("injoignable : %v", err)
	}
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

// Aucune redirection suivie : le jeton n'est jamais présenté à un autre hôte.
func TestClaudeToken286cNoRedirect(t *testing.T) {
	var other int32
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { atomic.AddInt32(&other, 1) }))
	defer evil.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, evil.URL, http.StatusFound) }))
	defer srv.Close()
	defer SetClaudeUsageURLForTest(srv.URL)()
	sp := claudeSpace286(t)
	if _, err := claudeSet286(sp); err == nil {
		t.Error("redirection acceptée")
	}
	if atomic.LoadInt32(&other) != 0 {
		t.Error("jeton présenté à l'hôte de redirection")
	}
	if r := FetchUserUsage(context.Background(), claudeTok286); r.Err == "" && !r.Refused {
		t.Errorf("lecture de consommation à travers une redirection : %+v", r)
	}
	if atomic.LoadInt32(&other) != 0 {
		t.Error("lecture : jeton présenté à l'hôte de redirection")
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
	_ = os.Chmod(tf, 0o644)
	if tok, _ := sp.ReadClaudeToken(); tok != "" {
		t.Error("fichier 0644 lu")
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
	b, _ := UserSpace("github-287")
	if tok, _ := b.ReadClaudeToken(); tok != "" {
		t.Error("jeton d'un autre utilisateur lu")
	}
	if _, err := AdminSpace().ClaudeTokenSet(context.Background(), claudeTok286, SecretWrite{Source: "test"}); err == nil {
		t.Error("jeton claude accepté dans l'espace de l'admin (Q6 : inexistant pour lui)")
	}
}

// Consommation par utilisateur : 200 → limites ; 401/403 → Refused ; 429 → TooMany avec Retry-After ; indisponible → Err nommé ; jamais de valeur dans les résultats.
func TestClaudeUsage286cFetchUserUsage(t *testing.T) {
	f := &fakeClaudeUsage286{status: 200}
	f.serve(t)
	if r := FetchUserUsage(context.Background(), claudeTok286); len(r.Limits) != 1 || r.Refused || r.TooMany || r.Err != "" {
		t.Errorf("200 : %+v", r)
	}
	for _, c := range []struct {
		status int
		retry  string
		check  func(UserUsageResult) bool
	}{
		{401, "", func(r UserUsageResult) bool { return r.Refused && len(r.Limits) == 0 }},
		{403, "", func(r UserUsageResult) bool { return r.Refused }},
		{429, "120", func(r UserUsageResult) bool { return r.TooMany && r.Wait == 120*time.Second }},
		{429, "", func(r UserUsageResult) bool { return r.TooMany && r.Wait == 0 }},
		{500, "", func(r UserUsageResult) bool { return r.Err != "" && !r.Refused && !r.TooMany }},
	} {
		f.status, f.retry = c.status, c.retry
		r := FetchUserUsage(context.Background(), claudeTok286)
		if !c.check(r) {
			t.Errorf("HTTP %d (Retry-After %q) : %+v", c.status, c.retry, r)
		}
		if strings.Contains(r.Err, "CANARYCLAUDE286") {
			t.Errorf("HTTP %d : valeur dans l'erreur", c.status)
		}
	}
}

// Recul sur 429 : Retry-After respecté ; sinon doublement ; bornes minimale et maximale (mêmes que l'admin).
func TestClaudeUsage286cNextWaitBackoff(t *testing.T) {
	min := NextUsageWait(0, 0)
	if min <= 0 {
		t.Fatalf("attente minimale = %v", min)
	}
	if got := NextUsageWait(0, 10*time.Minute); got != 10*time.Minute {
		t.Errorf("Retry-After 10 min : %v", got)
	}
	if got := NextUsageWait(min, 0); got < min || got > 2*min && got != min {
		t.Errorf("doublement : %v après %v", got, min)
	}
	if got := NextUsageWait(100*time.Hour, 0); got > 24*time.Hour {
		t.Errorf("plafond non appliqué : %v", got)
	}
	prev := min
	for i := 0; i < 20; i++ {
		next := NextUsageWait(prev, 0)
		if next < prev {
			t.Fatalf("l'attente diminue : %v → %v", prev, next)
		}
		prev = next
	}
	if prev > 24*time.Hour {
		t.Errorf("attente non plafonnée : %v", prev)
	}
}

// Seuil « à renouveler » : 11 mois.
func TestClaudeToken286cOldThreshold(t *testing.T) {
	if ClaudeTokenOld < 300*24*time.Hour || ClaudeTokenOld > 365*24*time.Hour {
		t.Errorf("ClaudeTokenOld = %v, attendu environ 11 mois", ClaudeTokenOld)
	}
}

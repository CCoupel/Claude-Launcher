package core

// LOT-3.3 (#281) — tests de SPÉCIFICATION du PAT GitHub de l'utilisateur (contracts/user-backends.md §7, §8 « PAT », §12.7), complémentaires à
// ghtoken281_test.go (dev-backend) : redirection non suivie, jeton seulement dans l'en-tête, coffre (lien symbolique sur le fichier ET sur le
// dossier, jamais d'écriture hors coffre), suppression idempotente, nom `_github` hors des noms de backend, valeur nulle part ailleurs.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

const specPAT281 = "ghp_SPECPAT0123456789abcdefghijklmnopq"

func spec281Space(t *testing.T) Identity {
	t.Helper()
	unixOnly(t)
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	t.Setenv("CL_CACHE_DIR", t.TempDir())
	sp, err := NewIdentity("github-77")
	if err != nil {
		t.Fatal(err)
	}
	return sp
}

func spec281Github(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(h)
	old := githubAPIBase
	githubAPIBase = srv.URL
	t.Cleanup(func() { githubAPIBase = old; srv.Close() })
}

func spec281OK(t *testing.T) {
	spec281Github(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"login":"alice"}`)) })
}

func spec281Set(sp Identity) (PatSetResult, error) {
	return sp.PatSet(context.Background(), specPAT281, "alice", SecretWrite{Source: "test"})
}

// Le jeton n'est que dans l'en-tête Authorization de GET /user : jamais dans l'URL ni la requête.
func TestPAT281SpecTokenOnlyInAuthorizationHeader(t *testing.T) {
	var gotPath, gotQuery, gotAuth string
	spec281Github(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery, gotAuth = r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"login":"alice"}`))
	})
	if _, err := spec281Set(spec281Space(t)); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/user" || strings.Contains(gotPath+gotQuery, "SPECPAT") || !strings.Contains(gotAuth, specPAT281) {
		t.Errorf("requête de vérification : path=%q query=%q auth=%q", gotPath, gotQuery, gotAuth)
	}
}

// Une redirection n'est jamais suivie : le jeton n'est pas présenté à un autre hôte, rien n'est enregistré.
func TestPAT281SpecNoRedirectFollowed(t *testing.T) {
	var hits int32
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { atomic.AddInt32(&hits, 1) }))
	defer evil.Close()
	spec281Github(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, evil.URL+"/user", http.StatusFound) })
	sp := spec281Space(t)
	if _, err := spec281Set(sp); err == nil {
		t.Error("redirection acceptée : PAT enregistré")
	}
	if atomic.LoadInt32(&hits) != 0 {
		t.Error("le jeton a été présenté à l'hôte de redirection")
	}
	if _, err := os.Stat(filepath.Join(sp.VaultDir(), "_github", "token")); err == nil {
		t.Error("PAT écrit après une redirection")
	}
}

// Formes invalides refusées AVANT tout appel réseau.
func TestPAT281SpecFormRefusedBeforeNetwork(t *testing.T) {
	var hits int32
	spec281Github(t, func(w http.ResponseWriter, r *http.Request) { atomic.AddInt32(&hits, 1) })
	sp := spec281Space(t)
	for name, v := range map[string]string{"vide": "", "256": strings.Repeat("a", 256), "tiret": "ghp-abc", "newline": "ghp_abc\nX", "espace": "ghp_a b"} {
		if _, err := sp.PatSet(context.Background(), v, "alice", SecretWrite{Source: "test"}); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
	if n := atomic.LoadInt32(&hits); n != 0 {
		t.Errorf("%d appel(s) réseau pour des formes invalides, attendu 0", n)
	}
}

// Un refus (401/403) ne laisse rien sur le disque et ne contient pas la valeur dans le message.
func TestPAT281SpecRefusalWritesNothingNoValueInMessage(t *testing.T) {
	for _, code := range []int{401, 403} {
		spec281Github(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) })
		sp := spec281Space(t)
		_, err := spec281Set(sp)
		if err == nil || !strings.Contains(err.Error(), "rien n'a été enregistré") || strings.Contains(err.Error(), "SPECPAT") {
			t.Errorf("HTTP %d : erreur = %v", code, err)
		}
		if _, e := os.Stat(filepath.Join(sp.VaultDir(), "_github")); e == nil {
			t.Errorf("HTTP %d : dossier du coffre créé malgré le refus", code)
		}
	}
}

// Coffre : dossier 0700, fichier 0600 ; fichier remplacé par un lien symbolique → jamais suivi à la lecture, écriture refusée sans toucher la cible.
func TestPAT281SpecVaultFileSymlink(t *testing.T) {
	spec281OK(t)
	sp := spec281Space(t)
	if _, err := spec281Set(sp); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(sp.VaultDir(), "_github")
	if st, err := os.Stat(dir); err != nil || st.Mode().Perm() != 0o700 {
		t.Errorf("dossier _github : %v %v, attendu 0700", st, err)
	}
	f := filepath.Join(dir, "token")
	target := filepath.Join(t.TempDir(), "ailleurs")
	_ = os.WriteFile(target, []byte("avant\n"), 0o600)
	_ = os.Remove(f)
	if err := os.Symlink(target, f); err != nil {
		t.Skip("liens symboliques indisponibles")
	}
	if tok, _, _ := sp.ResolveGithubToken(nil); tok != "" {
		t.Error("lien symbolique suivi à la lecture")
	}
	_, err := spec281Set(sp)
	if b, _ := os.ReadFile(target); strings.Contains(string(b), "SPECPAT") {
		t.Error("PAT écrit À TRAVERS le lien symbolique, dans un fichier hors coffre")
	}
	if err == nil {
		if st, e := os.Lstat(f); e != nil || st.Mode()&os.ModeSymlink != 0 {
			t.Errorf("écriture acceptée mais le fichier du coffre reste un lien : %v %v", st, e)
		}
	}
}

// Coffre : dossier `_github` remplacé par un lien symbolique → refus ; rien n'est écrit dans la cible.
func TestPAT281SpecVaultDirSymlink(t *testing.T) {
	spec281OK(t)
	sp := spec281Space(t)
	if err := sp.Ensure(); err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll(sp.VaultDir(), 0o700)
	other := t.TempDir()
	if err := os.Symlink(other, filepath.Join(sp.VaultDir(), "_github")); err != nil {
		t.Skip("liens symboliques indisponibles")
	}
	if _, err := spec281Set(sp); err == nil {
		t.Error("dossier _github en lien symbolique accepté")
	}
	if es, _ := os.ReadDir(other); len(es) != 0 {
		t.Errorf("jeton écrit hors du coffre via le lien : %v", es)
	}
	if _, err := sp.PatStatus(); err == nil {
		t.Error("état lu à travers un dossier en lien symbolique")
	}
}

// Suppression : fichiers retirés, état « non défini », idempotente ; le coffre des backends voisins est intact.
func TestPAT281SpecDeleteIdempotentKeepsOtherVault(t *testing.T) {
	spec281OK(t)
	sp := spec281Space(t)
	other := filepath.Join(sp.VaultDir(), "mon-backend")
	_ = os.MkdirAll(other, 0o700)
	_ = os.WriteFile(filepath.Join(other, "kubeconfig"), []byte("x"), 0o600)
	if _, err := spec281Set(sp); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := sp.PatDelete(SecretWrite{Source: "test"}); err != nil {
			t.Fatalf("suppression n°%d : %v (idempotente attendue)", i+1, err)
		}
	}
	if info, err := sp.PatStatus(); err != nil || info.Set {
		t.Errorf("état après suppression : %+v %v", info, err)
	}
	if tok, _, _ := sp.ResolveGithubToken(nil); tok != "" {
		t.Error("PAT supprimé mais résolu")
	}
	if _, err := os.Stat(filepath.Join(other, "kubeconfig")); err != nil {
		t.Errorf("coffre d'un backend touché par la suppression du PAT : %v", err)
	}
}

// `_github` n'est pas un nom de backend valide : aucune collision possible avec un backend de l'utilisateur.
func TestPAT281SpecNoBackendNameCollision(t *testing.T) {
	if err := CheckUserBackendName("_github"); err == nil {
		t.Error("« _github » accepté comme nom de backend")
	}
}

// La valeur du PAT n'est écrite que dans le fichier du coffre : ni config.json, ni settings.json, ni traces, ni backends.yaml, ni la méta.
func TestPAT281SpecValueOnlyInVaultTokenFile(t *testing.T) {
	spec281OK(t)
	sp := spec281Space(t)
	if _, err := spec281Set(sp); err != nil {
		t.Fatal(err)
	}
	_ = sp.SaveSettings(UserSettings{GithubToken: GithubTokenPAT})
	tokenFile := filepath.Join(sp.VaultDir(), "_github", "token")
	_ = filepath.Walk(sp.Dir(), func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || p == tokenFile {
			return nil
		}
		if b, e := os.ReadFile(p); e == nil && strings.Contains(string(b), "SPECPAT") {
			t.Errorf("valeur du PAT écrite dans %s", p)
		}
		return nil
	})
	// l'état n'expose ni la valeur ni sa forme complète
	info, _ := sp.PatStatus()
	if strings.Contains(info.SHA256+info.Login+info.Expires, "SPECPAT") || len(info.SHA256) > 16 {
		t.Errorf("état : %+v", info)
	}
}

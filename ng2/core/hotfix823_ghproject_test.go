package core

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

// Hotfix v8.2.3, partie 2 (test-writer) — jeton GitHub PAR PROJET, côté coffre : vault/_github/projects/<pid>/{token,meta.json}, chiffré, 0600,
// vérifié (GET /user) avant écriture, suivi au déplacement, supprimé avec le projet, indépendant du PAT de l'identité.

const ghTokProj823 = "ghp_CANARYPROJET823abcdefghijklmnopqrstuv"
const ghTokUser823 = "ghp_CANARYIDENTITE823abcdefghijklmnopqrst"

func ghFake823(t *testing.T, code int) *atomic.Int32 {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if strings.Contains(r.Header.Get("Authorization"), "CANARY") && code == 200 {
			w.Header().Set("github-authentication-token-expiration", "2027-06-01 00:00:00 UTC")
			_, _ = w.Write([]byte(`{"login":"projbot"}`))
			return
		}
		w.WriteHeader(code)
	}))
	old := githubAPIBase
	githubAPIBase = srv.URL
	t.Cleanup(func() { githubAPIBase = old; srv.Close() })
	return &hits
}

func ghProjDir823(sp Identity, b, c, n string) string {
	return filepath.Join(sp.VaultDir(), "_github", "projects", ProjectClaudeID(b, c, n))
}

func TestHotfix823GithubProjectStorageEncryptedAndIndependent(t *testing.T) {
	ghFake823(t, 200)
	sp := claudeSpace286(t)
	ctx := context.Background()
	if _, err := sp.PatSet(ctx, ghTokUser823, "", SecretWrite{Source: "test"}); err != nil {
		t.Fatalf("PAT de l'identité : %v", err)
	}
	res, err := sp.ProjectPatSet(ctx, "d", "cat", "proj", ghTokProj823, SecretWrite{Source: "test"})
	if err != nil || res.Login != "projbot" {
		t.Fatalf("ProjectPatSet : %+v %v", res, err)
	}
	dir := ghProjDir823(sp, "d", "cat", "proj")
	for _, n := range []string{"token", "meta.json"} {
		b, rerr := os.ReadFile(filepath.Join(dir, n))
		if rerr != nil || !strings.HasPrefix(string(b), "CLV1") || strings.Contains(string(b), "CANARY") {
			t.Errorf("%s : %v (chiffré CLV1 attendu)", n, rerr)
		}
		if st, _ := os.Stat(filepath.Join(dir, n)); st != nil && st.Mode().Perm() != 0o600 {
			t.Errorf("%s : droits %v", n, st.Mode().Perm())
		}
	}
	if got, err := sp.ProjectPat("d", "cat", "proj"); err != nil || got != ghTokProj823 {
		t.Errorf("relecture : %q %v", got, err)
	}
	if got, _ := sp.ProjectPat("d", "cat", "autre"); got != "" {
		t.Errorf("jeton d'un autre projet : %q", got)
	}
	info, _ := sp.ProjectPatStatus("d", "cat", "proj")
	if !info.Set || info.SHA256 == "" || info.Login != "projbot" || strings.Contains(info.SHA256, "CANARY") {
		t.Errorf("statut : %+v", info)
	}
	// le PAT de l'identité n'a pas bougé ; aucun nom de projet en clair dans le coffre
	if got, _ := sp.readPat(); got != ghTokUser823 {
		t.Errorf("PAT de l'identité modifié : %q", got)
	}
	_ = filepath.Walk(sp.VaultDir(), func(p string, _ os.FileInfo, err error) error {
		if err == nil && strings.Contains(p, "proj") && !strings.Contains(p, "projects") {
			t.Errorf("nom de projet en clair dans le coffre : %s", p)
		}
		return nil
	})
}

// Refus avant écriture : forme invalide (aucun appel réseau), GitHub 401 ou injoignable — RIEN n'est écrit ; la valeur n'est jamais dans l'erreur.
func TestHotfix823GithubProjectSetRefusalsWriteNothing(t *testing.T) {
	hits := ghFake823(t, 401)
	sp := claudeSpace286(t)
	for _, bad := range []string{"", "a b", "é", strings.Repeat("a", 256), "tok\nen", "a/b"} {
		if _, err := sp.ProjectPatSet(context.Background(), "d", "cat", "proj", bad, SecretWrite{Source: "test"}); err == nil {
			t.Errorf("forme invalide %q acceptée", bad)
		}
	}
	if hits.Load() != 0 {
		t.Errorf("%d appel(s) GitHub pour des formes invalides", hits.Load())
	}
	_, err := sp.ProjectPatSet(context.Background(), "d", "cat", "proj", ghTokProj823, SecretWrite{Source: "test"})
	if err == nil || strings.Contains(err.Error(), "CANARY") {
		t.Errorf("401 : erreur attendue sans valeur : %v", err)
	}
	if _, serr := os.Stat(ghProjDir823(sp, "d", "cat", "proj")); serr == nil {
		t.Error("jeton refusé mais dossier écrit")
	}
}

// Déplacement/renommage : le jeton suit (relisible sous le nouvel identifiant), l'ancien n'en porte plus, une destination déjà pourvue n'est jamais écrasée.
func TestHotfix823GithubProjectMoveFollowsProject(t *testing.T) {
	ghFake823(t, 200)
	sp := claudeSpace286(t)
	ctx := context.Background()
	if _, err := sp.ProjectPatSet(ctx, "d", "cat", "proj", ghTokProj823, SecretWrite{Source: "test"}); err != nil {
		t.Fatal(err)
	}
	if err := sp.ProjectPatMove("d", "cat", "proj", "d", "cat2", "neuf"); err != nil {
		t.Fatal(err)
	}
	if got, err := sp.ProjectPat("d", "cat2", "neuf"); err != nil || got != ghTokProj823 {
		t.Errorf("après déplacement : %q %v", got, err)
	}
	if got, _ := sp.ProjectPat("d", "cat", "proj"); got != "" {
		t.Error("l'ancien identifiant porte encore le jeton")
	}
	if err := sp.ProjectPatMove("d", "x", "y", "d", "x", "z"); err != nil {
		t.Errorf("sans jeton : %v", err)
	}
	if _, err := sp.ProjectPatSet(ctx, "d", "a", "b", ghTokProj823, SecretWrite{Source: "test"}); err != nil {
		t.Fatal(err)
	}
	if err := sp.ProjectPatMove("d", "a", "b", "d", "cat2", "neuf"); err == nil {
		t.Error("jeton de destination écrasé")
	}
}

// Suppression : idempotente, retire le dossier, ne touche ni le PAT de l'identité ni celui d'un autre projet.
func TestHotfix823GithubProjectDeleteIdempotent(t *testing.T) {
	ghFake823(t, 200)
	sp := claudeSpace286(t)
	ctx := context.Background()
	if _, err := sp.PatSet(ctx, ghTokUser823, "", SecretWrite{Source: "test"}); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"proj", "autre"} {
		if _, err := sp.ProjectPatSet(ctx, "d", "cat", n, ghTokProj823, SecretWrite{Source: "test"}); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		if err := sp.ProjectPatDelete("d", "cat", "proj", SecretWrite{Source: "test"}); err != nil {
			t.Fatalf("suppression %d : %v", i, err)
		}
	}
	if _, err := os.Stat(ghProjDir823(sp, "d", "cat", "proj")); err == nil {
		t.Error("dossier resté")
	}
	if got, _ := sp.ProjectPat("d", "cat", "autre"); got != ghTokProj823 {
		t.Error("le jeton d'un autre projet a été supprimé")
	}
	if got, _ := sp.readPat(); got != ghTokUser823 {
		t.Error("le PAT de l'identité a été touché")
	}
}

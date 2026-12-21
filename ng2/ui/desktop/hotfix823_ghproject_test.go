package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// Hotfix v8.2.3, partie 2 (test-writer) — jeton GitHub PROPRE À UN PROJET, calqué sur le jeton claude par projet (#287) : coffre vault/_github/projects/<pid>/{token,meta.json},
// méthodes projectGithubTokenStatus | projectGithubTokenSet | projectGithubTokenDelete {path[, token]}, résolution projet > identité (PAT/OAuth) > rien, propagation à la session
// ouverte, suppression avec le projet. Le jeton n'est qu'au stdin de l'exec fixe (#281), jamais en argv ni dans une réponse. Rouges sur la base 8.2.2.

const (
	ghProjCanary823 = "ghp_CANARYPROJET823abcdefghijklmnopqrstuv"
	ghUserCanary823 = "ghp_CANARYIDENTITE823abcdefghijklmnopqrst"
)

func ghProjDir823(t *testing.T) string {
	t.Helper()
	sp, err := core.NewIdentity("github-1111")
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(sp.VaultDir(), "_github", "projects", pid287(pidBackend, pidProjName))
}

// ghProjDeposit823 : dépose un jeton GitHub propre au projet dans le coffre (sans vérification réseau), comme ghInjectOpenToken pour l'identité.
func ghProjDeposit823(t *testing.T, token string) {
	t.Helper()
	d := ghProjDir823(t)
	if err := os.MkdirAll(d, 0o700); err != nil {
		t.Fatal(err)
	}
	sp, _ := core.NewIdentity("github-1111")
	if err := core.VaultWriteForTest(sp.VaultDir(), filepath.Join(d, "token"), []byte(token+"\n")); err != nil {
		t.Fatal(err)
	}
	if err := core.VaultWriteForTest(sp.VaultDir(), filepath.Join(d, "meta.json"), []byte(`{"login":"alice","expires":"","since":"2026-12-20T10:00:00Z"}`)); err != nil {
		t.Fatal(err)
	}
}

func ghStatus823(t *testing.T, u *ut4, path string) (string, map[string]any) {
	t.Helper()
	st := u.do(t, "alice", "projectGithubTokenStatus", map[string]any{"path": path})
	return fmt.Sprint(st), st
}

// Résolution projet > identité : le projet reçoit SON jeton, jamais celui de l'identité (stdin seulement, jamais argv) ; GH_TOKEN et GITHUB_TOKEN portent la même valeur.
func TestHotfix823GithubProjectOverIdentity(t *testing.T) {
	u := ut4Start(t)
	ghInjectOpenToken(t, "github-1111", ghUserCanary823)
	ghProjDeposit823(t, ghProjCanary823)
	u.create(t)
	openReady823(t, u, p4)
	in := readStdinNorm(u)
	if !strings.Contains(in, ghProjCanary823) {
		t.Errorf("jeton GitHub du projet absent du stdin de la session :\n%s", in)
	}
	if strings.Contains(in, ghUserCanary823) {
		t.Errorf("jeton de l'identité transmis à un projet qui a le sien :\n%s", in)
	}
	if strings.Contains(u.calls(), "CANARYPROJET823") || strings.Contains(u.calls(), "CANARYIDENTITE823") {
		t.Error("jeton GitHub dans l'argv ou le manifeste")
	}
	for _, h := range walkCanary(t, u.dir, ghProjCanary823) {
		base := filepath.ToSlash(h)
		if strings.Contains(base, "/vault/_github/projects/") || strings.HasSuffix(base, "/files/stdin.log") {
			continue
		}
		t.Errorf("jeton du projet retrouvé dans %s", h)
	}
}

// Un autre projet de la même identité garde le jeton de l'identité et ne voit jamais celui du premier.

// Statut : {set, source: project|user|none, sha256 tronqué, since}, sans valeur ni fuite ; source dite selon la résolution effective.
func TestHotfix823GithubStatusNoLeak(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	if _, st := ghStatus823(t, u, p4); st["set"] == true || st["source"] != "none" {
		t.Fatalf("sans aucun jeton : %v", st)
	}
	ghInjectOpenToken(t, "github-1111", ghUserCanary823)
	if _, st := ghStatus823(t, u, p4); st["set"] == true || st["source"] != "user" {
		t.Errorf("jeton d'identité seul : %v (source user attendue)", st)
	}
	ghProjDeposit823(t, ghProjCanary823)
	raw, st := ghStatus823(t, u, p4)
	if st["set"] != true || st["source"] != "project" || st["sha256"] == nil {
		t.Errorf("jeton propre : %s", raw)
	}
	if strings.Contains(raw, "CANARY") || strings.Contains(raw, "ghp_") {
		t.Errorf("valeur dans le statut : %s", raw)
	}
	if sh, _ := st["sha256"].(string); len([]rune(sh)) > 13 {
		t.Errorf("empreinte non tronquée : %q", sh)
	}
}

// Suppression : le jeton propre disparaît du coffre, la source retombe sur l'identité, la session ouverte reçoit le jeton de l'identité (propagation).
func TestHotfix823GithubDeleteFallsBackAndPropagates(t *testing.T) {
	u := ut4Start(t)
	ghInjectOpenToken(t, "github-1111", ghUserCanary823)
	ghProjDeposit823(t, ghProjCanary823)
	u.create(t)
	openReady823(t, u, p4)
	clearStdin823(t, u)
	if r := u.do(t, "alice", "projectGithubTokenDelete", map[string]any{"path": p4}); r["ok"] != true {
		t.Fatalf("projectGithubTokenDelete : %v", r)
	}
	if _, err := os.Stat(ghProjDir823(t)); err == nil {
		t.Error("dossier du jeton du projet toujours là après suppression")
	}
	if _, st := ghStatus823(t, u, p4); st["set"] == true || st["source"] != "user" {
		t.Errorf("après suppression : %v", st)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(readStdinNorm(u), ghUserCanary823) && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	in := readStdinNorm(u)
	if !strings.Contains(in, ghUserCanary823) {
		t.Errorf("la session ouverte n'a pas reçu le jeton de l'identité après la suppression :\n%s", in)
	}
	if strings.Contains(in, ghProjCanary823) {
		t.Error("le jeton supprimé a été reposé")
	}
	if r := u.do(t, "alice", "projectGithubTokenDelete", map[string]any{"path": p4}); r["ok"] != true { // idempotent
		t.Errorf("seconde suppression : %v", r)
	}
}

// Saisie (au plus 5 essais : le plafond de vérifications est de 6 par minute) : formes refusées avant tout réseau, RIEN n'est écrit ; chemin inconnu ou invalide refusé ; autre utilisateur refusé.
func TestHotfix823GithubSetRefusalsWriteNothing(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	for _, bad := range []string{"a b", "é", strings.Repeat("a", 300), "tok\nen", "a/b"} {
		if r := u.do(t, "alice", "projectGithubTokenSet", map[string]any{"path": p4, "token": bad}); r["ok"] == true {
			t.Errorf("forme invalide %q acceptée : %v", bad, r)
		}
	}
	if r := u.do(t, "alice", "projectGithubTokenSet", map[string]any{"path": "d/cat/inconnu", "token": ghProjCanary823}); r["ok"] == true {
		t.Errorf("projet inconnu accepté : %v", r)
	}
	if r := u.do(t, "alice", "projectGithubTokenSet", map[string]any{"path": "../x", "token": ghProjCanary823}); r["ok"] == true {
		t.Errorf("chemin invalide accepté : %v", r)
	}
	if r := u.do(t, "bob", "projectGithubTokenSet", map[string]any{"path": p4, "token": ghProjCanary823}); r["ok"] == true {
		t.Errorf("un autre utilisateur pose un jeton sur le projet d'alice : %v", r)
	}
	if _, err := os.Stat(ghProjDir823(t)); err == nil {
		t.Error("un refus a écrit dans le coffre")
	}
	// préalable de non-vacuité : la méthode de statut existe pour un chemin valide
	if r := u.do(t, "alice", "projectGithubTokenStatus", map[string]any{"path": p4}); r["error"] != nil {
		t.Errorf("projectGithubTokenStatus inconnue : %v", r)
	}
}

// Identité admin : même chemin d'ouverture, même résolution.
func TestHotfix823GithubAdminIdentityUsesProjectToken(t *testing.T) {
	t.Setenv("CL_AUTH_ADMINS", "alice")
	u := ut4Start(t)
	ghInjectOpenToken(t, "github-1111", ghUserCanary823)
	ghProjDeposit823(t, ghProjCanary823)
	u.create(t)
	openReady823(t, u, p4)
	in := readStdinNorm(u)
	if !strings.Contains(in, ghProjCanary823) || strings.Contains(in, ghUserCanary823) {
		t.Errorf("identité admin : jeton du projet attendu seul :\n%s", in)
	}
}

// Descriptif des droits du jeton GitHub (boîte du projet et saisie utilisateur) + boîte du projet — settings.js RÉEL sous node.
func TestHotfix823ClientGithubProjectBoxAndRights(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "pjgithub823.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// Un autre projet de la même identité garde le jeton de l'identité et ne voit jamais celui du premier : le jeton propre de p4 est dans le coffre quand l'autre projet s'ouvre.
func TestHotfix823GithubOtherProjectUnchanged(t *testing.T) {
	u := ut4Start(t)
	ghInjectOpenToken(t, "github-1111", ghUserCanary823)
	ghProjDeposit823(t, ghProjCanary823) // jeton propre du projet p4 (« cat/proj »), qui n'existe pas encore : seul « cat/autre » s'ouvre
	if r := u.do(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": "autre"}); r["ok"] != true {
		t.Fatalf("create autre : %v", r)
	}
	if s := u.waitTab(t, "alice", otherPath, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet autre : %q", s)
	}
	if _, st := ghStatus823(t, u, otherPath); st["source"] != "user" || st["set"] == true {
		t.Errorf("autre projet : %v (source user, set faux attendus)", st)
	}
	in := readStdinNorm(u)
	if !strings.Contains(in, ghUserCanary823) || strings.Contains(in, ghProjCanary823) {
		t.Errorf("l'autre projet doit recevoir le jeton de l'identité et jamais celui du premier :\n%s", in)
	}
	// puis p4 : son propre jeton, jamais celui de l'identité
	u.create(t)
	openReady823(t, u, p4)
	if s := readStdinNorm(u); !strings.Contains(s, ghProjCanary823) {
		t.Errorf("p4 n'a pas reçu son jeton propre :\n%s", s)
	}
}

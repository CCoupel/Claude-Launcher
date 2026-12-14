package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

const canaryInject = "ghp_CANARYINJECT0123456789abcdef"

func ghInjectOpen(t *testing.T, u *ut4, token string) {
	t.Helper()
	sp, _ := core.NewIdentity("github-1111")
	if token != "" {
		d := filepath.Join(sp.VaultDir(), "_github")
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
		_ = os.Chmod(d, 0o700)
		if err := core.VaultWriteForTest(sp.VaultDir(), filepath.Join(d, "token"), []byte(token+"\n")); err != nil {
			t.Fatal(err)
		}
	}
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
}

// walkCanary : fichiers de l'arbre de test contenant le canari.
func walkCanary(t *testing.T, root, canary string) []string {
	t.Helper()
	var hits []string
	_ = filepath.Walk(root, func(p string, st os.FileInfo, err error) error {
		if err != nil || !st.Mode().IsRegular() || st.Size() > 8<<20 {
			return nil
		}
		if b, rerr := os.ReadFile(p); rerr == nil && strings.Contains(string(b), canary) {
			hits = append(hits, p)
		}
		return nil
	})
	return hits
}

// #281 : le jeton GitHub n'est que dans le stdin de l'exec fixe (et le coffre du PAT) — jamais en argv ni dans un fichier, un journal ou l'audit.
func TestInjectionJetonCanari281(t *testing.T) {
	u := ut4Start(t)
	ghInjectOpen(t, u, canaryInject)
	calls := u.calls()
	if strings.Contains(calls, canaryInject) {
		t.Fatalf("jeton dans l'argv des exec :\n%s", calls)
	}
	if !strings.Contains(calls, "IFS= read -r t") {
		t.Errorf("exec à stdin attendu (lecture du jeton) :\n%s", calls)
	}
	if b := []byte(readStdinNorm(u)); !strings.Contains(string(b), canaryInject) {
		t.Errorf("jeton absent du stdin de l'exec : %q", b)
	}
	for _, h := range walkCanary(t, u.dir, canaryInject) {
		base := filepath.ToSlash(h)
		if strings.HasSuffix(base, "/vault/_github/token") || strings.HasSuffix(base, "/files/stdin.log") {
			continue // coffre du PAT ; stdin capturé par le faux docker
		}
		t.Errorf("jeton retrouvé dans %s", h)
	}
	// la réponse d'état du jeton ne le porte pas
	if raw, _, _ := u.call(t, "alice", "githubTokenStatus", map[string]any{}); strings.Contains(raw, canaryInject) {
		t.Errorf("jeton dans la réponse : %s", raw)
	}
}

// Sans jeton : rien ne passe par stdin, les entrées du helper gh sont retirées (jamais les autres), ouverture réussie.
func TestSansJetonRetraitDuHelperGit281(t *testing.T) {
	u := ut4Start(t)
	ghInjectOpen(t, u, "")
	calls := u.calls()
	if !strings.Contains(calls, "--unset-all") || !strings.Contains(calls, "gh auth git-credential") {
		t.Errorf("retrait des entrées du helper gh attendu :\n%s", calls)
	}
	if b := []byte(readStdinNorm(u)); strings.Contains(string(b), "GH_TOKEN") || strings.Contains(string(b), "ghp_") || strings.HasPrefix(string(b), "g") { // ligne du jeton vide ; seules les variables du launcher de l'utilisateur suivent
		t.Errorf("jeton ou variable GitHub dans le stdin sans jeton : %q", b)
	}
	if strings.Contains(calls, "setup-git") {
		t.Error("setup-git lancé sans jeton")
	}
}

// Avec jeton, gh présent : setup-git rejoué à chaque ouverture (idempotent), jeton sur stdin seulement.
func TestSetupGitRejoue281(t *testing.T) {
	u := ut4Start(t)
	ghInjectOpen(t, u, canaryInject)
	if n := strings.Count(u.calls(), "gh auth setup-git --hostname github.com"); n < 1 {
		t.Fatalf("setup-git non lancé :\n%s", u.calls())
	}
	if strings.Contains(u.calls(), "credential.helper") && strings.Contains(u.calls(), canaryInject) {
		t.Error("jeton près d'une écriture de configuration")
	}
}

// gh absent de l'image : bandeau nommé dans le terminal, ouverture réussie, aucune écriture git.
func TestGhAbsentOuvertureReussie281(t *testing.T) {
	u := ut4StartWith(t, `      *"command -v gh"*) exit 1 ;;`)
	ghInjectOpen(t, u, canaryInject)
	if strings.Contains(u.calls(), "setup-git") {
		t.Errorf("setup-git lancé sans gh :\n%s", u.calls())
	}
}

// ghInjectOpenToken : dépose un PAT dans le coffre de l'utilisateur (sans vérification GitHub).
func ghInjectOpenToken(t *testing.T, uid, token string) {
	t.Helper()
	sp, _ := core.NewIdentity(uid)
	d := filepath.Join(sp.VaultDir(), "_github")
	if err := os.MkdirAll(d, 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(d, 0o700)
	if err := core.VaultWriteForTest(sp.VaultDir(), filepath.Join(d, "token"), []byte(token+"\n")); err != nil {
		t.Fatal(err)
	}
}

// audit sécu cycle 2, M1 puis LOT-4 : plus aucune variable en argv (ni new-session -e) — variables et jeton posés par un fichier de commandes sur tmpfs (source-file), session relancée ; tmux ancien ou récent, même chemin.
func TestTmuxAncienReplisetEnvironment281(t *testing.T) {
	u := ut4Start(t)
	if err := os.WriteFile(filepath.Join(u.files, "oldtmux"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	ghInjectOpen(t, u, canaryInject)
	calls := u.calls()
	if !strings.Contains(calls, "source-file") || !strings.Contains(calls, "respawn-pane") {
		t.Errorf("repli set-environment absent :\n%s", calls)
	}
	if strings.Contains(calls, canaryInject) {
		t.Errorf("jeton dans l'argv :\n%s", calls)
	}
	if b := []byte(readStdinNorm(u)); !strings.Contains(string(b), canaryInject) {
		t.Errorf("jeton absent du stdin : %q", b)
	}
}

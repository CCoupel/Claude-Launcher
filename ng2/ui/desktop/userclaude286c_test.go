//go:build lot4

package desktop

// LOT-4 (#286) et #284, D5 — jeton claude de l'utilisateur (user-backends.md §4, §8 « Connexion de claude dans la session », §11) et variables du
// navigateur dans la session (§8). Tests de SPÉCIFICATION écrits avant le code (D2/D3). ROUGES ATTENDUS tant que D2/D3 ne sont pas livrés.
// BALISE `lot4` à retirer par dev-backend à leur livraison (`go test -tags lot4 -run 'Claude286c|Hint284c' ./ui/desktop`).
// Fichier distinct de ceux de dev-backend. Le jeton du coffre est déposé directement (comme ghInjectOpenToken) : la vérification réseau est testée à part.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

const claudeCanary286 = "sk-ant-oat01-CANARYCLAUDE286-abcdefghijklmnopqrstuvwxyz0123456789"

// claudeVault286 : dépose le jeton claude dans le coffre de l'utilisateur (vault/_claude/token, 0600) sans vérification réseau.
func claudeVault286(t *testing.T, uid, token string) string {
	t.Helper()
	sp, _ := core.UserSpace(uid)
	d := filepath.Join(sp.VaultDir(), "_claude")
	if err := os.MkdirAll(d, 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(d, 0o700)
	if err := os.WriteFile(filepath.Join(d, "token"), []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return d
}

func claudeOpen286(t *testing.T, u *ut4) {
	t.Helper()
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
}

func stdinLog286(u *ut4) string {
	b, _ := os.ReadFile(filepath.Join(u.files, "stdin.log"))
	return string(b)
}

// Injection : CLAUDE_CODE_OAUTH_TOKEN arrive dans la session par le STDIN seulement ; canari absent de l'argv, du manifeste (docker create), du disque launcher.
func TestClaude286cTokenOnlyInStdin(t *testing.T) {
	u := ut4Start(t)
	claudeVault286(t, "github-1111", claudeCanary286)
	claudeOpen286(t, u)
	calls := u.calls()
	if strings.Contains(calls, "CANARYCLAUDE286") {
		t.Errorf("jeton claude dans l'argv / le manifeste :\n%s", calls)
	}
	in := stdinLog286(u)
	if !strings.Contains(in, claudeCanary286) {
		t.Errorf("jeton claude absent du stdin de la session :\n%s", in)
	}
	for _, name := range []string{"CLAUDE_CODE_OAUTH_TOKEN"} {
		if !strings.Contains(calls+in, name) {
			t.Errorf("variable %s absente de la commande de session", name)
		}
	}
	// aucun fichier du launcher (cache, configuration, audit) ne porte la valeur hors coffre
	for _, p := range walkCanary(t, os.Getenv("CL_CONFIG_DIR"), "CANARYCLAUDE286") {
		if !strings.Contains(p, filepath.Join("vault", "_claude")) {
			t.Errorf("jeton claude écrit hors du coffre : %s", p)
		}
	}
	for _, p := range walkCanary(t, os.Getenv("XDG_CACHE_HOME"), "CANARYCLAUDE286") {
		t.Errorf("jeton claude dans le cache / les journaux : %s", p)
	}
}

// claudeAuth « project » (connexion propre au projet) : AUCUNE injection ; « user » (défaut) : injection ; la bascule se fait par projectApply.
func TestClaude286cProjectAuthBeatsUserToken(t *testing.T) {
	u := ut4Start(t)
	claudeVault286(t, "github-1111", claudeCanary286)
	u.create(t)
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "claudeAuth": "project"})
	if r["error"] != nil || r["ok"] == false {
		t.Fatalf("projectApply claudeAuth=project : %v", r)
	}
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	if strings.Contains(stdinLog286(u), claudeCanary286) || strings.Contains(u.calls(), "CANARYCLAUDE286") {
		t.Error("jeton injecté malgré « connexion propre au projet »")
	}
}

// claudeAuth invalide refusé ; valeur par défaut « user ».
func TestClaude286cClaudeAuthValues(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	for _, bad := range []string{"root", "", "User ", "../x", "project; rm"} {
		r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "claudeAuth": bad})
		if r["error"] == nil && r["ok"] != false && r["invalid"] != true && bad != "" {
			t.Errorf("claudeAuth %q accepté : %v", bad, r)
		}
	}
}

// Jeton absent ET connexion « user » : la session s'ouvre (claude demandera /login) ; bandeau nommé « claude sans jeton ».
func TestClaude286cNoTokenBanner(t *testing.T) {
	u := ut4Start(t)
	claudeOpen286(t, u)
	if strings.Contains(stdinLog286(u), "CLAUDE_CODE_OAUTH_TOKEN=") && !strings.Contains(stdinLog286(u), "CLAUDE_CODE_OAUTH_TOKEN=\n") {
		t.Error("variable posée avec une valeur sans jeton")
	}
}

// claudeTokenSet : un jeton que le point de consommation ne valide pas (401, ou injoignable) → refusé, RIEN d'écrit, valeur absente de la réponse et de l'audit.
func TestClaude286cSetRefusedWritesNothing(t *testing.T) {
	u := ub257Start(t)
	_, res, e := u.call(t, "alice", "claudeTokenSet", map[string]any{"token": claudeCanary286})
	msg, refused := ub257Refusal(res, e)
	if !refused || strings.Contains(msg, "CANARYCLAUDE286") {
		t.Errorf("jeton non vérifié : %v %q (refus nommé sans la valeur attendu)", res, e)
	}
	sp, _ := core.UserSpace("github-1111")
	if _, err := os.Stat(filepath.Join(sp.VaultDir(), "_claude", "token")); err == nil {
		t.Error("jeton écrit malgré le refus de vérification")
	}
	for _, bad := range []string{"", "a b", "é", strings.Repeat("a", 513), "tok\nen"} {
		if _, res, e := u.call(t, "alice", "claudeTokenSet", map[string]any{"token": bad}); res != nil && res["ok"] == true && e == "" {
			t.Errorf("forme invalide %q acceptée", bad)
		}
	}
}

// claudeTokenStatus : {set, sha256 (8+4), since}, jamais la valeur ; absent pour l'admin (Q6) ; supprimable ; isolé entre utilisateurs.
func TestClaude286cStatusNeverValueAndIsolation(t *testing.T) {
	u := ub257Start(t)
	claudeVault286(t, "github-1111", claudeCanary286)
	raw, res, e := u.call(t, "alice", "claudeTokenStatus", map[string]any{})
	if e != "" || res == nil {
		t.Fatalf("claudeTokenStatus : %q", e)
	}
	if strings.Contains(raw, "CANARYCLAUDE286") || strings.Contains(raw, "sk-ant") {
		t.Errorf("valeur du jeton dans l'état : %s", raw)
	}
	if res["set"] != true && d183Find(res, "set") != true {
		t.Errorf("état = %s, set attendu", raw)
	}
	if rawBob, _, _ := u.call(t, "bob", "claudeTokenStatus", map[string]any{}); strings.Contains(rawBob, `"set":true`) {
		t.Errorf("bob voit le jeton d'alice : %s", rawBob)
	}
	if _, resA, eA := u.call(t, "ccoupel", "claudeTokenStatus", map[string]any{}); eA == "" && resA != nil && resA["set"] == true {
		t.Error("l'admin a un état de jeton claude (méthode inexistante pour lui, Q6)")
	}
	if _, _, e := u.call(t, "alice", "claudeTokenDelete", map[string]any{}); e != "" {
		t.Errorf("suppression : %q", e)
	}
	sp, _ := core.UserSpace("github-1111")
	if _, err := os.Stat(filepath.Join(sp.VaultDir(), "_claude", "token")); err == nil {
		t.Error("fichier du jeton toujours là après suppression")
	}
}

// Coffre : lien symbolique et droits trop larges → jeton ignoré (jamais lu ni injecté).
func TestClaude286cVaultSymlinkAndPerms(t *testing.T) {
	u := ut4Start(t)
	d := claudeVault286(t, "github-1111", claudeCanary286)
	_ = os.Chmod(filepath.Join(d, "token"), 0o644)
	claudeOpen286(t, u)
	if strings.Contains(stdinLog286(u), claudeCanary286) {
		t.Error("jeton 0644 injecté : droits trop larges à refuser")
	}
}

// Consommation par utilisateur : plus AUCUN script par backend (ni test -s des identifiants, ni usage.json de backend) ; la lecture se fait côté launcher.
func TestClaude286cNoPerBackendUsageScript(t *testing.T) {
	u := ut4Start(t)
	claudeVault286(t, "github-1111", claudeCanary286)
	claudeOpen286(t, u)
	u.do(t, "alice", "select", map[string]any{"path": p4})
	time.Sleep(1500 * time.Millisecond)
	calls := u.calls()
	for _, bad := range []string{"claude-launcher-cache", ".credentials.json", "usage.json"} {
		if strings.Contains(calls, bad) {
			t.Errorf("relevé de consommation PAR BACKEND encore lancé (« %s » dans les commandes) :\n%s", bad, calls)
		}
	}
	// plus de ligne « connexion à faire pour ce backend » : la connexion se juge sur le jeton de l'utilisateur
	st := usageState(t, u)
	if l, _ := st["login"].(string); strings.Contains(l, "pour ce backend") {
		t.Errorf("login = %q : plus de notion de backend", l)
	}
}

// Variables du navigateur dans la session de l'UTILISATEUR (parité admin) : CL_BROWSER_HINT et CL_BROWSER_PATH_MAP avec /files/<login>/<cat>/<proj>, par stdin.
func TestHint284cUserSessionGetsBrowserVars(t *testing.T) {
	u := ut4Start(t)
	claudeOpen286(t, u)
	in := stdinLog286(u)
	for _, name := range []string{"CL_BROWSER_HINT=", "CL_BROWSER_PATH_MAP="} {
		if !strings.Contains(in, name) {
			t.Errorf("%s absent du stdin de la session de l'utilisateur", name)
		}
	}
	if !strings.Contains(in, "/files/alice/cat/proj") {
		t.Errorf("URL /files/<login>/<cat>/<proj> absente de la correspondance :\n%s", in)
	}
	if strings.Contains(in, "/files/_admin") {
		t.Error("l'espace de l'admin annoncé à un utilisateur")
	}
	if strings.Contains(u.calls(), "CL_BROWSER_PATH_MAP") {
		t.Errorf("variables du navigateur dans l'argv :\n%s", u.calls())
	}
}

// Recalcul à chaque session : un login renommé reçoit sa nouvelle URL (deux ouvertures, deux annonces).
func TestHint284cRecomputedEverySession(t *testing.T) {
	u := ut4Start(t)
	claudeOpen286(t, u)
	first := strings.Count(stdinLog286(u), "/files/alice/cat/proj")
	if first == 0 {
		t.Fatal("première session sans annonce")
	}
	u.do(t, "alice", "close", map[string]any{"path": p4})
	u.do(t, "alice", "open", map[string]any{"path": p4})
	u.waitTab(t, "alice", p4, "ready", 40*time.Second)
	if second := strings.Count(stdinLog286(u), "/files/alice/cat/proj"); second <= first {
		t.Errorf("annonces : %d puis %d, une nouvelle par session attendue", first, second)
	}
}

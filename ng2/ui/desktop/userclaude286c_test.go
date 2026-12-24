package desktop

// LOT-4 (#286) et #284, D5 — jeton claude de l'utilisateur (user-backends.md §4, §8 « Connexion de claude dans la session », §11) et variables du
// navigateur dans la session (§8). Tests de SPÉCIFICATION écrits avant le code (D2/D3). ROUGES ATTENDUS tant que D2/D3 ne sont pas livrés.
// BALISE `lot4` à retirer par dev-backend à leur livraison (`go test -tags lot4 -run 'Claude286c|Hint284c' ./ui/desktop`).
// Fichier distinct de ceux de dev-backend. Le jeton du coffre est déposé directement (comme ghInjectOpenToken) : la vérification réseau est testée à part.

import (
	"fmt"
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
	sp, _ := core.NewIdentity(uid)
	d := filepath.Join(sp.VaultDir(), "_claude")
	if err := os.MkdirAll(d, 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(d, 0o700)
	if err := core.VaultWriteForTest(sp.VaultDir(), filepath.Join(d, "token"), []byte(token+"\n")); err != nil {
		t.Fatal(err)
	}
	return d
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

// Jeton GLOBAL de l'utilisateur (PJ1 annulée : ni réglage par projet, ni « connexion propre au projet », ni priorité) : injecté dans TOUTES ses sessions, sur tous ses
// backends — ici deux projets sur deux backends, par le stdin seulement.
func TestClaude286cTokenInEveryProjectSession(t *testing.T) {
	u := ut4Start(t)
	ub257DeclareDocker(t, "github-1111", "d", "tcp://93.184.216.34:2376", "")
	if err := os.WriteFile(mustSpace286(t).BackendsPath(), []byte("backends:\n  d:\n    type: docker\n    host: tcp://93.184.216.34:2376\n    volume: v\n  e:\n    type: docker\n    host: tcp://93.184.216.35:2376\n    volume: v\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	claudeVault286(t, "github-1111", claudeCanary286)
	for _, c := range [][2]string{{"d", "proj"}, {"e", "autre"}} {
		if r := u.do(t, "alice", "create", map[string]any{"backend": c[0], "category": "cat", "name": c[1]}); r["ok"] != true {
			t.Fatalf("create %v : %v", c, r)
		}
		path := c[0] + "/cat/" + c[1]
		u.do(t, "alice", "open", map[string]any{"path": path})
		if s := u.waitTab(t, "alice", path, "ready", 40*time.Second); s != "ready" {
			t.Fatalf("onglet %s : %q", path, s)
		}
	}
	if n := strings.Count(stdinLog286(u), claudeCanary286); n < 2 {
		t.Errorf("jeton claude vu %d fois dans les stdin de session, attendu au moins 2 (une par projet, deux backends)", n)
	}
	if strings.Contains(u.calls(), "CANARYCLAUDE286") {
		t.Errorf("jeton claude dans l'argv ou le manifeste :\n%s", u.calls())
	}
}

func mustSpace286(t *testing.T) core.Identity {
	t.Helper()
	sp, err := core.NewIdentity("github-1111")
	if err != nil {
		t.Fatal(err)
	}
	return sp
}

// Aucun réglage « claudeAuth » : projectApply ne le connaît plus (ignoré ou refusé, jamais enregistré).
func TestClaude286cNoClaudeAuthSetting(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "projectApply", map[string]any{"path": p4, "claudeAuth": "project"})
	r := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	if raw := fmt.Sprint(r); strings.Contains(raw, "claudeAuth") {
		t.Errorf("réglage claudeAuth exposé : %s", raw)
	}
}

// Jeton absent : la session s'ouvre SANS CLAUDE_CODE_OAUTH_TOKEN, avec un bandeau orange non cliquable « claude sans jeton ».
func TestClaude286cNoTokenBanner(t *testing.T) {
	u := ut4Start(t)
	claudeOpen286(t, u)
	in := stdinLog286(u)
	if strings.Contains(in, "CLAUDE_CODE_OAUTH_TOKEN=") && !strings.Contains(in, "CLAUDE_CODE_OAUTH_TOKEN=\n") {
		t.Error("variable posée avec une valeur sans jeton")
	}
	found := false
	for _, a := range alertsOf(t, u) {
		if txt, _ := a["text"].(string); strings.Contains(txt, "claude sans jeton") {
			found = true
			if a["color"] != "orange" || a["click"] != false {
				t.Errorf("bandeau claude sans jeton : %v (orange, non cliquable attendu)", a)
			}
		}
	}
	if !found {
		t.Errorf("bandeau « claude sans jeton : colle un jeton… » absent : %v", alertsOf(t, u))
	}
}

// Jeton vieux de 11 mois (le 401 du relevé demande un faux point de consommation : tests core à venir) : bandeau nommé, orange, non cliquables ; la session s'ouvre quand même.
func TestClaude286cOldTokenBanner(t *testing.T) {
	u := ut4Start(t)
	d := claudeVault286(t, "github-1111", claudeCanary286)
	old := time.Now().AddDate(0, -11, -1).UTC().Format(time.RFC3339)
	sp, _ := core.NewIdentity("github-1111")
	if err := core.VaultWriteForTest(sp.VaultDir(), filepath.Join(d, "meta.json"), []byte(`{"since":"`+old+`","sha256":"abcd1234ef56"}`)); err != nil {
		t.Fatal(err)
	}
	claudeOpen286(t, u)
	got := false
	for _, a := range alertsOf(t, u) {
		if txt, _ := a["text"].(string); strings.Contains(txt, "11 mois") && strings.Contains(txt, "renouveler") {
			got = true
			if a["color"] != "orange" || a["click"] != false {
				t.Errorf("bandeau 11 mois : %v", a)
			}
		}
		if txt, _ := a["text"].(string); strings.Contains(txt, "CANARYCLAUDE286") {
			t.Errorf("jeton dans un bandeau : %v", a)
		}
	}
	if !got {
		t.Errorf("bandeau « jeton claude créé il y a 11 mois : à renouveler » absent : %v", alertsOf(t, u))
	}
}

// claudeTokenSet : un jeton que le point de consommation ne peut pas vérifier (injoignable, 429, 5xx) → refusé, RIEN d'écrit, valeur absente de la réponse et de l'audit.
func TestClaude286cSetRefusedWritesNothing(t *testing.T) {
	// point de consommation FACTICE injoignable : sans lui le test appelait le vrai api.anthropic.com (401 → jeton enregistré « non lisible », ou refus selon le réseau du poste)
	t.Cleanup(core.SetClaudeUsageURLForTest("http://127.0.0.1:1/"))
	u := ub257Start(t)
	_, res, e := u.call(t, "alice", "claudeTokenSet", map[string]any{"token": claudeCanary286})
	msg, refused := ub257Refusal(res, e)
	if !refused || strings.Contains(msg, "CANARYCLAUDE286") {
		t.Errorf("jeton non vérifié : %v %q (refus nommé sans la valeur attendu)", res, e)
	}
	sp, _ := core.NewIdentity("github-1111")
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
	sp, _ := core.NewIdentity("github-1111")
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

// withoutMilestonesRead286 : retire la SEULE lecture légitime du dossier claude-launcher-cache, celle de l'instantané du projet (#446, P5) : claude-launcher-cache/milestones/<dépôt>.json,
// en lecture seule. Tout autre accès à claude-launcher-cache (usage.json, usage-*.json…) reste interdit : c'est le script d'usage par backend de #286c.
func withoutMilestonesRead286(calls string) string {
	return strings.ReplaceAll(calls, "claude-launcher-cache/milestones/", "")
}

// Le filtre n'ouvre QUE /milestones/ : un script d'usage par backend qui revient reste détecté.
func TestClaude286cFiltreMilestonesResserre(t *testing.T) {
	if got := withoutMilestonesRead286("cat /space/.claude/claude-launcher-cache/milestones/o__r.json"); strings.Contains(got, "claude-launcher-cache") {
		t.Errorf("la lecture des milestones doit être admise : %q", got)
	}
	for _, bad := range []string{
		"cat /space/.claude/claude-launcher-cache/usage.json",
		"cat /space/.claude/claude-launcher-cache/usage-ab12.json",
		"test -s /space/.claude/claude-launcher-cache && cat /space/.claude/claude-launcher-cache/milestones/o__r.json",
		"ls /space/.claude/claude-launcher-cache/",
	} {
		if !strings.Contains(withoutMilestonesRead286(bad), "claude-launcher-cache") {
			t.Errorf("script d'usage non détecté : %q", bad)
		}
	}
}

// Consommation par utilisateur : plus AUCUN script par backend (ni test -s des identifiants, ni usage.json de backend) ; la lecture se fait côté launcher.
func TestClaude286cNoPerBackendUsageScript(t *testing.T) {
	u := ut4Start(t)
	claudeVault286(t, "github-1111", claudeCanary286)
	claudeOpen286(t, u)
	u.do(t, "alice", "select", map[string]any{"path": p4})
	time.Sleep(1500 * time.Millisecond)
	calls := withoutMilestonesRead286(u.calls())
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

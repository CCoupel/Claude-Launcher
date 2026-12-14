package desktop

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"claude-launcher-ng2/core"
)

// #287 (v8.1.0, test-writer) — jeton claude PROPRE À UN PROJET (contracts/user-backends.md §8 « Jeton claude propre à un projet », §11 ; M4 A) :
// stockage chiffré CLV1 sous vault/_claude/projects/<pid>/, résolution projet > utilisateur > poste, propagation au seul projet, statut sans fuite,
// suppression avec le projet, isolation, audit sans valeur. Écrits avant le code : rouges jusqu'à la livraison du LOT-4.

const (
	projTok287  = "sk-ant-oat01-CANARYPROJET287-abcdefghijklmnopqrstuvwxyz0123456789"
	userTok287  = "sk-ant-oat01-CANARYUTILISATEUR287-abcdefghijklmnopqrstuvwxyz01234"
	otherPath   = "d/cat/autre"
	pidBackend  = "d"
	pidProjName = "cat/proj"
)

// pid287 : 16 premiers hexadécimaux de SHA-256(<backend> "\x00" <catégorie>/<projet>) — aucun nom de projet en clair dans le coffre.
func pid287(backend, project string) string {
	h := sha256.Sum256([]byte(backend + "\x00" + project))
	return hex.EncodeToString(h[:])[:16]
}

// fakeUsage287 : point de consommation factice qui accepte tout jeton (vérification de la saisie).
func fakeUsage287(t *testing.T, status int) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != 200 {
			w.WriteHeader(status)
			return
		}
		w.Header().Set("anthropic-ratelimit-unified-5h-utilization", "0.10")
		w.Header().Set("anthropic-ratelimit-unified-5h-reset", "1767225600")
		w.Header().Set("anthropic-ratelimit-unified-5h-status", "allowed")
		_, _ = w.Write([]byte(`{"content":[]}`))
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(core.SetClaudeUsageURLForTest(srv.URL))
}

func projVault287(t *testing.T) string {
	t.Helper()
	sp, err := core.NewIdentity("github-1111")
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(sp.VaultDir(), "_claude", "projects", pid287(pidBackend, pidProjName))
}

func lastTokenInStdin287(in string) string {
	last := ""
	for _, l := range strings.Split(in, "\n") {
		if strings.HasPrefix(l, "CLAUDE_CODE_OAUTH_TOKEN=") {
			last = strings.TrimPrefix(l, "CLAUDE_CODE_OAUTH_TOKEN=")
		}
	}
	return last
}

func status287(t *testing.T, u *ut4, user, path string) (raw string, st map[string]any) {
	t.Helper()
	st = u.do(t, user, "projectClaudeTokenStatus", map[string]any{"path": path})
	return fmt.Sprint(st), st
}

// Saisie : jeton vérifié comme celui de l'utilisateur, écrit CHIFFRÉ sous le <pid>, statut sans valeur, réponse sans valeur.
func TestProjClaude287SetStatusDeleteEncrypted(t *testing.T) {
	fakeUsage287(t, 200)
	u := ut4Start(t)
	u.create(t)
	r := u.do(t, "alice", "projectClaudeTokenSet", map[string]any{"path": p4, "token": projTok287})
	if r["ok"] != true || r["since"] == nil {
		t.Fatalf("projectClaudeTokenSet : %v", r)
	}
	if strings.Contains(fmt.Sprint(r), "CANARYPROJET287") {
		t.Error("la réponse de saisie contient la valeur")
	}
	d := projVault287(t)
	for _, n := range []string{"token", "meta.json"} {
		b, err := os.ReadFile(filepath.Join(d, n))
		if err != nil {
			t.Fatalf("%s absent sous vault/_claude/projects/<pid>/ : %v", n, err)
		}
		if len(b) < 4 || string(b[:4]) != "CLV1" || strings.Contains(string(b), "CANARYPROJET287") {
			t.Errorf("%s non chiffré (début %q)", n, b[:min(8, len(b))])
		}
		if st, _ := os.Stat(filepath.Join(d, n)); st.Mode().Perm() != 0o600 {
			t.Errorf("%s : droits %v", n, st.Mode().Perm())
		}
	}
	// aucun nom de projet en clair dans le coffre : le dossier est le <pid>
	if strings.Contains(d, "proj/") || filepath.Base(d) != pid287(pidBackend, pidProjName) {
		t.Errorf("dossier du coffre %s", d)
	}
	raw, st := status287(t, u, "alice", p4)
	if st["set"] != true || st["source"] != "project" || st["sha256"] == nil || st["since"] == nil {
		t.Errorf("statut : %s", raw)
	}
	if strings.Contains(raw, "CANARYPROJET287") || strings.Contains(raw, "sk-ant") {
		t.Errorf("valeur dans le statut : %s", raw)
	}
	if sh, _ := st["sha256"].(string); utf8.RuneCountInString(sh) > 13 {
		t.Errorf("empreinte non tronquée : %q", sh)
	}
	if r := u.do(t, "alice", "projectClaudeTokenDelete", map[string]any{"path": p4}); r["ok"] != true {
		t.Fatalf("projectClaudeTokenDelete : %v", r)
	}
	if _, err := os.Stat(d); err == nil {
		t.Error("dossier du jeton du projet toujours là après suppression")
	}
	if _, st := status287(t, u, "alice", p4); st["set"] == true || st["source"] != "none" {
		t.Errorf("statut après suppression : %v", st)
	}
}

// Formes refusées avant tout réseau, jeton non vérifiable refusé : RIEN n'est écrit.
func TestProjClaude287RefusalsWriteNothing(t *testing.T) {
	fakeUsage287(t, 200)
	u := ut4Start(t)
	u.create(t)
	for _, bad := range []string{"", "a b", "é", strings.Repeat("a", 513), "tok\nen", "a/b", "a$b"} {
		if r := u.do(t, "alice", "projectClaudeTokenSet", map[string]any{"path": p4, "token": bad}); r["ok"] == true {
			t.Errorf("forme invalide %q acceptée", bad)
		}
	}
	for _, st := range []int{401, 429, 500} {
		fakeUsage287(t, st)
		r := u.do(t, "alice", "projectClaudeTokenSet", map[string]any{"path": p4, "token": projTok287})
		if st != 401 && r["ok"] == true {
			t.Errorf("point de consommation %d : jeton accepté sans vérification", st)
		}
		if strings.Contains(fmt.Sprint(r), "CANARYPROJET287") {
			t.Errorf("%d : la valeur est dans la réponse", st)
		}
	}
	// chemin inexistant ou étranger : refus, rien d'écrit
	if r := u.do(t, "alice", "projectClaudeTokenSet", map[string]any{"path": "d/cat/inconnu", "token": projTok287}); r["ok"] == true {
		t.Errorf("projet inconnu accepté : %v", r)
	}
}

// Résolution projet > utilisateur : le jeton du projet est injecté (stdin seulement) dans ce projet, jamais en argv ; supprimé → repli sur l'utilisateur.
func TestProjClaude287ResolutionProjectOverUser(t *testing.T) {
	fakeUsage287(t, 200)
	u := ut4Start(t)
	claudeVault286(t, "github-1111", userTok287)
	u.create(t)
	if _, st := status287(t, u, "alice", p4); st["source"] != "user" {
		t.Fatalf("sans jeton de projet : source %v, user attendu", st["source"])
	}
	if r := u.do(t, "alice", "projectClaudeTokenSet", map[string]any{"path": p4, "token": projTok287}); r["ok"] != true {
		t.Fatal(r)
	}
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	in := stdinLog286(u)
	if got := lastTokenInStdin287(in); got != projTok287 {
		t.Errorf("jeton injecté = %q, celui du projet attendu (prioritaire)", got)
	}
	if strings.Contains(u.calls(), "CANARYPROJET287") || strings.Contains(u.calls(), "CANARYUTILISATEUR287") {
		t.Error("jeton dans l'argv ou le manifeste")
	}
	if r := u.do(t, "alice", "projectClaudeTokenDelete", map[string]any{"path": p4}); r["ok"] != true {
		t.Fatal(r)
	}
	if _, st := status287(t, u, "alice", p4); st["source"] != "user" {
		t.Errorf("après suppression : source %v, repli sur l'utilisateur attendu", st["source"])
	}
	if got := lastTokenInStdin287(stdinLog286(u)); got != userTok287 {
		t.Errorf("après suppression, la session reçoit %q (jeton de l'utilisateur attendu, propagé par set-environment)", got)
	}
}

// Propagation limitée au projet : un autre projet de la même identité garde le jeton de l'utilisateur et ne voit jamais celui du premier.
func TestProjClaude287PropagationLimitedToProject(t *testing.T) {
	fakeUsage287(t, 200)
	u := ut4Start(t)
	claudeVault286(t, "github-1111", userTok287)
	u.create(t)
	if r := u.do(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": "autre"}); r["ok"] != true {
		t.Fatalf("create autre : %v", r)
	}
	u.do(t, "alice", "open", map[string]any{"path": p4}) // session de p4 prête AVANT le set : la propagation est alors synchrone
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet p4 : %q", s)
	}
	if r := u.do(t, "alice", "projectClaudeTokenSet", map[string]any{"path": p4, "token": projTok287}); r["ok"] != true {
		t.Fatal(r)
	}
	if !strings.Contains(stdinLog286(u), projTok287) {
		t.Error("le jeton du projet n'a pas été propagé (set-environment) à la session de p4")
	}
	if _, st := status287(t, u, "alice", otherPath); st["source"] != "user" || st["set"] == true {
		t.Errorf("l'autre projet : %v (source user, set faux attendus)", st)
	}
	before := len(stdinLog286(u))
	u.do(t, "alice", "open", map[string]any{"path": otherPath})
	if s := u.waitTab(t, "alice", otherPath, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet autre : %q", s)
	}
	if news := stdinLog286(u)[before:]; strings.Contains(news, "CANARYPROJET287") {
		t.Error("le jeton du premier projet a atteint la session de l'autre")
	}
}

// Jeton du projet illisible (clé du coffre changée) : pas remplacé en silence par celui de l'utilisateur sans le dire — statut `unreadable`, bandeau nommé,
// repli sur l'utilisateur, fichier du projet non écrasé.
func TestProjClaude287UnreadableNotSilentlyReplaced(t *testing.T) {
	fakeUsage287(t, 200)
	keyDir := t.TempDir()
	kf := filepath.Join(keyDir, "vault-key")
	if err := os.WriteFile(kf, []byte("Aa0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUV\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CL_VAULT_KEY_FILE", kf)
	u := ut4Start(t)
	u.create(t)
	if r := u.do(t, "alice", "projectClaudeTokenSet", map[string]any{"path": p4, "token": projTok287}); r["ok"] != true {
		t.Fatal(r)
	}
	f := filepath.Join(projVault287(t), "token")
	before, _ := os.ReadFile(f)
	_ = os.Remove(kf)
	if err := os.WriteFile(kf, []byte("Zz9876543210ZYXWVUTSRQPONMLKJIHGFEDCBAzyxwvutsrqponmlkjihgfedcba\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	claudeVault286(t, "github-1111", userTok287) // jeton de l'utilisateur déposé avec la NOUVELLE clé : lui reste lisible
	raw, st := status287(t, u, "alice", p4)
	if st["unreadable"] != true {
		t.Errorf("statut : %s (unreadable attendu)", raw)
	}
	if st["source"] != "user" {
		t.Errorf("source %v : repli sur l'utilisateur attendu", st["source"])
	}
	if r := stopProject(func(m string, a map[string]any) map[string]any { return u.do(t, "alice", m, a) }, p4); r["ok"] != true {
		t.Fatalf("close : %v", r)
	}
	u.do(t, "alice", "open", map[string]any{"path": p4}) // rouverture : le jeton du projet est relu avec la nouvelle clé
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	found := false
	for _, a := range alertsOf(t, u) {
		if txt, _ := a["text"].(string); strings.Contains(txt, "jeton du projet illisible") {
			found = true
			if a["color"] != "orange" || a["click"] != false {
				t.Errorf("bandeau : %v", a)
			}
		}
	}
	if !found {
		t.Errorf("bandeau « jeton du projet illisible : ressaisis-le » absent : %v", alertsOf(t, u))
	}
	if got, _ := os.ReadFile(f); string(got) != string(before) {
		t.Error("le jeton illisible du projet a été écrasé")
	}
	if got := lastTokenInStdin287(stdinLog286(u)); got != userTok287 {
		t.Errorf("session : %q, repli sur le jeton de l'utilisateur attendu", got)
	}
}

// Isolation entre identités : bob ne lit, ne pose ni ne supprime le jeton du projet d'alice.
func TestProjClaude287IsolationBetweenIdentities(t *testing.T) {
	fakeUsage287(t, 200)
	u := ut4Start(t)
	u.create(t)
	if r := u.do(t, "alice", "projectClaudeTokenSet", map[string]any{"path": p4, "token": projTok287}); r["ok"] != true {
		t.Fatal(r)
	}
	raw, st := status287(t, u, "bob", p4)
	if st["set"] == true || strings.Contains(raw, projTok287) || strings.Contains(raw, "project") && st["source"] == "project" {
		t.Errorf("bob voit le jeton du projet d'alice : %s", raw)
	}
	if r := u.do(t, "bob", "projectClaudeTokenSet", map[string]any{"path": p4, "token": userTok287}); r["ok"] == true {
		t.Errorf("bob a posé un jeton sur le projet d'alice : %v", r)
	}
	if r := u.do(t, "bob", "projectClaudeTokenDelete", map[string]any{"path": p4}); r["ok"] == true {
		t.Errorf("bob a supprimé le jeton du projet d'alice : %v", r)
	}
	if _, st := status287(t, u, "alice", p4); st["set"] != true {
		t.Error("le jeton d'alice a disparu")
	}
	// jamais dans le coffre de bob
	bob, _ := core.NewIdentity("github-2222")
	if _, err := os.Stat(filepath.Join(bob.VaultDir(), "_claude", "projects")); err == nil {
		t.Error("coffre de bob touché")
	}
}

// Jeton jamais ailleurs que dans le coffre chiffré : ni disque en clair, ni audit, ni journaux ; audit user.vault.set/delete {kind: claude-project}.
func TestProjClaude287NoValueAnywhereAndAudit(t *testing.T) {
	fakeUsage287(t, 200)
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "projectClaudeTokenSet", map[string]any{"path": p4, "token": projTok287})
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	for _, root := range []string{os.Getenv("CL_CONFIG_DIR"), os.Getenv("CL_CACHE_DIR"), os.Getenv("XDG_CACHE_HOME")} {
		if root == "" {
			continue
		}
		for _, p := range walkCanary(t, root, "CANARYPROJET287") {
			t.Errorf("jeton du projet en clair dans %s", p)
		}
	}
	if strings.Contains(u.calls(), "CANARYPROJET287") {
		t.Error("jeton dans l'argv ou le manifeste")
	}
	if !strings.Contains(stdinLog286(u), projTok287) {
		t.Error("jeton absent du stdin de la session (canal unique)")
	}
	u.do(t, "alice", "projectClaudeTokenDelete", map[string]any{"path": p4})
	var set, del bool
	for _, l := range u.s.auditLines(t) {
		if l["method"] == "user.vault.set" && fmt.Sprint(l["kind"]) == "claude-project" {
			set = true
		}
		if l["method"] == "user.vault.delete" && fmt.Sprint(l["kind"]) == "claude-project" {
			del = true
		}
	}
	if !set || !del {
		t.Errorf("audit user.vault.set/delete {kind: claude-project} : set=%v delete=%v", set, del)
	}
}

// Suppression du projet : le jeton du projet part avec lui (étape idempotente de projectDelete).
func TestProjClaude287DeletedWithProject(t *testing.T) {
	fakeUsage287(t, 200)
	u, _ := del373(t)
	if r := u.do(t, "alice", "projectClaudeTokenSet", map[string]any{"path": p4, "token": projTok287}); r["ok"] != true {
		t.Fatal(r)
	}
	d := projVault287(t)
	if _, err := os.Stat(d); err != nil {
		t.Fatalf("jeton non posé : %v", err)
	}
	info := info373(t, u)
	tok, _ := info["token"].(string)
	if r := u.do(t, "alice", "projectDelete", map[string]any{"path": p4, "token": tok, "deleteStorage": true, "acceptUnverified": true, "confirmName": "proj"}); r["ok"] != true {
		t.Fatalf("projectDelete : %v", r)
	}
	if _, err := os.Stat(d); err == nil {
		t.Error("jeton du projet resté après la suppression du projet")
	}
}

// Purge d'une trace « introuvable » (projectPurge) : le jeton du projet est supprimé avec elle ; celui d'un autre projet et celui de l'utilisateur restent.
func TestProjClaude287PurgeRemovesProjectToken(t *testing.T) {
	fakeUsage287(t, 200)
	u := ut4Start(t)
	sp, _ := core.NewIdentity("github-1111")
	for _, p := range []string{"proj", "autre"} {
		if err := sp.RecordTrace(core.Trace{Backend: "d", Kind: "docker", Object: "cl-" + p, Project: p, Category: "cat"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"proj", "autre"} { // projet « introuvable » (trace seule) : le jeton est posé directement dans le coffre, comme avant la perte de l'objet
		if _, err := sp.ClaudeProjectStore("d", "cat", p).ClaudeTokenSet(context.Background(), projTok287, core.SecretWrite{Source: "test"}); err != nil {
			t.Fatalf("jeton de %s : %v", p, err)
		}
	}
	dProj := projVault287(t)
	dAutre := filepath.Join(filepath.Dir(dProj), pid287("d", "cat/autre"))
	if r := u.do(t, "alice", "projectPurge", map[string]any{"path": "d/cat/proj"}); r["ok"] != true {
		t.Fatalf("projectPurge : %v", r)
	}
	if _, err := os.Stat(dProj); err == nil {
		t.Error("jeton du projet purgé resté dans le coffre")
	}
	if _, err := os.Stat(dAutre); err != nil {
		t.Errorf("jeton de l'autre projet touché : %v", err)
	}
}

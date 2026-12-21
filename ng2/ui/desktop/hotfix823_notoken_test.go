package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Hotfix v8.2.3 (test-writer) — réglage par projet « claudeNoToken » : le launcher ne transmet AUCUN CLAUDE_CODE_OAUTH_TOKEN à ce projet (la variable d'environnement
// prime sur /login et empêche l'extension Chrome de se connecter). Marqueur vide `notoken` dans le coffre du projet ; méthode projectClaudeNoTokenSet {path, on}.
// Statut : projectClaudeTokenStatus → {noToken:true, source:"none", set:false}. Rouges sur la base 8.2.2 (méthode inconnue, jeton toujours injecté).

const hf823Tok = userTok287 // jeton de l'utilisateur (canari CANARYUTILISATEUR287)

func noTokenSet823(t *testing.T, u *ut4, user, path string, on bool) map[string]any {
	t.Helper()
	return u.do(t, user, "projectClaudeNoTokenSet", map[string]any{"path": path, "on": on})
}

// marker823 : pose directement le marqueur (état persistant), sans passer par la méthode — isole la résolution de l'écriture.
func marker823(t *testing.T) string {
	t.Helper()
	d := projVault287(t)
	if err := os.MkdirAll(d, 0o700); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(d, "notoken")
	if err := os.WriteFile(f, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

func openReady823(t *testing.T, u *ut4, path string) {
	t.Helper()
	u.do(t, "alice", "open", map[string]any{"path": path})
	if s := u.waitTab(t, "alice", path, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %s : %q", path, s)
	}
}

// (a)+(d) marqueur posé + jeton utilisateur présent : la session s'ouvre SANS CLAUDE_CODE_OAUTH_TOKEN (ni canari du jeton, ni celui de l'environnement du launcher),
// et aucune note « claude sans jeton » n'est affichée (voulu : l'utilisateur a choisi /login).
func TestHotfix823NoTokenOpenInjectsNothing(t *testing.T) {
	fakeUsage287(t, 200)
	u := ut4Start(t)
	claudeVault286(t, "github-1111", userTok287)
	u.create(t)
	marker823(t)
	clearStdin823(t, u)
	openReady823(t, u, p4)
	in := stdinLog286(u)
	if got := lastTokenInStdin287(in); got != "" {
		t.Errorf("CLAUDE_CODE_OAUTH_TOKEN transmis malgré notoken : %q", got)
	}
	if strings.Contains(in+u.calls(), "CANARYUTILISATEUR287") {
		t.Errorf("jeton de l'utilisateur dans la session, l'argv ou le manifeste après réglage")
	}
	if row := fmt.Sprint(u.rowOf(t, "alice", p4)); strings.Contains(row, "claude sans jeton") {
		t.Errorf("note « claude sans jeton » alors que le projet est en notoken : %s", row)
	}
}

// (a) statut : noToken vrai, source « none », jamais de valeur ; (g) rien ne fuit.
func TestHotfix823StatusReportsNoToken(t *testing.T) {
	fakeUsage287(t, 200)
	u := ut4Start(t)
	claudeVault286(t, "github-1111", userTok287)
	u.create(t)
	if _, st := status287(t, u, "alice", p4); st["noToken"] == true || st["source"] != "user" {
		t.Fatalf("défaut : %v (noToken faux et source user attendus : comportement 8.2.2)", st)
	}
	if r := noTokenSet823(t, u, "alice", p4, true); r["ok"] != true {
		t.Fatalf("projectClaudeNoTokenSet : %v", r)
	}
	raw, st := status287(t, u, "alice", p4)
	if st["noToken"] != true || st["source"] != "none" || st["set"] == true {
		t.Errorf("statut noToken : %s", raw)
	}
	if strings.Contains(raw, "CANARY") || strings.Contains(raw, "sk-ant") || st["sha256"] != nil {
		t.Errorf("valeur ou empreinte dans le statut : %s", raw)
	}
	if strings.Contains(fmt.Sprint(noTokenSet823(t, u, "alice", p4, true)), "CANARY") {
		t.Error("la réponse de projectClaudeNoTokenSet contient une valeur")
	}
	if _, err := os.Stat(filepath.Join(projVault287(t), "notoken")); err != nil {
		t.Errorf("marqueur absent du coffre du projet : %v", err)
	}
	// idempotent, et réversible
	if r := noTokenSet823(t, u, "alice", p4, false); r["ok"] != true {
		t.Fatalf("décocher : %v", r)
	}
	if _, st := status287(t, u, "alice", p4); st["noToken"] == true || st["source"] != "user" {
		t.Errorf("après décochage : %v (jeton de l'utilisateur de nouveau effectif)", st)
	}
	if _, err := os.Stat(filepath.Join(projVault287(t), "notoken")); err == nil {
		t.Error("marqueur resté après décochage")
	}
}

// (b) un autre projet de la même identité garde le jeton de l'utilisateur ; le réglage ne s'y propage pas.
func TestHotfix823OtherProjectUnchanged(t *testing.T) {
	fakeUsage287(t, 200)
	u := ut4Start(t)
	claudeVault286(t, "github-1111", userTok287)
	u.create(t)
	if r := u.do(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": "autre"}); r["ok"] != true {
		t.Fatalf("create autre : %v", r)
	}
	if r := noTokenSet823(t, u, "alice", p4, true); r["ok"] != true {
		t.Fatal(r)
	}
	if _, st := status287(t, u, "alice", otherPath); st["noToken"] == true || st["source"] != "user" {
		t.Errorf("l'autre projet : %v (jeton de l'utilisateur attendu)", st)
	}
	openReady823(t, u, otherPath)
	if got := lastTokenInStdin287(stdinLog286(u)); got != userTok287 {
		t.Errorf("l'autre projet reçoit %q, jeton de l'utilisateur attendu", got)
	}
}

// (c) cocher sur une session DÉJÀ ouverte : la variable est retirée (set-environment -r) pour les nouveaux panes ; décocher la repose.
func TestHotfix823TogglePropagatesToOpenSession(t *testing.T) {
	fakeUsage287(t, 200)
	u := ut4Start(t)
	claudeVault286(t, "github-1111", userTok287)
	u.create(t)
	openReady823(t, u, p4)
	if got := lastTokenInStdin287(stdinLog286(u)); got != userTok287 {
		t.Fatalf("préalable : session ouverte avec %q", got)
	}
	if r := noTokenSet823(t, u, "alice", p4, true); r["ok"] != true {
		t.Fatal(r)
	}
	if c := u.calls(); !strings.Contains(c, "set-environment -r") || !strings.Contains(c, "CLAUDE_CODE_OAUTH_TOKEN") {
		t.Errorf("cocher n'a pas retiré la variable de la session ouverte :\n%s", c)
	}
	before := len(stdinLog286(u))
	if r := noTokenSet823(t, u, "alice", p4, false); r["ok"] != true {
		t.Fatal(r)
	}
	if news := stdinLog286(u)[before:]; lastTokenInStdin287(news) != userTok287 {
		t.Errorf("décocher n'a pas reposé le jeton de l'utilisateur : %q", news)
	}
}

// (f) exclusion mutuelle : poser un jeton PROPRE retire le marqueur (le jeton est alors transmis) ; cocher supprime le jeton propre
// (repli : plus rien transmis, pas le jeton de l'utilisateur).
func TestHotfix823MutualExclusionWithProjectToken(t *testing.T) {
	fakeUsage287(t, 200)
	u := ut4Start(t)
	claudeVault286(t, "github-1111", userTok287)
	u.create(t)
	if r := noTokenSet823(t, u, "alice", p4, true); r["ok"] != true {
		t.Fatal(r)
	}
	if r := u.do(t, "alice", "projectClaudeTokenSet", map[string]any{"path": p4, "token": projTok287}); r["ok"] != true {
		t.Fatalf("pose du jeton propre : %v", r)
	}
	if _, st := status287(t, u, "alice", p4); st["noToken"] == true || st["source"] != "project" || st["set"] != true {
		t.Errorf("après pose du jeton : %v (noToken retiré, source project)", st)
	}
	openReady823(t, u, p4)
	if got := lastTokenInStdin287(stdinLog286(u)); got != projTok287 {
		t.Errorf("jeton propre non transmis : %q", got)
	}
	if r := noTokenSet823(t, u, "alice", p4, true); r["ok"] != true {
		t.Fatal(r)
	}
	if _, st := status287(t, u, "alice", p4); st["set"] == true || st["noToken"] != true || st["source"] != "none" {
		t.Errorf("après cochage : %v (jeton propre supprimé, noToken vrai)", st)
	}
	if _, err := os.Stat(projVault287(t) + "/token"); err == nil {
		t.Error("jeton propre toujours dans le coffre après cochage")
	}
}

// chemin invalide ou inconnu : refus, rien écrit hors du coffre du projet.
func TestHotfix823RefusesInvalidPath(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	if r := noTokenSet823(t, u, "alice", p4, false); r["ok"] != true { // préalable : la méthode existe et accepte un chemin valide
		t.Fatalf("projectClaudeNoTokenSet (chemin valide) : %v", r)
	}
	for _, p := range []string{"", "d/cat/inconnu", "../x", "d/../../etc"} {
		if r := noTokenSet823(t, u, "alice", p, true); r["ok"] == true {
			t.Errorf("chemin %q accepté : %v", p, r)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(projVault287(t)), "..", "notoken")); err == nil {
		t.Error("marqueur écrit hors du dossier du projet")
	}
}

// isolation : la méthode est refusée à un autre utilisateur sur un projet qui n'est pas le sien (isolation entre identités).
func TestHotfix823IsolationBetweenIdentities(t *testing.T) {
	fakeUsage287(t, 200)
	u := ut4Start(t)
	claudeVault286(t, "github-2222", userTok287)
	u.create(t)
	if r := noTokenSet823(t, u, "alice", p4, false); r["ok"] != true { // préalable : la méthode existe pour le propriétaire
		t.Fatalf("projectClaudeNoTokenSet (propriétaire) : %v", r)
	}
	if r := u.do(t, "bob", "projectClaudeNoTokenSet", map[string]any{"path": p4, "on": true}); r["ok"] == true {
		t.Errorf("un autre utilisateur a posé le réglage sur le projet d'alice : %v", r)
	}
	if _, st := status287(t, u, "alice", p4); st["noToken"] == true {
		t.Errorf("le réglage d'un autre utilisateur a atteint alice : %v", st)
	}
}

// (h) boîte « Connexion claude » du projet : case « Ne pas transmettre de jeton » — settings.js RÉEL sous node.
func TestHotfix823ClientNoTokenCheckbox(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "pjnotoken823.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// clearStdin823 : vide le journal stdin du faux docker — `create` a déjà ouvert une session et y a posé le jeton ; seules les lignes postérieures au réglage comptent.
func clearStdin823(t *testing.T, u *ut4) {
	t.Helper()
	u.waitTab(t, "alice", p4, "ready", 40*time.Second) // l'ouverture lancée par create doit être terminée (sa pose du jeton est asynchrone)
	if err := os.Truncate(filepath.Join(u.files, "stdin.log"), 0); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

// Partie 3 : ligne « Données de … » de la boîte Consommation — fixe, avant les barres, dans tous les états (les cartes ne bougent plus) ; app.js RÉEL sous node.
func TestHotfix823ClientUsageDataLineFixed(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "usage_line823.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// Partie 4 (#433) : pastilles d'état des teammates dans la carte Team (déclaré ○ gris, spawné ● plein, actif ● plein vert) — renderCardsBase de app.js RÉEL sous node.
func TestHotfix823ClientTeamDots433(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "team_dots433.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

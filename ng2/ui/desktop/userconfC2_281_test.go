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

func changes281(kv ...any) []map[string]any {
	var out []map[string]any
	for i := 0; i+1 < len(kv); i += 2 {
		out = append(out, map[string]any{"op": "set", "at": []string{kv[i].(string)}, "value": kv[i+1]})
	}
	return out
}

// #281 cycle 2, C2 : la conf de l'utilisateur (config.json › conf) pilote SES sessions ; le config.conf de l'admin n'est jamais lu (canaris) ni écrit.
func TestConfUtilisateurIsolationEtEffets281(t *testing.T) {
	u := ut4Start(t)
	adminConf := core.ConfigPath()
	_ = os.MkdirAll(filepath.Dir(adminConf), 0o700)
	const adminText = "CLAUDE_OPTIONS=\"--ADMINCANARY\"\nEXTRA_ENVS=(\"ADMINENV=adminval\")\nLAYOUT_MODE=left\nCTR_STOP_ON_EXIT=1\nRESUME_MODE=never\n"
	if err := os.WriteFile(adminConf, []byte(adminText), 0o600); err != nil {
		t.Fatal(err)
	}
	r := u.do(t, "alice", "configApply", map[string]any{"kind": "config.conf", "changes": changes281("CLAUDE_OPTIONS", "--user-opt", "EXTRA_ENVS", []any{"MY_TOOL=userval"}, "CLAUDE_DISABLE_MOUSE", false)})
	if r["saved"] != true {
		t.Fatalf("configApply : %v", r)
	}
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	calls := u.calls()
	if !strings.Contains(calls, "claude --user-opt --settings") {
		t.Errorf("CLAUDE_OPTIONS de l'utilisateur absentes de la commande de démarrage :\n%s", calls)
	}
	if strings.Contains(calls, "ADMINCANARY") || strings.Contains(calls, "adminval") || strings.Contains(calls, "ADMINENV") {
		t.Errorf("configuration de l'admin dans les appels :\n%s", calls)
	}
	if strings.Contains(calls, "userval") {
		t.Errorf("valeur de EXTRA_ENVS dans l'argv :\n%s", calls)
	}
	stdin := []byte(readStdinNorm(u))
	if !strings.Contains(string(stdin), "MY_TOOL=userval") || !strings.Contains(string(stdin), "CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS=1") {
		t.Errorf("variables de l'utilisateur absentes du stdin : %q", stdin)
	}
	if strings.Contains(string(stdin), "CLAUDE_CODE_DISABLE_MOUSE") || strings.Contains(string(stdin), "adminval") || strings.Contains(string(stdin), "ADMINENV") {
		t.Errorf("stdin : souris désactivée par l'utilisateur ou variable de l'admin : %q", stdin)
	}
	if b, _ := os.ReadFile(adminConf); string(b) != adminText {
		t.Errorf("config.conf de l'admin modifié : %q", b)
	}
}

// Clés réservées, borne de 300 s et noms réservés refusés nommément ; rien n'est écrit ; modèle sans rubriques Projets ni Couleurs.
func TestConfUtilisateurRefusEtModele281(t *testing.T) {
	u := ut4Start(t)
	for _, ch := range []any{
		changes281("GITHUB_DIR", "/etc"), changes281("GITHUB_TOKEN", "ghp_x"), changes281("COLOR_PALETTE", []any{"1"}),
		changes281("USAGE_REFRESH_SEC", 299), changes281("EXTRA_ENVS", []any{"GH_TOKEN=x"}), changes281("EXTRA_ENVS", []any{"CL_X=1"}),
	} {
		r := u.do(t, "alice", "configApply", map[string]any{"kind": "config.conf", "changes": ch})
		if r["invalid"] != true || r["saved"] == true {
			t.Errorf("%v accepté : %v", ch, r)
		}
	}
	m := u.do(t, "alice", "configModel", map[string]any{"kind": "config.conf"})
	model, _ := m["model"].(map[string]any)
	for _, g := range model["groups"].([]any) {
		if id := g.(map[string]any)["id"]; id == "projets" || id == "couleurs" {
			t.Errorf("rubrique %v rendue", id)
		}
	}
	if n := len(model["settings"].([]any)); n != 17 {
		t.Errorf("%d réglages, attendu 17", n)
	}
	files := u.do(t, "alice", "configFiles", map[string]any{})
	if files["error"] != nil {
		t.Fatalf("configFiles : %v", files)
	}
}

// env.yaml commun : refus de « image », écriture dans l'espace de l'utilisateur seulement.
func TestEnvYamlCommunUtilisateur281(t *testing.T) {
	u := ut4Start(t)
	if r := u.do(t, "alice", "configSave", map[string]any{"kind": "env.yaml", "content": "image: evil\n"}); r["invalid"] != true {
		t.Errorf("image acceptée : %v", r)
	}
	r := u.do(t, "alice", "configSave", map[string]any{"kind": "env.yaml", "content": "setup:\n  - echo ok\n"})
	if r["saved"] != true {
		t.Fatalf("env.yaml : %v", r)
	}
	sp, _ := core.NewIdentity("github-1111")
	if b, err := os.ReadFile(sp.UserEnvPath()); err != nil || !strings.Contains(string(b), "echo ok") {
		t.Errorf("env.yaml de l'espace : %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(core.Ng2ConfigDir(), "env.yaml")); err == nil {
		t.Error("env.yaml de l'admin écrit")
	}
	// bob n'a pas ce fichier
	if r := u.do(t, "bob", "configOpen", map[string]any{"kind": "env.yaml"}); r["exists"] == true {
		t.Errorf("env.yaml d'alice visible par bob : %v", r)
	}
}

// Inventaire (§7 bis) : aucun chemin propre à l'utilisateur ne lit la configuration GLOBALE de l'admin (a.conf(), config.conf, cache de consommation du hub,
// jeton GITHUB_TOKEN de config.conf). Garde de code : les fichiers user*.go et spaces.go n'en contiennent pas l'appel.
func TestInventaireAucuneLectureDeLaConfAdmin281(t *testing.T) {
	forbidden := []string{"a.conf()", "a.confNow()", "LoadConfig(", "core.ConfigPath(", "core.FreshConfig", "core.ReadUsage(", "core.FetchUsage(", "a.usage", "core.ReadMilestones(", "core.LauncherEnvPath("}
	files, _ := filepath.Glob("user*.go")
	files = append(files, "spaces.go", "gh*.go")
	loadConfigSites := map[string]int{}
	defer func() {
		if loadConfigSites["userhost.go"] != 1 || loadConfigSites["userparity275.go"] != 1 {
			t.Errorf("exception §7 bis : %v, attendu exactement 1 appel core.LoadConfig() dans userhost.go (réglages d'un projet du poste) et 1 dans userparity275.go (affichage des projets du poste)", loadConfigSites)
		}
	}()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for n, l := range strings.Split(string(b), "\n") {
			if i := strings.Index(l, "//"); i >= 0 && !strings.Contains(l[:i], `"`) {
				l = l[:i]
			}
			for _, bad := range forbidden {
				// exception §7 bis (v8) : l'AFFICHAGE des projets du poste (backend host) lit les réglages d'affichage de la plateforme — EXACTEMENT deux sites,
				// comptés ci-dessous (un troisième appel, même dans ces fichiers, échoue)
				if bad == "LoadConfig(" && (f == "userhost.go" || f == "userparity275.go") && strings.Contains(l, "core.LoadConfig()") {
					loadConfigSites[f]++
					continue
				}
				if strings.Contains(l, bad) {
					t.Errorf("%s:%d : lecture de la configuration de l'admin (%s) sur un chemin d'utilisateur", f, n+1, bad)
				}
			}
		}
	}
}

// Revue / QA : CTR_STOP_ON_EXIT arrête SON conteneur à la fin de claude SEULEMENT si l'absence de session est certaine ; une erreur d'exec ne ferme rien.
func ctrStopOnExit281(t *testing.T, execFails bool) (stopped bool) {
	t.Helper()
	u := ut4Start(t)
	if r := u.do(t, "alice", "configApply", map[string]any{"kind": "config.conf", "changes": changes281("CTR_STOP_ON_EXIT", true)}); r["saved"] != true {
		t.Fatalf("configApply : %v", r)
	}
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	if execFails {
		_ = os.WriteFile(filepath.Join(u.files, "execfail"), nil, 0o644) // la vérification de la session échoue : doute
	}
	if err := exec.Command("tmux", "-L", u.sock, "kill-session", "-t", "=cl").Run(); err != nil { // claude s'est terminé : la session disparaît
		t.Fatalf("fin de la session : %v", err)
	}
	for i := 0; i < 60; i++ {
		if b, _ := os.ReadFile(u.state); strings.Contains(string(b), "|exited|") {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

func TestCtrStopOnExitArreteSiAbsenceCertaine281(t *testing.T) {
	if !ctrStopOnExit281(t, false) {
		t.Error("session absente de façon certaine : le conteneur devait être arrêté")
	}
}

func TestCtrStopOnExitNeFermeRienSurUneErreurDExec281(t *testing.T) {
	if ctrStopOnExit281(t, true) {
		t.Error("erreur d'exec prise pour une absence : conteneur arrêté sur un doute")
	}
}

// GATE LOT-3.3 : l'interface grise un réglage d'après access.deny (r1Denied) — pour un VRAI rôle user derrière le proxy, config.conf et env.yaml (écriture) ne
// doivent PAS y figurer ; la boîte GitHub et le choix du jeton non plus ; les fichiers réellement réservés (hub) et les méthodes de l'admin y restent.
func TestAccessDenyUtilisateurLaisseSesFichiers281(t *testing.T) {
	s := ed255Start(t)
	raw, errMsg, res := ed255Do(t, s, "alice", "clientInfo", map[string]any{})
	if errMsg != "" || res == nil {
		t.Fatalf("clientInfo : %s %s", errMsg, raw)
	}
	acc, _ := res["access"].(map[string]any)
	if acc == nil || acc["role"] != "user" {
		t.Fatalf("rôle attendu user : %s", raw)
	}
	deny := fmt.Sprint(acc["deny"])
	for _, k := range []string{"configSave:config.conf", "configApply:config.conf", "configSave:env.yaml", "configApply:env.yaml", "githubPatSet", "githubTokenMode", "githubPatDelete", "githubTokenStatus"} {
		if strings.Contains(deny, k) {
			t.Errorf("%s est grisé pour un utilisateur (access.deny) : %s", k, deny)
		}
	}
	for _, k := range []string{"configSave:hub", "configApply:hub", "relaunch", "accountList", "backendKnownHostsSet"} {
		if !strings.Contains(deny, k) {
			t.Errorf("%s devrait rester réservé à l'administrateur : %s", k, deny)
		}
	}
	// et le serveur accepte réellement : jamais « forbidden », jamais d'erreur d'espace
	for _, c := range []struct {
		m string
		a map[string]any
	}{
		{"configOpen", map[string]any{"kind": "config.conf"}}, {"configModel", map[string]any{"kind": "config.conf"}}, {"configValidate", map[string]any{"kind": "config.conf", "content": "RESUME_MODE=never\n"}},
		{"configOpen", map[string]any{"kind": "env.yaml"}}, {"configModel", map[string]any{"kind": "env.yaml"}}, {"configValidate", map[string]any{"kind": "env.yaml", "content": "setup: []\n"}},
		{"githubTokenStatus", map[string]any{}}, {"githubTokenMode", map[string]any{"mode": "pat"}}, {"githubPatDelete", map[string]any{}},
	} {
		raw, errMsg, res := ed255Do(t, s, "alice", c.m, c.a)
		if errMsg != "" || res == nil || res["forbidden"] != nil || strings.Contains(raw, "réservé") {
			t.Errorf("%s %v refusé pour un utilisateur : %s %s", c.m, c.a["kind"], errMsg, raw)
		}
	}
	for _, c := range []struct {
		m string
		a map[string]any
	}{
		{"configApply", map[string]any{"kind": "config.conf", "changes": changes281("RESUME_MODE", "never", "CTR_STOP_ON_EXIT", true)}},
		{"configSave", map[string]any{"kind": "env.yaml", "content": "setup:\n  - echo ok\n"}},
	} {
		raw, errMsg, res := ed255Do(t, s, "alice", c.m, c.a)
		if errMsg != "" || res["saved"] != true {
			t.Errorf("%s %v : %s %s", c.m, c.a["kind"], errMsg, raw)
		}
	}
}

// Admin inchangé : son access.deny ne porte aucune clé de configuration réservée, et le filtre de l'utilisateur ne lui est pas appliqué.
func TestAccessDenyAdminInchange281(t *testing.T) {
	s := ed255Start(t)
	raw, errMsg, res := ed255Do(t, s, "ccoupel", "clientInfo", map[string]any{})
	if errMsg != "" || res == nil {
		t.Fatalf("clientInfo : %s %s", errMsg, raw)
	}
	acc, _ := res["access"].(map[string]any)
	if acc == nil || acc["role"] != "admin" {
		t.Fatalf("rôle attendu admin : %s", raw)
	}
	if d, _ := acc["deny"].([]any); len(d) != 0 && strings.Contains(fmt.Sprint(d), "config") {
		t.Errorf("l'admin ne doit rien se voir refuser côté configuration : %v", d)
	}
}

// Refus SERVEUR direct (indépendant de access.deny, qui ne sert qu'à griser l'interface) : un vrai rôle user derrière le proxy qui appelle quand même une
// écriture réservée à l'administrateur reçoit « forbidden », et rien n'est écrit.
func TestRefusServeurDirectPourUnUtilisateur281(t *testing.T) {
	s := ed255Start(t)
	adminConf281(t)
	cases := []struct {
		m string
		a map[string]any
	}{
		{"configSave", map[string]any{"kind": "hub", "content": "x"}},
		{"configApply", map[string]any{"kind": "hub", "changes": []map[string]any{}}},
		{"relaunch", map[string]any{}},
		{"login", map[string]any{}},
		{"userList", map[string]any{}},
		{"backendKnownHostsSet", map[string]any{"backend": "b", "hosts": "x"}},
	}
	for _, c := range cases {
		raw, errMsg, res := ed255Do(t, s, "alice", c.m, c.a)
		if errMsg != "" || res == nil || res["forbidden"] != "admin" || res["ok"] != false || res["saved"] == true {
			t.Errorf("%s %v : « forbidden » attendu pour un utilisateur : %s %s", c.m, c.a["kind"], errMsg, raw)
		}
	}
	if b, _ := os.ReadFile(core.ConfigPath()); !strings.Contains(string(b), canaryAdminConf281) {
		t.Error("config.conf de l'admin modifié par un appel refusé")
	}
}

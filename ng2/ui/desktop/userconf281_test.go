package desktop

// LOT-3.3 (#281) cycle 2, C4 — configuration de l'utilisateur = configuration de l'admin FILTRÉE (contracts/user-backends.md §7 bis, §12.10).
// Tests de spécification écrits avant le code (C1/C2). ROUGES ATTENDUS tant que C1/C2 ne sont pas livrés.
//
// BALISE DE BUILD `lot281c2` : retirée par dev-backend (première ligne `//go:build lot281c2` de ce fichier ET de core/userconf281_test.go /
// core/userresume281_test.go) quand C1+C2 sont commités ; lancer d'ici là avec `go test -tags lot281c2 -run 'UserConf281' ./ui/desktop`.
// Hypothèses d'API : l'utilisateur appelle configModel / configApply {kind: config.conf} (écriture dans users/<uid>/config.json › conf) et
// configSave {kind: env.yaml, content, mtime} (users/<uid>/env.yaml), HORS R1 ; réponses comme celles de l'admin (settings[], saved, problems/msg).

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

var userConf281Open = []string{
	"LAYOUT_MODE", "LAYOUT_LEFT_LEADER_PCT", "CLAUDE_OPTIONS", "CLAUDE_DISABLE_MOUSE", "CLAUDE_EXPERIMENTAL_TEAMS", "EXTRA_ENVS",
	"RESUME_MODE", "RESUME_MAX_AGE_H", "ATTENTION_NOTIFY", "TEAM_HIDE_IDLE_ENABLED", "TEAM_HIDE_IDLE", "LAYOUT_2ROW_LEADER_PCT",
	"LAYOUT_3ROW_LEADER_NUM", "LAYOUT_3ROW_MID_NUM", "LAYOUT_3ROW_DEN", "CTR_STOP_ON_EXIT", "USAGE_REFRESH_SEC", "CLAUDE_MODEL", "CLAUDE_EFFORT", // #451
}

var userConf281Reserved = []string{
	"GITHUB_DIR", "GITHUB_DIRS", "SHARE_WRITE_TIMEOUT", "CLAUDE_CONFIG_DIR", "GITHUB_TOKEN", "PANE_LEADER_COLOR", "PANE_COLOR", "COLOR_PALETTE",
}

const canaryAdminConf281 = "CANARYADMINCONF281"

// adminConf281 : config.conf et env.yaml de l'admin avec canaris, que l'utilisateur ne doit jamais lire ni modifier.
func adminConf281(t *testing.T) (confBefore, envBefore string) {
	t.Helper()
	conf := "RESUME_MODE=always\nTEAM_HIDE_IDLE=45\nUSAGE_REFRESH_SEC=777\nCLAUDE_OPTIONS=\"--" + canaryAdminConf281 + "\"\nGITHUB_DIR=\"/admin/" + canaryAdminConf281 + "\"\n"
	env := "setup:\n  - echo " + canaryAdminConf281 + "\n"
	if err := os.WriteFile(core.ConfigPath(), []byte(conf), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(core.LauncherEnvPath(), []byte(env), 0o644); err != nil {
		t.Fatal(err)
	}
	return conf, env
}

func keys281(res map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	m, _ := res["model"].(map[string]any)
	ss, _ := m["settings"].([]any)
	for _, s := range ss {
		if sm, ok := s.(map[string]any); ok {
			out[fmt.Sprint(sm["key"])] = sm
		}
	}
	return out
}

func apply281(t *testing.T, s *px172, user, kind string, changes ...core.ConfigChange) (string, string, map[string]any) {
	t.Helper()
	return ed255Do(t, s, user, "configApply", map[string]any{"kind": kind, "mtime": "", "changes": changes})
}

func set281(key string, v any) core.ConfigChange {
	return core.ConfigChange{Op: "set", At: []string{key}, Value: v}
}

// Modèle filtré par clé côté serveur : exactement les 19 clés ouvertes ; aucune clé réservée ; aucun groupe Projets / Couleurs ; le modèle de
// l'admin, lui, les contient toujours (NR).
func TestUserConf281ModelIsWhitelist(t *testing.T) {
	s := ed255Start(t)
	adminConf281(t)
	_, errMsg, res := ed255Do(t, s, "alice", "configModel", map[string]any{"kind": "config.conf"})
	if errMsg != "" || res == nil {
		t.Fatalf("configModel de l'utilisateur : %q %v", errMsg, res)
	}
	got := keys281(res)
	if len(got) != len(userConf281Open) {
		t.Errorf("%d clés renvoyées, attendu %d (liste blanche §7 bis) : %v", len(got), len(userConf281Open), got)
	}
	for _, k := range userConf281Open {
		if _, ok := got[k]; !ok {
			t.Errorf("clé ouverte %s absente du modèle de l'utilisateur", k)
		}
	}
	for _, k := range userConf281Reserved {
		if _, ok := got[k]; ok {
			t.Errorf("clé réservée %s renvoyée à l'utilisateur", k)
		}
	}
	for _, g := range []string{"projets", "couleurs", "github"} { // « github » : la boîte GitHub n'a aucune clé de config.conf (§8)
		for k, sm := range got {
			if sm["group"] == g {
				t.Errorf("la clé %s appartient au groupe %q, absent côté utilisateur", k, g)
			}
		}
	}
	// canari de l'admin : jamais dans une réponse à l'utilisateur
	raw, _, _ := ed255Do(t, s, "alice", "configModel", map[string]any{"kind": "config.conf"})
	if strings.Contains(raw, canaryAdminConf281) {
		t.Error("valeur de config.conf de l'admin dans le modèle de l'utilisateur")
	}
	// NR : l'admin voit toujours tout
	_, _, ares := ed255Do(t, s, "ccoupel", "configModel", map[string]any{"kind": "config.conf"})
	ak := keys281(ares)
	for _, k := range append(append([]string{}, userConf281Open...), userConf281Reserved[:5]...) {
		if _, ok := ak[k]; !ok {
			t.Errorf("modèle de l'admin : clé %s absente (régression)", k)
		}
	}
}

// Isolement : les valeurs de l'admin (RESUME_MODE=always, TEAM_HIDE_IDLE=45, USAGE_REFRESH_SEC=777) ne sont jamais lues pour un utilisateur :
// il voit les défauts de la plateforme, `set` faux. Aucun chemin utilisateur ne lit a.conf().
func TestUserConf281NeverReadsAdminConf(t *testing.T) {
	s := ed255Start(t)
	adminConf281(t)
	for _, u := range []string{"alice", "bob"} {
		_, _, res := ed255Do(t, s, u, "configModel", map[string]any{"kind": "config.conf"})
		got := keys281(res)
		for k, want := range map[string]any{"RESUME_MODE": "ask", "TEAM_HIDE_IDLE": 30.0} {
			if sm := got[k]; sm == nil || sm["set"] == true || sm["value"] != want {
				t.Errorf("%s/%s : %v, attendu défaut %v non posé (la valeur de l'admin fuit)", u, k, sm, want)
			}
		}
		if sm := got["USAGE_REFRESH_SEC"]; sm == nil || sm["set"] == true || sm["value"] == 777.0 {
			t.Errorf("%s/USAGE_REFRESH_SEC : %v (777 est la valeur de l'admin)", u, sm)
		}
	}
}

// Clés réservées : refus nommé « <clé> : réservée à l'administrateur », RIEN n'est écrit (ni config.json › conf, ni config.conf de l'admin).
func TestUserConf281ReservedKeysRefused(t *testing.T) {
	s := ed255Start(t)
	confBefore, _ := adminConf281(t)
	sp, _ := core.NewIdentity("github-1111")
	for _, k := range userConf281Reserved {
		raw, errMsg, res := apply281(t, s, "alice", "config.conf", set281(k, "x"))
		msg, refused := ed255Refusal(res, errMsg)
		if !refused || res["saved"] == true {
			t.Errorf("%s : accepté (%s)", k, raw)
			continue
		}
		if !strings.Contains(msg+raw, k) || !strings.Contains(strings.ToLower(msg+raw), "réservée à l'administrateur") {
			t.Errorf("%s : message %q, attendu « %s : réservée à l'administrateur »", k, msg, k)
		}
	}
	if b, err := os.ReadFile(sp.SettingsPath()); err == nil && strings.Contains(string(b), `"conf"`) {
		t.Errorf("config.json porte `conf` après des refus : %s", b)
	}
	if b, _ := os.ReadFile(core.ConfigPath()); string(b) != confBefore {
		t.Error("config.conf de l'admin modifié par l'écriture d'un utilisateur")
	}
}

// Écriture ouverte : écrite dans config.json › conf (0600), ni config.conf ni env.yaml de l'admin touchés, les autres champs de config.json
// conservés, l'autre utilisateur et l'admin n'en voient rien.
func TestUserConf281WriteIsolated(t *testing.T) {
	s := ed255Start(t)
	confBefore, envBefore := adminConf281(t)
	sp, _ := core.NewIdentity("github-1111")
	if err := sp.SaveSettings(core.UserSettings{GithubToken: core.GithubTokenOAuth}); err != nil {
		t.Fatal(err)
	}
	raw, errMsg, res := apply281(t, s, "alice", "config.conf", set281("RESUME_MODE", "never"), set281("TEAM_HIDE_IDLE", 15), set281("CTR_STOP_ON_EXIT", true))
	if errMsg != "" || res["saved"] != true {
		t.Fatalf("écriture refusée : %s", raw)
	}
	b, err := os.ReadFile(sp.SettingsPath())
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if json.Unmarshal(b, &doc) != nil {
		t.Fatalf("config.json illisible : %s", b)
	}
	conf, _ := doc["conf"].(map[string]any)
	if conf["RESUME_MODE"] != "never" || fmt.Sprint(conf["TEAM_HIDE_IDLE"]) != "15" {
		t.Errorf("conf = %v", conf)
	}
	if doc["github_token"] != core.GithubTokenOAuth {
		t.Errorf("autres champs de config.json perdus : %v", doc)
	}
	if st, _ := os.Stat(sp.SettingsPath()); st.Mode().Perm() != 0o600 {
		t.Errorf("config.json en %v, attendu 0600", st.Mode().Perm())
	}
	if c, _ := os.ReadFile(core.ConfigPath()); string(c) != confBefore {
		t.Error("config.conf de l'admin modifié")
	}
	if e, _ := os.ReadFile(core.LauncherEnvPath()); string(e) != envBefore {
		t.Error("env.yaml de l'admin modifié")
	}
	// l'utilisateur relit sa valeur ; bob et l'admin non
	_, _, mine := ed255Do(t, s, "alice", "configModel", map[string]any{"kind": "config.conf"})
	if sm := keys281(mine)["RESUME_MODE"]; sm["value"] != "never" || sm["set"] != true {
		t.Errorf("relecture : %v", sm)
	}
	_, _, bob := ed255Do(t, s, "bob", "configModel", map[string]any{"kind": "config.conf"})
	if sm := keys281(bob)["RESUME_MODE"]; sm["set"] == true || sm["value"] == "never" {
		t.Errorf("bob voit le réglage d'alice : %v", sm)
	}
	_, _, adm := ed255Do(t, s, "ccoupel", "configModel", map[string]any{"kind": "config.conf"})
	if sm := keys281(adm)["RESUME_MODE"]; sm["value"] != "always" {
		t.Errorf("l'admin voit autre chose que sa propre valeur : %v", sm)
	}
}

// Borne de 300 s pour l'utilisateur (une lecture = une requête minimale sur son quota ; l'admin : 60 s) : USAGE_REFRESH_SEC < 300 refusé avec un message nommé ; 300 accepté.
func TestUserConf281UsageRefreshFloor(t *testing.T) {
	s := ed255Start(t)
	for _, v := range []any{0, 60, 120, 299} {
		raw, errMsg, res := apply281(t, s, "alice", "config.conf", set281("USAGE_REFRESH_SEC", v))
		msg, refused := ed255Refusal(res, errMsg)
		if !refused || res["saved"] == true || !strings.Contains(msg+raw, "USAGE_REFRESH_SEC") || !strings.Contains(msg+raw, "300") {
			t.Errorf("USAGE_REFRESH_SEC=%v : %s (refus nommé avec la borne 300 attendu)", v, raw)
		}
	}
	if raw, errMsg, res := apply281(t, s, "alice", "config.conf", set281("USAGE_REFRESH_SEC", 300)); errMsg != "" || res["saved"] != true {
		t.Errorf("USAGE_REFRESH_SEC=300 refusé : %s", raw)
	}
}

// EXTRA_ENVS : noms réservés refusés ; forme NOM=valeur ; valeur jamais dans la réponse en clair d'un refus d'un autre nom.
func TestUserConf281ExtraEnvsReserved(t *testing.T) {
	s := ed255Start(t)
	for _, name := range []string{"GH_TOKEN", "GITHUB_TOKEN", "GITHUB_PERSONAL_ACCESS_TOKEN", "GITHUB_FOO", "CLAUDE_CONFIG_DIR", "HOME", "PATH",
		"XDG_DATA_HOME", "LANG", "CL_WEB_TOKEN", "CL_ANYTHING", "TMUX", "TMUX_TMPDIR"} {
		raw, errMsg, res := apply281(t, s, "alice", "config.conf", set281("EXTRA_ENVS", []string{name + "=valeur"}))
		msg, refused := ed255Refusal(res, errMsg)
		if !refused || res["saved"] == true || !strings.Contains(msg+raw, name) {
			t.Errorf("EXTRA_ENVS %s : %s (refus nommé attendu)", name, raw)
		}
	}
	for _, bad := range []string{"sans-egal", "1BAD=x", "A B=x"} {
		if _, errMsg, res := apply281(t, s, "alice", "config.conf", set281("EXTRA_ENVS", []string{bad})); res["saved"] == true && errMsg == "" {
			t.Errorf("EXTRA_ENVS %q accepté", bad)
		}
	}
	if raw, errMsg, res := apply281(t, s, "alice", "config.conf", set281("EXTRA_ENVS", []string{"HTTPS_PROXY=http://proxy:3128", "MON_REGLAGE=1"})); errMsg != "" || res["saved"] != true {
		t.Errorf("noms libres refusés : %s", raw)
	}
}

// env.yaml commun de l'utilisateur : mêmes champs que celui de l'admin (packages, setup, on_start…) et AUCUN autre ; écrit dans users/<uid>/env.yaml,
// jamais celui de l'admin ; 64 Kio au plus.
func TestUserConf281EnvYaml(t *testing.T) {
	s := ed255Start(t)
	_, envBefore := adminConf281(t)
	sp, _ := core.NewIdentity("github-1111")
	save := func(content string) (string, map[string]any, string) {
		raw, errMsg, res := ed255Do(t, s, "alice", "configSave", map[string]any{"kind": "env.yaml", "content": content, "mtime": ""})
		return raw, res, errMsg
	}
	if raw, res, e := save("packages:\n  - jq\nsetup:\n  - echo hi\non_start:\n  - echo go\n"); e != "" || res["saved"] != true {
		t.Fatalf("env.yaml valide refusé : %s", raw)
	}
	p := filepath.Join(sp.Dir(), "env.json") // enregistré en JSON (#408)
	if b, err := os.ReadFile(p); err != nil || !strings.Contains(string(b), "echo hi") {
		t.Errorf("users/<uid>/env.yaml : %q %v", b, err)
	}
	for name, c := range map[string]string{
		"image":    "image: docker.io/library/debian:12\n",
		"mounts":   "mounts:\n  - path: /etc\n",
		"env":      "env:\n  A: b\n",
		"prefer":   "prefer: x\n",
		"inconnue": "autre: 1\n",
	} {
		raw, res, e := save(c)
		msg, refused := ed255Refusal(res, e)
		if !refused || res["saved"] == true {
			t.Errorf("env.yaml avec %s accepté : %s", name, raw)
			continue
		}
		key := strings.SplitN(c, ":", 2)[0]
		if !strings.Contains(msg+raw, key) {
			t.Errorf("env.yaml avec %s : le refus ne nomme pas la clé (%s)", name, raw)
		}
	}
	if raw, res, e := save("setup:\n  - echo " + strings.Repeat("x", 70<<10) + "\n"); e == "" && res["saved"] == true {
		t.Errorf("env.yaml > 64 Kio accepté : %.80s", raw)
	}
	if b, _ := os.ReadFile(core.LauncherEnvPath()); string(b) != envBefore {
		t.Error("env.yaml de l'admin modifié par l'écriture d'un utilisateur")
	}
	// bob ne voit pas le fichier d'alice, ni celui de l'admin
	raw, _, _ := ed255Do(t, s, "bob", "configModel", map[string]any{"kind": "env.yaml"})
	if strings.Contains(raw, "echo hi") || strings.Contains(raw, canaryAdminConf281) {
		t.Errorf("bob lit l'env.yaml d'un autre : %s", raw)
	}
}

// Schéma de l'espace (§12.10) : users/<uid>/ ne contient que backends.yaml, vault/, config.json, env.yaml, traces.json (et la clé d'approbation existante).
func TestUserConf281SpaceSchema(t *testing.T) {
	s := ed255Start(t)
	apply281(t, s, "alice", "config.conf", set281("RESUME_MODE", "never"))
	ed255Do(t, s, "alice", "configSave", map[string]any{"kind": "env.yaml", "content": "packages:\n  - jq\n", "mtime": ""})
	sp, _ := core.NewIdentity("github-1111")
	es, _ := os.ReadDir(sp.Dir())
	allowed := map[string]bool{"backends.yaml": true, "vault": true, "config.json": true, "env.yaml": true, "env.json": true, "traces.json": true, "approval.key": true, "approval.json": true, ".lock": true}
	for _, e := range es {
		if !allowed[e.Name()] && !strings.HasPrefix(e.Name(), ".") && !strings.Contains(e.Name(), "approv") {
			t.Errorf("fichier inattendu dans l'espace de l'utilisateur : %s", e.Name())
		}
	}
}

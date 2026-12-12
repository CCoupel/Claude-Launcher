package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func confSpace281(t *testing.T) Identity {
	t.Helper()
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	t.Setenv("CL_CACHE_DIR", t.TempDir())
	sp, err := NewIdentity("github-77")
	if err != nil {
		t.Fatal(err)
	}
	return sp
}

func set281(key string, v any) ConfigChange {
	return ConfigChange{Op: "set", At: []string{key}, Value: v}
}

// C1 : la liste blanche compte 17 clés ; toute autre est refusée nommément et rien n'est écrit.
func TestUserConfListeBlanche281(t *testing.T) {
	if len(userConfKeyList) != 17 {
		t.Fatalf("%d clés, attendu 17", len(userConfKeyList))
	}
	sp := confSpace281(t)
	for _, k := range []string{"GITHUB_DIR", "GITHUB_DIRS", "SHARE_WRITE_TIMEOUT", "CLAUDE_CONFIG_DIR", "GITHUB_TOKEN", "PANE_ACTIVE_BRIGHTEN_STEP", "COLOR_PALETTE", "INCONNUE"} {
		ps, err := sp.ApplyUserConfChanges([]ConfigChange{set281(k, "x")}, "")
		if !errors.Is(err, ErrConfigInvalid) || len(ps) == 0 || !strings.Contains(ps[0].Message, "réservée à l'administrateur") {
			t.Errorf("%s : %v %v", k, err, ps)
		}
		ps, err = sp.SaveUserConfText(k+"=1\n", "")
		if !errors.Is(err, ErrConfigInvalid) {
			t.Errorf("%s en texte : %v %v", k, err, ps)
		}
	}
	if _, err := os.Stat(sp.SettingsPath()); err == nil {
		t.Error("config.json créé malgré les refus")
	}
}

func TestUserConfBornesEtReserves281(t *testing.T) {
	sp := confSpace281(t)
	bad := []ConfigChange{
		set281("USAGE_REFRESH_SEC", 299), set281("USAGE_REFRESH_SEC", "abc"), set281("LAYOUT_MODE", "diagonal"), set281("RESUME_MAX_AGE_H", 0),
		set281("EXTRA_ENVS", []any{"GH_TOKEN=x"}), set281("EXTRA_ENVS", []any{"GITHUB_TOKEN=x"}), set281("EXTRA_ENVS", []any{"CL_ROOT_BASE=/"}),
		set281("EXTRA_ENVS", []any{"PATH=/x"}), set281("EXTRA_ENVS", []any{"XDG_CONFIG_HOME=/x"}), set281("EXTRA_ENVS", []any{"TMUX_TMPDIR=/x"}),
		set281("EXTRA_ENVS", []any{"HOME=/x"}), set281("EXTRA_ENVS", []any{"LANG=C"}), set281("EXTRA_ENVS", []any{"CLAUDE_CONFIG_DIR=/x"}),
		set281("EXTRA_ENVS", []any{"pas de forme"}), set281("CLAUDE_OPTIONS", "a\nb"),
	}
	for _, ch := range bad {
		if _, err := sp.ApplyUserConfChanges([]ConfigChange{ch}, ""); !errors.Is(err, ErrConfigInvalid) {
			t.Errorf("%v %v accepté (%v)", ch.At, ch.Value, err)
		}
	}
	if _, err := os.Stat(sp.SettingsPath()); err == nil {
		t.Error("config.json créé malgré les refus")
	}
	ok := []ConfigChange{set281("USAGE_REFRESH_SEC", 300), set281("LAYOUT_MODE", "left"), set281("EXTRA_ENVS", []any{"MON_OUTIL=1", "AUTRE=deux", "HTTPS_PROXY=http://proxy:3128"}), set281("CTR_STOP_ON_EXIT", true)}
	for _, ch := range ok {
		if _, err := sp.ApplyUserConfChanges([]ConfigChange{ch}, sp.UserConfVersion()); err != nil {
			t.Errorf("%v %v refusé : %v", ch.At, ch.Value, err)
		}
	}
}

// Écriture : clé posée puis retirée (↺ défaut), autres champs de config.json conservés, version de conflit, ancien claude_options migré.
func TestUserConfEcritureVersionEtMigration281(t *testing.T) {
	sp := confSpace281(t)
	if err := sp.SaveSettings(UserSettings{GithubToken: GithubTokenOAuth, ClaudeOptions: "--ancien", Display: map[string]any{"theme": "dark"}}); err != nil {
		t.Fatal(err)
	}
	if cfg := sp.UserConfig(); cfg.ClaudeOptions != "--ancien" {
		t.Fatalf("migration de claude_options : %q", cfg.ClaudeOptions)
	}
	v0 := sp.UserConfVersion()
	if _, err := sp.ApplyUserConfChanges([]ConfigChange{set281("LAYOUT_MODE", "left")}, v0); err != nil {
		t.Fatal(err)
	}
	st, _ := sp.LoadSettings()
	if st.ClaudeOptions != "" || st.Conf["CLAUDE_OPTIONS"] != "--ancien" || st.Conf["LAYOUT_MODE"] != "left" || st.GithubToken != GithubTokenOAuth || st.Display["theme"] != "dark" {
		t.Fatalf("config.json : %+v", st)
	}
	// conflit : version périmée
	if _, err := sp.ApplyUserConfChanges([]ConfigChange{set281("LAYOUT_MODE", "top")}, v0); !errors.Is(err, ErrConfigConflict) {
		t.Errorf("conflit attendu : %v", err)
	}
	// ↺ défaut : la clé est retirée
	if _, err := sp.ApplyUserConfChanges([]ConfigChange{{Op: "delete", At: []string{"LAYOUT_MODE"}}}, sp.UserConfVersion()); err != nil {
		t.Fatal(err)
	}
	if st, _ = sp.LoadSettings(); st.Conf["LAYOUT_MODE"] != nil || sp.UserConfig().LayoutMode != LayoutTop {
		t.Errorf("clé non retirée : %+v", st.Conf)
	}
}

// Le modèle ne rend que les clés ouvertes : ni Projets ni Couleurs ; la borne basse de la consommation de l'utilisateur est 300 (l'admin : 60).
func TestUserConfModeleFiltre281(t *testing.T) {
	sp := confSpace281(t)
	m, err := sp.UserConfModel(IfaceDesktop)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, s := range m.Settings {
		if !UserConfKeyAllowed(s.Key) {
			t.Errorf("clé réservée rendue : %s", s.Key)
		}
		if s.Key == "USAGE_REFRESH_SEC" && (s.Min == nil || *s.Min != 300) {
			t.Errorf("borne de la consommation : %v", s.Min)
		}
		n++
	}
	if n != 17 {
		t.Errorf("%d réglages, attendu 17", n)
	}
	for _, g := range m.Groups {
		if g.ID == "projets" || g.ID == "couleurs" {
			t.Errorf("rubrique %s rendue", g.ID)
		}
	}
	if len(m.Groups) == 0 {
		t.Error("aucune rubrique")
	}
}

// Isolation : le config.conf de l'admin n'est jamais lu ni écrit ; l'effective config vient des défauts de la plateforme.
func TestUserConfNeTouchePasLAdmin281(t *testing.T) {
	sp := confSpace281(t)
	admin := filepath.Join(Ng2ConfigDir(), "config.conf")
	_ = os.MkdirAll(filepath.Dir(admin), 0o700)
	const adminText = "LAYOUT_MODE=left\nCLAUDE_OPTIONS=\"--admin-secret\"\nGITHUB_TOKEN=\"ghp_ADMINTOKEN01234567\"\n"
	if err := os.WriteFile(admin, []byte(adminText), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := sp.UserConfig()
	if cfg.LayoutMode != LayoutTop || cfg.ClaudeOptions != "" || cfg.GithubToken != "" {
		t.Errorf("configuration de l'admin lue : %+v", cfg)
	}
	if _, err := sp.ApplyUserConfChanges([]ConfigChange{set281("CLAUDE_OPTIONS", "--moi")}, ""); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(admin); string(b) != adminText {
		t.Errorf("config.conf de l'admin modifié : %q", b)
	}
	if cfg = sp.UserConfig(); cfg.ClaudeOptions != "--moi" {
		t.Errorf("conf de l'utilisateur : %+v", cfg)
	}
}

func TestUserConfEffective281(t *testing.T) {
	sp := confSpace281(t)
	_, err := sp.ApplyUserConfChanges([]ConfigChange{set281("TEAM_HIDE_IDLE_ENABLED", false), set281("RESUME_MODE", "never"), set281("ATTENTION_NOTIFY", false),
		set281("CLAUDE_DISABLE_MOUSE", false), set281("USAGE_REFRESH_SEC", 600), set281("TEAM_HIDE_IDLE", 0)}, "")
	if err != nil {
		t.Fatal(err)
	}
	c := sp.UserConfig()
	if !c.TeamHideIdleDisabled || c.ResumeMode != "never" || c.AttentionNotify || c.DisableMouse || c.UsageRefreshSec != 600 || c.TeamHideIdle != 0 || !c.ExpTeams {
		t.Errorf("config effective : %+v", c)
	}
	d := DefaultUserConfig()
	if !d.AttentionNotify || d.ResumeMode != "ask" || d.LayoutMode != LayoutTop || d.UsageRefreshSec != 300 {
		t.Errorf("défauts : %+v", d)
	}
}

// env.yaml commun : packages, paquets par gestionnaire, setup, on_start seulement ; image, mounts, env… refusés nommément.
func TestUserEnvCommun281(t *testing.T) {
	unixOnly(t)
	sp := confSpace281(t)
	for _, k := range []string{"image: x", "mounts: []", "env: {A: b}", "prefer: x", "inconnue: 1"} {
		ps := ValidateUserEnv([]byte(k + "\n"))
		if !HasErrors(ps) || !strings.Contains(ps[0].Message, strings.Split(k, ":")[0]) {
			t.Errorf("%q accepté ou sans nom : %v", k, ps)
		}
	}
	if ps := ValidateUserEnv([]byte(strings.Repeat("# x\n", 20000))); !HasErrors(ps) {
		t.Error("env.yaml de plus de 64 Kio accepté")
	}
	ok := []byte("packages: [jq]\nsetup:\n  - echo ok\non_start:\n  - echo go\n")
	if _, err := sp.SaveUserEnv(ok, timeZero()); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(sp.UserEnvPath()); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("droits : %v %v", st, err)
	}
	if e := sp.UserEnvSpec(); len(e.Packages) != 1 || len(e.Setup) != 1 || len(e.OnStart) != 1 {
		t.Errorf("env commun : %+v", e)
	}
	if _, err := sp.SaveUserEnv([]byte("image: evil\n"), timeZero()); !errors.Is(err, ErrConfigInvalid) {
		t.Errorf("image acceptée : %v", err)
	}
	if _, err := sp.SaveUserEnv(ok, timeZero()); !errors.Is(err, ErrConfigConflict) { // fichier existant, date d'ouverture absente
		t.Errorf("conflit attendu : %v", err)
	}
	if adm := AdminIdentity(); adm.UserEnvPath() != filepath.Join(adm.Dir(), "env.yaml") {
		t.Errorf("env.yaml de l'admin = %q : celui de son identité attendu", adm.UserEnvPath())
	}
}

func timeZero() (t time.Time) { return }

// audit sécu cycle 2 : CLAUDE_OPTIONS sans chaînage, EXTRA_ENVS sans GH_* ni GIT_CONFIG* et sans « $ » (jamais développé).
func TestUserConfDurcissementAudit281(t *testing.T) {
	sp := confSpace281(t)
	bad := []ConfigChange{
		set281("CLAUDE_OPTIONS", "--a; rm -rf ~"), set281("CLAUDE_OPTIONS", "--a | tee x"), set281("CLAUDE_OPTIONS", "--a && b"), set281("CLAUDE_OPTIONS", "--a 'b'"),
		set281("CLAUDE_OPTIONS", "--a > f"), set281("CLAUDE_OPTIONS", "--a (b)"), set281("CLAUDE_OPTIONS", "--a #c"),
		set281("EXTRA_ENVS", []any{"GH_HOST=x"}), set281("EXTRA_ENVS", []any{"GH_ENTERPRISE_TOKEN=x"}), set281("EXTRA_ENVS", []any{"GIT_CONFIG_GLOBAL=/x"}),
		set281("EXTRA_ENVS", []any{"GIT_CONFIG_COUNT=1"}), set281("EXTRA_ENVS", []any{"MON_CHEMIN=$HOME/bin"}),
	}
	for _, ch := range bad {
		if _, err := sp.ApplyUserConfChanges([]ConfigChange{ch}, ""); !errors.Is(err, ErrConfigInvalid) {
			t.Errorf("%v %v accepté (%v)", ch.At, ch.Value, err)
		}
	}
	for _, ch := range []ConfigChange{set281("CLAUDE_OPTIONS", "--model opus --allow-dangerously-skip-permissions --add-dir=$HOME/x"), set281("EXTRA_ENVS", []any{"MON_OUTIL=valeur.1"})} {
		if _, err := sp.ApplyUserConfChanges([]ConfigChange{ch}, sp.UserConfVersion()); err != nil {
			t.Errorf("%v %v refusé : %v", ch.At, ch.Value, err)
		}
	}
	// texte brut (éditeur) : mêmes règles
	if _, err := sp.SaveUserConfText("CLAUDE_OPTIONS=\"--a; b\"\n", sp.UserConfVersion()); !errors.Is(err, ErrConfigInvalid) {
		t.Errorf("éditeur de texte : chaînage accepté (%v)", err)
	}
}

// revue cycle 2 : UN seul chemin d'écriture de config.json (lecture-modification-écriture sous verrou) — aucune mise à jour perdue entre préférences, choix du
// jeton et conf du launcher écrits en même temps.
func TestConfigJSONSansMiseAJourPerdue281(t *testing.T) {
	sp := confSpace281(t)
	const n = 24
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			var err error
			switch i % 3 {
			case 0:
				err = sp.UpdateSettings(func(st *UserSettings) error {
					if st.Display == nil {
						st.Display = map[string]any{}
					}
					st.Display[fmt.Sprintf("k%d", i)] = i
					return nil
				})
			case 1:
				err = sp.UpdateSettings(func(st *UserSettings) error { st.GithubToken = GithubTokenOAuth; return nil })
			default:
				for { // écritures de la conf : conflit de version possible entre elles, on réessaie avec la version courante
					_, err = sp.ApplyUserConfChanges([]ConfigChange{set281("TEAM_HIDE_IDLE", i)}, sp.UserConfVersion())
					if !errors.Is(err, ErrConfigConflict) {
						break
					}
				}
			}
			if err != nil {
				t.Errorf("écriture %d : %v", i, err)
			}
		}(i)
	}
	wg.Wait()
	st, err := sp.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i += 3 {
		if st.Display[fmt.Sprintf("k%d", i)] == nil {
			t.Errorf("préférence k%d perdue : %v", i, st.Display)
		}
	}
	if st.GithubToken != GithubTokenOAuth || st.Conf["TEAM_HIDE_IDLE"] == nil {
		t.Errorf("choix du jeton ou conf perdus : %+v", st)
	}
}

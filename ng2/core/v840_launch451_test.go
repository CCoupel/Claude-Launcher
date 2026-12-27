package core

import (
	"slices"
	"strings"
	"testing"
)

// #451 (LOT-5, v8.4.0, P4) — contracts/desktop-dispatch.md « v8.4.0 — modèle et effort de Claude par défaut ».
// Complète effectivelaunch_test.go (dev) : matrice complète des 5 sources, indépendance modèle/effort, injection,
// « sans réglage = commande inchangée ».

// Chaque source, seule, puis chaque paire : la plus prioritaire l'emporte, pour le modèle ET pour l'effort.
func TestEffectiveLaunchMatrix451(t *testing.T) {
	type src struct {
		name, src      string
		mval, eval     string
		cfg            func(*Config)
		settings, opts string
		addsArgs       bool
	}
	srcs := []src{
		{"options", LaunchSrcOptions, "opus", "max", func(*Config) {}, "", "--model opus --effort max", false},
		{"projet", LaunchSrcProject, "sonnet", "high", func(c *Config) {
			c.ProjectModels, c.ProjectEfforts = map[string]string{"p": "sonnet"}, map[string]string{"p": "high"}
		}, "", "", true},
		{"settings", LaunchSrcSettings, "haiku", "medium", func(*Config) {}, `{"model":"haiku","effortLevel":"medium"}`, "", false},
		{"compte", LaunchSrcAccount, "fable", "low", func(c *Config) { c.ClaudeModel, c.ClaudeEffort = "fable", "low" }, "", "", true},
	}
	// ordre de priorité décroissante
	for i := range srcs {
		for j := i; j < len(srcs); j++ {
			var cfg Config
			var sj []byte
			opts := ""
			for _, k := range []int{i, j} {
				srcs[k].cfg(&cfg)
				if srcs[k].settings != "" {
					sj = []byte(srcs[k].settings)
				}
				opts = strings.TrimSpace(opts + " " + srcs[k].opts)
			}
			l := EffectiveLaunch(cfg, "p", sj, opts)
			w := srcs[i] // la plus prioritaire (i <= j)
			if l.ModelSrc != w.src || l.Model != w.mval || l.EffortSrc != w.src || l.Effort != w.eval {
				t.Errorf("%s + %s : %+v, attendu %s (%s, %s)", srcs[i].name, srcs[j].name, l, w.src, w.mval, w.eval)
			}
			wantArgs := ""
			if w.addsArgs {
				wantArgs = " --model " + w.mval + " --effort " + w.eval
			}
			if got := l.LaunchArgs(); got != wantArgs {
				t.Errorf("%s + %s : LaunchArgs = %q, attendu %q", srcs[i].name, srcs[j].name, got, wantArgs)
			}
		}
	}
	// rien : défaut de Claude Code
	if l := EffectiveLaunch(Config{}, "p", nil, ""); l.Model != "" || l.Effort != "" || l.ModelSrc != LaunchSrcNone || l.EffortSrc != LaunchSrcNone {
		t.Errorf("rien : %+v", l)
	}
}

// Modèle et effort ont chacun leur source : une option sur l'un n'empêche pas le compte de régler l'autre.
func TestEffectiveLaunchIndependence451(t *testing.T) {
	l := EffectiveLaunch(Config{ClaudeModel: "sonnet", ClaudeEffort: "low"}, "p", nil, "--effort=max")
	if l.ModelSrc != LaunchSrcAccount || l.EffortSrc != LaunchSrcOptions || l.Model != "sonnet" || l.Effort != "max" {
		t.Fatalf("%+v", l)
	}
	if got := l.LaunchArgs(); got != " --model sonnet" {
		t.Fatalf("LaunchArgs = %q, attendu seulement le modèle", got)
	}
}

// Injection : une valeur de projet ou de compte hors liste fermée n'est JAMAIS composée dans la commande (elle est tapée
// dans le shell du projet) ; la valeur d'un settings.json ou de CLAUDE_OPTIONS n'est jamais ajoutée par le launcher.
func TestEffectiveLaunchInjection451(t *testing.T) {
	hostile := []string{"opus --effort max", "opus; id", "$(id)", "`id`", "opus\nid", "-- --model x", "opus && id", "'opus'", "\"opus\"", "OPUS", " opus", "opus ", "../opus", "opus|id", "", "--"}
	for _, h := range hostile {
		cfg := Config{ClaudeModel: h, ClaudeEffort: h, ProjectModels: map[string]string{"p": h}, ProjectEfforts: map[string]string{"p": h}}
		for _, proj := range []string{"p", "/a/b/p"} {
			l := EffectiveLaunch(cfg, proj, nil, "")
			args := l.LaunchArgs()
			// seules les valeurs valides (ou rien) peuvent apparaître
			for _, f := range strings.Fields(args) {
				if strings.HasPrefix(f, "--") {
					continue
				}
				if !slices.Contains(Models, f) && !slices.Contains(Efforts, f) {
					t.Errorf("valeur %q (%s) : mot inattendu %q dans %q", h, proj, f, args)
				}
			}
		}
	}
	// settings.json et CLAUDE_OPTIONS hostiles : jamais d'argument ajouté
	l := EffectiveLaunch(Config{}, "p", []byte(`{"model":"opus; id","effortLevel":"$(id)"}`), "--model=$(id) --effort ; id")
	if got := l.LaunchArgs(); got != "" {
		t.Errorf("sources settings/options : LaunchArgs = %q, attendu vide", got)
	}
	// types inattendus dans settings.json : ignorés
	if l := EffectiveLaunch(Config{ClaudeModel: "opus"}, "p", []byte(`{"model":3,"effortLevel":["high"]}`), ""); l.ModelSrc != LaunchSrcAccount {
		t.Errorf("settings de mauvais type : %+v", l)
	}
}

// critical : sans réglage (ni compte, ni projet), la commande de claude est inchangée — LaunchArgs vide pour toutes les
// sources non ajoutantes, et LaunchArgsWith / launchArgsOf ne rajoutent rien.
func TestNoSettingLeavesCommandUnchanged451(t *testing.T) {
	for _, opts := range []string{"", "--allow-foo", "--model opus", "--effort=max"} {
		cfg := Config{ClaudeOptions: opts}
		if got := cfg.LaunchArgsWith("p", nil); got != "" {
			t.Errorf("options %q : LaunchArgsWith = %q, attendu vide", opts, got)
		}
		if got := cfg.LaunchArgsWith("p", []byte(`{"model":"opus","effortLevel":"high"}`)); got != "" {
			t.Errorf("options %q + settings : LaunchArgsWith = %q, attendu vide", opts, got)
		}
		if got := cfg.launchArgsOf(t.TempDir()); got != "" {
			t.Errorf("options %q : launchArgsOf = %q, attendu vide", opts, got)
		}
	}
	// avec un réglage de compte, seule la partie ajoutée change
	cfg := Config{ClaudeOptions: "--allow-foo", ClaudeModel: "sonnet"}
	if got := cfg.LaunchArgsWith("p", nil); got != " --model sonnet" {
		t.Errorf("compte : %q", got)
	}
}

// « Défaut de Claude Code » au niveau du projet (valeur "default") : le projet n'impose rien et ignore le compte ;
// settings.json et CLAUDE_OPTIONS restent lus ; jamais de --model / --effort ajouté.
func TestEffectiveLaunchProjectDefault451(t *testing.T) {
	acct := Config{ClaudeModel: "haiku", ClaudeEffort: "low", ProjectModels: map[string]string{"p": LaunchDefault}, ProjectEfforts: map[string]string{"p": LaunchDefault}}
	if l := EffectiveLaunch(acct, "p", nil, ""); l.Model != "" || l.Effort != "" || l.ModelSrc != LaunchSrcNone || l.EffortSrc != LaunchSrcNone || l.LaunchArgs() != "" {
		t.Errorf("default ignore le compte : %+v args=%q", l, l.LaunchArgs())
	}
	// un autre projet garde le compte
	if l := EffectiveLaunch(acct, "q", nil, ""); l.ModelSrc != LaunchSrcAccount || l.Model != "haiku" {
		t.Errorf("autre projet : %+v", l)
	}
	// settings.json du projet : toujours lu (source settings), aucun argument ajouté
	l := EffectiveLaunch(acct, "p", []byte(`{"model":"opus","effortLevel":"max"}`), "")
	if l.ModelSrc != LaunchSrcSettings || l.Model != "opus" || l.EffortSrc != LaunchSrcSettings || l.LaunchArgs() != "" {
		t.Errorf("default + settings : %+v args=%q", l, l.LaunchArgs())
	}
	// CLAUDE_OPTIONS l'emporte toujours
	if l := EffectiveLaunch(acct, "p", nil, "--model=sonnet"); l.ModelSrc != LaunchSrcOptions || l.Model != "sonnet" {
		t.Errorf("default + options : %+v", l)
	}
	// modèle et effort indépendants : default sur le modèle seulement
	one := Config{ClaudeModel: "haiku", ClaudeEffort: "low", ProjectModels: map[string]string{"p": LaunchDefault}}
	if l := EffectiveLaunch(one, "p", nil, ""); l.ModelSrc != LaunchSrcNone || l.EffortSrc != LaunchSrcAccount || l.LaunchArgs() != " --effort low" {
		t.Errorf("default modèle seul : %+v args=%q", l, l.LaunchArgs())
	}
	// default n'est pas masquant (ne fait pas passer settings pour masqué)
	if m, e := EffectiveLaunch(acct, "p", []byte(`{"model":"opus"}`), "").Masked(); m != "" || e != "" {
		t.Errorf("Masked avec default = %q %q", m, e)
	}
}

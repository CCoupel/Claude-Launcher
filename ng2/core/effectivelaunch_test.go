package core

import (
	"strings"
	"testing"
)

// #451 : priorité CLAUDE_OPTIONS > projet > settings.json > compte > rien, modèle et effort indépendants.
func TestEffectiveLaunchPriority451(t *testing.T) {
	cfg := Config{ClaudeModel: "haiku", ClaudeEffort: "low", ProjectModels: map[string]string{"p": "sonnet"}, ProjectEfforts: map[string]string{"p": "high"}}
	sj := []byte(`{"model":"opus","effortLevel":"max"}`)
	tests := []struct {
		name         string
		cfg          Config
		proj         string
		settings     []byte
		opts         string
		model, mSrc  string
		effort, eSrc string
		args         string
	}{
		{"rien", Config{}, "p", nil, "", "", "none", "", "none", ""},
		{"compte", Config{ClaudeModel: "haiku", ClaudeEffort: "low"}, "p", nil, "", "haiku", "account", "low", "account", " --model haiku --effort low"},
		{"settings bat le compte", cfg, "q", sj, "", "opus", "settings", "max", "settings", ""},
		{"projet bat settings", cfg, "p", sj, "", "sonnet", "project", "high", "project", " --model sonnet --effort high"},
		{"options bat tout", cfg, "p", sj, "--model=opus --effort max", "opus", "options", "max", "options", ""},
		{"forme séparée", cfg, "p", sj, "--allow-x --model x --effort y", "x", "options", "y", "options", ""},
		{"modèle indépendant de l'effort", cfg, "p", sj, "--model opus", "opus", "options", "high", "project", " --effort high"},
		{"chemin complet : nom de base", cfg, "/a/b/p", nil, "", "sonnet", "project", "high", "project", " --model sonnet --effort high"},
		{"valeur hors liste ignorée", Config{ClaudeModel: "x; rm -rf", ProjectEfforts: map[string]string{"p": "$(id)"}, ClaudeEffort: "low"}, "p", nil, "", "", "none", "low", "account", " --effort low"},
		{"défaut de Claude Code du projet : compte ignoré", Config{ClaudeModel: "haiku", ProjectModels: map[string]string{"p": "default"}, ClaudeEffort: "low"}, "p", nil, "", "", "none", "low", "account", " --effort low"},
		{"settings illisible = absent", cfg, "q", []byte(`{`), "", "haiku", "account", "low", "account", " --model haiku --effort low"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := EffectiveLaunch(tt.cfg, tt.proj, tt.settings, tt.opts)
			if l.Model != tt.model || l.ModelSrc != tt.mSrc || l.Effort != tt.effort || l.EffortSrc != tt.eSrc {
				t.Fatalf("%+v, attendu %s/%s %s/%s", l, tt.model, tt.mSrc, tt.effort, tt.eSrc)
			}
			if got := l.LaunchArgs(); got != tt.args {
				t.Fatalf("LaunchArgs = %q, attendu %q", got, tt.args)
			}
		})
	}
}

func TestLaunchMasked451(t *testing.T) {
	l := Launch{Model: "o", ModelSrc: LaunchSrcOptions, Effort: "high", EffortSrc: LaunchSrcProject}
	if m, e := l.Masked(); m != "options" || e != "project" {
		t.Fatalf("masked = %q %q", m, e)
	}
	if m, e := (Launch{ModelSrc: LaunchSrcSettings, EffortSrc: LaunchSrcAccount}).Masked(); m != "" || e != "" {
		t.Fatalf("settings/compte ne masquent pas : %q %q", m, e)
	}
	if n := (LaunchMasked{Model: "project", Effort: "project"}).MaskNote(); n != "masqué par : surcharge du projet" {
		t.Fatalf("note = %q", n)
	}
	if n := (LaunchMasked{Model: "options"}).MaskNote(); !strings.Contains(n, "options de claude") {
		t.Fatalf("note = %q", n)
	}
}

func TestSetProjectModelEffort451(t *testing.T) {
	out, err := SetProjectModel("", "p", "sonnet")
	if err != nil || !strings.Contains(out, `PROJECT_MODELS`) || !strings.Contains(out, `["p"]="sonnet"`) {
		t.Fatalf("%q %v", out, err)
	}
	out, err = SetProjectModel(out, "p", "inherit")
	if err != nil || strings.Contains(out, `["p"]`) {
		t.Fatalf("retrait : %q %v", out, err)
	}
	for _, bad := range []string{"gpt", "opus 1", "$(x)", "Opus"} {
		if _, err := SetProjectModel("", "p", bad); err == nil {
			t.Errorf("modèle %q accepté", bad)
		}
	}
	if _, err := SetProjectEffort("", "p", "extreme"); err == nil {
		t.Error("effort hors liste accepté")
	}
	if out, err := SetProjectEffort("", "p", "xhigh"); err != nil || !strings.Contains(out, "PROJECT_EFFORTS") {
		t.Fatalf("%q %v", out, err)
	}
}

// config.conf : CLAUDE_MODEL / CLAUDE_EFFORT et tableaux par projet lus par les deux lecteurs (bash et Go), valeurs hors liste écartées.
func TestConfLiteLaunch451(t *testing.T) {
	src := "CLAUDE_MODEL=\"opus\"\nCLAUDE_EFFORT=high\ndeclare -A PROJECT_MODELS=([\"p\"]=\"sonnet\" [\"q\"]=\"zzz\")\ndeclare -A PROJECT_EFFORTS=([\"p\"]=\"max\")\n"
	out := confLite(src, "/home/x")
	for _, want := range []string{"cmodel\topus", "ceffort\thigh", "pmodel\tp\tsonnet", "pmodel\tq\tzzz", "peffort\tp\tmax"} {
		if !strings.Contains(out, want) {
			t.Errorf("confLite sans %q :\n%s", want, out)
		}
	}
}

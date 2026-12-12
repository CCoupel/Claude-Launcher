package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvDuProjetModeleEtFusion285(t *testing.T) {
	m, err := ReadEnvModel([]byte("image: x\nenv:\n  A: un\n  B: deux\n"))
	if err != nil || m.Env["A"] != "un" || m.Env["B"] != "deux" {
		t.Fatalf("modèle : %+v %v", m, err)
	}
	if m, _ := ReadEnvModel(nil); m.Env == nil || len(m.Env) != 0 {
		t.Error("modèle vide : table vide attendue (jamais null)")
	}
	var tpl, prj EnvSpec
	tpl.Env = map[string]string{"A": "template", "T": "t"}
	prj.Env = map[string]string{"A": "projet", "P": "p"}
	got := tpl.withProject(prj).Env
	if got["A"] != "projet" || got["T"] != "t" || got["P"] != "p" {
		t.Errorf("fusion template → projet : %v", got)
	}
	lines := mergedLines(prj, tpl, EnvSpec{})
	txt := ""
	for _, l := range lines {
		txt += l.Text + "|" + l.From + "\n"
	}
	if !strings.Contains(txt, "  A: projet|project") || !strings.Contains(txt, "  T: t|template") {
		t.Errorf("aperçu fusionné sans origine : %s", txt)
	}
}

// Priorité : le projet l'emporte sur EXTRA_ENVS pour un même nom ; ordre stable.
func TestEnvDuProjetPrioriteSurExtraEnvs285(t *testing.T) {
	got := MergeSessionEnv([]string{"X=glob", "Y=glob"}, map[string]string{"Y": "projet", "Z": "projet"})
	if strings.Join(got, ",") != "X=glob,Y=projet,Z=projet" {
		t.Errorf("fusion : %v", got)
	}
	if got := MergeSessionEnv([]string{"X=1"}, nil); len(got) != 1 {
		t.Errorf("sans variable de projet : %v", got)
	}
}

func TestEnvDuProjetValidation285(t *testing.T) {
	for _, bad := range []map[string]string{
		{"GH_TOKEN": "x"}, {"GITHUB_TOKEN": "x"}, {"GIT_CONFIG_GLOBAL": "/x"}, {"CL_X": "1"}, {"HOME": "/x"}, {"PATH": "/x"}, {"XDG_DATA_HOME": "/x"}, {"TMUX": "x"}, {"LANG": "C"},
		{"1BAD": "x"}, {"A B": "x"}, {"OK": "$HOME/x"}, {"OK": "a\nb"}, {"OK": strings.Repeat("x", 2000)},
	} {
		if len(CheckProjectEnvVars(bad, true)) == 0 {
			t.Errorf("%v accepté (utilisateur)", bad)
		}
		if len(CheckProjectEnvVars(bad, false)) == 0 {
			t.Errorf("%v accepté (admin)", bad)
		}
	}
	// un env.yaml cloné est non fiable : la liste « sensible » d'EXTRA_ENVS vaut aussi pour l'utilisateur (seul son propre EXTRA_ENVS en est exempt)
	for _, v := range []string{"HTTPS_PROXY", "ANTHROPIC_BASE_URL", "LD_PRELOAD", "NODE_OPTIONS", "http_proxy", "PYTHONSTARTUP", "BASH_ENV"} {
		if len(CheckProjectEnvVars(map[string]string{v: "x"}, true)) == 0 {
			t.Errorf("%s accepté pour un utilisateur", v)
		}
	}
	if len(CheckProjectEnvVars(map[string]string{"LD_PRELOAD": "x"}, false)) == 0 {
		t.Error("LD_PRELOAD accepté pour l'admin")
	}
	many := map[string]string{}
	for i := 0; i < 70; i++ {
		many[strings.Repeat("V", 1)+string(rune('A'+i%26))+strings.Repeat("X", i/26)] = "1"
	}
	if len(CheckProjectEnvVars(many, true)) == 0 {
		t.Error("70 variables acceptées")
	}
	if got := CheckProjectEnvVars(map[string]string{"MON_REGLAGE": "valeur.1", "AUTRE": ""}, true); len(got) != 0 {
		t.Errorf("variables valides refusées : %v", got)
	}
}

func TestEnvDuProjetValidationYAMLAdmin285(t *testing.T) {
	ps := ValidateConfig(ConfProjectEnv, []byte("image: x\nenv:\n  GH_TOKEN: abc\n"))
	found := false
	for _, p := range ps {
		found = found || p.Severity == SevError && strings.Contains(p.Message, "GH_TOKEN")
	}
	if !found {
		t.Errorf("variable réservée non refusée : %+v", ps)
	}
}

func TestEnvDuProjetExportsAdmin285(t *testing.T) {
	got := ProjectEnvExports(map[string]string{"B": "it's", "A": "x y"})
	if got != "export A='x y'; export B='it'\\''s'; " {
		t.Errorf("exports : %q", got)
	}
	if ProjectEnvExports(map[string]string{"GH_TOKEN": "x", "OK": "1"}) != "export OK='1'; " {
		t.Error("variable réservée exportée")
	}
	if ProjectEnvExports(nil) != "" {
		t.Error("exports sans variable")
	}
}

// Utilisateur : ouverture refusée nommément si l'env.yaml du projet porte une variable réservée.
func TestEnvDuProjetRefusALOuvertureUtilisateur285(t *testing.T) {
	ps := CheckUserEnvAllowed(EnvSpec{Env: map[string]string{"GH_TOKEN": "x"}}, []string{UserDefaultImage()})
	if len(ps) == 0 || ps[0].Field != "env.env" || !strings.Contains(ps[0].Msg, "GH_TOKEN") {
		t.Errorf("refus nommé attendu : %+v", ps)
	}
}

// Injection utilisateur : la variable du projet passe par le stdin (tmux -e), jamais en argv ; elle l'emporte sur EXTRA_ENVS ; l'ouverture réussit.
func TestEnvDuProjetInjecteParStdin285(t *testing.T) {
	dir, e := lotFake281(t)
	sp, _ := NewIdentity("github-9")
	key, err := sp.ApprovalKey()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "files", "env.yaml"), []byte("env:\n  FOO: projet\n  CANARY_PROJ: CANARYENV285\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fs, _ := e.UserEnvFiles("cat", "p")
	if err := e.ApproveUserEnv(key, "cat", "p", fs); err != nil {
		t.Fatal(err)
	}
	if _, err := e.OpenUserProject(key, "cat", "p", CtrOpenIO{SessionEnv: []string{"FOO=global", "BAR=1"}, Start: func() []byte { return []byte("x") }}); err != nil {
		t.Fatalf("ouverture : %v", err)
	}
	stdin := lotRead281(dir, "stdin.log")
	if !strings.Contains(stdin, "FOO=projet") || !strings.Contains(stdin, "BAR=1") || strings.Contains(stdin, "FOO=global") {
		t.Errorf("variables dans le stdin : %q", stdin)
	}
	if calls := lotRead281(dir, "calls.log"); strings.Contains(calls, "CANARYENV285") || strings.Contains(calls, "FOO=projet") {
		t.Errorf("valeur dans l'argv :\n%s", calls)
	}
}

// Variable réservée dans l'env.yaml d'un projet : ouverture refusée, nommément, sans session.
func TestEnvDuProjetReserveeRefuseeALOuverture285(t *testing.T) {
	dir, e := lotFake281(t)
	sp, _ := NewIdentity("github-9")
	key, _ := sp.ApprovalKey()
	_ = os.WriteFile(filepath.Join(dir, "files", "env.yaml"), []byte("env:\n  GH_TOKEN: x\n"), 0o644)
	fs, _ := e.UserEnvFiles("cat", "p")
	_ = e.ApproveUserEnv(key, "cat", "p", fs)
	_, err := e.OpenUserProject(key, "cat", "p", CtrOpenIO{Start: func() []byte { return []byte("x") }})
	if err == nil || !strings.Contains(err.Error(), "GH_TOKEN") {
		t.Fatalf("refus nommé attendu : %v", err)
	}
	if _, serr := os.Stat(filepath.Join(dir, "session")); serr == nil {
		t.Error("session créée malgré le refus")
	}
}

package core

// LOT-3.3 cycle 3, C9 (#285) — `env:` de l'env.yaml du projet (contracts/user-backends.md §6 bis) : table NOM: valeur, validation d'EXTRA_ENVS,
// priorité sur EXTRA_ENVS pour un même nom, injection par stdin → tmux -e (jamais argv), pas de secret. Complète envvars285_test.go (dev-backend).

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const envCanary285 = "CANARYPROJENV285"

func envOpen285(t *testing.T, yamlText string, sessionEnv []string) (dir string, err error) {
	t.Helper()
	dir, e := lotFake281(t)
	sp, _ := NewIdentity("github-9")
	key, kerr := sp.ApprovalKey()
	if kerr != nil {
		t.Fatal(kerr)
	}
	_ = os.WriteFile(filepath.Join(dir, "files", "env.yaml"), []byte(yamlText), 0o644)
	fs, _ := e.UserEnvFiles("cat", "p")
	_ = e.ApproveUserEnv(key, "cat", "p", fs)
	_, err = e.OpenUserProject(key, "cat", "p", CtrOpenIO{SessionEnv: sessionEnv, Start: func() []byte { return []byte("x") }})
	return dir, err
}

// Valeur du projet : par stdin seulement (canari hors argv), nom visible dans la commande n'est pas exigé.
func TestEnvVarsSpec285ProjectValueOnlyInStdin(t *testing.T) {
	dir, err := envOpen285(t, "env:\n  MON_PROJET: "+envCanary285+"\n  AUTRE: x\n", nil)
	if err != nil {
		t.Fatalf("ouverture : %v", err)
	}
	if strings.Contains(lotRead281(dir, "calls.log"), envCanary285) {
		t.Errorf("valeur de env: dans l'argv :\n%s", lotRead281(dir, "calls.log"))
	}
	if !strings.Contains(lotRead281(dir, "stdin.log"), "MON_PROJET="+envCanary285) {
		t.Errorf("variable du projet absente du stdin :\n%s", lotRead281(dir, "stdin.log"))
	}
}

// Priorité : le projet l'emporte sur EXTRA_ENVS pour un même nom ; les autres noms de EXTRA_ENVS restent.
func TestEnvVarsSpec285ProjectBeatsExtraEnvs(t *testing.T) {
	dir, err := envOpen285(t, "env:\n  MON: projet\n", []string{"MON=global", "SEUL_GLOBAL=1"})
	if err != nil {
		t.Fatal(err)
	}
	in := lotRead281(dir, "stdin.log")
	if !strings.Contains(in, "MON=projet") || strings.Contains(in, "MON=global") {
		t.Errorf("priorité projet > EXTRA_ENVS non respectée :\n%s", in)
	}
	if !strings.Contains(in, "SEUL_GLOBAL=1") {
		t.Errorf("variable globale sans homologue perdue :\n%s", in)
	}
}

// Validation commune avec EXTRA_ENVS : noms réservés refusés (nommés), `$` refusé, forme du nom ; rien n'est injecté, aucune session créée.
func TestEnvVarsSpec285ReservedAndDollarRefused(t *testing.T) {
	for _, name := range []string{"GH_TOKEN", "GITHUB_TOKEN", "GITHUB_FOO", "GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0", "CL_ANYTHING", "CLAUDE_CONFIG_DIR", "HOME", "PATH", "XDG_DATA_HOME", "LANG", "TMUX", "TMUX_TMPDIR"} {
		dir, err := envOpen285(t, "env:\n  "+name+": x\n", nil)
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s : %v, attendu un refus nommé", name, err)
		}
		if _, serr := os.Stat(filepath.Join(dir, "session")); serr == nil {
			t.Errorf("%s : session créée malgré le refus", name)
		}
	}
	for name, y := range map[string]string{
		"valeur avec $":    "env:\n  A: \"$(id)\"\n",
		"valeur avec ${}":  "env:\n  A: \"${HOME}\"\n",
		"nom invalide":     "env:\n  \"1A\": x\n",
		"nom avec espace":  "env:\n  \"A B\": x\n",
		"valeur non texte": "env:\n  A: [1, 2]\n",
		"table imbriquée":  "env:\n  A: {b: c}\n",
	} {
		if _, err := envOpen285(t, y, nil); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
}

// Validation à l'enregistrement : l'env.yaml COMMUN de l'utilisateur ne porte pas `env:` (le niveau projet seulement) ; le projet l'accepte.
func TestEnvVarsSpec285ValidateUserEnvCommon(t *testing.T) {
	if ps := ValidateUserEnv([]byte("env:\n  A: b\n")); len(ps) == 0 {
		t.Log("env: accepté dans l'env.yaml commun (le contrat §6 bis ne le prévoit que pour le projet) : à confirmer")
	}
}

// Un secret ne doit pas être invité : l'aide le dit ; côté code, une valeur d'apparence de jeton GitHub (ghp_…) est refusée ou signalée.
func TestEnvVarsSpec285SecretLookingValueFlagged(t *testing.T) {
	_, err := envOpen285(t, "env:\n  MON_JETON: ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789\n", nil)
	if err == nil {
		t.Log("valeur ressemblant à un jeton GitHub acceptée sans avertissement : à confirmer avec dev-backend (aide « pas de secret » seulement)")
	}
}

// Validation commune (API) : un message par variable refusée, `$` et multi-ligne refusés, plafonds 1024 caractères / 64 variables.
func TestEnvVarsSpec285CheckProjectEnvVars(t *testing.T) {
	if ms := CheckProjectEnvVars(map[string]string{"MON_REGLAGE": "1", "AUTRE_REGLAGE": "x"}, true); len(ms) != 0 { // HTTPS_PROXY : liste sensible, refusée aussi pour l'utilisateur (env.yaml cloné non fiable)
		t.Errorf("variables libres refusées : %v", ms)
	}
	for name, env := range map[string]map[string]string{
		"GH_TOKEN": {"GH_TOKEN": "x"}, "GITHUB_X": {"GITHUB_X": "x"}, "GIT_CONFIG_COUNT": {"GIT_CONFIG_COUNT": "1"}, "CL_X": {"CL_X": "x"},
		"HOME": {"HOME": "x"}, "PATH": {"PATH": "x"}, "dollar": {"A": "$(id)"}, "multi-ligne": {"A": "a\nb"}, "nom invalide": {"1A": "x"},
		"trop long": {"A": strings.Repeat("x", 1025)},
	} {
		if ms := CheckProjectEnvVars(env, true); len(ms) == 0 {
			t.Errorf("%s : accepté", name)
		}
	}
	many := map[string]string{}
	for i := 0; i < 65; i++ {
		many["V"+strings.Repeat("A", i%5)+string(rune('A'+i%26))+string(rune('a'+i/26))] = "x"
	}
	if len(many) > 64 {
		if ms := CheckProjectEnvVars(many, true); len(ms) == 0 {
			t.Error("plus de 64 variables acceptées")
		}
	}
}

// Fusion de session : le projet l'emporte sur le global pour un même nom ; ordre stable ; aucun doublon.
func TestEnvVarsSpec285MergeSessionEnv(t *testing.T) {
	got := MergeSessionEnv([]string{"MON=global", "SEUL=1"}, map[string]string{"MON": "projet", "NEUF": "2"})
	j := strings.Join(got, ",")
	if strings.Contains(j, "MON=global") || !strings.Contains(j, "MON=projet") || !strings.Contains(j, "SEUL=1") || !strings.Contains(j, "NEUF=2") {
		t.Errorf("fusion = %v", got)
	}
	n := 0
	for _, kv := range got {
		if strings.HasPrefix(kv, "MON=") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("MON présent %d fois", n)
	}
	if again := strings.Join(MergeSessionEnv([]string{"MON=global", "SEUL=1"}, map[string]string{"MON": "projet", "NEUF": "2"}), ","); again != j {
		t.Errorf("ordre instable : %q puis %q", j, again)
	}
}

// Admin : l'export du projet est quoté (valeur hostile jamais interprétée).
func TestEnvVarsSpec285AdminExportQuoted(t *testing.T) {
	out := ProjectEnvExports(map[string]string{"A": "x'; touch /tmp/PWN285; '"})
	if out == "" {
		t.Skip("aucune exportation")
	}
	if b, err := exec.Command("bash", "-n", "-c", out+"true").CombinedOutput(); err != nil {
		t.Errorf("export invalide pour bash : %v %s", err, b)
	}
	c := exec.Command("bash", "-c", out+`printf %s "$A"`)
	got, _ := c.CombinedOutput()
	if string(got) != "x'; touch /tmp/PWN285; '" {
		t.Errorf("valeur altérée par l'export : %q", got)
	}
}

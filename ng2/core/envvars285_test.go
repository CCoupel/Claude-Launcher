//go:build lot285

package core

// LOT-3.3 cycle 3, C9 (#285) — `env:` de l'env.yaml du projet (contracts/user-backends.md §6 bis) : table NOM: valeur, validation d'EXTRA_ENVS,
// priorité sur EXTRA_ENVS pour un même nom, injection par stdin → tmux -e (jamais argv), pas de secret. ROUGE ATTENDU tant que C7 n'est pas livré.
// BALISE `lot285` à retirer par dev-backend quand C7 est commité (`go test -tags lot285 -run EnvVars285 ./core`).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const envCanary285 = "CANARYPROJENV285"

func envOpen285(t *testing.T, yamlText string, sessionEnv []string) (dir string, err error) {
	t.Helper()
	dir, e := lotFake281(t)
	sp, _ := UserSpace("github-9")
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
func TestEnvVars285ProjectValueOnlyInStdin(t *testing.T) {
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
func TestEnvVars285ProjectBeatsExtraEnvs(t *testing.T) {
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
func TestEnvVars285ReservedAndDollarRefused(t *testing.T) {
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
func TestEnvVars285ValidateUserEnvCommon(t *testing.T) {
	if ps := ValidateUserEnv([]byte("env:\n  A: b\n")); len(ps) == 0 {
		t.Log("env: accepté dans l'env.yaml commun (le contrat §6 bis ne le prévoit que pour le projet) : à confirmer")
	}
}

// Un secret ne doit pas être invité : l'aide le dit ; côté code, une valeur d'apparence de jeton GitHub (ghp_…) est refusée ou signalée.
func TestEnvVars285SecretLookingValueFlagged(t *testing.T) {
	_, err := envOpen285(t, "env:\n  MON_JETON: ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789\n", nil)
	if err == nil {
		t.Log("valeur ressemblant à un jeton GitHub acceptée sans avertissement : à confirmer avec dev-backend (aide « pas de secret » seulement)")
	}
}

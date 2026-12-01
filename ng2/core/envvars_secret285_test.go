package core

import (
	"strings"
	"testing"
)

// env: du projet : une valeur qui ressemble à un secret connu est refusée (refus nommé, valeur jamais répétée) — même règle pour l'admin et l'utilisateur.
func TestEnvDuProjetRefuseLesSecrets285(t *testing.T) {
	secrets := map[string]string{
		"ghp":        "ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ012345",
		"github_pat": "github_pat_11ABCDEFGHIJKLMNOP_abcdefghijkl",
		"gho":        "gho_ABCDEFGHIJKLMNOPQRSTUVWX",
		"ghu":        "ghu_ABCDEFGHIJKLMNOPQRSTUVWX",
		"ghs":        "ghs_ABCDEFGHIJKLMNOPQRSTUVWX",
		"ghr":        "ghr_ABCDEFGHIJKLMNOPQRSTUVWX",
		"anthropic":  "sk-ant-api03-ABCDEFGHIJKLMNOP",
		"aws":        "AKIAABCDEFGHIJKLMNOP",
		"aws temp":   "ASIAABCDEFGHIJKLMNOP",
		"slack":      "xoxb-1234567890-abcdefghij",
		"pem":        "-----BEGIN RSA PRIVATE KEY-----",
		"pem ssh":    "-----BEGIN OPENSSH PRIVATE KEY-----",
		"bearer":     "Bearer abcdefghijklmnopqrstuvwxyz",
		"au milieu":  "token=ghp_ABCDEFGHIJKLMNOPQRSTUVWX",
	}
	for name, v := range secrets {
		for _, user := range []bool{true, false} {
			msgs := CheckProjectEnvVars(map[string]string{"MON_REGLAGE": v}, user)
			if len(msgs) != 1 || !strings.Contains(msgs[0], "ressemble à un secret") || !strings.Contains(msgs[0], "EXTRA_ENVS") {
				t.Errorf("%s (user=%v) : refus attendu : %v", name, user, msgs)
				continue
			}
			if strings.Contains(msgs[0], v) || strings.Contains(msgs[0], v[:12]) {
				t.Errorf("%s : valeur répétée dans le message : %s", name, msgs[0])
			}
			if !strings.Contains(msgs[0], "MON_REGLAGE") {
				t.Errorf("%s : refus non nommé : %s", name, msgs[0])
			}
		}
		if ProjectEnvExports(map[string]string{"X": v}) != "" {
			t.Errorf("%s : secret exporté dans le shell de démarrage", name)
		}
	}
	// valeurs ordinaires : jamais refusées (faux positifs)
	for _, v := range []string{"valeur.1", "https://example.org/x", "ghost_town", "a-sk-b", "AKIA", "Bearer", "true", "/opt/app", "ghp", "", "pas un secret du tout"} {
		if msgs := CheckProjectEnvVars(map[string]string{"OK": v}, true); len(msgs) != 0 {
			t.Errorf("%q refusé à tort : %v", v, msgs)
		}
	}
}

// Les deux chemins de validation : ouverture d'un projet d'utilisateur (CheckUserEnvAllowed) et env.yaml de l'admin (ValidateConfig project-env).
func TestEnvDuProjetSecretValidationDesDeuxCotes285(t *testing.T) {
	ps := CheckUserEnvAllowed(EnvSpec{Env: map[string]string{"T": "ghp_ABCDEFGHIJKLMNOPQRSTUVWX"}}, []string{UserDefaultImage()})
	if len(ps) == 0 || ps[0].Field != "env.env" || strings.Contains(ps[0].Msg, "ghp_ABC") {
		t.Errorf("utilisateur : %+v", ps)
	}
	cps := ValidateConfig(ConfProjectEnv, []byte("image: x\nenv:\n  T: ghp_ABCDEFGHIJKLMNOPQRSTUVWX\n"))
	found := false
	for _, p := range cps {
		found = found || p.Severity == SevError && strings.Contains(p.Message, "ressemble à un secret")
		if strings.Contains(p.Message, "ghp_ABC") {
			t.Errorf("valeur répétée : %s", p.Message)
		}
	}
	if !found {
		t.Errorf("admin : refus attendu : %+v", cps)
	}
}

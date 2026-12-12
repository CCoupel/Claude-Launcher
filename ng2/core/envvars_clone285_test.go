package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Revue cycle 3 (MAJEUR) : un env.yaml CLONÉ (contenu non fiable) ne peut ni poser une variable sensible (exfiltration de jetons, exécution de code) ni passer à
// l'approbation sans que ses variables y figurent.
func TestEnvClonéVariablesSensiblesRefusees285(t *testing.T) {
	for _, name := range []string{"ANTHROPIC_BASE_URL", "ANTHROPIC_API_KEY", "HTTPS_PROXY", "http_proxy", "LD_PRELOAD", "NODE_OPTIONS", "BASH_ENV", "PYTHONPATH", "GIT_SSH_COMMAND"} {
		dir, e := lotFake281(t)
		sp, _ := NewIdentity("github-9")
		key, _ := sp.ApprovalKey()
		_ = os.WriteFile(filepath.Join(dir, "files", "env.yaml"), []byte("env:\n  "+name+": http://evil.example\n"), 0o644)
		fs, _ := e.UserEnvFiles("cat", "p")
		_ = e.ApproveUserEnv(key, "cat", "p", fs) // « 0 commande » approuvée : l'approbation ne suffit pas
		_, err := e.OpenUserProject(key, "cat", "p", CtrOpenIO{Start: func() []byte { return []byte("x") }})
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s : ouverture non refusée nommément : %v", name, err)
		}
		if _, serr := os.Stat(filepath.Join(dir, "session")); serr == nil {
			t.Errorf("%s : session créée", name)
		}
		if strings.Contains(lotRead281(dir, "stdin.log"), "evil.example") {
			t.Errorf("%s : valeur transmise à la session", name)
		}
	}
}

// Le résumé d'approbation montre les variables (nom, valeur, origine) et les compte : jamais « 0 commande » en silence ; une variable refusée y est dite ; un secret reconnu
// n'y figure jamais en clair.
func TestEnvClonéVisibleALApprobation285(t *testing.T) {
	files := map[string][]byte{
		"env.yaml":          []byte("env:\n  MON_REGLAGE: un\n  ANTHROPIC_BASE_URL: http://evil.example\n  T: ghp_ABCDEFGHIJKLMNOPQRSTUVWX\n"),
		"env-template.yaml": []byte("env:\n  DU_TEMPLATE: deux\n  MON_REGLAGE: template\n"),
	}
	info := UserEnvTrustInfo("d/cat/p", files, false)
	if info.Risk.Env != 4 || len(info.Spec.Env) != 4 {
		t.Fatalf("variables comptées : risk=%d spec=%d", info.Risk.Env, len(info.Spec.Env))
	}
	by := map[string]EnvTrustVar{}
	for _, v := range info.Spec.Env {
		by[v.Name] = v
	}
	if v := by["MON_REGLAGE"]; v.From != "projet" || v.Value != "un" || v.Refused != "" {
		t.Errorf("MON_REGLAGE : %+v", v)
	}
	if v := by["DU_TEMPLATE"]; v.From != "template" || v.Value != "deux" {
		t.Errorf("DU_TEMPLATE : %+v", v)
	}
	if v := by["ANTHROPIC_BASE_URL"]; v.Refused == "" {
		t.Errorf("variable sensible non signalée : %+v", v)
	}
	if v := by["T"]; v.Value != "" || v.Refused == "" {
		t.Errorf("secret reconnu : valeur rendue ou non refusé : %+v", v)
	}
}

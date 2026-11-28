package desktop

import (
	"fmt"
	"strings"
	"testing"
)

// GATE LOT-3.2 (k8s KO) : backend k8s déclaré SANS kubeconfig dans le coffre → refus lisibles et exploitables, jamais « enregistrer avant de coller ».

func TestKubeconfigManquant275(t *testing.T) {
	u := ub257Start(t)
	call := func(m string, a any) map[string]any {
		t.Helper()
		_, res, e := u.call(t, "alice", m, a)
		if e != "" {
			t.Fatalf("%s : %s", m, e)
		}
		return res
	}
	kc := ub257Kube("https://93.184.216.34:6443", "", "")
	// 1. déclaration seule (kubeconfig: true), secret absent
	if r := call("configApply", map[string]any{"kind": "backends.yaml", "changes": []any{map[string]any{"op": "set", "at": []string{"backends", "k"},
		"value": map[string]any{"type": "k8s", "namespace": "ns", "pvc": "p", "kubeconfig": true}}}}); r["saved"] != true {
		t.Fatalf("déclaration : %v", r)
	}
	r := call("create", map[string]any{"backend": "k", "category": "c", "name": "n"})
	if r["ok"] != false || r["code"] != "secret_missing" || r["field"] != "backend" || !strings.Contains(fmt.Sprint(r["msg"]), "kubeconfig manquant") {
		t.Errorf("create sans kubeconfig : %v", r)
	}
	st, _ := call("backendStates", map[string]any{})["states"].(map[string]any)
	if k, _ := st["k"].(map[string]any); k == nil || k["ok"] != false || k["code"] != "secret_missing" || !strings.Contains(fmt.Sprint(k["text"]), "kubeconfig manquant") {
		t.Errorf("backendStates : %v", st)
	}
	if m, _ := call("configModel", map[string]any{"kind": "backends.yaml"})["secretsMissing"].(map[string]any); !strings.Contains(fmt.Sprint(m["k"]), "kubeconfig manquant") {
		t.Errorf("configModel.secretsMissing : %v", m)
	}
	if r := call("open", map[string]any{"path": "k/c/n"}); r["code"] != "secret_missing" {
		t.Errorf("open : %v", r)
	}
	// 2. le secret se dépose sur le backend DÉCLARÉ ; plus de refus « secret manquant »
	if r := call("backendSecretSet", map[string]any{"backend": "k", "kubeconfig": kc}); r["ok"] != true {
		t.Fatalf("dépôt du kubeconfig : %v", r)
	}
	if r := call("create", map[string]any{"backend": "k", "category": "c", "name": "n"}); r["code"] == "secret_missing" {
		t.Errorf("create encore refusé après dépôt : %v", r)
	}
	if st, _ := call("backendStates", map[string]any{})["states"].(map[string]any); st["k"] != nil {
		t.Errorf("état « manquant » persistant : %v", st)
	}
	// 3. déclaration k8s SANS kubeconfig: true : refus avec la voie à suivre (pas de cercle « enregistrer / coller »)
	r = call("configApply", map[string]any{"kind": "backends.yaml", "changes": []any{map[string]any{"op": "set", "at": []string{"backends", "k2"},
		"value": map[string]any{"type": "k8s", "namespace": "ns", "pvc": "p"}}}})
	if !strings.Contains(fmt.Sprint(r), "+ Ajouter") || !strings.Contains(fmt.Sprint(r), "kubeconfig: true") {
		t.Errorf("refus sans voie à suivre : %v", r)
	}
	// 4. dépôt sur un backend inconnu : message qui indique « + Ajouter »
	if r := call("backendSecretSet", map[string]any{"backend": "inconnu", "kubeconfig": kc}); !strings.Contains(fmt.Sprint(r["msg"]), "+ Ajouter") {
		t.Errorf("secret sur backend inconnu : %v", r)
	}
	u.scanLeaks(t)
}

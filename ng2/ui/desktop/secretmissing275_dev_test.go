package desktop

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// GATE LOT-3.2 (k8s KO) : backend k8s déclaré SANS kubeconfig dans le coffre → refus lisibles et exploitables, jamais « enregistrer avant de coller ».

func TestKubeconfigManquant275(t *testing.T) {
	u := ub257Start(t)
	// #439 : la durée venait de l'attente du compagnon de fichiers à la création (2 min par défaut, le faux kubectl ne le déclare jamais prêt), pas du réseau :
	// aucune connexion n'est ouverte vers l'adresse du kubeconfig (le refus « secret manquant » précède tout accès). Attente courte, sondage rapide.
	t.Cleanup(core.SetCompanionCreateWaitForTest(time.Second, 20*time.Millisecond))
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
	if st, _ := call("backendStates", map[string]any{})["states"].(map[string]any); st["k"] != nil { // #259 : tout backend déclaré a un état ; plus de « secret manquant »
		if k, _ := st["k"].(map[string]any); k == nil || k["code"] != nil || k["state"] != "ok" {
			t.Errorf("état « manquant » persistant : %v", st)
		}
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

// GATE : « server: https://198.168.1.220 » — message du kubeconfig (jamais tcp://), 443 par défaut, privé dit par le paramètre de l'administrateur.
func TestKubeconfigServeurRefus275(t *testing.T) {
	u := ub257Start(t)
	add := func(name, server string) map[string]any {
		_, res, e := u.call(t, "alice", "userBackendAdd", map[string]any{"backend": map[string]any{"name": name, "type": "k8s", "namespace": "ns", "pvc": "p"},
			"secrets": map[string]any{"kubeconfig": ub257Kube(server, "", "")}})
		if e != "" {
			t.Fatalf("%s : %s", name, e)
		}
		return res
	}
	if r := add("noport", "https://198.168.1.221"); r["ok"] != true { // port facultatif : 443 par défaut (décision de l'utilisateur)
		t.Errorf("sans port : %v", r)
	}
	r := add("lan", "https://192.168.1.220:6443")
	msg := fmt.Sprint(r["msg"])
	if r["ok"] != false || r["field"] != "kubeconfig" || r["code"] != "forbidden_address" || !strings.Contains(msg, "users.allowPrivateNetworks") || strings.Contains(msg, "tcp://") {
		t.Errorf("privé refusé : %v", r)
	}
	r = add("res", "https://127.0.0.1:6443")
	if msg := fmt.Sprint(r["msg"]); !strings.Contains(msg, "adresse réservée") || strings.Contains(msg, "tcp://") {
		t.Errorf("réservé : %v", r)
	}
	r = add("forme", "http://k8s.example.org:6443")
	if msg := fmt.Sprint(r["msg"]); !strings.Contains(msg, "https://hôte[:port]") || strings.Contains(msg, "tcp://") {
		t.Errorf("forme : %v", r)
	}
}

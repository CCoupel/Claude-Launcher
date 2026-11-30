package desktop

import (
	"strings"
	"testing"
)

// #285 : un utilisateur (hors R1) enregistre « pools: » dans SON backends.yaml ; chaque machine est bornée (message uniforme, adresse jamais nommée) ; « hosts »
// directement ou un pool cité par un backend k8s sont refusés.
func TestPoolsDeLUtilisateurHorsR1285(t *testing.T) {
	s := ed255Start(t)
	save := func(content string) (string, map[string]any) {
		raw, errMsg, res := ed255Do(t, s, "alice", "configSave", map[string]any{"kind": "backends.yaml", "content": content, "mtime": ""})
		if errMsg != "" {
			t.Fatalf("configSave : %s", errMsg)
		}
		return raw, res
	}
	good := "pools:\n  dev: {hosts: [93.184.216.34, 93.184.216.35], drain: [93.184.216.35]}\nbackends:\n  d:\n    type: docker\n    pool: dev\n    host: 'tcp://{}:2376'\n    tls: {enabled: true, verify: false}\n"
	if raw, res := save(good); res["saved"] != true {
		t.Fatalf("pools de l'utilisateur refusés : %s", raw)
	}
	for name, y := range map[string]string{
		"machine interdite": "pools:\n  dev: {hosts: [93.184.216.34, 169.254.169.254]}\nbackends:\n  d: {type: docker, pool: dev, host: 'tcp://{}:2376'}\n",
		"hosts direct":      "backends:\n  d: {type: docker, host: 'tcp://93.184.216.34:2376', hosts: [93.184.216.34]}\n",
		"pool k8s":          "pools:\n  dev: {hosts: [93.184.216.34]}\nbackends:\n  k: {type: k8s, namespace: n, kubeconfig: true, pool: dev}\n",
		"pool ssh":          "pools:\n  dev: {hosts: [93.184.216.34]}\nbackends:\n  s: {type: ssh, pool: dev, host: 'u@{}'}\n",
	} {
		raw, res := save(y)
		if res["saved"] == true {
			t.Errorf("%s : accepté", name)
			continue
		}
		if res["forbidden"] != nil && name != "hosts direct" && name != "pool k8s" && name != "pool ssh" {
			t.Errorf("%s : refus R1 au lieu d'un refus nommé : %s", name, raw)
		}
		if name == "machine interdite" && (strings.Contains(raw, "169.254") || !strings.Contains(raw, "adresse non autorisée")) {
			t.Errorf("machine interdite : message non uniforme ou adresse nommée : %s", raw)
		}
	}
}

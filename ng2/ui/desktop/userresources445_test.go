package desktop

import (
	"os"
	"strings"
	"testing"
)

// #445 (v8.3.0, LOT-2), test-writer — userResourcesInfo.error (contracts/user-resources.md §9) : un backends.json refusé (backend k8s sans namespace / sans pvc) ou illisible
// est dit dans le champ « error » du RÉSULTAT (la boîte « Ressources et utilisateur » l'affiche), au lieu d'un échec silencieux ou d'un défaut « aucun réglage ».
// Hypothèse signalée (handoff) : forme `result.error` = message nommé (backend + champ, ou fichier).

func TestUR445UserResourcesInfoErreurFichierRefuse(t *testing.T) {
	cas := map[string]struct{ contenu, motsCles string }{
		"k8s sans namespace": {`{"backends": {"fautif": {"type": "k8s", "pvc": "pvc-1", "kubeconfig": true}}}`, "fautif|namespace|obligatoire"},
		"k8s sans pvc":       {`{"backends": {"fautif": {"type": "k8s", "namespace": "ns", "kubeconfig": true}}}`, "fautif|pvc|obligatoire"},
		"JSON invalide":      {`{"backends": {"x": `, "backends.json"},
	}
	for nom, c := range cas {
		t.Run(nom, func(t *testing.T) {
			s := sp255Server(t)
			_, jp := aliceFiles408(t)
			if err := os.WriteFile(jp, []byte(c.contenu), 0o600); err != nil {
				t.Fatal(err)
			}
			raw, errMsg, res := ed255Do(t, s, "alice", "userResourcesInfo", map[string]any{})
			if errMsg != "" || res == nil {
				t.Fatalf("userResourcesInfo doit répondre un résultat portant « error » (pas un échec de l'appel) : %s %.300s", errMsg, raw)
			}
			msg, _ := res["error"].(string)
			if msg == "" {
				t.Fatalf("champ « error » absent ou vide : %.400s", raw)
			}
			for _, w := range strings.Split(c.motsCles, "|") {
				if !strings.Contains(msg, w) {
					t.Errorf("error sans %q : %s", w, msg)
				}
			}
		})
	}
}

// Fichier sain : pas de champ « error » (absent ou vide).
func TestUR445UserResourcesInfoSansErreurQuandSain(t *testing.T) {
	s := sp255Server(t)
	_, jp := aliceFiles408(t)
	if err := os.WriteFile(jp, []byte(`{`+bk438+`}`), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, errMsg, res := ed255Do(t, s, "alice", "userResourcesInfo", map[string]any{})
	if errMsg != "" || res == nil {
		t.Fatalf("userResourcesInfo : %s %.300s", errMsg, raw)
	}
	if e, _ := res["error"].(string); e != "" {
		t.Errorf("fichier sain : aucune erreur attendue, vu %q", e)
	}
}

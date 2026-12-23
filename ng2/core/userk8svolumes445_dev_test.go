package core

import (
	"strings"
	"testing"
)

// #445 (précision utilisateur) : « volumes » ne remplace pas « pvc » — namespace + volumes sans pvc est refusé en bloc, et le message le dit.
func TestK8sVolumesNeRemplacePasPvc445(t *testing.T) {
	sp := h445Identity(t, p445Admin, true, `{"backends": {"qualif": {"type": "k8s", "namespace": "claude-qualif", "kubeconfig": true, "volumes": {"/a": "b"}}}}`)
	_, ownErr, err := sp.LoadBackendsDetailed()
	if err != nil {
		t.Fatalf("la plateforme reste rendue : %v", err)
	}
	if ownErr == nil || !strings.Contains(ownErr.Error(), "pvc obligatoire") || !strings.Contains(ownErr.Error(), "volumes") || !strings.Contains(ownErr.Error(), "qualif") {
		t.Fatalf("refus en bloc attendu, nommant qualif, pvc et volumes : %v", ownErr)
	}
}

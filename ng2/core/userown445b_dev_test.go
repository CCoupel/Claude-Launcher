package core

import (
	"strings"
	"testing"
)

// #445 (revue LOT-2) : sur un refus en bloc, le niveau U du MÊME contenu reste lu (lecture unique) et PlatformBackend traite le fichier refusé comme « aucun backend propre ».
func TestRefusEnBlocGardeNiveauUEtPlateforme445(t *testing.T) {
	sp := h445Identity(t, p445Admin, true, `{"defaults": {"run_as": {"uid": 1234, "gid": 1234}}, "backends": {"fautif": {"type": "k8s", "namespace": "ns", "kubeconfig": true}}}`)
	_, ur, ownErr, err := sp.LoadBackendsWithRes()
	if err != nil || ownErr == nil {
		t.Fatalf("refus en bloc attendu sans erreur de chargement : own=%v err=%v", ownErr, err)
	}
	if ur == nil {
		t.Fatal("le niveau U du fichier refusé doit rester lisible (lecture unique)")
	}
	if !sp.PlatformBackend("plat-dock") || !sp.PlatformBackend("fautif") {
		t.Error("fichier propre refusé : aucun backend propre, tout backend vu vient de la plateforme")
	}
}

// La mention « volumes ne remplace pas pvc » n'apparaît que si le backend déclare volumes.
func TestMentionVolumesSeulementSiDeclares445(t *testing.T) {
	for _, c := range []struct {
		nom, be string
		veut    bool
	}{
		{"sans volumes", `"type": "k8s", "namespace": "ns", "kubeconfig": true`, false},
		{"avec volumes", `"type": "k8s", "namespace": "ns", "kubeconfig": true, "volumes": {"/a": "b"}`, true},
	} {
		sp := h445Identity(t, p445Admin, true, `{"backends": {"q": {`+c.be+`}}}`)
		for _, m := range []string{ownMsg(sp), problemsMsg(sp.ValidateBackends([]byte(`{"backends": {"q": {` + c.be + `}}}`)))} {
			if got := strings.Contains(m, "ne remplace pas pvc"); got != c.veut {
				t.Errorf("%s : mention volumes = %v, attendu %v : %s", c.nom, got, c.veut, m)
			}
		}
	}
}

func ownMsg(sp Identity) string {
	if err := sp.OwnBackendsErr(); err != nil {
		return err.Error()
	}
	return ""
}

func problemsMsg(ps []ConfigProblem) string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Message)
	}
	return strings.Join(out, " | ")
}

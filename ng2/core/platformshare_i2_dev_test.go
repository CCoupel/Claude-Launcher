package core

import (
	"strings"
	"testing"
)

func TestPlatformShareWarningI2(t *testing.T) {
	admin := []BackendConf{
		{Name: "k", Type: "k8s", Namespace: "claude", Volumes: map[string]string{"/share": "projets-admin"}},
		{Name: "d", Type: "docker", Volume: "vol-admin"},
		{Name: "u", Type: "k8s", Namespace: "chez-alice", PVC: "x", user: true}, // un backend d'utilisateur n'est pas la plateforme
	}
	for name, c := range map[string]struct {
		typ, ns, pvc, vol string
		want              string // sous-chaîne attendue ("" : aucun avertissement)
	}{
		"même PVC et namespace": {"k8s", "claude", "projets-admin", "", "PVC « projets-admin »"},
		"même namespace":        {"k8s", "claude", "autre", "", "namespace « claude »"},
		"même volume":           {"docker", "", "", "vol-admin", "volume « vol-admin »"},
		"stockage propre":       {"k8s", "mon-ns", "mon-pvc", "", ""},
		"volume propre":         {"podman", "", "", "mon-vol", ""},
		"namespace d'un user":   {"k8s", "chez-alice", "x", "", ""},
	} {
		got := platformShare(admin, c.typ, c.ns, c.pvc, c.vol)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s : %q, attendu %q", name, got, c.want)
		}
		if got != "" && (!strings.Contains(got, "run_as") || !strings.Contains(got, "responsabilité")) {
			t.Errorf("%s : message sans remède ni responsabilité : %q", name, got)
		}
	}
}

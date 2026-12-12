package core

import (
	"encoding/json"
	"testing"
)

// LOT-2 (#262) — les NetworkPolicy du chart (<release>-projects) visent des LABELS DE POD : le gabarit de pod (pas seulement le StatefulSet)
// d'un projet doit donc porter cl.launcher=ng2 et cl.user=<identité>. Contrat v8 §9, helm-values.md §v8.0.0.
// ROUGE tant que userManifest ne pose pas cl.user sur le gabarit de pod.

func netpol262Labels(t *testing.T, manifest []byte) (sts, pod map[string]string) {
	t.Helper()
	var m struct {
		Metadata struct{ Labels map[string]string } `json:"metadata"`
		Spec     struct {
			Template struct {
				Metadata struct{ Labels map[string]string } `json:"metadata"`
			} `json:"template"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(manifest, &m); err != nil {
		t.Fatal(err)
	}
	return m.Metadata.Labels, m.Spec.Template.Metadata.Labels
}

func TestNetpol262PodDeProjetPorteIdentiteEtLauncher(t *testing.T) {
	for _, id := range []string{iso316A, iso316B} {
		m, err := iso316K8s(id).userManifest("/space/PROJETS/cat/proj", EnvSpec{Image: "debian:12"})
		if err != nil {
			t.Fatal(err)
		}
		sts, pod := netpol262Labels(t, m)
		for name, l := range map[string]map[string]string{"StatefulSet": sts, "gabarit de pod": pod} {
			if l["cl.user"] != id {
				t.Errorf("%s : %s cl.user = %q, attendu %q", id, name, l["cl.user"], id)
			}
			if l["cl.launcher"] != "ng2" {
				t.Errorf("%s : %s cl.launcher = %q, attendu ng2 (cible de la NetworkPolicy)", id, name, l["cl.launcher"])
			}
		}
	}
}

func TestNetpol262IdentitesDistinctesDeuxPodsDeuxLabels(t *testing.T) {
	ma, _ := iso316K8s(iso316A).userManifest("/space/PROJETS/cat/proj", EnvSpec{Image: "debian:12"})
	mb, _ := iso316K8s(iso316B).userManifest("/space/PROJETS/cat/proj", EnvSpec{Image: "debian:12"})
	_, pa := netpol262Labels(t, ma)
	_, pb := netpol262Labels(t, mb)
	if pa["cl.user"] == "" || pa["cl.user"] == pb["cl.user"] {
		t.Errorf("deux identités, même label cl.user : %q / %q", pa["cl.user"], pb["cl.user"])
	}
}

// Un projet de l'admin (local-admin) est une identité comme une autre (v8 : règle unique) : son pod est aussi cloisonné.
func TestNetpol262IdentiteAdminCloisonneeComme(t *testing.T) {
	m, err := iso316K8s("local-admin").userManifest("/space/PROJETS/cat/proj", EnvSpec{Image: "debian:12"})
	if err != nil {
		t.Fatal(err)
	}
	_, pod := netpol262Labels(t, m)
	if pod["cl.user"] != "local-admin" {
		t.Errorf("pod de local-admin : cl.user = %q", pod["cl.user"])
	}
}

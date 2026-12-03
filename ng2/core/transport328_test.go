package core

import (
	"encoding/json"
	"strings"
	"testing"
)

// v7.1.1 LOT-4 (#328) — transport de l'environnement du projet vers le conteneur d'un utilisateur : jamais dans un argv (`ps`), ni dans l'`env:` du pod spec
// ou du StatefulSet (lisible par `kubectl get -o yaml`), ni dans un label. Contrat §5 bis : k8s par stdin, docker/podman par `--env-file` 0600 du hub.
// Canaris : un paquet, une ligne de setup et un chemin watch reconnaissables.

const (
	canaryPkg328   = "canarypkg328x"
	canarySetup328 = "CANARYSETUP328"
	canaryWatch328 = "canary328watch.txt"
)

func canaryEnv328() EnvSpec {
	return EnvSpec{Image: "debian:12", Packages: []string{canaryPkg328, "apt:" + canaryPkg328 + "2"}, Setup: []string{"echo " + canarySetup328}, Watch: []string{canaryWatch328},
		Timeouts: EnvTimeouts{"packages": 600, "setup": 1200}}
}

func TestTransport328K8sManifestHasNoEnvValues(t *testing.T) {
	e := k8sEngine281(t)
	e.B.PVC = "projets"
	m, err := e.userManifest("/space/PROJETS/toto/test", canaryEnv328())
	if err != nil {
		t.Fatal(err)
	}
	s := string(m)
	for _, c := range []string{canaryPkg328, canarySetup328, canaryWatch328} {
		if strings.Contains(s, c) {
			t.Errorf("le manifeste k8s porte %q (lisible par kubectl get -o yaml)", c)
		}
	}
	var doc struct {
		Spec struct {
			Template struct {
				Spec struct {
					Containers []struct {
						Env []struct{ Name, Value string } `json:"env"`
					} `json:"containers"`
				} `json:"spec"`
			} `json:"template"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(m, &doc); err != nil {
		t.Skipf("manifeste non JSON : %v", err)
	}
	for _, c := range doc.Spec.Template.Spec.Containers {
		for _, v := range c.Env {
			if strings.HasPrefix(v.Name, "CL_") {
				t.Errorf("variable %s dans l'env: du pod (réservée au canal stdin)", v.Name)
			}
		}
	}
}

func TestTransport328DockerArgvHasNoEnvValues(t *testing.T) {
	e := k8sEngine281(t)
	e.B.Volume = "vol328"
	args, err := e.userRunArgs("cl-test328", "/space/PROJETS/toto/test", canaryEnv328())
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(args, "\x00")
	for _, c := range []string{canaryPkg328, canarySetup328, canaryWatch328, "CL_PKGS=", "CL_SETUP=", "CL_WATCH=", "CL_TIMEOUT"} {
		if strings.Contains(all, c) {
			t.Errorf("l'argv de docker create porte %q (visible par ps)", c)
		}
	}
	for i, a := range args {
		if (a == "-e" || a == "--env") && i+1 < len(args) && strings.HasPrefix(args[i+1], "CL_") {
			t.Errorf("-e %s dans l'argv", args[i+1])
		}
	}
}

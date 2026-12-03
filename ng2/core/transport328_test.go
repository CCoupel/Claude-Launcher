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
	for _, c := range []string{canaryPkg328, canarySetup328, canaryWatch328} {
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

// Vrai contrat du canal (§5 bis, tel que livré) : les VALEURS ne voyagent que par le stdin d'un exec sous l'uid, vers <marqueurs>/env, lu sans exécution.
// Le texte de l'exec (argv) et le script de démarrage ne portent aucune valeur ; le fichier porte les variables, une par ligne.
func TestTransport328EnvFileCarriesValuesOnlyThere(t *testing.T) {
	env := canaryEnv328()
	file, err := userEnvFile(env)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"CL_PKGS=" + canaryPkg328 + " apt:" + canaryPkg328 + "2\n", "CL_TIMEOUT_PACKAGES=600\n", "CL_TIMEOUT_SETUP=1200\n", "CL_TIMEOUT_SETUP_COMMAND=300\n", "CL_WATCH=" + canaryWatch328 + "\n", "CL_ENV_FP=" + UserEnvFingerprint(env) + "\n"} {
		if !strings.Contains(file, want) {
			t.Errorf("fichier d'environnement sans %q :\n%s", want, file)
		}
	}
	if strings.Contains(file, canarySetup328) { // CL_SETUP est en base64, jamais en clair
		t.Errorf("setup en clair dans le fichier :\n%s", file)
	}
	for _, l := range strings.Split(strings.TrimRight(file, "\n"), "\n") {
		if !strings.HasPrefix(l, "CL_") || strings.Count(l, "=") < 1 {
			t.Errorf("ligne mal formée (une variable CL_ par ligne, jamais du shell) : %q", l)
		}
	}
	for name, s := range map[string]string{"dépôt (argv de l'exec)": userEnvDeposit, "script de démarrage": UserBootstrapScript(1000, 1000)} {
		for _, c := range []string{canaryPkg328, canarySetup328, canaryWatch328} {
			if strings.Contains(s, c) {
				t.Errorf("%s porte la valeur %q", name, c)
			}
		}
	}
}

// Bornes du canal : setup ≤ 32 Kio avant encodage, chemins watch sans caractère de contrôle ni « : » (séparateur).
func TestTransport328EnvFileRefusals(t *testing.T) {
	if _, err := userEnvFile(EnvSpec{Setup: []string{strings.Repeat("a", 32<<10+1)}}); err == nil {
		t.Error("setup de plus de 32 Kio accepté")
	}
	if _, err := userEnvFile(EnvSpec{Setup: []string{strings.Repeat("a", 32<<10-1)}}); err != nil {
		t.Errorf("setup de 32 Kio refusé : %v", err)
	}
	for _, w := range []string{"a:b", "a\nb"} {
		if _, err := userEnvFile(EnvSpec{Watch: []string{w}}); err == nil {
			t.Errorf("watch %q accepté", w)
		}
	}
	if _, err := userEnvFile(EnvSpec{Packages: []string{"a b"}}); err == nil {
		t.Error("paquet à espace accepté en défense en profondeur")
	}
}

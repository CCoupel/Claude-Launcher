package desktop

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

// #328 (LOT-4) : format unique des paquets et délais du démarrage — le settings.js RÉEL est exécuté par node.
func TestClientPaquetsEtDelais328(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "packages_timeouts328.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

// #328 : défauts et bornes affichés par l'UI = ceux du backend (core.EnvTimeouts, source de vérité).
func TestClientDelaisAlignesSurBackend328(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "packages_timeouts328.js"), filepath.Join(wd, "frontend", "settings.js"), "fields").Output()
	if err != nil {
		t.Fatalf("simulation : %v", err)
	}
	var fields []struct {
		Key           string
		Def, Min, Max int
	}
	i := len(out) - 1
	for i > 0 && out[i-1] != '\n' {
		i--
	}
	if err := json.Unmarshal(out[i:], &fields); err != nil || len(fields) != 3 {
		t.Fatalf("champs illisibles : %v %q", err, out)
	}
	for _, f := range fields {
		if got := (core.EnvTimeouts{}).Effective(f.Key); got != f.Def {
			t.Errorf("%s : défaut UI %d, backend %d", f.Key, f.Def, got)
		}
		base := core.EnvTimeouts{}
		if f.Key == "setup" {
			base["setup_command"] = 10 // l'ordre setup ≥ setup_command ne doit pas masquer la borne
		} else if f.Key == "setup_command" {
			base["setup"] = 3600
		}
		with := func(v int) error {
			m := core.EnvTimeouts{}
			for k, x := range base {
				m[k] = x
			}
			m[f.Key] = v
			return m.Validate()
		}
		if with(f.Min) != nil || with(f.Max) != nil || with(f.Min-1) == nil || with(f.Max+1) == nil {
			t.Errorf("%s : bornes UI %d–%d différentes du backend", f.Key, f.Min, f.Max)
		}
	}
}

// #328 (cosmétique) : « Rafraîchir (F5) » en permanence dans l'en-tête de la carte projet ; l'ancien libellé « démarrer et rafraîchir » a disparu.
func TestClientBoutonRafraichir328(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("frontend", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if strings.Contains(s, "démarrer et rafraîchir") {
		t.Error("ancien libellé « démarrer et rafraîchir » encore présent")
	}
	if !strings.Contains(s, "rf.title = 'Rafraîchir (F5) — démarre le projet s\\'il est arrêté'") || !strings.Contains(s, "pk.firstChild.append(rf, mb)") {
		t.Error("bouton Rafraîchir permanent absent de l'en-tête de la carte Projet")
	}
}

// #342 : « Réglages du projet… » seul ouvre la page de config du projet ; plus d'entrées « Environnement du conteneur… » ni « Couleur… » dans le menu contextuel.
func TestClientMenuProjetSansDoublons342(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("frontend", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, bad := range []string{"it('Environnement du conteneur…'", "it('Couleur…'"} {
		if strings.Contains(s, bad) {
			t.Errorf("entrée de menu supprimée encore présente : %s", bad)
		}
	}
	if !strings.Contains(s, "it('⚙ Réglages du projet…'") {
		t.Error("« Réglages du projet… » absent du menu")
	}
}

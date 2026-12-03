package desktop

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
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

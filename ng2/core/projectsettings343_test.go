package core

import (
	"strings"
	"testing"
)

// #343 : le champ « Backend préféré » n'est plus affiché, mais la clé `prefer` de l'env.yaml reste LUE (ReadEnvModel → env.prefer, que le frontend garde dans son brouillon)
// et CONSERVÉE par un enregistrement qui ne touche qu'une autre clé (aucune perte).
func TestEnvPreferLueEtConservee343(t *testing.T) {
	src := []byte("image: debian:12\nprefer: srv1\npackages: [tree]\n")
	m, err := ReadEnvModel(src)
	if err != nil || m.Prefer != "srv1" {
		t.Fatalf("prefer non lu : %q (%v)", m.Prefer, err)
	}
	out, err := ApplyConfigChanges(ConfProjectEnv, src, []ConfigChange{{Op: "set", At: []string{"packages"}, Value: []any{"vim"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"prefer": "srv1"`) || !strings.Contains(string(out), "vim") {
		t.Errorf("prefer perdu ou changement absent :\n%s", out)
	}
}

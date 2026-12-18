package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Sans backends.json, aucun moteur n'est deviné dans le PATH : un « podman » présent mais non déclaré ne devient JAMAIS un backend (ni sondage, ni alerte « injoignable »).
func TestV821AucunMoteurDevineSansBackendsDeclares(t *testing.T) {
	unixOnly(t)
	withHome(t)
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	bin := t.TempDir()
	for _, n := range []string{"podman", "docker"} {
		if err := os.WriteFile(filepath.Join(bin, n), []byte("#!/bin/sh\necho 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	bs, err := LoadBackends()
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bs {
		if b.Type == "podman" || b.Type == "docker" {
			t.Errorf("backend %q (%s) deviné sans être déclaré", b.Name, b.Type)
		}
	}
	if len(CtrBackends()) != 0 {
		t.Errorf("backends conteneur sans déclaration : %v", CtrBackends())
	}
}

// Registre des types : chacun est accepté par la validation, un type inconnu est refusé en listant le registre.
func TestV821BackendTypesRegistreEtValidation(t *testing.T) {
	ex := map[string]string{
		"host": "  host:\n    type: host\n", "podman": "  p:\n    type: podman\n", "docker": "  d:\n    type: docker\n",
		"ssh": "  s:\n    type: ssh\n    host: h\n", "k8s": "  k:\n    type: k8s\n    namespace: ns\n",
	}
	for _, typ := range BackendTypes {
		y, ok := ex[typ]
		if !ok {
			t.Fatalf("type %q sans exemple : à ajouter", typ)
		}
		if _, err := loadBackendsData([]byte("backends:\n"+y), nil); err != nil {
			t.Errorf("type %q refusé par la validation : %v", typ, err)
		}
	}
	_, err := loadBackendsData([]byte("backends:\n  x:\n    type: inconnu\n"), nil)
	if err == nil || !strings.Contains(err.Error(), strings.Join(BackendTypes, ", ")) {
		t.Errorf("type inconnu : %v", err)
	}
}

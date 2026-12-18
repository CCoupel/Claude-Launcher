package core

import (
	"os"
	"path/filepath"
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

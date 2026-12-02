package core

import (
	"os"
	"path/filepath"
	"testing"
)

// Garde d'isolation : un chemin sous le dossier temporaire dont les dossiers ont été effacés (bac à sable vidé pendant qu'un écrivain tardif écrit) reste « sous le temporaire » ;
// un chemin hors du temporaire est toujours refusé.
func TestUnderTempAfterDirectoriesRemoved(t *testing.T) {
	d, err := os.MkdirTemp("", "cl-sbx-gone-")
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(d, "cl_config_dir", "config.conf.bak")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if !underTemp(p) {
		t.Error("chemin existant sous le temporaire refusé")
	}
	_ = os.RemoveAll(d)
	if !underTemp(p) {
		t.Error("chemin sous le temporaire, dossiers effacés : refusé à tort")
	}
	home, _ := os.UserHomeDir()
	if home != "" && underTemp(filepath.Join(home, "inexistant-cl", "config.conf")) && !underTemp(os.TempDir()+"/x") {
		t.Error("garde incohérente")
	}
	if outside := filepath.Join(filepath.VolumeName(os.TempDir())+string(filepath.Separator), "cl-hors-temp-xyz", "f"); underTemp(outside) && filepath.Dir(os.TempDir()) != filepath.Dir(outside) {
		t.Errorf("chemin hors du temporaire accepté : %s", outside)
	}
}

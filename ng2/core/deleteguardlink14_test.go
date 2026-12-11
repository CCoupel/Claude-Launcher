package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// La garde de suppression contrôle les liens SOUS la racine d'identité, jamais sur son ascendant : profil sous une jonction, nom court 8.3, dossier redirigé (Windows), /home monté en lien (Unix).
func TestGardeSuppressionLiensSousLaRacineSeulement14(t *testing.T) {
	real := t.TempDir()
	if r, err := filepath.EvalSymlinks(real); err == nil {
		real = r
	}
	proj := filepath.Join(real, "data", "local-admin", "PROJETS", "TEST", "alpha")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "profil")
	if err := os.Symlink(filepath.Join(real, "data"), alias); err != nil {
		t.Skipf("liens symboliques indisponibles : %v", err)
	}
	// ascendant de la racine = lien : légitime
	root := filepath.Join(alias, "local-admin", "PROJETS")
	dir := filepath.Join(root, "TEST", "alpha")
	guard := func(d string) error {
		return GuardDeleteDirDepth(context.Background(), LocalDeleteFS{}, d, []string{root}, nil, 2)
	}
	if err := guard(dir); err != nil {
		t.Errorf("ascendant de la racine en lien : refusé : %v", err)
	}
	if err := (LocalDeleteFS{}).RemoveAll(context.Background(), filepath.Join(root, "TEST", "alpha")); err != nil {
		t.Errorf("RemoveAll sous un ascendant en lien : refusé : %v", err)
	}
	if _, err := os.Stat(proj); !os.IsNotExist(err) {
		t.Errorf("projet non supprimé : %v", err)
	}
	// lien DANS la catégorie ou le projet : refusé, rien n'est supprimé
	out := t.TempDir()
	_ = os.WriteFile(filepath.Join(out, "secret"), []byte("x"), 0o600)
	cat := filepath.Join(real, "data", "local-admin", "PROJETS", "LNK")
	if err := os.MkdirAll(filepath.Join(real, "data", "local-admin", "PROJETS"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, cat); err != nil { // catégorie = lien
		t.Skipf("liens symboliques indisponibles : %v", err)
	}
	if err := os.MkdirAll(filepath.Join(out, "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	d2 := filepath.Join(root, "LNK", "p")
	if err := guard(d2); err == nil {
		t.Error("catégorie en lien : garde acceptée")
	}
	if err := (LocalDeleteFS{}).RemoveAll(context.Background(), d2); err == nil {
		t.Error("catégorie en lien : RemoveAll accepté")
	}
	if _, err := os.Stat(filepath.Join(out, "p")); err != nil {
		t.Errorf("la cible du lien a été supprimée : %v", err)
	}
	pl := filepath.Join(real, "data", "local-admin", "PROJETS", "TEST", "lien")
	if err := os.MkdirAll(filepath.Dir(pl), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, pl); err != nil {
		t.Skip(err)
	}
	if err := guard(filepath.Join(root, "TEST", "lien")); err == nil {
		t.Error("projet en lien : garde acceptée")
	}
	if err := (LocalDeleteFS{}).RemoveAll(context.Background(), filepath.Join(root, "TEST", "lien")); err == nil {
		t.Error("projet en lien : RemoveAll accepté")
	}
}

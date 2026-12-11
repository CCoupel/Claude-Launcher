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

// Lien INTERNE au projet : RemoveAll supprime le lien avec le projet, jamais sa cible.
func TestSuppressionNeSuitPasUnLienInterne14(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "TEST", "alpha")
	out := t.TempDir()
	_ = os.WriteFile(filepath.Join(out, "secret"), []byte("x"), 0o600)
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, filepath.Join(proj, "ext")); err != nil {
		t.Skipf("liens symboliques indisponibles : %v", err)
	}
	if err := (LocalDeleteFS{}).RemoveAll(context.Background(), proj); err != nil {
		t.Fatalf("RemoveAll : %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "secret")); err != nil {
		t.Errorf("la cible du lien interne a été supprimée : %v", err)
	}
}

// Racine d'identité = lien : acceptée (résolue une fois ; indiscernable d'une jonction ou d'un profil redirigé légitime — contrat v8 §5.3) ; le chemin compagnon (projectDir) est inchangé.
func TestRacineEnLienAccepteeEtCompagnonInchange14(t *testing.T) {
	real := t.TempDir()
	if err := os.MkdirAll(filepath.Join(real, "PROJETS", "TEST", "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "id")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("liens symboliques indisponibles : %v", err)
	}
	root := filepath.Join(link, "PROJETS")
	if err := GuardDeleteDirDepth(context.Background(), LocalDeleteFS{}, filepath.Join(root, "TEST", "alpha"), []string{root}, nil, 2); err != nil {
		t.Errorf("racine en lien refusée : %v", err)
	}
	lf := NewLocalFiles(link).(localFiles)
	if _, ok, err := lf.projectDir("TEST", "alpha"); err != nil || !ok {
		t.Errorf("compagnon : projectDir sous une racine en lien : ok=%v err=%v", ok, err)
	}
}

// noRootFS : système de fichiers qui ne résout pas hors du projet (comme le compagnon) : la racine n'est pas résolvable.
type noRootFS struct {
	LocalDeleteFS
	root string
}

func (f noRootFS) Realpath(ctx context.Context, p string) (string, error) {
	if p == f.root {
		return "", os.ErrPermission
	}
	return f.LocalDeleteFS.Realpath(ctx, p)
}

// Racine non résolvable (compagnon) : repli STRICT sur la racine telle quelle — le projet normal est accepté (suppression non régressée), un lien dans la catégorie refusé.
func TestGardeRacineNonResolvableRepliStrict14(t *testing.T) {
	base := t.TempDir()
	if r, err := filepath.EvalSymlinks(base); err == nil {
		base = r
	}
	root := filepath.Join(base, "PROJETS")
	proj := filepath.Join(root, "TEST", "alpha")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	fs := noRootFS{root: root}
	if err := GuardDeleteDirDepth(context.Background(), fs, proj, []string{root}, nil, 2); err != nil {
		t.Errorf("racine non résolvable : projet normal refusé : %v", err)
	}
	out := t.TempDir()
	_ = os.MkdirAll(filepath.Join(out, "p"), 0o755)
	if err := os.Symlink(out, filepath.Join(root, "LNK")); err != nil {
		t.Skip(err)
	}
	if err := GuardDeleteDirDepth(context.Background(), fs, filepath.Join(root, "LNK", "p"), []string{root}, nil, 2); err == nil {
		t.Error("catégorie en lien acceptée")
	}
}

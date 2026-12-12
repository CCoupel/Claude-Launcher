package core

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// #296 — arborescence par identité : <stockage>/<identité>/PROJETS/<catégorie>/<projet> et <stockage>/<identité>/.claude.

func TestIdentityValide(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"github-1", "github-12345", "local-admin", "local-cyril", "local-a-b"} {
		if !ValidIdentity(ok) {
			t.Errorf("%q devrait être admise", ok)
		}
	}
	for _, bad := range []string{"", "_admin", "admin", "github-0", "github-01", "github-", "local-", "local-Admin", "local--x", "github-1/..", "../github-1", "github-1\n", "x-1"} {
		if ValidIdentity(bad) {
			t.Errorf("%q devrait être refusée", bad)
		}
	}
}

func TestIdentitySousChemins(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		got  func() (string, error)
		want string
	}{
		"identité": {func() (string, error) { return IdentitySub("github-9") }, "github-9"},
		"projets":  {func() (string, error) { return ProjectsSub("github-9") }, "github-9/PROJETS"},
		"projet":   {func() (string, error) { return ProjectSub("local-admin", "cat", "p.1") }, "local-admin/PROJETS/cat/p.1"},
		"claude":   {func() (string, error) { return ClaudeSub("github-9") }, "github-9/.claude"},
	} {
		if got, err := c.got(); err != nil || got != c.want {
			t.Errorf("%s : %q, %v (attendu %q)", name, got, err, c.want)
		}
	}
	for _, bad := range [][2]string{{"..", "p"}, {"c", ".."}, {"a/b", "p"}, {"c", "p/q"}, {"", "p"}, {"c", ""}, {"-c", "p"}} {
		if _, err := ProjectSub("github-9", bad[0], bad[1]); err == nil {
			t.Errorf("ProjectSub(%q, %q) : refus attendu", bad[0], bad[1])
		}
	}
	if _, err := ProjectSub("_admin", "c", "p"); err == nil {
		t.Error("_admin n'est plus une identité")
	}
	if _, err := ClaudeSub("github-9/../github-8"); err == nil {
		t.Error("identité avec séparateur refusée")
	}
}

func TestIdentityDirsHote(t *testing.T) {
	root := filepath.Join(t.TempDir(), "stock") // absolu sur tout OS (« \stock » ne l'est pas sous Windows)
	if d, err := IdentityDir(root, "github-9"); err != nil || d != filepath.Join(root, "github-9") {
		t.Errorf("IdentityDir : %q %v", d, err)
	}
	if d, err := IdentityProjectDir(root, "github-9", "c", "p"); err != nil || d != filepath.Join(root, "github-9", "PROJETS", "c", "p") {
		t.Errorf("IdentityProjectDir : %q %v", d, err)
	}
	if d, err := IdentityClaudeDir(root, "github-9"); err != nil || d != filepath.Join(root, "github-9", ".claude") {
		t.Errorf("IdentityClaudeDir : %q %v", d, err)
	}
	if _, err := IdentityDir("relatif", "github-9"); err == nil {
		t.Error("stockage relatif refusé")
	}
	if _, err := IdentityDir(root, "x"); err == nil {
		t.Error("identité invalide refusée")
	}
}

func TestUserRunArgsSousCheminsParIdentite(t *testing.T) {
	e := Engine{rcBackend(t)}
	args, err := e.userRunArgs("cl-x", "/space/PROJETS/cat/proj", EnvSpec{Image: "debian:12"})
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Join(args, " ")
	for _, want := range []string{
		"--mount=type=volume,src=vol,dst=/space/PROJETS/cat/proj,volume-subpath=github-9/PROJETS/cat/proj",
		"--mount=type=volume,src=vol,dst=/space/.claude,volume-subpath=github-9/.claude",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("montage attendu %q :\n%s", want, s)
		}
	}
	if strings.Contains(s, "dst=/space ") || strings.Contains(s, "dst=/space,") {
		t.Errorf("le volume entier ne doit jamais être monté :\n%s", s)
	}
	e.B.Type = "podman"
	args, _ = e.userRunArgs("cl-x", "/space/PROJETS/cat/proj", EnvSpec{Image: "debian:12"})
	if s = strings.Join(args, " "); !strings.Contains(s, ",subpath=github-9/PROJETS/cat/proj") || strings.Contains(s, "volume-subpath") {
		t.Errorf("podman : option subpath attendue :\n%s", s)
	}
}

func TestUserManifestSubPathParIdentite(t *testing.T) {
	e := iso316K8s("github-9")
	raw, err := e.userManifest("/space/PROJETS/cat/proj", EnvSpec{Image: "debian:12"})
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		t.Fatal("manifeste non JSON")
	}
	for _, want := range []string{`"subPath":"github-9/PROJETS/cat/proj"`, `"subPath":"github-9/.claude"`} {
		if !strings.Contains(s, want) {
			t.Errorf("manifeste : %s manquant", want)
		}
	}
	if strings.Contains(s, `"subPath":"PROJETS/`) || strings.Contains(s, `"subPath":".claude"`) {
		t.Error("sous-chemin sans identité (ancien format)")
	}
}

func TestIdentityDirsScriptEtArgv(t *testing.T) {
	e := Engine{rcBackend(t)}
	argv, err := e.identityDirsArgv("debian:12", "cat", "proj")
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Join(argv, " ")
	if !strings.Contains(s, "--network none") || !strings.Contains(s, "dst=/space") || !strings.HasSuffix(s, "github-9 cat proj 2000 2000") {
		t.Errorf("argv inattendu : %s", s)
	}
	if _, err := e.identityDirsArgv("debian:12", "..", "proj"); err == nil {
		t.Error("catégorie piégée refusée")
	}
	e.B.uid = "_admin"
	if _, err := e.identityDirsArgv("debian:12", "", ""); err == nil {
		t.Error("identité invalide refusée")
	}
}

// Exécution réelle du script de préparation (sh, sur un dossier de test à la place de /space).
func runIdentityDirsScript(t *testing.T, root string, args ...string) (string, error) {
	t.Helper()
	unixOnly(t)
	script := strings.Replace(identityDirsScript, "cd /space", "cd "+root, 1)
	out, err := exec.Command("sh", append([]string{"-c", script, "sh"}, args...)...).CombinedOutput()
	return string(out), err
}

func TestIdentityDirsScriptCreeLesDossiers(t *testing.T) {
	root := t.TempDir()
	if out, err := runIdentityDirsScript(t, root, "github-9", "cat", "proj", "2000", "2000"); err != nil {
		t.Fatalf("%v : %s", err, out)
	}
	for _, d := range []string{"github-9/PROJETS/cat/proj", "github-9/.claude"} {
		if st, err := os.Stat(filepath.Join(root, d)); err != nil || !st.IsDir() {
			t.Errorf("%s non créé : %v", d, err)
		}
	}
	if out, err := runIdentityDirsScript(t, root, "github-9", "", "", "2000", "2000"); err != nil { // idempotent, compagnon : sans projet
		t.Fatalf("seconde passe : %v : %s", err, out)
	}
}

func TestIdentityDirsScriptRefuseLesLiens(t *testing.T) {
	for _, link := range []string{"github-9", "github-9/PROJETS", "github-9/PROJETS/cat", "github-9/.claude", "github-9/PROJETS/cat/proj"} {
		root, ailleurs := t.TempDir(), t.TempDir()
		_ = os.MkdirAll(filepath.Join(root, "github-9", "PROJETS", "cat"), 0o755)
		_ = os.MkdirAll(filepath.Join(root, "github-9", ".claude"), 0o755)
		p := filepath.Join(root, link)
		_ = os.RemoveAll(p)
		if err := os.Symlink(ailleurs, p); err != nil {
			t.Fatal(err)
		}
		out, err := runIdentityDirsScript(t, root, "github-9", "cat", "proj", "2000", "2000")
		if err == nil || !strings.Contains(out, "lien symbolique refusé") {
			t.Errorf("lien %s : refus attendu, vu %v %q", link, err, out)
		}
		if es, _ := os.ReadDir(ailleurs); len(es) != 0 {
			t.Errorf("lien %s : écriture à travers le lien (%d entrées)", link, len(es))
		}
	}
}

// Le contexte de l'appelant est transmis (annulation) : un contexte déjà annulé n'exécute rien.
func TestEnsureIdentityDirsContexte(t *testing.T) {
	e := Engine{rcBackend(t)}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := e.ensureIdentityDirs(ctx, "debian:12", "cat", "p"); err == nil {
		t.Error("contexte annulé : erreur attendue")
	}
}

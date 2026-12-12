package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Audit conformité A1 (rm -rf d'un dossier préexistant) et A2 (écriture à travers un lien symbolique).

func TestEcritureSansLien275(t *testing.T) {
	unixOnly(t)
	root := t.TempDir()
	proj := filepath.Join(root, "p")
	_ = os.MkdirAll(proj, 0o755)
	secret := filepath.Join(root, "credentials.json")
	_ = os.WriteFile(secret, []byte("SECRET"), 0o600)
	run := func(path, content string) (int, string) {
		c := exec.Command("sh", "-c", userWriteScript, "sh", "1000", path)
		c.Stdin = strings.NewReader(content)
		out, err := c.CombinedOutput()
		code := 0
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		}
		return code, string(out)
	}
	// 1. écriture normale (atomique : aucun temporaire ne reste)
	if code, out := run(filepath.Join(proj, "env.yaml"), "image: x\n"); code != 0 {
		t.Fatalf("écriture : %d %s", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(proj, "env.yaml")); string(b) != "image: x\n" {
		t.Errorf("contenu : %q", b)
	}
	if ents, _ := os.ReadDir(proj); len(ents) != 1 {
		t.Errorf("temporaire laissé : %v", ents)
	}
	// 2. la cible est un lien vers un autre fichier de l'utilisateur : refus, cible intacte
	link := filepath.Join(proj, "trust.json")
	_ = os.Symlink(secret, link)
	if code, _ := run(link, "ECRASE"); code != 5 {
		t.Errorf("lien cible : code %d (5 attendu)", code)
	}
	if b, _ := os.ReadFile(secret); string(b) != "SECRET" {
		t.Errorf("fichier derrière le lien écrasé : %q", b)
	}
	// 3. un composant du dossier est un lien : refus
	_ = os.Symlink(root, filepath.Join(root, "viaLien"))
	if code, _ := run(filepath.Join(root, "viaLien", "p", "env.yaml"), "X"); code != 4 {
		t.Errorf("dossier par un lien : code %d (4 attendu)", code)
	}
	// 4. la cible est un dossier : refus
	_ = os.MkdirAll(filepath.Join(proj, "dossier"), 0o755)
	if code, _ := run(filepath.Join(proj, "dossier"), "X"); code != 5 {
		t.Errorf("cible dossier : code %d (5 attendu)", code)
	}
	// 5. taille bornée
	c := exec.Command("sh", "-c", userWriteScript, "sh", "4", filepath.Join(proj, "gros"))
	c.Stdin = strings.NewReader("0123456789")
	_ = c.Run()
	if b, _ := os.ReadFile(filepath.Join(proj, "gros")); len(b) > 4 {
		t.Errorf("fichier de %d octets (4 au plus)", len(b))
	}
}

func a1Fake(t *testing.T) (dir string, e Engine) {
	t.Helper()
	unixOnly(t)
	dir = t.TempDir()
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
echo "$*" >> "` + dir + `/calls.log"
` + compReadyDocker + `case "$1" in
  ps) : ;;
  inspect) echo github-9 ;;
  exec)
    case "$*" in
      *"test -d"*) [ -f "` + dir + `/mesure-en-erreur" ] && exit 2; [ -f "` + dir + `/mesure-kubectl-1" ] && exit 1; [ -f "` + dir + `/preexiste" ] && echo present || echo absent ;;
      *"git "*) exit 1 ;;
      *) : ;;
    esac ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir, Engine{rcBackend(t)}
}

func TestEchecDeCreationNeDetruitPasUnDossierExistant275(t *testing.T) {
	for name, pre := range map[string]bool{"dossier préexistant": true, "dossier créé par l'appel": false} {
		dir, e := a1Fake(t)
		if pre {
			_ = os.WriteFile(filepath.Join(dir, "preexiste"), nil, 0o644)
		}
		sp, _ := NewIdentity("github-9")
		err := sp.CreateProjectFull(context.Background(), e, "cat", "p", CreateOpts{Source: "git", URL: "https://github.com/a/b.git"})
		if err == nil {
			t.Fatalf("%s : clone en échec accepté", name)
		}
		b, _ := os.ReadFile(filepath.Join(dir, "calls.log"))
		rmDir := strings.Contains(string(b), "find . -xdev -mindepth 1 -delete") // suppression du dossier par le COMPAGNON (jamais « rm -rf » dans le conteneur du projet)
		if pre && rmDir {
			t.Errorf("%s : « rm -rf » lancé sur le dossier de l'utilisateur :\\n%s", name, b)
		}
		if !pre && !rmDir {
			t.Errorf("%s : dossier créé par l'appel non retiré :\\n%s", name, b)
		}
		if !strings.Contains(string(b), "rm -f cl-") { // l'objet créé par l'appel est toujours retiré
			t.Errorf("%s : objet non retiré :\\n%s", name, b)
		}
	}
}

// Revue : le délai EFFECTIF du clone est celui de la création asynchrone (30 min), pas celui de l'installation de claude (5 min) ; il est borné par le seam.
func TestDelaiDuClone275(t *testing.T) {
	if userCloneTimeout != 30*time.Minute {
		t.Errorf("délai du clone : %v (30 min attendues)", userCloneTimeout)
	}
	if userLongTimeout >= userCloneTimeout {
		t.Errorf("le clone (%v) doit durer plus que l'installation (%v)", userCloneTimeout, userLongTimeout)
	}
	dir, e := a1Fake(t)
	_ = dir
	old := userCloneTimeout
	userCloneTimeout = 300 * time.Millisecond
	defer func() { userCloneTimeout = old }()
	sp, _ := NewIdentity("github-9")
	t0 := time.Now()
	if err := sp.CreateProjectFull(context.Background(), e, "cat", "lent", CreateOpts{Source: "git", URL: "https://github.com/a/b.git"}); err == nil {
		t.Error("clone en échec accepté")
	}
	if d := time.Since(t0); d > 10*time.Second {
		t.Errorf("clone non borné par userCloneTimeout : %v", d)
	}
}

func TestImageParDefautListeVide275(t *testing.T) {
	sp := imgSpace(t, "")
	if got := sp.UserDefaultImageOf(); got != UserDefaultImage() {
		t.Errorf("sans fichier : %q", got)
	}
	var admin Identity = AdminIdentity()
	if got := admin.UserDefaultImageOf(); got == "" {
		t.Error("espace admin : image vide")
	}
}

// R-a : la mesure « le dossier existait-il ? » en erreur — autre code, ou code 1 comme un kubectl exec en échec — = préexistant : jamais effacé.
func TestMesureEnErreurNeSupprimeRien275(t *testing.T) {
	for _, marque := range []string{"mesure-en-erreur", "mesure-kubectl-1"} {
		dir, e := a1Fake(t)
		_ = os.WriteFile(filepath.Join(dir, marque), nil, 0o644)
		sp, _ := NewIdentity("github-9")
		if err := sp.CreateProjectFull(context.Background(), e, "cat", "p", CreateOpts{Source: "git", URL: "https://github.com/a/b.git"}); err == nil {
			t.Fatalf("%s : clone en échec accepté", marque)
		}
		b, _ := os.ReadFile(filepath.Join(dir, "calls.log"))
		if strings.Contains(string(b), "rm -rf") {
			t.Errorf("%s : rm -rf malgré une mesure en erreur :\n%s", marque, b)
		}
	}
}

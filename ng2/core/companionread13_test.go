//go:build read298

package core

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// LOT-1.3 (#298) — lecture d'un projet par l'adaptateur COMPAGNON (ReadDir, ReadCard, ReadTeammates, ListProjects), mêmes cas que specs/read13 (adaptateur local).
// TAG `read298` : l'API n'est pas encore dans core ; dev-backend RETIRE la ligne « //go:build read298 » en livrant (une ligne), et les tests tournent alors dans `go test ./...`.
// Faux docker en mode subpaths (cf13Start).

func cf13Write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCompagnonRead13ReadDir(t *testing.T) {
	f := cf13Start(t)
	cf13Write(t, filepath.Join(f.proj, "src", "a.go"), "package a\n")
	_ = os.Symlink(filepath.Join(f.d, "space", cf13Other), filepath.Join(f.proj, "lien"))
	es, err := f.pf.ReadDir(f.ctx, "cat", "proj", "")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range es {
		got = append(got, fmt.Sprintf("%s:%v", e.Name, e.Dir))
	}
	if want := []string{"env.yaml:false", "src:true"}; !reflect.DeepEqual(got, want) {
		t.Errorf("entrées = %v, attendu %v (tri, liens omis)", got, want)
	}
	if _, err := f.pf.ReadDir(f.ctx, "cat", "proj", "absent"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("dossier absent : %v", err)
	}
	for i := 0; i < 2100; i++ {
		cf13Write(t, filepath.Join(f.proj, "many", fmt.Sprintf("f%04d", i)), "")
	}
	if es, err := f.pf.ReadDir(f.ctx, "cat", "proj", "many"); err != nil || len(es) > 2000 {
		t.Errorf("plafond : %d entrées, %v", len(es), err)
	}
}

func TestCompagnonRead13RefusDeLecture(t *testing.T) {
	f := cf13Start(t)
	_ = os.Symlink(filepath.Join(f.d, "space", cf13Other), filepath.Join(f.proj, "lien-dossier"))
	for name, c := range map[string][3]string{
		"traversée":           {"cat", "proj", "../proj2"},
		"lien de dossier":     {"cat", "proj", "lien-dossier/PROJETS/cat/proj"},
		"catégorie ..":        {"..", "proj", ""},
		"hors PROJETS":        {"..", ".claude", ""},
		"catégorie imbriquée": {"cat/proj", "x", ""},
		"autre identité":      {"../../" + cf13Other + "/PROJETS/cat", "proj", ""},
	} {
		es, err := f.pf.ReadDir(f.ctx, c[0], c[1], c[2])
		if err == nil || errors.Is(err, ErrFilesNotWired) {
			t.Errorf("%s : ReadDir non refusé par une garde (%v, %v)", name, es, err)
		}
		if _, err := f.pf.ReadCard(f.ctx, c[0], c[1]); err == nil && c[2] == "" {
			t.Errorf("%s : ReadCard accepté", name)
		}
		if _, err := f.pf.ReadTeammates(f.ctx, c[0], c[1]); err == nil && c[2] == "" {
			t.Errorf("%s : ReadTeammates accepté", name)
		}
	}
}

func TestCompagnonRead13ListProjects(t *testing.T) {
	f := cf13Start(t)
	root := filepath.Join(f.d, "space", ccUID, "PROJETS")
	cf13Write(t, filepath.Join(root, "cat", "b", "x"), "")
	cf13Write(t, filepath.Join(root, "aaa", "z", "x"), "")
	cf13Write(t, filepath.Join(root, "cat", "nom invalide", "x"), "")
	cf13Write(t, filepath.Join(root, "seul-fichier"), "")
	_ = os.Symlink(filepath.Join(f.d, "space", cf13Other), filepath.Join(root, "cat", "lien"))
	ps, err := f.pf.ListProjects(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range ps {
		got = append(got, p.Cat+"/"+p.Proj)
	}
	if want := []string{"aaa/z", "cat/b", "cat/proj"}; !reflect.DeepEqual(got, want) {
		t.Errorf("projets = %v, attendu %v (jamais l'autre identité ni .claude)", got, want)
	}
}

func TestCompagnonRead13CarteGitEtEquipe(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	f := cf13Start(t)
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", f.proj, "-c", "user.email=t@t", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v : %v %s", args, err, out)
		}
	}
	run("init", "-q", "-b", "main")
	run("add", "-A")
	run("commit", "-q", "-m", "premier <b>message</b>")
	run("remote", "add", "origin", "https://github.com/acme/proj.git")
	cf13Write(t, filepath.Join(f.proj, "env.yaml"), "image: modifié\n")
	cf13Write(t, filepath.Join(f.proj, "nouveau.txt"), "n")
	c, err := f.pf.ReadCard(f.ctx, "cat", "proj")
	if err != nil {
		t.Fatal(err)
	}
	if !c.IsRepo || c.Branch != "main" || !c.Dirty || c.Origin != "https://github.com/acme/proj.git" {
		t.Errorf("carte = %+v", c)
	}
	if strings.ContainsAny(c.LastMsg, "<>") || !strings.Contains(c.LastMsg, "premier") {
		t.Errorf("dernier message = %q", c.LastMsg)
	}
	ch := map[string]string{}
	for _, fl := range c.Files {
		ch[fl.Name] = fl.Change
	}
	if ch["env.yaml"] != "M" || ch["nouveau.txt"] != "?" {
		t.Errorf("modifications = %v", ch)
	}
	// configuration hostile : rien ne s'exécute
	canary := filepath.Join(t.TempDir(), "executed")
	cfg := filepath.Join(f.proj, ".git", "config")
	old, _ := os.ReadFile(cfg)
	_ = os.WriteFile(cfg, append(old, []byte("[core]\n\tfsmonitor = touch "+canary+"\n[alias]\n\tstatus = !touch "+canary+"\n")...), 0o644)
	_, _ = f.pf.ReadCard(f.ctx, "cat", "proj")
	if _, err := os.Stat(canary); err == nil {
		t.Error("la configuration du dépôt a exécuté une commande pendant la lecture de la carte")
	}
	// équipe : même résultat que la lecture directe
	cf13Write(t, filepath.Join(f.proj, ".claude", "project-config.json"), `{"agents":{"registry":[{"name":"qa","tag":"qa"}]}}`)
	cf13Write(t, filepath.Join(f.proj, ".claude", "agents", "qa.template.md"), "---\nmodel: haiku\n---\n")
	got, err := f.pf.ReadTeammates(f.ctx, "cat", "proj")
	if want := ReadTeammates(f.proj); err != nil || len(want) == 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("équipe par le compagnon = %+v, %v ; lecture directe = %+v", got, err, want)
	}
}

// Compagnon indisponible : refus nommé, jamais une lecture de repli dans le conteneur du projet ni dans la racine.
func TestCompagnonRead13CompagnonAbsentRefusNomme(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	ccUser(t)
	ccTouch(t, d, "subpaths")
	_ = os.MkdirAll(filepath.Join(d, "space", ccUID, "PROJETS", "cat", "proj"), 0o755)
	_ = os.WriteFile(filepath.Join(d, "down"), []byte(ccHost(e)+"\n"), 0o644)
	if _, err := e.Files().ReadCard(ccCtx(t), "cat", "proj"); err == nil {
		t.Error("ReadCard sans compagnon : refus nommé attendu")
	}
	if _, err := e.Files().ListProjects(ccCtx(t)); err == nil {
		t.Error("ListProjects sans compagnon : refus nommé attendu")
	}
}

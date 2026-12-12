// Package read13 : spécification LOT-1.3 (#298) de la LECTURE d'un projet par l'interface fichiers (carte git/branche/équipe, arbre), adaptateur LOCAL.
// API fixée : _work/handoff/dev-backend-lot1.3-b2.md « API de lecture #298 » (ReadDir, ReadCard, ReadTeammates, ListProjects sur core.ProjectFiles).
// Les mêmes cas sont rejoués sur l'adaptateur compagnon par core/companionread13_test.go (tag read298 jusqu'à la livraison de l'API).
package read13

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

type fixture struct {
	storage, root, proj, other string
	pf                         core.ProjectFiles
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	st := t.TempDir()
	f := fixture{storage: st, root: filepath.Join(st, "github-501"), other: filepath.Join(st, "github-502")}
	f.proj = filepath.Join(f.root, "PROJETS", "cat", "proj")
	write(t, filepath.Join(f.proj, "README.md"), "# proj\n")
	write(t, filepath.Join(f.proj, "src", "a.go"), "package a\n")
	write(t, filepath.Join(f.root, ".claude", "secret"), "CLAUDE-CANARY")
	write(t, filepath.Join(f.other, "PROJETS", "cat", "proj", "env.yaml"), "AUTRE-IDENTITE-CANARY")
	f.pf = core.NewLocalFiles(f.root)
	return f
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=t@t", "-c", "user.name=t", "-c", "commit.gpgsign=false", "-c", "protocol.file.allow=always"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v : %v %s", args, err, out)
	}
	return string(out)
}

func needGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
}

func TestReadDir_RacineTriParNomEtTypes(t *testing.T) {
	f := newFixture(t)
	if err := os.Symlink(f.other, filepath.Join(f.proj, "lien")); err != nil {
		t.Skipf("lien impossible : %v", err)
	}
	es, err := f.pf.ReadDir(context.Background(), "cat", "proj", "")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range es {
		got = append(got, fmt.Sprintf("%s:%v", e.Name, e.Dir))
		if e.Name == "lien" {
			t.Error("un lien symbolique est listé (les liens sont omis)")
		}
	}
	if want := []string{"README.md:false", "src:true"}; !reflect.DeepEqual(got, want) {
		t.Errorf("entrées = %v, attendu %v (tri par nom)", got, want)
	}
	if es[0].Size != int64(len("# proj\n")) {
		t.Errorf("taille de README.md = %d", es[0].Size)
	}
	sub, err := f.pf.ReadDir(context.Background(), "cat", "proj", "src")
	if err != nil || len(sub) != 1 || sub[0].Name != "a.go" {
		t.Errorf("sous-dossier = %v, %v", sub, err)
	}
}

func TestReadDir_RefusEtPlafond(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	_ = os.Symlink(f.other, filepath.Join(f.proj, "lien-dossier"))
	for name, c := range map[string][3]string{
		"traversée":           {"cat", "proj", "../proj2"},
		"absolu":              {"cat", "proj", f.other},
		"lien de dossier":     {"cat", "proj", "lien-dossier/PROJETS/cat/proj"},
		"catégorie ..":        {"..", "proj", ""},
		"hors PROJETS":        {"..", ".claude", ""},
		"catégorie imbriquée": {"cat/proj", "x", ""},
		"autre identité":      {"../../github-502/PROJETS/cat", "proj", ""},
	} {
		es, err := f.pf.ReadDir(ctx, c[0], c[1], c[2])
		if err == nil {
			t.Errorf("%s : lecture non refusée (%v)", name, es)
		}
		for _, e := range es {
			if strings.Contains(e.Name, "CANARY") || e.Name == "env.yaml" || e.Name == "secret" {
				t.Errorf("%s : entrée protégée révélée : %s", name, e.Name)
			}
		}
	}
	if _, err := f.pf.ReadDir(ctx, "cat", "proj", "absent"); err == nil || !os.IsNotExist(err) {
		t.Errorf("dossier absent : %v (fs.ErrNotExist attendu)", err)
	}
	for i := 0; i < 2100; i++ {
		write(t, filepath.Join(f.proj, "many", fmt.Sprintf("f%04d", i)), "")
	}
	es, err := f.pf.ReadDir(ctx, "cat", "proj", "many")
	if err != nil || len(es) > 2000 {
		t.Errorf("plafond : %d entrées, %v (2000 au plus)", len(es), err)
	}
	if len(es) > 1 && es[0].Name > es[1].Name {
		t.Error("entrées non triées")
	}
}

func TestListProjects_ProfondeurFixeSansLiensNiNomsInvalides(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.root, "PROJETS", "cat", "b", "x"), "")
	write(t, filepath.Join(f.root, "PROJETS", "aaa", "z", "x"), "")
	write(t, filepath.Join(f.root, "PROJETS", "cat", "nom invalide", "x"), "")
	write(t, filepath.Join(f.root, "PROJETS", "cat", "proj", "profond", "e", "x"), "")
	write(t, filepath.Join(f.root, "PROJETS", "seul-fichier"), "")
	_ = os.Symlink(f.other, filepath.Join(f.root, "PROJETS", "cat", "lien"))
	ps, err := f.pf.ListProjects(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range ps {
		got = append(got, p.Cat+"/"+p.Proj)
	}
	if want := []string{"aaa/z", "cat/b", "cat/proj"}; !reflect.DeepEqual(got, want) {
		t.Errorf("projets = %v, attendu %v (profondeur 2, tri (cat, proj), sans lien ni nom invalide, jamais .claude ni l'autre identité)", got, want)
	}
}

func TestReadCard_DepotAvecBrancheOrigineEtModifications(t *testing.T) {
	needGit(t)
	f := newFixture(t)
	bare := filepath.Join(t.TempDir(), "origin.git")
	git(t, f.storage, "init", "-q", "--bare", "-b", "main", bare)
	git(t, f.proj, "init", "-q", "-b", "main")
	git(t, f.proj, "add", "-A")
	git(t, f.proj, "commit", "-q", "-m", "premier <b>message</b>")
	git(t, f.proj, "remote", "add", "origin", "https://github.com/acme/proj.git")
	git(t, f.proj, "remote", "set-url", "--push", "origin", bare)
	git(t, f.proj, "push", "-q", "-u", "origin", "main")
	git(t, f.proj, "remote", "set-url", "origin", "https://github.com/acme/proj.git")
	write(t, filepath.Join(f.proj, "README.md"), "# modifié\n")
	write(t, filepath.Join(f.proj, "nouveau.txt"), "n")
	c, err := f.pf.ReadCard(context.Background(), "cat", "proj")
	if err != nil {
		t.Fatal(err)
	}
	if !c.IsRepo || c.Branch != "main" || !c.Dirty {
		t.Errorf("carte = %+v (dépôt, branche main, modifications attendus)", c)
	}
	if c.Origin != "https://github.com/acme/proj.git" {
		t.Errorf("origine = %q", c.Origin)
	}
	if strings.ContainsAny(c.LastMsg, "<>") || !strings.Contains(c.LastMsg, "premier") {
		t.Errorf("dernier message = %q (texte nettoyé : ni « < » ni « > »)", c.LastMsg)
	}
	changes := map[string]string{}
	for _, fl := range c.Files {
		changes[fl.Name] = fl.Change
	}
	if changes["README.md"] != "M" || changes["nouveau.txt"] != "?" {
		t.Errorf("modifications par fichier = %v", changes)
	}
	if _, ok := changes[".git"]; ok {
		t.Error(".git listé parmi les fichiers de la carte")
	}
}

func TestReadCard_HorsDepotEtConfigurationHostile(t *testing.T) {
	needGit(t)
	f := newFixture(t)
	c, err := f.pf.ReadCard(context.Background(), "cat", "proj")
	if err != nil || c.IsRepo || len(c.Files) == 0 {
		t.Errorf("hors dépôt : %+v, %v (fichiers listés, IsRepo faux)", c, err)
	}
	git(t, f.proj, "init", "-q", "-b", "main")
	git(t, f.proj, "add", "-A")
	git(t, f.proj, "commit", "-q", "-m", "x")
	canary := filepath.Join(t.TempDir(), "executed")
	cfg := filepath.Join(f.proj, ".git", "config")
	old, _ := os.ReadFile(cfg)
	_ = os.WriteFile(cfg, append(old, []byte("[core]\n\tfsmonitor = touch "+canary+"\n\tpager = touch "+canary+"\n[alias]\n\tstatus = !touch "+canary+"\n")...), 0o644)
	_, _ = f.pf.ReadCard(context.Background(), "cat", "proj")
	if _, err := os.Stat(canary); err == nil {
		t.Error("la configuration du dépôt a exécuté une commande pendant la lecture de la carte")
	}
	for _, c := range [][2]string{{"..", "proj"}, {"cat", ".."}, {"cat/proj", "x"}, {"", ""}} {
		if _, err := f.pf.ReadCard(context.Background(), c[0], c[1]); err == nil {
			t.Errorf("ReadCard(%q,%q) accepté", c[0], c[1])
		}
	}
}

func TestReadTeammates_MemeResultatQueLaLectureDirecte(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.proj, ".claude", "project-config.json"), `{"agents":{"registry":[{"name":"dev-backend","tag":"backend"},{"name":"qa","tag":"qa"}]}}`)
	write(t, filepath.Join(f.proj, ".claude", "agents", "dev-backend.template.md"), "---\nmodel: sonnet\neffort: high\n---\ncorps\n")
	write(t, filepath.Join(f.proj, ".claude", "agents", "dev-backend.md"), "---\nmodel: opus\n---\ncompagnon\n")
	write(t, filepath.Join(f.proj, ".claude", "agents", "qa.template.md"), "---\nmodel: haiku\n---\n")
	got, err := f.pf.ReadTeammates(context.Background(), "cat", "proj")
	if err != nil {
		t.Fatal(err)
	}
	want := core.ReadTeammates(f.proj)
	if len(want) == 0 {
		t.Fatal("fixture sans équipe")
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ReadTeammates par l'interface = %+v\n   lecture directe = %+v", got, want)
	}
	byName := map[string]core.Teammate{}
	for _, m := range got {
		byName[m.Name] = m
	}
	if m := byName["dev-backend"]; m.Model != "opus" || m.Effort != "high" || !m.Companion {
		t.Errorf("dev-backend = %+v (compagnon > template : opus ; effort du template : high)", m)
	}
	if _, err := f.pf.ReadTeammates(context.Background(), "..", "proj"); err == nil {
		t.Error("ReadTeammates hors identité accepté")
	}
}

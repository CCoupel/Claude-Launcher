package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// LOT-1.5 (#300) — CLI `claude-launcher-ng2 migrate --check` (contrat v8 §8.1) : options, codes de sortie 0/1/2/64, JSON, lecture seule.
// Arbres factices (t.TempDir), jamais de vrai projet.

func migRoot(t *testing.T) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func run(t *testing.T, args ...string) (code int, out, errw string) {
	t.Helper()
	var o, e bytes.Buffer
	code = runMigrate(args, &o, &e)
	return code, o.String(), e.String()
}

func TestMigrateCLIUsage64(t *testing.T) {
	root := migRoot(t)
	t.Setenv("CL_ROOT_BASE", "")
	for name, args := range map[string][]string{
		"sans --check":       {"--root", root},
		"sans racine":        {"--check"},
		"option inconnue":    {"--check", "--root", root, "--force"},
		"valeur manquante":   {"--check", "--root"},
		"--storage sans '='": {"--check", "--root", root, "--storage", "github-1"},
	} {
		code, out, errw := run(t, args...)
		if code != 64 || out != "" || errw == "" {
			t.Errorf("%s : code %d, stdout %q, stderr %q (attendu 64, message sur stderr seulement)", name, code, out, errw)
		}
	}
}

// Une migration réelle n'existe pas : jamais d'action autre que --check, même demandée.
func TestMigrateCLISeulLeReleveExiste(t *testing.T) {
	root := migRoot(t)
	if code, _, errw := run(t, "--root", root, "--apply"); code != 64 || errw == "" {
		t.Errorf("--apply : code %d %q", code, errw)
	}
}

func TestMigrateCLICodesDeSortie(t *testing.T) {
	// 1 : actions listées (projet à déplacer)
	r1 := migRoot(t)
	if err := os.MkdirAll(filepath.Join(r1, "PROJETS", "INFRA", "alpha", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, out, _ := run(t, "--check", "--root", r1)
	if code != 1 || !strings.Contains(out, "code de sortie : 1") || !strings.Contains(out, "INFRA/alpha") {
		t.Errorf("actions : code %d\n%s", code, out)
	}
	// 2 : bloquant (cible existante)
	r2 := migRoot(t)
	for _, d := range []string{filepath.Join(r2, "PROJETS", "INFRA", "alpha", ".git"), filepath.Join(r2, "local-admin", "PROJETS", "INFRA", "alpha")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if code, out, _ = run(t, "--check", "--root", r2); code != 2 || !strings.Contains(out, "BLOQUANT") {
		t.Errorf("bloquant : code %d\n%s", code, out)
	}
	// 0 (rien à faire) : testé sur le cœur avec le seam uid (ici les fichiers appartiennent à l'utilisateur du test : un chown serait légitimement listé)
}

func TestMigrateCLIJSONEtRacineParEnvironnement(t *testing.T) {
	root := migRoot(t)
	if err := os.MkdirAll(filepath.Join(root, "PROJETS", "INFRA", "alpha", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CL_ROOT_BASE", root) // --root omis : CL_ROOT_BASE
	code, out, errw := run(t, "--check", "--json")
	if code != 1 || errw != "" {
		t.Fatalf("code %d stderr %q", code, errw)
	}
	var doc struct {
		Root  string
		Exit  int
		Items []struct{ Section, Level, Project, Msg, Action string }
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("stdout n'est pas un JSON seul : %v\n%s", err, out)
	}
	if doc.Root != root || doc.Exit != 1 || len(doc.Items) == 0 {
		t.Errorf("JSON : %+v", doc)
	}
	found := false
	for _, it := range doc.Items {
		found = found || (it.Section == "deplacements" && it.Project == "INFRA/alpha" && strings.HasPrefix(it.Action, "mv "))
	}
	if !found {
		t.Errorf("déplacement INFRA/alpha absent du JSON : %+v", doc.Items)
	}
}

func TestMigrateCLIStorageEtLectureSeule(t *testing.T) {
	root, st := migRoot(t), migRoot(t)
	for _, d := range []string{filepath.Join(root, "PROJETS", "c", "p", ".git"), filepath.Join(st, "PROJETS", "perso", "app", ".git")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	before := walkPrint(t, root, st)
	code, out, _ := run(t, "--check", "--root", root, "--storage", "github-9="+st)
	if code != 1 || !strings.Contains(out, "github-9 : projet à déplacer") {
		t.Errorf("stockage 7.x : code %d\n%s", code, out)
	}
	if after := walkPrint(t, root, st); after != before {
		t.Errorf("le CLI a modifié l'arbre :\n%s\n≠\n%s", before, after)
	}
	// ni <root>/.config ni aucun fichier créé par le relevé
	if _, err := os.Stat(filepath.Join(root, ".config")); err == nil {
		t.Error("le relevé a créé <racine>/.config")
	}
}

func walkPrint(t *testing.T, roots ...string) string {
	t.Helper()
	var b strings.Builder
	for _, r := range roots {
		_ = filepath.WalkDir(r, func(p string, d os.DirEntry, err error) error {
			fi, _ := d.Info()
			b.WriteString(p + " " + fi.Mode().String() + " " + fi.ModTime().String() + "\n")
			return nil
		})
	}
	return b.String()
}

// Revue LOT-1.5 — M1 (CLI) : --root inexistant = code 2 (jamais 0), stdout nomme le bloquant ; idem --storage inexistant.
func TestMigrateCLIRacineEtStorageAbsentsCode2(t *testing.T) {
	root := migRoot(t)
	if err := os.MkdirAll(filepath.Join(root, "local-admin", "PROJETS"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CL_ROOT_BASE", "")
	if code, out, _ := run(t, "--check", "--root", filepath.Join(root, "faute-de-frappe")); code != 2 || !strings.Contains(out, "BLOQUANT") {
		t.Errorf("--root inexistant : code %d (attendu 2)\n%s", code, out)
	}
	if code, out, _ := run(t, "--check", "--root", root, "--storage", "github-5="+filepath.Join(root, "absent")); code != 2 || !strings.Contains(out, "github-5") {
		t.Errorf("--storage inexistant : code %d (attendu 2)\n%s", code, out)
	}
}

func TestMigrateCopyProject8Usage(t *testing.T) {
	var out, errw bytes.Buffer
	for _, args := range [][]string{
		{"copy-project"},
		{"copy-project", "--from", "/a", "--to", "/b", "--identity", "local-admin", "--project", "seul"},
		{"copy-project", "--bidon", "x"},
		{"copy-project", "--from"},
	} {
		if code := runMigrate(args, &out, &errw); code != 64 {
			t.Errorf("%v : code %d, 64 attendu", args, code)
		}
	}
	// catégorie imbriquée : refus nommé (code 2), aucun effet
	src, dst := t.TempDir(), t.TempDir()
	out.Reset()
	if code := runMigrate([]string{"copy-project", "--from", src, "--to", dst, "--identity", "local-admin", "--project", "a/b/c", "--apply", "--assume-stopped"}, &out, &errw); code != 2 || !strings.Contains(out.String(), "profondeur exactement 2") {
		t.Errorf("catégorie imbriquée : code %d : %s", code, out.String())
	}
}

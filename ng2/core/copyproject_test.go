package core

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// Fixtures factices : aucune racine réelle, aucun cluster, aucun moteur (Run remplacé), jamais de vrai claude.
type cp8Fix struct {
	src, dst, proj string
	runs           []string
}

func newCp8(t *testing.T) *cp8Fix {
	t.Helper()
	f := &cp8Fix{src: t.TempDir(), dst: t.TempDir()}
	f.proj = filepath.Join(f.src, "PROJETS", "cat", "proj")
	w := func(p, c string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w(filepath.Join(f.proj, "README.md"), "bonjour")
	w(filepath.Join(f.proj, "src", "main.go"), "package main")
	w(filepath.Join(f.proj, ".credentials.json"), "SECRET-CANARI-PROJET")
	w(filepath.Join(f.proj, ".claude", "settings.json"), `{"hook":"`+f.src+`/PROJETS/cat/proj/x.sh"}`)
	_ = os.Symlink("README.md", filepath.Join(f.proj, "lien"))
	_ = os.Chmod(filepath.Join(f.proj, "src", "main.go"), 0o750)
	enc := claudeEncodePath(f.proj)
	w(filepath.Join(f.src, ".claude", "projects", enc, "conv.jsonl"), "{}")
	w(filepath.Join(f.src, ".claude", "projects", enc, ".credentials.json"), "SECRET-CANARI-HISTO")
	w(filepath.Join(f.src, ".claude", "projects", "-autre-projet", "x.jsonl"), "{}")
	// éléments globaux de la 7.2.0 : ne doivent JAMAIS arriver côté cible
	w(filepath.Join(f.src, ".claude", ".credentials.json"), "SECRET-CANARI-GLOBAL")
	w(filepath.Join(f.src, ".claude", "settings.json"), "{}")
	w(filepath.Join(f.src, "vault", "_claude", "token"), "SECRET-CANARI-COFFRE")
	w(filepath.Join(f.src, "config.conf"), "x")
	w(filepath.Join(f.src, "projects.json"), "{}")
	return f
}

func (f *cp8Fix) opts() CopyOptions {
	return CopyOptions{SrcRoot: f.src, Category: "cat", Project: "proj", DstRoot: f.dst, Identity: "local-admin", AssumeStopped: true,
		Run: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			f.runs = append(f.runs, name+" "+strings.Join(args, " "))
			return nil, nil
		}}
}

func cp8Snapshot(t *testing.T, root string) string {
	t.Helper()
	var lines []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		fi, _ := d.Info()
		h := ""
		if fi != nil && fi.Mode().IsRegular() {
			b, _ := os.ReadFile(p)
			h = fmt.Sprintf("%x", sha256.Sum256(b))
		}
		if fi != nil {
			lines = append(lines, fmt.Sprintf("%s %v %s %d", p, fi.Mode(), h, fi.ModTime().UnixNano()))
		}
		return nil
	})
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

func TestCopyProject8DryRunNeEcritRien(t *testing.T) {
	f := newCp8(t)
	before := cp8Snapshot(t, f.src)
	r := CopyProject(f.opts())
	if r.Exit != 0 || r.Apply {
		t.Fatalf("à blanc : %+v", r)
	}
	if r.Files == 0 || len(r.History) != 1 {
		t.Errorf("le plan doit annoncer des fichiers et 1 historique : %+v", r)
	}
	if ents, _ := os.ReadDir(f.dst); len(ents) != 0 {
		t.Errorf("cible modifiée à blanc : %v", ents)
	}
	if cp8Snapshot(t, f.src) != before {
		t.Error("source modifiée")
	}
	if !strings.Contains(r.Text(), "À BLANC") {
		t.Error("rapport : mode non annoncé")
	}
}

func TestCopyProject8ApplyExclusionsEtHistorique(t *testing.T) {
	f := newCp8(t)
	before := cp8Snapshot(t, f.src)
	o := f.opts()
	o.Apply = true
	r := CopyProject(o)
	if r.Exit != 0 {
		t.Fatalf("apply : %s", r.Text())
	}
	dst := filepath.Join(f.dst, "local-admin", "PROJETS", "cat", "proj")
	for _, p := range []string{"README.md", "src/main.go", ".claude/settings.json"} {
		if _, err := os.Stat(filepath.Join(dst, p)); err != nil {
			t.Errorf("%s non copié : %v", p, err)
		}
	}
	if fi, _ := os.Stat(filepath.Join(dst, "src", "main.go")); fi == nil || fi.Mode().Perm() != 0o750 {
		t.Errorf("droits non conservés : %v", fi)
	}
	if l, err := os.Readlink(filepath.Join(dst, "lien")); err != nil || l != "README.md" {
		t.Errorf("lien : %q %v", l, err)
	}
	hist := filepath.Join(f.dst, "local-admin", ".claude", "projects", claudeEncodePath("/space/PROJETS/cat/proj"), "conv.jsonl")
	if _, err := os.Stat(hist); err != nil {
		t.Errorf("historique non renommé : %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.dst, "local-admin", ".claude", "projects", "-autre-projet")); err == nil {
		t.Error("l'historique d'un autre projet a été copié")
	}
	// secrets : aucune des valeurs canari ne doit exister côté cible, ni aucun élément global
	_ = filepath.WalkDir(f.dst, func(p string, d fs.DirEntry, err error) error {
		if d.IsDir() {
			return nil
		}
		b, _ := os.ReadFile(p)
		if strings.Contains(string(b), "SECRET-CANARI") || d.Name() == ".credentials.json" {
			t.Errorf("secret copié : %s", p)
		}
		for _, n := range []string{"vault", "config.conf", "projects.json", "trust.json", "env.yaml"} {
			if d.Name() == n {
				t.Errorf("élément global copié : %s", p)
			}
		}
		return nil
	})
	if _, err := os.Stat(filepath.Join(f.dst, "local-admin", ".claude", "settings.json")); err == nil {
		t.Error("settings.json global copié")
	}
	if len(r.Excluded) != 2 {
		t.Errorf("exclusions annoncées : %v", r.Excluded)
	}
	if len(r.Fixes) == 0 {
		t.Error("chemin de l'ancienne racine non signalé dans .claude/settings.json")
	}
	if cp8Snapshot(t, f.src) != before {
		t.Error("source modifiée par la copie")
	}
}

func TestCopyProject8Idempotent(t *testing.T) {
	f := newCp8(t)
	o := f.opts()
	o.Apply = true
	if r := CopyProject(o); r.Exit != 0 {
		t.Fatal(r.Text())
	}
	snap := cp8Snapshot(t, f.dst)
	r := CopyProject(o)
	if r.Exit != 0 || r.Files != 0 || r.Unchanged == 0 {
		t.Errorf("relance : fichiers recopiés (%d) ou rien d'inchangé (%d) : %s", r.Files, r.Unchanged, r.Text())
	}
	if cp8Snapshot(t, f.dst) != snap {
		t.Error("la relance a modifié la cible")
	}
}

func TestCopyProject8RefuseSiEnMarche(t *testing.T) {
	f := newCp8(t)
	ctr := CtrName(f.proj)
	for name, tc := range map[string]struct {
		set func(o *CopyOptions)
		out string
	}{
		"pod k8s": {func(o *CopyOptions) { o.K8sNamespace = "claude-prod" }, "pod/other-0\npod/" + ctr + "-0\n"},
		"podman":  {func(o *CopyOptions) { o.Engines = []string{"podman"} }, ctr + "\n"},
	} {
		o := f.opts()
		o.Apply = true
		o.AssumeStopped = false
		tc.set(&o)
		o.Run = func(ctx context.Context, n string, args ...string) ([]byte, error) { return []byte(tc.out), nil }
		r := CopyProject(o)
		if r.Exit != 2 || !strings.Contains(r.Text(), "tourne côté 7.2.0") {
			t.Errorf("%s : refus attendu : %s", name, r.Text())
		}
		if ents, _ := os.ReadDir(f.dst); len(ents) != 0 {
			t.Errorf("%s : cible écrite malgré le refus", name)
		}
	}
	// arrêté : détecteur répond sans le projet → copie permise
	o := f.opts()
	o.Apply, o.AssumeStopped, o.K8sNamespace = true, false, "claude-prod"
	o.Engines = []string{"podman"}
	o.Run = func(ctx context.Context, n string, args ...string) ([]byte, error) {
		if n == "kubectl" {
			return []byte("pod/autre-0\n"), nil
		}
		return nil, nil
	}
	if r := CopyProject(o); r.Exit != 0 {
		t.Errorf("projet arrêté refusé : %s", r.Text())
	}
}

func TestCopyProject8SansDetecteurRefuseApply(t *testing.T) {
	f := newCp8(t)
	o := f.opts()
	o.Apply, o.AssumeStopped, o.Engines = true, false, []string{"podman"}
	o.Run = func(ctx context.Context, n string, args ...string) ([]byte, error) {
		return nil, errors.New("podman : absent")
	}
	if r := CopyProject(o); r.Exit != 2 {
		t.Errorf("détecteur en échec : refus attendu : %s", r.Text())
	}
	o.Apply = false // à blanc : permis, avec note
	if r := CopyProject(o); r.Exit != 0 || !strings.Contains(r.Text(), "--assume-stopped") {
		t.Errorf("à blanc sans détecteur : %s", r.Text())
	}
}

func TestCopyProject8NomsInvalidesEtGarde(t *testing.T) {
	f := newCp8(t)
	for name, mod := range map[string]func(o *CopyOptions){
		"catégorie ..":       func(o *CopyOptions) { o.Category = ".." },
		"projet avec /":      func(o *CopyOptions) { o.Project = "a/b" },
		"projet vide":        func(o *CopyOptions) { o.Project = "" },
		"segment hostile":    func(o *CopyOptions) { o.Project = "-x;rm" },
		"identité invalide":  func(o *CopyOptions) { o.Identity = "../evil" },
		"identité inconnue":  func(o *CopyOptions) { o.Identity = "root" },
		"chown invalide":     func(o *CopyOptions) { o.Chown = "root:root" },
		"racines imbriquées": func(o *CopyOptions) { o.DstRoot = filepath.Join(f.src, "sous") },
		"projet introuvable": func(o *CopyOptions) { o.Project = "absent" },
	} {
		o := f.opts()
		o.Apply = true
		mod(&o)
		if r := CopyProject(o); r.Exit != 2 {
			t.Errorf("%s : refus attendu, code %d : %s", name, r.Exit, r.Text())
		}
	}
	if ents, _ := os.ReadDir(f.dst); len(ents) != 0 {
		t.Errorf("cible écrite malgré les refus : %v", ents)
	}
}

func TestCopyProject8CibleExistanteEtLienSortant(t *testing.T) {
	f := newCp8(t)
	dst := filepath.Join(f.dst, "local-admin", "PROJETS", "cat", "proj")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "travail.txt"), []byte("à garder"), 0o644); err != nil {
		t.Fatal(err)
	}
	o := f.opts()
	o.Apply = true
	if r := CopyProject(o); r.Exit != 2 || !strings.Contains(r.Text(), "déjà") {
		t.Errorf("cible existante non créée par l'outil : refus attendu : %s", r.Text())
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "travail.txt")); string(b) != "à garder" {
		t.Error("cible existante modifiée")
	}
	// source = lien symbolique vers l'extérieur de PROJETS
	g := newCp8(t)
	out := t.TempDir()
	if err := os.RemoveAll(g.proj); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, g.proj); err != nil {
		t.Fatal(err)
	}
	o = g.opts()
	o.Apply = true
	if r := CopyProject(o); r.Exit != 2 {
		t.Errorf("source hors PROJETS (lien) : refus attendu : %s", r.Text())
	}
}

func TestCopyProject8GitWorktreeRepairEtMarque(t *testing.T) {
	f := newCp8(t)
	// dépôt factice avec un dossier worktrees et un worktree (.git fichier)
	_ = os.MkdirAll(filepath.Join(f.proj, ".git", "worktrees", "wt"), 0o755)
	_ = os.MkdirAll(filepath.Join(f.proj, "wt"), 0o755)
	_ = os.WriteFile(filepath.Join(f.proj, "wt", ".git"), []byte("gitdir: /ancien/.git/worktrees/wt\n"), 0o644)
	o := f.opts()
	o.Apply = true
	if r := CopyProject(o); r.Exit != 0 {
		t.Fatal(r.Text())
	}
	var got string
	for _, c := range f.runs {
		if strings.HasPrefix(c, "git ") {
			got = c
		}
	}
	dst := filepath.Join(f.dst, "local-admin", "PROJETS", "cat", "proj")
	if !strings.Contains(got, "-C "+dst+" worktree repair") || !strings.Contains(got, filepath.Join(dst, "wt")) {
		t.Errorf("git worktree repair attendu avec le worktree copié : %q", got)
	}
	if _, err := os.Stat(filepath.Join(f.dst, "local-admin", copyMarkerDir, "cat__proj")); err != nil {
		t.Errorf("marque de copie absente : %v", err)
	}
	_ = time.Now
}

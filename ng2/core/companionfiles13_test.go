package core

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// LOT-1.3 (#381) — gardes de l'adaptateur COMPAGNON de l'interface ProjectFiles (e.Files()), mêmes cas que l'adaptateur local
// (ng2/specs/files13). Faux docker en mode « subpaths » : le compagnon ne voit QUE <identité>/PROJETS du stockage commun (contrat v8 §5.1).

const (
	cf13Other = "github-502"
	canary13  = "AUTRE-IDENTITE-CANARY"
)

type cf13 struct {
	e         Engine
	pf        ProjectFiles
	d, proj   string // dossier d'état du faux, dossier réel du projet de l'identité
	otherProj string // dossier réel du projet de l'AUTRE identité (même stockage)
	ctx       context.Context
}

func cf13Start(t *testing.T) cf13 {
	t.Helper()
	t.Setenv(UsersRunAsUIDVar, strconv.Itoa(os.Getuid())) // identité du projet = l'utilisateur du test (garde « propriétaire » du compagnon)
	t.Setenv(UsersRunAsGIDVar, strconv.Itoa(os.Getgid()))
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	ccUser(t)
	ccTouch(t, d, "subpaths")
	if err := e.EnsureCompanion(ccCtx(t)); err != nil { // le faux crée le compagnon, en marche et prêt (repère ready)
		t.Fatalf("compagnon : %v", err)
	}
	f := cf13{e: e, pf: e.Files(), d: d, ctx: ccCtx(t)}
	f.proj = filepath.Join(d, "space", ccUID, "PROJETS", "cat", "proj")
	f.otherProj = filepath.Join(d, "space", cf13Other, "PROJETS", "cat", "proj")
	for p, c := range map[string]string{filepath.Join(f.proj, "env.yaml"): "image: debian:12\n", filepath.Join(f.otherProj, "env.yaml"): canary13,
		filepath.Join(d, "space", ccUID, ".claude", "secret"): canary13} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func TestCompagnonFiles13ReadyEtLecture(t *testing.T) {
	f := cf13Start(t)
	if err := f.pf.Ready(f.ctx); err != nil {
		t.Fatalf("Ready : %v", err)
	}
	if b, err := f.pf.Read(f.ctx, "cat", "proj", "env.yaml"); err != nil || string(b) != "image: debian:12\n" {
		t.Errorf("Read = %q, %v", b, err)
	}
	if _, err := f.pf.Read(f.ctx, "cat", "proj", "absent.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("absent : %v (fs.ErrNotExist attendu)", err)
	}
}

// L'AUTRE identité du même stockage et `.claude` sont hors de portée du compagnon : lecture refusée, contenu jamais révélé.
func TestCompagnonFiles13LectureRefusee(t *testing.T) {
	f := cf13Start(t)
	if err := os.Symlink(filepath.Join(f.otherProj, "env.yaml"), filepath.Join(f.proj, "lien-fichier")); err != nil {
		t.Skip(err)
	}
	_ = os.Symlink(filepath.Join(f.d, "space", cf13Other), filepath.Join(f.proj, "lien-dossier"))
	cases := map[string][3]string{
		"traversée":           {"cat", "proj", "../../../../" + cf13Other + "/PROJETS/cat/proj/env.yaml"},
		"absolu":              {"cat", "proj", f.otherProj + "/env.yaml"},
		"lien vers un tiers":  {"cat", "proj", "lien-fichier"},
		"lien de dossier":     {"cat", "proj", "lien-dossier/PROJETS/cat/proj/env.yaml"},
		"catégorie ..":        {"..", "proj", "env.yaml"},
		"hors PROJETS":        {"..", ".claude", "secret"},
		"catégorie imbriquée": {"cat/proj", "x", "env.yaml"},
		"autre identité":      {"../../" + cf13Other + "/PROJETS/cat", "proj", "env.yaml"},
	}
	for name, c := range cases {
		b, err := f.pf.Read(f.ctx, c[0], c[1], c[2])
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s : lecture non refusée (%v)", name, err)
		}
		if strings.Contains(string(b), "CANARY") {
			t.Errorf("%s : contenu protégé révélé", name)
		}
	}
}

func TestCompagnonFiles13EcritureAtomiqueEtCondense(t *testing.T) {
	f := cf13Start(t)
	cur, _ := f.pf.Read(f.ctx, "cat", "proj", "env.yaml")
	if err := f.pf.Write(f.ctx, "cat", "proj", "env.yaml", []byte("image: ubuntu\n"), UserFileSum(cur, true)); err != nil {
		t.Fatalf("bon condensé : %v", err)
	}
	if err := f.pf.Write(f.ctx, "cat", "proj", "env.yaml", []byte("PERDU\n"), UserFileSum(cur, true)); !errors.Is(err, ErrCompanionStale) {
		t.Errorf("condensé périmé : %v", err)
	}
	if err := f.pf.Write(f.ctx, "cat", "proj", "env.yaml", []byte("x"), CompanionExpectAbsent); !errors.Is(err, ErrCompanionStale) {
		t.Errorf("« absent » alors que présent : %v", err)
	}
	if err := f.pf.Write(f.ctx, "cat", "proj", ".claude-launcher/state.json", []byte("{}"), CompanionExpectAbsent); err != nil {
		t.Errorf("création : %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(f.proj, "env.yaml")); string(b) != "image: ubuntu\n" {
		t.Errorf("contenu = %q", b)
	}
}

func TestCompagnonFiles13EcritureRefusee(t *testing.T) {
	f := cf13Start(t)
	if err := os.Symlink(filepath.Join(f.d, "space", cf13Other), filepath.Join(f.proj, "lien-dossier")); err != nil {
		t.Skip(err)
	}
	_ = os.Symlink(filepath.Join(f.otherProj, "env.yaml"), filepath.Join(f.proj, "lien-fichier"))
	cases := map[string][3]string{
		"traversée":           {"cat", "proj", "../x"},
		"lien de dossier":     {"cat", "proj", "lien-dossier/PROJETS/cat/proj/env.yaml"},
		"cible = lien":        {"cat", "proj", "lien-fichier"},
		"projet inexistant":   {"cat", "nouveau", "env.yaml"},
		"hors PROJETS":        {"..", ".claude", "x"},
		"catégorie imbriquée": {"cat/proj", "x", "env.yaml"},
	}
	for name, c := range cases {
		if err := f.pf.Write(f.ctx, c[0], c[1], c[2], []byte("PWNED"), ""); err == nil {
			t.Errorf("%s : écriture non refusée", name)
		}
	}
	for _, p := range []string{filepath.Join(f.otherProj, "env.yaml"), filepath.Join(f.d, "space", ccUID, ".claude", "secret")} {
		if b, _ := os.ReadFile(p); strings.Contains(string(b), "PWNED") {
			t.Errorf("%s modifié", p)
		}
	}
	if _, err := os.Stat(filepath.Join(f.proj, "..", "nouveau")); err == nil {
		t.Error("dossier d'un projet inexistant créé par une écriture")
	}
}

func TestCompagnonFiles13VerificationGit(t *testing.T) {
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
	run("init", "-q")
	run("add", "-A")
	run("commit", "-q", "-m", "x")
	if err := f.pf.GitCheck(f.ctx, "cat", "proj"); err != nil {
		t.Errorf("dépôt sain refusé : %v", err)
	}
	canary := filepath.Join(t.TempDir(), "executed")
	cfg := filepath.Join(f.proj, ".git", "config")
	old, _ := os.ReadFile(cfg)
	_ = os.WriteFile(cfg, append(old, []byte("[core]\n\tfsmonitor = touch "+canary+"\n[alias]\n\tstatus = !touch "+canary+"\n")...), 0o644)
	if err := f.pf.GitCheck(f.ctx, "cat", "proj"); err == nil {
		t.Error("configuration git dangereuse acceptée")
	}
	if _, err := os.Stat(canary); err == nil {
		t.Error("la configuration du dépôt a exécuté une commande")
	}
}

func TestCompagnonFiles13Suppression(t *testing.T) {
	f := cf13Start(t)
	if err := os.WriteFile(filepath.Join(f.proj, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Symlink(filepath.Join(f.d, "space", cf13Other), filepath.Join(f.proj, "lien-sortant"))
	for _, c := range [][2]string{{"..", "proj"}, {"cat", ".."}, {"cat/proj", "x"}, {"", ""}, {"cat", ""}} {
		if err := f.pf.RemoveDir(f.ctx, c[0], c[1]); err == nil {
			t.Errorf("RemoveDir(%q,%q) accepté", c[0], c[1])
		}
	}
	if err := f.pf.RemoveDir(f.ctx, "cat", "proj"); err != nil {
		t.Fatalf("suppression : %v", err)
	}
	if _, err := os.Stat(f.proj); err == nil {
		t.Error("dossier du projet resté")
	}
	if b, _ := os.ReadFile(filepath.Join(f.otherProj, "env.yaml")); string(b) != canary13 {
		t.Error("la suppression a atteint l'autre identité")
	}
	if b, _ := os.ReadFile(filepath.Join(f.d, "space", ccUID, ".claude", "secret")); string(b) != canary13 {
		t.Error(".claude touché")
	}
}

// Un compagnon indisponible : refus nommé, jamais une lecture de repli (contrat §5.4).
func TestCompagnonFiles13CompagnonAbsentRefusNomme(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	ccUser(t)
	ccTouch(t, d, "subpaths")
	proj := filepath.Join(d, "space", ccUID, "PROJETS", "cat", "proj")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(proj, "env.yaml"), []byte("image: x\n"), 0o644)
	ccTouch(t, d, "down")
	_ = os.WriteFile(filepath.Join(d, "down"), []byte(ccHost(e)+"\n"), 0o644)
	b, err := e.Files().Read(ccCtx(t), "cat", "proj", "env.yaml")
	if err == nil || len(b) != 0 {
		t.Errorf("compagnon injoignable : lecture = %q, %v (refus nommé attendu, aucun repli)", b, err)
	}
}

package core

import (
	"bytes"
	"context"
	"errors"
	"io"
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

// ── Batch 2 : Open (/files) et Move par le compagnon. ROUGES tant que companionFiles.Open/Move rendent ErrFilesNotWired. ──

func TestCompagnonFiles13OuvertureFluxEtPlage(t *testing.T) {
	f := cf13Start(t)
	data := bytes.Repeat([]byte("0123456789"), 1000)
	if err := os.WriteFile(filepath.Join(f.proj, "gros.bin"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	rc, size, err := f.pf.Open(f.ctx, "cat", "proj", "gros.bin", 0, -1)
	if err != nil || size != int64(len(data)) {
		t.Fatalf("Open = taille %d, %v", size, err)
	}
	all, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !bytes.Equal(all, data) {
		t.Error("flux complet différent du fichier")
	}
	rc, _, err = f.pf.Open(f.ctx, "cat", "proj", "gros.bin", 15, 10)
	if err != nil {
		t.Fatal(err)
	}
	part, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(part) != "5678901234" {
		t.Errorf("plage 15+10 = %q", part)
	}
	if _, _, err := f.pf.Open(f.ctx, "cat", "proj", "absent.bin", 0, -1); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("absent : %v", err)
	}
	if rc, _, err := f.pf.Open(f.ctx, "cat", "proj", "gros.bin", int64(len(data))+1, 1); err == nil {
		_ = rc.Close()
		t.Error("plage hors du fichier acceptée")
	}
}

func TestCompagnonFiles13OuvertureRefusee(t *testing.T) {
	f := cf13Start(t)
	if err := os.Symlink(filepath.Join(f.d, "space", ccUID, ".claude", "secret"), filepath.Join(f.proj, "lien")); err != nil {
		t.Skip(err)
	}
	for _, rel := range []string{"lien", "../../../.claude/secret", ".git/config", ".claude/x", ".claude-launcher/state.json", "../../../../" + cf13Other + "/PROJETS/cat/proj/env.yaml"} {
		rc, _, err := f.pf.Open(f.ctx, "cat", "proj", rel, 0, -1)
		if err == nil {
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			t.Errorf("Open(%q) accepté (%q) : liens, fichiers cachés et autres identités refusés", rel, b)
		} else if errors.Is(err, ErrFilesNotWired) {
			t.Errorf("Open(%q) : refus par défaut d'implémentation, pas par une garde", rel)
		}
	}
	for _, c := range [][2]string{{"..", ".claude"}, {"cat/proj", "x"}, {"..", "proj"}} {
		if rc, _, err := f.pf.Open(f.ctx, c[0], c[1], "env.yaml", 0, -1); err == nil {
			_ = rc.Close()
			t.Errorf("Open(%q,%q) accepté", c[0], c[1])
		}
	}
}

// Taille servie au plus 64 Mio (contrat §10) : au-delà, refus nommé, jamais un contenu partiel.
func TestCompagnonFiles13OuvertureTailleMax(t *testing.T) {
	f := cf13Start(t)
	big := filepath.Join(f.proj, "enorme.bin")
	fh, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	if err := fh.Truncate(64<<20 + 1); err != nil { // fichier creux : aucun octet réel écrit
		t.Skip(err)
	}
	_ = fh.Close()
	rc, size, err := f.pf.Open(f.ctx, "cat", "proj", "enorme.bin", 0, -1)
	if err == nil {
		_ = rc.Close()
		t.Fatalf("fichier de 64 Mio + 1 servi (taille %d) : refus nommé attendu", size)
	}
	if !strings.Contains(strings.ToLower(err.Error()), "gros") && !strings.Contains(err.Error(), "64") {
		t.Errorf("refus non nommé : %v", err)
	}
}

func TestCompagnonFiles13Deplacement(t *testing.T) {
	f := cf13Start(t)
	if err := os.MkdirAll(filepath.Join(f.proj, ".claude-launcher"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(f.proj, ".claude-launcher", "trust.json"), []byte("SCEAU"), 0o644)
	if err := f.pf.Move(f.ctx, "cat", "proj", "autre", "renomme"); err != nil {
		t.Fatalf("Move : %v", err)
	}
	dst := filepath.Join(f.d, "space", ccUID, "PROJETS", "autre", "renomme")
	if b, _ := os.ReadFile(filepath.Join(dst, ".claude-launcher", "trust.json")); string(b) != "SCEAU" {
		t.Error("le dossier entier (sceau compris) ne voyage pas")
	}
	if _, err := os.Stat(f.proj); err == nil {
		t.Error("la source existe encore")
	}
	if b, _ := os.ReadFile(filepath.Join(f.otherProj, "env.yaml")); string(b) != canary13 {
		t.Error("l'autre identité a été touchée")
	}
}

func TestCompagnonFiles13DeplacementRefuse(t *testing.T) {
	f := cf13Start(t)
	p2 := filepath.Join(f.d, "space", ccUID, "PROJETS", "cat", "p2")
	if err := os.MkdirAll(p2, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(p2, "f"), []byte("p2"), 0o644)
	for name, c := range map[string][2]string{"collision": {"cat", "proj"}, "traversée": {"..", "x"}, "nom ..": {"cat", ".."}, "hors identité": {"../../" + cf13Other + "/PROJETS/cat", "x"}, "imbriquée": {"a/b", "x"}} {
		if err := f.pf.Move(f.ctx, "cat", "p2", c[0], c[1]); err == nil || errors.Is(err, ErrFilesNotWired) {
			t.Errorf("%s : déplacement non refusé pour la bonne raison (%v)", name, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(p2, "f")); string(b) != "p2" {
		t.Error("un déplacement refusé a modifié la source")
	}
	if b, _ := os.ReadFile(filepath.Join(f.otherProj, "env.yaml")); string(b) != canary13 {
		t.Error("l'autre identité a été touchée")
	}
}

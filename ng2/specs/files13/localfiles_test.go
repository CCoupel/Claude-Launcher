// Package files13 : spécification LOT-1.3 (#381) de l'interface « fichiers d'un projet » (contrat v8 §5.3-5.4) et de son adaptateur LOCAL.
//
// Paquet EXTERNE à core, exprimé sur l'API exportée proposée dans _work/handoff/test-writer-lot1.3-api.md : tant que core.ProjectFiles et core.NewLocalFiles
// n'existent pas, le paquet ne compile pas (rouge « symbole absent », sans casser les suites de core). Les mêmes gardes valent pour l'adaptateur compagnon :
// core doit rejouer ces cas sur ses faux moteurs (voir l'API, §« Adaptateur compagnon »).
package files13

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

// fixture : racine d'identité <t>/github-501 avec PROJETS/cat/proj, .claude, et une AUTRE identité github-502 voisine (même stockage).
type fixture struct {
	storage, root, other, proj string
	pf                         core.ProjectFiles
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	st := t.TempDir()
	f := fixture{storage: st, root: filepath.Join(st, "github-501"), other: filepath.Join(st, "github-502")}
	f.proj = filepath.Join(f.root, "PROJETS", "cat", "proj")
	for _, d := range []string{f.proj, filepath.Join(f.root, ".claude"), filepath.Join(f.other, "PROJETS", "cat", "proj")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(t, filepath.Join(f.proj, "env.yaml"), "image: debian:12\n")
	mustWrite(t, filepath.Join(f.root, ".claude", "secret"), "CLAUDE-CANARY")
	mustWrite(t, filepath.Join(f.other, "PROJETS", "cat", "proj", "env.yaml"), "AUTRE-IDENTITE-CANARY")
	f.pf = core.NewLocalFiles(f.root)
	return f
}

func mustWrite(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("lien symbolique impossible ici : %v", err)
	}
}

func TestLocalFiles_ReadyEtLecture(t *testing.T) {
	f := newFixture(t)
	if err := f.pf.Ready(context.Background()); err != nil {
		t.Fatalf("Ready : %v (l'adaptateur local est toujours prêt)", err)
	}
	b, err := f.pf.Read(context.Background(), "cat", "proj", "env.yaml")
	if err != nil || string(b) != "image: debian:12\n" {
		t.Errorf("Read = %q, %v", b, err)
	}
	if _, err := f.pf.Read(context.Background(), "cat", "proj", "absent.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("fichier absent : %v (fs.ErrNotExist attendu)", err)
	}
}

// Gardes communes : chaque tentative est REFUSÉE et ne révèle jamais le contenu protégé.
func TestLocalFiles_LectureRefusee(t *testing.T) {
	f := newFixture(t)
	symlinkOrSkip(t, filepath.Join(f.other, "PROJETS", "cat", "proj", "env.yaml"), filepath.Join(f.proj, "lien-fichier"))
	symlinkOrSkip(t, f.other, filepath.Join(f.proj, "lien-dossier"))
	cases := map[string][4]string{
		"traversée":                  {"cat", "proj", "../../../../github-502/PROJETS/cat/proj/env.yaml"},
		"traversée simple":           {"cat", "proj", "../proj2/x"},
		"absolu":                     {"cat", "proj", filepath.Join(f.other, "PROJETS", "cat", "proj", "env.yaml")},
		"lien vers un fichier tiers": {"cat", "proj", "lien-fichier"},
		"lien de dossier":            {"cat", "proj", "lien-dossier/PROJETS/cat/proj/env.yaml"},
		"catégorie ..":               {"..", "proj", "env.yaml"},
		"projet ..":                  {"cat", "..", "env.yaml"},
		"hors PROJETS (.claude)":     {"..", ".claude", "secret"},
		"catégorie imbriquée":        {"cat/proj", "x", "env.yaml"},
		"autre identité":             {"../../github-502/PROJETS/cat", "proj", "env.yaml"},
	}
	for name, c := range cases {
		b, err := f.pf.Read(context.Background(), c[0], c[1], c[2])
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s : lecture non refusée (err = %v)", name, err)
		}
		if strings.Contains(string(b), "CANARY") {
			t.Errorf("%s : contenu protégé révélé", name)
		}
	}
}

func TestLocalFiles_EcritureAtomiqueEtCondense(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	cur, _ := f.pf.Read(ctx, "cat", "proj", "env.yaml")
	if err := f.pf.Write(ctx, "cat", "proj", "env.yaml", []byte("image: ubuntu\n"), core.UserFileSum(cur, true)); err != nil {
		t.Fatalf("écriture avec le bon condensé : %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(f.proj, "env.yaml")); string(b) != "image: ubuntu\n" {
		t.Errorf("contenu écrit = %q", b)
	}
	// condensé périmé : ErrCompanionStale, rien n'est écrit
	if err := f.pf.Write(ctx, "cat", "proj", "env.yaml", []byte("PERDU\n"), core.UserFileSum(cur, true)); !errors.Is(err, core.ErrCompanionStale) {
		t.Errorf("condensé périmé : %v (ErrCompanionStale attendu)", err)
	}
	if b, _ := os.ReadFile(filepath.Join(f.proj, "env.yaml")); string(b) != "image: ubuntu\n" {
		t.Errorf("écriture périmée appliquée : %q", b)
	}
	// « absent » : refus si le fichier existe, création sinon (sous-dossiers créés)
	if err := f.pf.Write(ctx, "cat", "proj", "env.yaml", []byte("x"), core.CompanionExpectAbsent); !errors.Is(err, core.ErrCompanionStale) {
		t.Errorf("absent attendu mais présent : %v", err)
	}
	if err := f.pf.Write(ctx, "cat", "proj", ".claude-launcher/state.json", []byte("{}"), core.CompanionExpectAbsent); err != nil {
		t.Errorf("création d'un fichier absent : %v", err)
	}
	// aucun temporaire ne reste
	ents, _ := os.ReadDir(f.proj)
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".cl-tmp.") {
			t.Errorf("temporaire resté : %s", e.Name())
		}
	}
}

func TestLocalFiles_EcritureRefusee(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	symlinkOrSkip(t, f.other, filepath.Join(f.proj, "lien-dossier"))
	symlinkOrSkip(t, filepath.Join(f.other, "PROJETS", "cat", "proj", "env.yaml"), filepath.Join(f.proj, "lien-fichier"))
	cases := map[string][3]string{
		"traversée":           {"cat", "proj", "../x"},
		"lien de dossier":     {"cat", "proj", "lien-dossier/PROJETS/cat/proj/env.yaml"},
		"cible = lien":        {"cat", "proj", "lien-fichier"},
		"projet inexistant":   {"cat", "nouveau", "env.yaml"}, // le dossier du projet n'est jamais créé par une écriture
		"hors PROJETS":        {"..", ".claude", "x"},
		"catégorie imbriquée": {"cat/proj", "x", "env.yaml"},
	}
	for name, c := range cases {
		if err := f.pf.Write(ctx, c[0], c[1], c[2], []byte("PWNED"), ""); err == nil {
			t.Errorf("%s : écriture non refusée", name)
		}
	}
	for _, p := range []string{filepath.Join(f.other, "PROJETS", "cat", "proj", "env.yaml"), filepath.Join(f.root, ".claude", "secret"), filepath.Join(f.root, "PROJETS", "cat", "nouveau")} {
		if b, err := os.ReadFile(p); err == nil && strings.Contains(string(b), "PWNED") {
			t.Errorf("%s a été modifié", p)
		}
	}
	if _, err := os.Stat(filepath.Join(f.proj, "..", "nouveau")); err == nil {
		t.Error("le dossier d'un projet inexistant a été créé par une écriture")
	}
}

// Servir (/files) : flux, Range (off, n), fichier absent, dossier, liens et fichiers cachés refusés.
func TestLocalFiles_OuvertureFluxEtPlage(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	data := bytes.Repeat([]byte("0123456789"), 1000)
	mustWrite(t, filepath.Join(f.proj, "gros.bin"), string(data))
	rc, size, err := f.pf.Open(ctx, "cat", "proj", "gros.bin", 0, -1)
	if err != nil || size != int64(len(data)) {
		t.Fatalf("Open = size %d, %v", size, err)
	}
	all, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !bytes.Equal(all, data) {
		t.Error("flux complet différent du fichier")
	}
	rc, _, err = f.pf.Open(ctx, "cat", "proj", "gros.bin", 15, 10)
	if err != nil {
		t.Fatal(err)
	}
	part, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(part) != "5678901234" {
		t.Errorf("plage 15+10 = %q", part)
	}
	if _, _, err := f.pf.Open(ctx, "cat", "proj", "absent.bin", 0, -1); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("absent : %v", err)
	}
	if _, _, err := f.pf.Open(ctx, "cat", "proj", "gros.bin", int64(len(data))+1, 1); err == nil {
		t.Error("plage hors du fichier acceptée")
	}
	symlinkOrSkip(t, filepath.Join(f.root, ".claude", "secret"), filepath.Join(f.proj, "lien"))
	for _, rel := range []string{"lien", "../../../.claude/secret", ".git/config", ".claude/x", ".claude-launcher/state.json"} {
		if rc, _, err := f.pf.Open(ctx, "cat", "proj", rel, 0, -1); err == nil {
			_ = rc.Close()
			t.Errorf("Open(%q) accepté (liens et fichiers cachés refusés)", rel)
		}
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=t@t", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v : %v %s", args, err, out)
	}
}

func TestLocalFiles_VerificationGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	f := newFixture(t)
	ctx := context.Background()
	git(t, f.proj, "init", "-q")
	git(t, f.proj, "add", "-A")
	git(t, f.proj, "commit", "-q", "-m", "x")
	if err := f.pf.GitCheck(ctx, "cat", "proj"); err != nil {
		t.Errorf("dépôt sain refusé : %v", err)
	}
	// configuration dangereuse (exécution de commande par git) : refus, et la commande ne s'exécute JAMAIS
	canary := filepath.Join(t.TempDir(), "executed")
	cfg := filepath.Join(f.proj, ".git", "config")
	old, _ := os.ReadFile(cfg)
	if err := os.WriteFile(cfg, append(old, []byte("[core]\n\tfsmonitor = touch "+canary+"\n[alias]\n\tstatus = !touch "+canary+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.pf.GitCheck(ctx, "cat", "proj"); err == nil {
		t.Error("configuration git dangereuse acceptée")
	}
	if _, err := os.Stat(canary); err == nil {
		t.Error("la configuration du dépôt a exécuté une commande pendant la vérification")
	}
}

func TestLocalFiles_Suppression(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	mustWrite(t, filepath.Join(f.proj, "sous", "a.txt"), "a")
	symlinkOrSkip(t, f.other, filepath.Join(f.proj, "lien-sortant"))
	for _, c := range [][2]string{{"..", "proj"}, {"cat", ".."}, {"cat/proj", "x"}, {"", ""}, {"cat", ""}} {
		if err := f.pf.RemoveDir(ctx, c[0], c[1]); err == nil {
			t.Errorf("RemoveDir(%q,%q) accepté", c[0], c[1])
		}
	}
	if err := f.pf.RemoveDir(ctx, "cat", "proj"); err != nil {
		t.Fatalf("suppression : %v", err)
	}
	if _, err := os.Stat(f.proj); err == nil {
		t.Error("le dossier du projet existe encore")
	}
	if _, err := os.Stat(filepath.Join(f.other, "PROJETS", "cat", "proj", "env.yaml")); err != nil {
		t.Errorf("la suppression a suivi un lien sortant : %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.root, ".claude", "secret")); err != nil {
		t.Errorf(".claude touché : %v", err)
	}
	if err := f.pf.RemoveDir(ctx, "cat", "proj"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("suppression d'un projet déjà absent : %v (idempotente ou fs.ErrNotExist)", err)
	}
	// le projet lui-même est un lien : refusé, jamais suivi
	link := filepath.Join(f.root, "PROJETS", "cat", "lien")
	symlinkOrSkip(t, f.other, link)
	if err := f.pf.RemoveDir(ctx, "cat", "lien"); err == nil {
		t.Error("projet = lien symbolique : suppression acceptée")
	}
	if _, err := os.Stat(filepath.Join(f.other, "PROJETS", "cat", "proj", "env.yaml")); err != nil {
		t.Errorf("l'autre identité a été touchée : %v", err)
	}
}

func TestLocalFiles_Deplacement(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	mustWrite(t, filepath.Join(f.proj, ".claude-launcher", "trust.json"), "SCEAU")
	if err := f.pf.Move(ctx, "cat", "proj", "autre", "renomme"); err != nil {
		t.Fatalf("Move : %v", err)
	}
	dst := filepath.Join(f.root, "PROJETS", "autre", "renomme")
	if b, _ := os.ReadFile(filepath.Join(dst, ".claude-launcher", "trust.json")); string(b) != "SCEAU" {
		t.Error("le sceau d'approbation ne suit pas le projet (même dossier, même chemin relatif)")
	}
	if _, err := os.Stat(f.proj); err == nil {
		t.Error("la source existe encore")
	}
	// refus : collision, traversée, hors PROJETS, autre identité ; le monde reste identique
	mustWrite(t, filepath.Join(f.root, "PROJETS", "cat", "p2", "f"), "p2")
	for name, c := range map[string][2]string{"collision": {"autre", "renomme"}, "traversée": {"..", "x"}, "nom ..": {"cat", ".."}, "hors identité": {"../../github-502/PROJETS/cat", "x"}, "imbriquée": {"a/b", "x"}} {
		if err := f.pf.Move(ctx, "cat", "p2", c[0], c[1]); err == nil {
			t.Errorf("%s : déplacement accepté", name)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(f.root, "PROJETS", "cat", "p2", "f")); string(b) != "p2" {
		t.Error("un déplacement refusé a modifié la source")
	}
	if _, err := os.Stat(filepath.Join(f.other, "PROJETS", "cat", "proj", "env.yaml")); err != nil {
		t.Errorf("l'autre identité a été touchée : %v", err)
	}
}

// Une identité ne sort jamais de sa racine : l'adaptateur construit lui-même <racine>/PROJETS/<cat>/<proj>.
func TestLocalFiles_RacineInvalide(t *testing.T) {
	if pf := core.NewLocalFiles(""); pf != nil {
		if err := pf.Ready(context.Background()); err == nil {
			t.Error("racine vide : Ready accepté")
		}
		if _, err := pf.Read(context.Background(), "cat", "proj", "env.yaml"); err == nil {
			t.Error("racine vide : lecture acceptée")
		}
	}
	if pf := core.NewLocalFiles(filepath.Join(t.TempDir(), "n-existe-pas")); pf != nil {
		if err := pf.Ready(context.Background()); err == nil {
			t.Error("racine absente : Ready accepté")
		}
	}
}

// Taille servie au plus 64 Mio (contrat §10), comme pour le compagnon : refus nommé, jamais un contenu partiel.
func TestLocalFiles_OuvertureTailleMax(t *testing.T) {
	f := newFixture(t)
	fh, err := os.Create(filepath.Join(f.proj, "enorme.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if err := fh.Truncate(64<<20 + 1); err != nil {
		t.Skip(err)
	}
	_ = fh.Close()
	if rc, size, err := f.pf.Open(context.Background(), "cat", "proj", "enorme.bin", 0, -1); err == nil {
		_ = rc.Close()
		t.Errorf("fichier de 64 Mio + 1 servi (taille %d)", size)
	}
}

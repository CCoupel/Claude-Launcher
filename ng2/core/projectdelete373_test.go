package core

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// LOT-2.3 (#373) — CompanionDeleteFS : la suppression du dossier d'un projet s'exécute DANS le compagnon, sous l'uid du projet, par ses gardes
// (contracts/project-delete.md §2.5, §2.6, §4 règle 8). Fixture : ccEngine/ccFiles (faux docker exécutant les vrais scripts sur $FAKE_CC/space).

func del373FS(t *testing.T) (CompanionDeleteFS, string, string) {
	t.Helper()
	t.Setenv(UsersRunAsUIDVar, strconv.Itoa(os.Getuid())) // identité du projet = l'utilisateur du test (garde « propriétaire » du compagnon)
	t.Setenv(UsersRunAsGIDVar, strconv.Itoa(os.Getgid()))
	e, _, pd := ccFiles(t)
	for _, f := range []string{".git/objects/ab/cd", "src/a.go", ".env", "x/.cache/y"} {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(pd, f)), 0o755)
		if err := os.WriteFile(filepath.Join(pd, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return CompanionDeleteFS{E: e, Cat: "perso", Proj: "p"}, pd, os.Getenv("FAKE_CC")
}

func TestCompanionDeleteFSSupprimeLeDossierEntierDotfilesCompris(t *testing.T) {
	fs, pd, _ := del373FS(t)
	if err := fs.RemoveAll(ccCtx(t), companionMountDir373("perso", "p")); err != nil {
		t.Fatalf("RemoveAll : %v", err)
	}
	if _, err := os.Stat(pd); !os.IsNotExist(err) {
		t.Errorf("le dossier doit disparaître ENTIÈREMENT (plus de « dossier vidé, conservé ») : %v", err)
	}
	if _, err := os.Stat(filepath.Dir(pd)); err != nil {
		t.Errorf("le dossier de la catégorie ne doit pas être supprimé : %v", err)
	}
}

func companionMountDir373(cat, proj string) string { return "/space/PROJETS/" + cat + "/" + proj }

func TestCompanionDeleteFSDossierDejaAbsentReussit(t *testing.T) {
	fs, pd, _ := del373FS(t)
	_ = os.RemoveAll(pd)
	if err := fs.RemoveAll(ccCtx(t), companionMountDir373("perso", "p")); err != nil {
		t.Errorf("dossier absent = reprise sûre, succès attendu : %v", err)
	}
}

// Jamais hors /space/PROJETS/<cat>/<proj> : autre projet, catégorie, racine, .claude, « .. » — refus AVANT toute commande, rien n'est supprimé.
func TestCompanionDeleteFSRefuseToutAutreChemin(t *testing.T) {
	fs, pd, d := del373FS(t)
	other := ccProjDir(t, d, "perso", "autre", true)
	_ = os.WriteFile(filepath.Join(other, "f"), []byte("x"), 0o644)
	claude := filepath.Join(d, "space", ".claude")
	_ = os.MkdirAll(claude, 0o755)
	_ = os.WriteFile(filepath.Join(claude, "creds"), []byte("x"), 0o644)
	for _, p := range []string{
		"/space/PROJETS/perso/autre", "/space/PROJETS/perso", "/space/PROJETS", "/space", "/space/.claude", "/space/.claude/creds",
		"/space/PROJETS/perso/p/..", "/space/PROJETS/perso/p/x", "/space/PROJETS/perso/p/../autre", "/", "", "perso/p", "/tmp",
	} {
		if err := fs.RemoveAll(ccCtx(t), p); err == nil {
			t.Errorf("RemoveAll(%q) accepté", p)
		}
	}
	for _, f := range []string{filepath.Join(pd, "src", "a.go"), filepath.Join(other, "f"), filepath.Join(claude, "creds")} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("%s supprimé par un chemin refusé : %v", f, err)
		}
	}
	// lectures : jamais hors /space/PROJETS non plus
	for _, p := range []string{"/space/.claude/creds", "/etc/passwd", "/space/PROJETS/../.claude/creds", "/space//.claude/creds", "//space/.claude", "/space/PROJETS/./../.claude", "/space/PROJETS/perso/p/../../../.claude"} {
		if _, _, err := fs.Lstat(ccCtx(t), p); err == nil {
			t.Errorf("Lstat(%q) accepté", p)
		}
		if _, err := fs.ReadFile(ccCtx(t), p, 100); err == nil {
			t.Errorf("ReadFile(%q) accepté", p)
		}
		if _, err := fs.Realpath(ccCtx(t), p); err == nil {
			t.Errorf("Realpath(%q) accepté", p)
		}
	}
}

// Un lien dans le projet n'est jamais suivi (sa cible survit) ; le dossier du projet lui-même ou son parent en lien : refus, cible intacte.
func TestCompanionDeleteFSJamaisDeLienSuivi(t *testing.T) {
	fs, pd, _ := del373FS(t)
	out := t.TempDir()
	canary := filepath.Join(out, "canari")
	_ = os.WriteFile(canary, []byte("ne jamais supprimer"), 0o644)
	if err := os.Symlink(out, filepath.Join(pd, "lien")); err != nil {
		t.Fatal(err)
	}
	if err := fs.RemoveAll(ccCtx(t), companionMountDir373("perso", "p")); err != nil {
		t.Fatalf("RemoveAll avec un lien interne : %v", err)
	}
	if _, err := os.Stat(canary); err != nil {
		t.Errorf("la cible d'un lien interne a été supprimée : %v", err)
	}
	// le dossier du projet est un lien
	fs2, pd2, d := del373FS(t)
	_ = d
	target := t.TempDir()
	tc := filepath.Join(target, "canari")
	_ = os.WriteFile(tc, []byte("x"), 0o644)
	_ = os.RemoveAll(pd2)
	if err := os.Symlink(target, pd2); err != nil {
		t.Fatal(err)
	}
	if err := fs2.RemoveAll(ccCtx(t), companionMountDir373("perso", "p")); err == nil {
		t.Error("dossier du projet en lien : suppression acceptée")
	}
	if _, err := os.Stat(tc); err != nil {
		t.Errorf("cible du lien supprimée : %v", err)
	}
}

// find -delete tué au milieu : erreur (le dossier reste, partiel), la relance termine ; la cause est dans l'erreur.
func TestCompanionDeleteFSExecInterrompuReprise(t *testing.T) {
	fs, pd, _ := del373FS(t)
	bin := t.TempDir()
	marker := filepath.Join(bin, "once")
	_ = os.WriteFile(marker, nil, 0o644)
	real, _ := exec.LookPath("find")
	script := "#!/bin/sh\ncase \"$*\" in *-delete*) if [ -e '" + marker + "' ]; then rm -f '" + marker + "'; f=$(" + real + " \"$1\" -type f | head -1); rm -f \"$f\"; echo 'find: interrompu' >&2; exit 137; fi;; esac\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "find"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	err := fs.RemoveAll(ccCtx(t), companionMountDir373("perso", "p"))
	if err == nil {
		t.Fatal("suppression interrompue acceptée")
	}
	if _, serr := os.Stat(pd); serr != nil {
		t.Fatalf("le dossier doit rester après l'interruption : %v", serr)
	}
	if err := fs.RemoveAll(ccCtx(t), companionMountDir373("perso", "p")); err != nil {
		t.Fatalf("reprise : %v", err)
	}
	if _, serr := os.Stat(pd); !os.IsNotExist(serr) {
		t.Errorf("la reprise doit terminer la suppression : %v", serr)
	}
}

// Compagnon recréé (drain) pendant l'étape dossier = même règle que l'interruption : erreur, dossier gardé, reprise possible.
func TestCompanionDeleteFSCompagnonIndisponibleRefus(t *testing.T) {
	t.Setenv(UsersRunAsUIDVar, strconv.Itoa(os.Getuid()))
	t.Setenv(UsersRunAsGIDVar, strconv.Itoa(os.Getgid()))
	e := ccEngine(t) // aucun compagnon : jamais de repli sur un conteneur de projet ni sur le dossier local
	d := os.Getenv("FAKE_CC")
	_ = ccUser(t)
	pd := ccProjDir(t, d, "perso", "p", true)
	_ = os.WriteFile(filepath.Join(pd, "f"), []byte("x"), 0o644)
	fs := CompanionDeleteFS{E: e, Cat: "perso", Proj: "p"}
	if err := fs.RemoveAll(ccCtx(t), companionMountDir373("perso", "p")); err == nil {
		t.Error("compagnon absent : suppression acceptée")
	}
	if _, err := os.Stat(filepath.Join(pd, "f")); err != nil {
		t.Errorf("rien ne devait être supprimé : %v", err)
	}
}

// Delete : l'objet est supprimé AVANT le dossier ; une indisponibilité (Ready) refuse avant toute suppression ; échec dossier : trace gardée.
func TestDeleteRefusAvantToutSiCompagnonOuGitIndisponible373(t *testing.T) {
	ctx := context.Background()
	root, dir := cleanRepo(t)
	rec := &delRec{}
	tg := targetFor(t, dir, root, rec)
	tg.Ready = func(context.Context) error { return errors.New("git absent du compagnon") }
	if info, err := DeleteInfo(ctx, tg); err == nil || info.Token != "" {
		t.Fatalf("DeleteInfo : cause nommée sans jeton attendue : %+v %v", info, err)
	}
	tg.Ready = nil
	info, _ := DeleteInfo(ctx, tg)
	tg.Ready = func(context.Context) error { return errors.New("git absent du compagnon") }
	r := Delete(ctx, tg, DeleteRequest{Token: info.Token, DeleteStorage: true, AcceptUnverified: true, ConfirmName: "p1"})
	if r.OK || !strings.Contains(r.Msg, "git absent du compagnon") || !strings.Contains(r.Msg, "rien n'a été supprimé") {
		t.Fatalf("refus nommé attendu : %+v", r)
	}
	for _, c := range rec.calls {
		if c == "objet" || c == "entrees" || c == "with:write" {
			t.Errorf("suppression lancée malgré l'indisponibilité : %v", rec.calls)
		}
	}
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("dossier supprimé : %v", err)
	}
}

func TestDeleteOrdreObjetAvantDossierEtReprise373(t *testing.T) {
	ctx := context.Background()
	root, dir := cleanRepo(t)
	rec := &delRec{}
	tg := targetFor(t, dir, root, rec)
	failing := true
	tg.With = func(c context.Context, write bool, fn func(context.Context, DeleteFS) error) error {
		if write {
			rec.calls = append(rec.calls, "with:write")
			if failing {
				return fn(c, failRemoveFS{})
			}
		}
		return fn(c, LocalDeleteFS{})
	}
	info, _ := DeleteInfo(ctx, tg)
	r := Delete(ctx, tg, DeleteRequest{Token: info.Token, DeleteStorage: true})
	if r.OK {
		t.Fatalf("échec dossier : %+v", r)
	}
	if got := strings.Join(rec.calls, ","); got != "objet,with:write" {
		t.Fatalf("ordre : objet puis dossier, trace (entrées) NON purgée : %q", got)
	}
	names := ""
	for _, s := range r.Steps {
		names += s.Name + ","
	}
	if !strings.HasPrefix(names, "verification,objet,dossier") {
		t.Errorf("étapes = %s", names)
	}
	// reprise : l'objet absent est sauté (RemoveObject idempotent), le dossier est supprimé, la trace purgée en dernier
	failing = false
	rec.calls = nil
	info, _ = DeleteInfo(ctx, tg)
	r = Delete(ctx, tg, DeleteRequest{Token: info.Token, DeleteStorage: true, AcceptUnverified: true, ConfirmName: "p1"})
	if !r.OK {
		t.Fatalf("reprise : %+v", r)
	}
	if c := rec.calls; len(c) == 0 || c[len(c)-1] != "entrees" {
		t.Errorf("la trace doit être purgée EN DERNIER : %v", c)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("dossier non supprimé par la reprise : %v", err)
	}
}

// Canaris (contrat §4) : aucune commande volume / pvc / rm -v / sudo dans les fichiers de la suppression.
func TestCompanionDeleteCanaris373(t *testing.T) {
	for _, f := range []string{"projectdelete.go", "projectdelete_companion.go"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{`"sudo"`, `"volume"`, `"pvc"`, `"-v"`, `rm", "-rf", "-v"`, "KeptEmpty", "kept-empty", "dossier vidé, conservé"} {
			if strings.Contains(string(b), bad) {
				t.Errorf("canari : %s présent dans %s", bad, f)
			}
		}
	}
}

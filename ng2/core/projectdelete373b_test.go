package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// LOT-2.3, corrections de revue (M-A, M-B) — tests NÉGATIFS d'une opération destructive : une panne n'est jamais lue « absent » ; jamais de purge de trace ni de suppression sans réponse définitive.

// ── M-A : Lstat « absent » seulement sur réponse DÉFINITIVE du compagnon ──────────────────────────────

func TestCompanionDeleteFSLstatCompagnonKOJamaisAbsent(t *testing.T) {
	t.Setenv(UsersRunAsUIDVar, itoa373s(os.Getuid()))
	t.Setenv(UsersRunAsGIDVar, itoa373s(os.Getgid()))
	e := ccEngine(t) // aucun compagnon : exec impossible (comme un compagnon en recréation ou injoignable)
	d := os.Getenv("FAKE_CC")
	_ = ccUser(t)
	_ = ccProjDir(t, d, "perso", "p", true)
	fs := CompanionDeleteFS{E: e, Cat: "perso", Proj: "p"}
	kind, _, err := fs.Lstat(ccCtx(t), "/space/PROJETS/perso/p")
	if err == nil {
		t.Fatalf("compagnon KO : Lstat doit renvoyer une erreur nommée, jamais « absent » (kind=%q)", kind)
	}
}

func TestCompanionDeleteFSLstatAbsentDefinitifEtPresent(t *testing.T) {
	fs, pd, _ := del373FS(t)
	kind, _, err := fs.Lstat(ccCtx(t), companionMountDir373("perso", "p"))
	if err != nil || kind != "dir" {
		t.Fatalf("dossier présent : %q %v", kind, err)
	}
	_ = os.RemoveAll(pd)
	kind, _, err = fs.Lstat(ccCtx(t), companionMountDir373("perso", "p"))
	if err != nil || kind != "" {
		t.Errorf("dossier réellement absent (réponse définitive du compagnon prêt) : %q %v", kind, err)
	}
}

// Un lien cassé n'est pas « absent » (ni « dossier »).
func TestCompanionDeleteFSLstatLienCasseNestPasAbsent(t *testing.T) {
	fs, pd, _ := del373FS(t)
	_ = os.RemoveAll(pd)
	if err := os.Symlink(filepath.Join(t.TempDir(), "nulle-part"), pd); err != nil {
		t.Fatal(err)
	}
	kind, _, err := fs.Lstat(ccCtx(t), companionMountDir373("perso", "p"))
	if err == nil && kind == "" {
		t.Error("un lien cassé ne doit pas être lu « absent »")
	}
}

type lstatKOFS struct{ LocalDeleteFS }

func (lstatKOFS) Lstat(context.Context, string) (string, time.Time, error) {
	return "", time.Time{}, errors.New("compagnon en cours de recréation")
}

// Delete : compagnon KO pendant l'étape dossier ⇒ OK=false, AUCUNE purge de trace, dossier intact, relance possible.
func TestDeleteCompagnonKOPendantLeDossierNePurgePasLaTrace373(t *testing.T) {
	ctx := context.Background()
	root, dir := cleanRepo(t)
	rec := &delRec{}
	tg := targetFor(t, dir, root, rec)
	ko := false
	tg.With = func(c context.Context, write bool, fn func(context.Context, DeleteFS) error) error {
		if write && ko {
			return fn(c, lstatKOFS{})
		}
		return fn(c, LocalDeleteFS{})
	}
	info, _ := DeleteInfo(ctx, tg)
	ko = true
	r := Delete(ctx, tg, DeleteRequest{Token: info.Token, DeleteStorage: true})
	if r.OK {
		t.Fatalf("suppression déclarée réussie alors que le compagnon est KO : %+v", r)
	}
	for _, c := range rec.calls {
		if c == "entrees" {
			t.Errorf("la trace a été purgée malgré l'échec : %v", rec.calls)
		}
	}
	for _, s := range r.Steps {
		if s.Name == "dossier" && s.OK && s.Skip {
			t.Errorf("étape dossier « sautée » (déjà supprimée) sur une panne : %+v", r.Steps)
		}
	}
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("dossier touché : %v", err)
	}
	// relance une fois le compagnon revenu : le dossier est supprimé et la trace purgée
	ko = false
	rec.calls = nil
	info, _ = DeleteInfo(ctx, tg)
	if r := Delete(ctx, tg, DeleteRequest{Token: info.Token, DeleteStorage: true, AcceptUnverified: true, ConfirmName: "p1"}); !r.OK {
		t.Fatalf("reprise : %+v", r)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("dossier non supprimé par la reprise")
	}
}

func itoa373s(n int) string { return intStr373(n) }

func intStr373(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

// ── M-B : « objet absent » seulement sur une phrase exacte du moteur ─────────────────────────────────

func docker373(t *testing.T, stderr string, code int) (Engine, string) {
	t.Helper()
	unixOnly(t)
	e := Engine{rcBackend(t)}
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	script := "#!/bin/sh\n[ \"$1\" = \"-H\" ] && shift 2\necho \"ARGV: $*\" >> '" + log + "'\ncase \"$1\" in inspect|ps) echo \"" + stderr + "\" >&2; exit " + intStr373(code) + " ;; esac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return e, log
}

func destructive373(log string) []string {
	b, _ := os.ReadFile(log)
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		for _, v := range []string{"ARGV: stop ", "ARGV: rm ", "ARGV: kill "} {
			if strings.HasPrefix(l, v) {
				out = append(out, l)
			}
		}
	}
	return out
}

func TestDeleteProjectObjectErreurDInfrastructureJamaisObjetAbsent(t *testing.T) {
	for _, msg := range []string{
		"Cannot connect to the Docker daemon at tcp://srv1:2376: dial tcp: lookup srv1: no such host",
		`exec: "docker": executable file not found in $PATH`,
		"Got permission denied while trying to connect to the Docker daemon socket",
		"error during connect: Get https://srv1/v1.24/containers/x/json: net/http: TLS handshake timeout",
		"open /etc/docker/ca.pem: no such file or directory",
	} {
		e, log := docker373(t, msg, 1)
		sp := Identity{}
		if err := sp.DeleteProjectObject(e, "cat", "proj"); err == nil {
			t.Errorf("%q lu « objet absent » (succès) : l'objet peut tourner encore", msg)
		}
		if d := destructive373(log); len(d) != 0 {
			t.Errorf("%q : commande destructive émise : %v", msg, d)
		}
	}
}

func TestDeleteProjectObjectObjetReellementAbsentReprise(t *testing.T) {
	// l'absence se lit sur la LISTE filtrée vide (réponse définitive de l'API, code 0), jamais sur un texte d'erreur
	e, log := docker373(t, "", 0)
	if err := (Identity{}).DeleteProjectObject(e, "cat", "proj"); err != nil {
		t.Errorf("liste filtrée vide : objet absent légitime = succès attendu : %v", err)
	}
	if d := destructive373(log); len(d) != 0 {
		t.Errorf("rien à supprimer, commande émise : %v", d)
	}
	// même une phrase « No such object » dans une ERREUR (code 1) n'est pas une preuve d'absence : erreur nommée, rien d'émis
	e, log = docker373(t, "Error: No such object: cl-x", 1)
	if err := (Identity{}).DeleteProjectObject(e, "cat", "proj"); err == nil {
		t.Error("une erreur de lecture n'est jamais un objet absent")
	}
	if d := destructive373(log); len(d) != 0 {
		t.Errorf("commande destructive sur une erreur : %v", d)
	}
}

func TestDeleteProjectObjectK8sErreurJamaisAbsentEtListeVideReprise(t *testing.T) {
	for _, msg := range []string{
		"Unable to connect to the server: dial tcp: lookup k: no such host",
		"Error from server (Forbidden): statefulsets.apps is forbidden: User cannot get resource",
		`exec: "kubectl": executable file not found in $PATH`,
	} {
		e, log := kubeFake340(t, `case "$*" in *"get statefulset"*) echo "`+msg+`" >&2; exit 1 ;; esac`)
		if err := (Identity{}).DeleteProjectObject(e, "cat", "proj"); err == nil {
			t.Errorf("%q lu « objet absent »", msg)
		}
		if b, _ := os.ReadFile(log); strings.Contains(string(b), "delete") {
			t.Errorf("%q : delete émis : %s", msg, b)
		}
	}
	// légitime : la liste filtrée est vide (--ignore-not-found) ⇒ succès, aucun delete
	e, log := kubeFake340(t, `case "$*" in *"get statefulset"*) : ;; esac`)
	if err := (Identity{}).DeleteProjectObject(e, "cat", "proj"); err != nil {
		t.Errorf("StatefulSet réellement absent : succès attendu : %v", err)
	}
	if b, _ := os.ReadFile(log); strings.Contains(string(b), "delete") {
		t.Errorf("delete émis sur un objet absent : %s", b)
	}
}

// ── m2 : Run du compagnon limité à des commandes de lecture connues ──────────────────────────────────

func TestCompanionDeleteFSRunRefuseUneCommandeDestructive(t *testing.T) {
	for _, argv := range [][]string{{"rm", "-rf", "/space/PROJETS/perso/p"}, {"sh", "-c", "rm -rf /space/PROJETS/perso/p"}, {"find", "/space/PROJETS/perso/p", "-delete"}, {"sudo", "id"}} {
		fs, pd, _ := del373FS(t) // un projet neuf par commande
		if _, err := fs.Run(ccCtx(t), nil, argv...); err == nil {
			t.Errorf("Run(%v) accepté : seules les lectures fixes (git, find sans -delete, head, realpath, test) sont admises", argv)
		}
		if _, err := os.Stat(filepath.Join(pd, "src", "a.go")); err != nil {
			t.Errorf("Run(%v) : le projet a été touché : %v", argv, err)
		}
	}
}

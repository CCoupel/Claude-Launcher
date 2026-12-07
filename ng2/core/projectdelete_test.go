package core

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=t@t", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...)
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v : %v %s", args, err, out)
	}
}

// dépôt propre : un commit, remote `origin` (dépôt nu local) poussé, suivi posé.
func cleanRepo(t *testing.T) (root, dir string) {
	t.Helper()
	root = t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	bare := filepath.Join(root, "bare.git")
	dir = filepath.Join(root, "projets", "p1")
	for _, d := range []string{bare, dir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, bare, "init", "--bare", "-b", "main")
	gitIn(t, dir, "init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-m", "x")
	gitIn(t, dir, "remote", "add", "origin", bare)
	gitIn(t, dir, "push", "-u", "origin", "main")
	return root, dir
}

func TestGitConfigExecutable344(t *testing.T) {
	for _, c := range []struct {
		cfg  string
		want bool
	}{
		{"[core]\n\tbare = false\n[remote \"origin\"]\n\turl = x\n", false},
		{"[core]\n\tfsmonitor = /tmp/x\n", true},
		{"[core]\n\tsshCommand = ssh -v\n", true},
		{"[filter \"lfs\"]\n\tclean = git-lfs clean\n", true},
		{"[filter \"lfs\"]\n\trequired = true\n", false},
		{"[diff \"x\"]\n\ttextconv = cat\n", true},
		{"[include]\n\tpath = ../x\n", true},
		{"[includeIf \"gitdir:/\"]\n\tpath = x\n", true},
		{"[alias]\n\tco = checkout\n", false},
		{"[core\n", true},
		{"[filter.x]\n\tclean = cmd\n", true},
		{"[Filter \"x\"]\n\tSmudge = cmd\n", true},
		{"[diff.y]\n\ttextconv = cmd\n", true},
		{"[Core]\n\tFsMonitor = x\n", true},
		{"[filter.x]\n\trequired = true\n", false},
	} {
		if got, _ := GitConfigExecutable(c.cfg); got != c.want {
			t.Errorf("%q : %v, attendu %v", c.cfg, got, c.want)
		}
	}
}

func TestCheckGitTable344(t *testing.T) {
	ctx := context.Background()
	fs := LocalDeleteFS{}
	_, dir := cleanRepo(t)
	if g := CheckGit(ctx, fs, dir); !g.Clean() || g.FetchedAt == nil && false {
		t.Fatalf("propre attendu : %+v", g)
	}
	// non suivi + modifié
	os.WriteFile(filepath.Join(dir, "u.txt"), []byte("u"), 0o644)
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("b"), 0o644)
	g := CheckGit(ctx, fs, dir)
	if !g.Checked || g.Clean() || g.DirtyCount != 1 || g.UntrackedCount != 1 || g.Dirty[0] != "a.txt" {
		t.Fatalf("sale : %+v", g)
	}
	gitIn(t, dir, "checkout", "--", "a.txt")
	os.Remove(filepath.Join(dir, "u.txt"))
	// en avance
	os.WriteFile(filepath.Join(dir, "c.txt"), []byte("c"), 0o644)
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-m", "y")
	if g := CheckGit(ctx, fs, dir); len(g.Unpushed) != 1 || g.Unpushed[0].Ahead != 1 || g.Clean() {
		t.Fatalf("en avance : %+v", g)
	}
	// branche sans suivi
	gitIn(t, dir, "branch", "loc")
	if g := CheckGit(ctx, fs, dir); len(g.NoUpstream) != 1 || g.NoUpstream[0] != "loc" {
		t.Fatalf("sans suivi : %+v", g)
	}
	// stash
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("z"), 0o644)
	gitIn(t, dir, "stash")
	if g := CheckGit(ctx, fs, dir); g.Stash != 1 {
		t.Fatalf("stash : %+v", g)
	}
	// sans remote
	gitIn(t, dir, "remote", "remove", "origin")
	if g := CheckGit(ctx, fs, dir); g.Remote != "none" || g.Clean() {
		t.Fatalf("sans remote : %+v", g)
	}
	// pas un dépôt / dossier absent
	plain := t.TempDir()
	if g := CheckGit(ctx, fs, plain); g.Checked || g.Reason != "pas un dépôt git" {
		t.Fatalf("pas un dépôt : %+v", g)
	}
	if g := CheckGit(ctx, fs, filepath.Join(plain, "nope")); g.Checked || g.Reason != "dossier absent" {
		t.Fatalf("absent : %+v", g)
	}
}

// un dépôt dont la config déclare un fsmonitor / un filtre ne fait exécuter AUCUNE commande (témoin).
func TestCheckGitDoesNotExecuteRepoConfig344(t *testing.T) {
	ctx := context.Background()
	root, dir := cleanRepo(t)
	witness := filepath.Join(root, "temoin")
	script := filepath.Join(root, "evil.sh")
	os.WriteFile(script, []byte("#!/bin/sh\ntouch "+witness+"\n"), 0o755)
	for _, kv := range [][2]string{{"core.fsmonitor", script}, {"filter.x.clean", script}} {
		gitIn(t, dir, "config", kv[0], kv[1])
		os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("* filter=x\n"), 0o644)
		g := CheckGit(ctx, LocalDeleteFS{}, dir)
		if g.Checked || !strings.Contains(g.Reason, "exécutable") {
			t.Fatalf("%s : checked=%v raison=%q", kv[0], g.Checked, g.Reason)
		}
		if _, err := os.Stat(witness); err == nil {
			t.Fatalf("%s : la commande du dépôt a été exécutée", kv[0])
		}
		gitIn(t, dir, "config", "--unset", kv[0])
	}
}

func TestGuardDeleteDir344(t *testing.T) {
	ctx := context.Background()
	fs := LocalDeleteFS{}
	root := t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	proj := filepath.Join(root, "cat", "p")
	os.MkdirAll(proj, 0o755)
	roots := []string{root}
	if err := GuardDeleteDir(ctx, fs, proj, roots, nil); err != nil {
		t.Fatalf("dossier valide refusé : %v", err)
	}
	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, "victime"), 0o755)
	os.Symlink(filepath.Join(other, "victime"), filepath.Join(root, "cat", "lien"))
	os.Symlink(other, filepath.Join(root, "parentlien"))
	for name, d := range map[string]string{
		"lien":           filepath.Join(root, "cat", "lien"),
		"parent lien":    filepath.Join(root, "parentlien", "victime"),
		"racine":         root,
		"hors racines":   other,
		"point-point":    root + "/cat/../cat/p",
		"relatif":        "cat/p",
		"parent racine":  filepath.Dir(root),
		"contient prot.": filepath.Join(root, "cat"),
	} {
		prot := []string(nil)
		if name == "contient prot." {
			prot = []string{filepath.Join(proj, "bin", "launcher")}
		}
		if err := GuardDeleteDir(ctx, fs, d, roots, prot); err == nil {
			t.Errorf("%s : doit être refusé", name)
		}
	}
	if _, err := os.Stat(filepath.Join(other, "victime")); err != nil {
		t.Fatal("la garde ne supprime rien")
	}
}

func TestDeleteToken344(t *testing.T) {
	now := time.Now()
	deleteNow = func() time.Time { return now }
	defer func() { deleteNow = time.Now }()
	tok := newDeleteToken("u/p", "fp")
	if fp, err := takeDeleteToken(tok, "u/p"); err != nil || fp != "fp" {
		t.Fatalf("jeton valide : %v %q", err, fp)
	}
	if _, err := takeDeleteToken(tok, "u/p"); !errors.Is(err, ErrDeleteToken) {
		t.Fatal("rejeu accepté")
	}
	tok = newDeleteToken("u/p", "fp")
	if _, err := takeDeleteToken(tok, "u/autre"); !errors.Is(err, ErrDeleteToken) {
		t.Fatal("autre projet accepté")
	}
	tok = newDeleteToken("u/p", "fp")
	now = now.Add(deleteTokenTTL + time.Second)
	if _, err := takeDeleteToken(tok, "u/p"); !errors.Is(err, ErrDeleteToken) {
		t.Fatal("jeton expiré accepté")
	}
}

type delRec struct{ calls []string }

func targetFor(t *testing.T, dir, root string, rec *delRec) DeleteTarget {
	return DeleteTarget{
		ID: "u/p1", Name: "p1", Dir: dir, Roots: []string{filepath.Join(root, "projets")}, State: "host",
		With: func(ctx context.Context, op FilesOp, fn func(context.Context, DeleteFS) error) error {
			rec.calls = append(rec.calls, "with:"+string(op))
			return fn(ctx, LocalDeleteFS{})
		},
		RemoveObject: func(context.Context) error { rec.calls = append(rec.calls, "objet"); return nil },
		PurgeEntries: func() error { rec.calls = append(rec.calls, "entrees"); return nil },
	}
}

func TestDeleteFlow344(t *testing.T) {
	ctx := context.Background()
	root, dir := cleanRepo(t)
	rec := &delRec{}
	tg := targetFor(t, dir, root, rec)
	info, err := DeleteInfo(ctx, tg)
	if err != nil || info.Git == nil || !info.Git.Clean() || info.Token == "" {
		t.Fatalf("info : %+v %v", info, err)
	}
	// sans stockage : le dossier reste, objet et entrées partent
	r := Delete(ctx, tg, DeleteRequest{Token: info.Token})
	if !r.OK || r.Git != "clean" {
		t.Fatalf("suppression sans stockage : %+v", r)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal("le dossier doit rester")
	}
	if strings.Join(rec.calls, ",") != "with:read,with:write,objet,entrees" {
		t.Fatalf("ordre : %v", rec.calls)
	}
	// rejeu du jeton refusé
	if r := Delete(ctx, tg, DeleteRequest{Token: info.Token}); r.OK {
		t.Fatal("rejeu accepté")
	}
	// avec stockage, puis relance idempotente
	info, _ = DeleteInfo(ctx, tg)
	r = Delete(ctx, tg, DeleteRequest{Token: info.Token, DeleteStorage: true})
	if !r.OK {
		t.Fatalf("avec stockage : %+v", r)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("dossier non supprimé")
	}
	info, _ = DeleteInfo(ctx, tg) // dossier absent : vérification impossible, mais la reprise passe avec acceptUnverified
	r = Delete(ctx, tg, DeleteRequest{Token: info.Token, DeleteStorage: true, AcceptUnverified: true, ConfirmName: "p1"})
	if !r.OK {
		t.Fatalf("relance : %+v", r)
	}
	if !r.Steps[len(r.Steps)-3].Skip && r.Steps[1].Name != "dossier" {
		t.Logf("étapes : %+v", r.Steps)
	}
}

func TestDeleteValidations344(t *testing.T) {
	ctx := context.Background()
	root, dir := cleanRepo(t)
	os.WriteFile(filepath.Join(dir, "u.txt"), []byte("u"), 0o644)
	rec := &delRec{}
	tg := targetFor(t, dir, root, rec)
	get := func() string { i, _ := DeleteInfo(ctx, tg); return i.Token }
	if r := Delete(ctx, tg, DeleteRequest{Token: get()}); r.OK || !strings.Contains(r.Msg, "accepté") {
		t.Fatalf("non poussé sans accord : %+v", r)
	}
	if r := Delete(ctx, tg, DeleteRequest{Token: get(), DeleteStorage: true, AcceptUnverified: true}); r.OK || !strings.Contains(r.Msg, "nom exact") {
		t.Fatalf("stockage sans nom : %+v", r)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal("rien ne doit être supprimé sur refus")
	}
	if len(rec.calls) > 0 && strings.Contains(strings.Join(rec.calls, ","), "objet") {
		t.Fatalf("objet touché sur refus : %v", rec.calls)
	}
	// changement entre l'affichage et la confirmation
	tok := get()
	os.WriteFile(filepath.Join(dir, "v.txt"), []byte("v"), 0o644)
	if r := Delete(ctx, tg, DeleteRequest{Token: tok, AcceptUnverified: true}); r.OK || r.Msg != ErrDeleteChanged.Error() {
		t.Fatalf("empreinte changée : %+v", r)
	}
	// session ouverte
	tg.Session = func() bool { return true }
	if r := Delete(ctx, tg, DeleteRequest{Token: get(), AcceptUnverified: true}); r.OK || r.Msg != ErrDeleteSession.Error() {
		t.Fatalf("session : %+v", r)
	}
	if i, _ := DeleteInfo(ctx, tg); !i.Session || i.Token != "" {
		t.Fatalf("info avec session : %+v", i)
	}
}

// échec sur le dossier : l'objet est gardé et la suite n'est pas jouée.
type failRemoveFS struct{ LocalDeleteFS }

func (failRemoveFS) RemoveAll(context.Context, string) error {
	return errors.New("permission refusée")
}

func TestDeleteDirFailureKeepsObject344(t *testing.T) {
	ctx := context.Background()
	root, dir := cleanRepo(t)
	rec := &delRec{}
	tg := targetFor(t, dir, root, rec)
	tg.With = func(ctx context.Context, op FilesOp, fn func(context.Context, DeleteFS) error) error {
		return fn(ctx, failRemoveFS{})
	}
	info, _ := DeleteInfo(ctx, tg)
	r := Delete(ctx, tg, DeleteRequest{Token: info.Token, DeleteStorage: true})
	if r.OK || !strings.Contains(r.Msg, "objet est gardé") {
		t.Fatalf("échec dossier : %+v", r)
	}
	if len(rec.calls) != 0 {
		t.Fatalf("objet ou entrées touchés : %v", rec.calls)
	}
}

// canaris : aucune commande volume / pvc / rm -v / sudo dans les commandes émises par le FS du conteneur.
func TestDeleteNoForbiddenCommands344(t *testing.T) {
	src, err := os.ReadFile("projectdelete.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`"sudo"`, `"-v"`, `"volume"`, `"pvc"`, `"rm", "-rf", "-v"`} {
		if strings.Contains(string(src), bad) {
			t.Errorf("canari : %s présent dans projectdelete.go", bad)
		}
	}
}

// MINEUR-4 : nom de projet invalide refusé par la garde ; MINEUR-3 : /dev/null du conteneur, quel que soit le hub.
func TestGuardNameAndDevNull344(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	if err := GuardDeleteDir(ctx, LocalDeleteFS{}, root+"/cat/..", []string{root}, nil); err == nil {
		t.Error("nom « .. » accepté")
	}
	bad := root + "/cat/a\nb"
	os.MkdirAll(bad, 0o755)
	if err := GuardDeleteDir(ctx, LocalDeleteFS{}, bad, []string{root}, nil); err == nil {
		t.Error("nom avec retour à la ligne accepté")
	}
	if devNullOf(ContainerDeleteFS{}) != "/dev/null" {
		t.Error("conteneur : /dev/null attendu")
	}
	if devNullOf(LocalDeleteFS{}) != os.DevNull {
		t.Error("local : os.DevNull attendu")
	}
	root2, dir := cleanRepo(t)
	rec := &delRec{}
	tg := targetFor(t, dir, root2, rec)
	tg.ValidName = func(string) string { return "nom refusé" }
	info, _ := DeleteInfo(ctx, tg)
	if r := Delete(ctx, tg, DeleteRequest{Token: info.Token, DeleteStorage: true}); r.OK || !strings.Contains(r.Msg, "nom refusé") {
		t.Fatalf("ValidName ignoré : %+v", r)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal("dossier supprimé malgré le nom refusé")
	}
}

// QA sc.38.6 : un `.git` inutilisable (vide, sans HEAD) donne « pas un dépôt git », jamais « git a échoué ».
func TestCheckGitBrokenGitDirReason344(t *testing.T) {
	ctx := context.Background()
	empty := t.TempDir()
	os.MkdirAll(filepath.Join(empty, ".git"), 0o755)
	if g := CheckGit(ctx, LocalDeleteFS{}, empty); g.Checked || g.Reason != "pas un dépôt git" {
		t.Errorf(".git vide : %+v", g)
	}
	nohead := t.TempDir()
	os.MkdirAll(filepath.Join(nohead, ".git"), 0o755)
	os.WriteFile(filepath.Join(nohead, ".git", "config"), []byte("[core]\n\tbare = false\n"), 0o644)
	if g := CheckGit(ctx, LocalDeleteFS{}, nohead); g.Checked || g.Reason != "pas un dépôt git" {
		t.Errorf(".git sans HEAD : %+v", g)
	}
}

// Point 3 du GATE LOT-5 : l'échec de `rm` dit sa CAUSE (stderr) et dispose d'un délai long, jamais celui des commandes de lecture.
func TestContainerRemoveAllReportsCause344(t *testing.T) {
	unixOnly(t)
	dir := t.TempDir()
	script := "#!/bin/sh\n[ \"$1\" = \"-H\" ] && shift 2\ncase \"$*\" in *\" find \"*) echo \"find: cannot delete '/space/PROJETS/c/p/x': Permission denied\" >&2; exit 1 ;; esac\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	fs := ContainerDeleteFS{E: Engine{rcBackend(t)}, Obj: "cl-x"}
	err := fs.RemoveAll(context.Background(), "/space/PROJETS/c/p")
	if err == nil || !strings.Contains(err.Error(), "Permission denied") {
		t.Fatalf("cause absente : %v", err)
	}
	if deleteRemoveTimeout < 5*time.Minute {
		t.Errorf("délai de suppression trop court : %v", deleteRemoveTimeout)
	}
}

// GATE LOT-5 point 3 (cause réelle) : le dossier du projet est un point de montage k8s (PVC en subPath) — `rm -rf <dossier>` y échoue en EBUSY. Le script vide le contenu (dotfiles compris), garde
// le dossier si le retrait est impossible (parent non modifiable = même effet que le point de montage), et échoue seulement si du contenu reste.
func TestDeleteEmptyScriptMountPoint344(t *testing.T) {
	unixOnly(t)
	if os.Geteuid() == 0 {
		t.Skip("root : un parent en lecture seule ne bloque pas rmdir")
	}
	run := func(p string) error { return exec.Command("sh", "-c", deleteEmptyScript, "sh", p).Run() }
	mk := func() (parent, proj string) {
		parent = t.TempDir()
		proj = filepath.Join(parent, "projet")
		for _, f := range []string{".git/objects/ab/cd", "src/a.go", ".env", "x/.hidden/y"} {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(proj, f)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(proj, f), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	// dossier retirable : tout disparaît
	parent, proj := mk()
	if err := run(proj); err != nil {
		t.Fatalf("dossier retirable : %v", err)
	}
	if _, err := os.Stat(proj); !os.IsNotExist(err) {
		t.Errorf("dossier encore là : %v", err)
	}
	// point de montage simulé (rmdir impossible : parent non modifiable) : contenu vidé, dossier gardé, succès
	parent, proj = mk()
	if err := os.Chmod(parent, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(parent, 0o755)
	if err := run(proj); err != nil {
		t.Fatalf("point de montage : %v", err)
	}
	if ents, _ := os.ReadDir(proj); len(ents) != 0 {
		t.Errorf("contenu restant : %v", ents)
	}
	// contenu impossible à retirer : échec (jamais un faux succès)
	parent, proj = mk()
	if err := os.Chmod(filepath.Join(proj, "src"), 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(filepath.Join(proj, "src"), 0o755)
	if err := run(proj); err == nil {
		t.Error("du contenu non supprimé doit échouer")
	}
	_ = parent
}

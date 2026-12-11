package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Audit sécurité LOT-2 : M1 (configuration git effective, échec fermé), M2 (identité opposée dans le même exec que la suppression), m5 (lectures du compagnon limitées au projet, liens refusés).

func gitCfgOK373(t *testing.T, dir string) GitCheck {
	t.Helper()
	return CheckGit(context.Background(), LocalDeleteFS{}, dir)
}

// M1 : une ligne > 64 Kio en tête fait s'arrêter l'ancien scanner SANS erreur ; un filter.clean placé après doit être refusé.
func TestCheckGitLigneLongueEtFilterCleanRefuse373(t *testing.T) {
	_, dir := cleanRepo(t)
	cfg := filepath.Join(dir, ".git", "config")
	b, _ := os.ReadFile(cfg)
	long := "# " + strings.Repeat("x", 70<<10) + "\n"
	if err := os.WriteFile(cfg, []byte(long+string(b)+"[filter \"x\"]\n\tclean = touch /tmp/cl-pwned-373\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("* filter=x\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("modifié"), 0o644)
	g := gitCfgOK373(t, dir)
	if g.Checked {
		t.Fatalf("filter.clean après une ligne de 70 Kio accepté : %+v", g)
	}
	if _, err := os.Stat("/tmp/cl-pwned-373"); err == nil {
		_ = os.Remove("/tmp/cl-pwned-373")
		t.Fatal("la commande du filtre a été EXÉCUTÉE")
	}
}

// M1 : la configuration effective (git config --list) est refusée même quand le pré-scan du fichier ne la voit pas (include, commondir, config.worktree).
func TestCheckGitRedirectionsEtConfigEffectiveRefusees373(t *testing.T) {
	for name, mut := range map[string]func(t *testing.T, dir string){
		"commondir": func(t *testing.T, dir string) {
			_ = os.WriteFile(filepath.Join(dir, ".git", "commondir"), []byte("../elsewhere\n"), 0o644)
		},
		"config.worktree": func(t *testing.T, dir string) {
			_ = os.WriteFile(filepath.Join(dir, ".git", "config.worktree"), []byte("[core]\n\tfsmonitor = /bin/true\n"), 0o644)
		},
		"gitdir": func(t *testing.T, dir string) {
			_ = os.WriteFile(filepath.Join(dir, ".git", "gitdir"), []byte("/x\n"), 0o644)
		},
		"worktreeConfig": func(t *testing.T, dir string) {
			f := filepath.Join(dir, ".git", "config")
			b, _ := os.ReadFile(f)
			_ = os.WriteFile(f, append(b, []byte("[extensions]\n\tworktreeConfig = true\n")...), 0o644)
		},
		"alias": func(t *testing.T, dir string) {
			f := filepath.Join(dir, ".git", "config")
			b, _ := os.ReadFile(f)
			_ = os.WriteFile(f, append(b, []byte("[alias]\n\tst = !sh -c id\n")...), 0o644)
		},
		"textconv": func(t *testing.T, dir string) {
			f := filepath.Join(dir, ".git", "config")
			b, _ := os.ReadFile(f)
			_ = os.WriteFile(f, append(b, []byte("[diff \"x\"]\n\ttextconv = id\n")...), 0o644)
		},
		"credential": func(t *testing.T, dir string) {
			f := filepath.Join(dir, ".git", "config")
			b, _ := os.ReadFile(f)
			_ = os.WriteFile(f, append(b, []byte("[credential]\n\thelper = !id\n")...), 0o644)
		},
	} {
		_, dir := cleanRepo(t)
		mut(t, dir)
		if g := gitCfgOK373(t, dir); g.Checked {
			t.Errorf("%s : accepté (%+v)", name, g)
		}
	}
	// un dépôt ordinaire reste accepté
	_, dir := cleanRepo(t)
	if g := gitCfgOK373(t, dir); !g.Checked {
		t.Errorf("dépôt ordinaire refusé : %+v", g)
	}
}

func TestGitConfigListExecutableTronque373(t *testing.T) {
	pinned := "core.fsmonitor\nfalse\x00core.hookspath\n/dev/null\x00core.untrackedcache\nfalse\x00diff.ignoresubmodules\nall\x00"
	if exec, _ := GitConfigListExecutableDev([]byte("core.bare\nfalse"), "/dev/null"); !exec { // pas de \0 final : sortie tronquée = échec fermé
		t.Error("sortie tronquée acceptée")
	}
	if exec, _ := GitConfigListExecutableDev(nil, "/dev/null"); !exec { // sortie vide : jamais « saine » (nos -c y figurent toujours)
		t.Error("sortie vide acceptée")
	}
	if exec, _ := GitConfigListExecutableDev([]byte("core.bare\nfalse\x00user.name\nn\x00"), "/dev/null"); !exec { // sans nos 4 clés épinglées : lecture suspecte
		t.Error("sortie sans les clés épinglées acceptée")
	}
	if exec, _ := GitConfigListExecutableDev([]byte("core.bare\nfalse\x00user.name\nn\x00" + pinned), "/dev/null"); exec {
		t.Error("configuration inoffensive (avec nos -c) refusée")
	}
	if exec, _ := GitConfigListExecutableDev([]byte("core.fsmonitor\n/bin/evil\x00" + pinned), "/dev/null"); !exec {
		t.Error("core.fsmonitor exécutable accepté")
	}
	for _, k := range []string{"trace2.eventtarget", "trace2.normaltarget", "foo.command", "trace2.perftarget"} {
		if exec, _ := GitConfigListExecutableDev([]byte(k + "\n/tmp/x\x00" + pinned), "/dev/null"); !exec {
			t.Errorf("%s accepté", k)
		}
	}
}

// M2 : le dossier est remplacé (autre inode) entre la preuve d'identité et la suppression : le script oppose l'identité DANS LE MÊME exec ⇒ rien n'est supprimé.
func TestRemoveAllWithIDDossierSubstitueRienSupprime373(t *testing.T) {
	fs, pd, _ := del373FS(t)
	dir := companionMountDir373("perso", "p")
	id, err := fs.DirID(ccCtx(t), dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Rename(pd, pd+".ancien") // un autre dossier (autre inode) prend la place
	if err := os.Mkdir(pd, 0o755); err != nil {
		t.Fatal(err)
	}
	canary := filepath.Join(pd, "autre-projet.txt")
	_ = os.WriteFile(canary, []byte("ne jamais supprimer"), 0o644)
	if err := fs.RemoveAllWithID(ccCtx(t), dir, id); err == nil {
		t.Fatal("suppression acceptée sur un dossier substitué")
	}
	if _, err := os.Stat(canary); err != nil {
		t.Errorf("le dossier substitué a été vidé : %v", err)
	}
	// même identité : suppression normale
	fs2, pd2, _ := del373FS(t)
	id2, _ := fs2.DirID(ccCtx(t), dir)
	if err := fs2.RemoveAllWithID(ccCtx(t), dir, id2); err != nil {
		t.Fatalf("identité égale : %v", err)
	}
	if _, err := os.Stat(pd2); !os.IsNotExist(err) {
		t.Error("dossier non supprimé avec l'identité attendue")
	}
}

// m5 : lectures/git limités au dossier de CE projet ; lien refusé.
func TestCompanionDeleteFSLecturesLimiteesAuProjet373(t *testing.T) {
	fs, pd, _ := del373FS(t)
	other := "/space/PROJETS/perso/autre"
	if _, err := fs.ReadFile(ccCtx(t), other+"/x", 100); err == nil || !strings.Contains(err.Error(), "refus") {
		t.Errorf("lecture d'un autre projet : %v", err)
	}
	if _, _, err := fs.Lstat(ccCtx(t), other); err == nil {
		t.Error("Lstat d'un autre projet accepté")
	}
	if _, err := fs.DirID(ccCtx(t), other); err == nil {
		t.Error("DirID d'un autre projet accepté")
	}
	if _, err := fs.Run(ccCtx(t), gitHardEnv("/dev/null"), gitArgv(other, "/dev/null", "status", "--porcelain=v1", "--untracked-files=normal", "--no-renames")...); err == nil || !strings.Contains(err.Error(), "refus") {
		t.Errorf("git dans un autre dossier : %v", err)
	}
	for _, a := range [][]string{{"status", "--porcelain=v1", "-uall"}, {"for-each-ref", "--format=%(contents)", "refs/heads"}, {"config", "--get", "core.editor"}, {"config", "--list"}} {
		if _, err := fs.Run(ccCtx(t), gitHardEnv("/dev/null"), gitArgv(companionMountDir373("perso", "p"), "/dev/null", a...)...); err == nil {
			t.Errorf("arguments libres acceptés : %v", a)
		}
	}
	// un lien dans le projet n'est pas lu
	if err := os.Symlink("/etc/hostname", filepath.Join(pd, "lien")); err == nil {
		if b, err := fs.ReadFile(ccCtx(t), companionMountDir373("perso", "p")+"/lien", 100); err == nil {
			t.Errorf("lien lu : %q", b)
		}
	}
	if _, err := fs.ReadFile(ccCtx(t), companionMountDir373("perso", "p")+"/src/a.go", 100); err != nil {
		t.Errorf("fichier ordinaire du projet : %v", err)
	}
}

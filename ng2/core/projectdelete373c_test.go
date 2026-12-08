package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Revue LOT-2.3 (2e passe) : m-1 identité stable, m-2 Run = git de lecture épinglé, m-3 « absent » seulement si l'ancêtre est traversable.

// m-1 : l'identité ne porte JAMAIS le numéro de périphérique (instable sur FUSE/MooseFS/NFS) ; elle est stable d'un appel à l'autre ; format v2.
func TestCompanionDeleteFSDirIDSansPeripheriqueEtStable373(t *testing.T) {
	fs, pd, _ := del373FS(t)
	a, err := fs.DirID(ccCtx(t), companionMountDir373("perso", "p"))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := fs.DirID(ccCtx(t), companionMountDir373("perso", "p"))
	if a != b || !strings.HasPrefix(a, "v2:") {
		t.Errorf("identité instable ou format inattendu : %q / %q", a, b)
	}
	if strings.Count(strings.TrimPrefix(a, "v2:"), ":") > 1 {
		t.Errorf("trop de champs (périphérique ?) : %q", a)
	}
	// un autre dossier (autre inode) a une autre identité
	// (l'ancien dossier est GARDÉ à côté : deux inodes distincts garantis, jamais un inode recyclé par le système de fichiers)
	if err := os.Rename(pd, pd+".ancien"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(pd, 0o755); err != nil {
		t.Fatal(err)
	}
	c, err := fs.DirID(ccCtx(t), companionMountDir373("perso", "p"))
	if err != nil || c == "" || c == a {
		t.Errorf("un autre dossier doit avoir une autre identité : %q (ancienne %q) %v", c, a, err)
	}
}

// m-2 : Run n'exécute que le git durci de CheckGit, sous-commandes de lecture ; rien d'autre.
func TestCompanionDeleteFSRunGitEpingle373(t *testing.T) {
	fs, pd, _ := del373FS(t)
	dir := companionMountDir373("perso", "p")
	hard := gitArgv(dir, "/dev/null", "status", "--porcelain=v1", "--untracked-files=normal", "--no-renames")
	if _, err := fs.Run(ccCtx(t), gitHardEnv("/dev/null"), hard...); err != nil && strings.Contains(err.Error(), "refusé") {
		t.Fatalf("le git de CheckGit doit passer : %v", err)
	}
	bad := [][]string{
		{"find", dir, "-fprintf", "/space/PROJETS/x", "%p"},
		{"head", "-c", "1", dir},
		{"realpath", dir}, {"test", "-e", dir}, {"stat", dir},
		{"git"}, {"git", "status"},
		gitArgv(dir, "/dev/null", "clean", "-fdx"),
		gitArgv(dir, "/dev/null", "gc"),
		gitArgv(dir, "/dev/null", "remote", "add", "x", "/tmp/y"),
		gitArgv(dir, "/dev/null", "remote", "set-url", "origin", "/tmp/y"),
		gitArgv(dir, "/dev/null", "remote", "prune", "origin"),
		gitArgv(dir, "/dev/null", "remote", "remove", "origin"),
		gitArgv(dir, "/dev/null", "stash", "drop"),
		gitArgv(dir, "/dev/null", "rev-parse", "--git-dir", "--output=x"),
		gitArgv(dir, "/dev/null", "status", "--output=/space/PROJETS/x"),
		[]string{"git", "-C", dir, "-c", "core.fsmonitor=/bin/sh", "-c", "core.hooksPath=/dev/null", "-c", "core.untrackedCache=false", "-c", "diff.ignoreSubmodules=all", "status"},
		[]string{"git", "-C", dir, "-c", "alias.x=!rm -rf /", "-c", "core.hooksPath=/dev/null", "-c", "core.untrackedCache=false", "-c", "diff.ignoreSubmodules=all", "x"},
		{"git", "--exec-path=/tmp", "-C", dir, "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null", "-c", "core.untrackedCache=false", "-c", "diff.ignoreSubmodules=all", "status"},
	}
	for _, argv := range bad {
		if _, err := fs.Run(ccCtx(t), nil, argv...); err == nil || !strings.Contains(err.Error(), "refus") {
			t.Errorf("Run(%v) doit être refusé : %v", argv, err)
		}
	}
	if _, err := os.Stat(filepath.Join(pd, "src", "a.go")); err != nil {
		t.Errorf("projet touché : %v", err)
	}
}

// m-3 : un ancêtre non traversable (EACCES) n'est jamais « absent » ; un dossier réellement absent (parent traversable) l'est.
func TestCompanionDeleteFSLstatAncetreNonTraversableErreur373(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root traverse tout")
	}
	fs, pd, _ := del373FS(t)
	cat := filepath.Dir(pd)
	if err := os.Chmod(cat, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(cat, 0o755) })
	kind, _, err := fs.Lstat(ccCtx(t), companionMountDir373("perso", "p"))
	if err == nil {
		t.Fatalf("ancêtre non traversable lu « absent » ou présent sans erreur (kind=%q)", kind)
	}
	_ = os.Chmod(cat, 0o755)
	_ = os.RemoveAll(pd)
	if kind, _, err := fs.Lstat(ccCtx(t), companionMountDir373("perso", "p")); err != nil || kind != "" {
		t.Errorf("dossier réellement absent : %q %v", kind, err)
	}
	// catégorie absente aussi : absent (le plus proche ancêtre existant est traversable)
	_ = os.RemoveAll(cat)
	if kind, _, err := fs.Lstat(ccCtx(t), companionMountDir373("perso", "p")); err != nil || kind != "" {
		t.Errorf("catégorie absente : %q %v", kind, err)
	}
}

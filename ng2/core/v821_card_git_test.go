package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// #416 (audit M1) : la carte ne lance JAMAIS un filtre / fsmonitor / sshCommand déclaré par le .git/config du projet ; un dépôt sain reste lu.
func cardRun(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command("sh", "-c", userCardScript, "sh", dir).Output()
	if err != nil {
		t.Fatalf("script de carte : %v", err)
	}
	return string(out)
}

func cardRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	d := t.TempDir()
	run := func(args ...string) {
		c := exec.Command("git", append([]string{"-C", d, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v : %v %s", args, err, out)
		}
	}
	run("init", "-q")
	if err := os.WriteFile(filepath.Join(d, "f.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, ".gitattributes"), []byte("* filter=x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "f.txt")
	run("commit", "-q", "-m", "init")
	return d
}

func TestV821CarteGitSainLu416(t *testing.T) {
	d := cardRepo(t)
	if out := cardRun(t, d); !strings.HasPrefix(out, "R\n") {
		t.Fatalf("dépôt sain : carte attendue, vu %q", out)
	}
}

func TestV821CarteGitConfigHostileNExecuteRien416(t *testing.T) {
	for name, cfg := range map[string]string{
		"filter":        "\n[filter \"x\"]\n\tclean = sh -c 'touch MARK'\n",
		"fsmonitor":     "\n[core]\n\tfsmonitor = touch MARK\n",
		"sshCommand":    "\n[core]\n\tsshCommand = touch MARK\n",
		"include":       "\n[include]\n\tpath = /tmp/x\n",
		"en-tête diff":  "\n[diff \"x\"] textconv = touch MARK\n",
		"en-tête core":  "\n[core] fsmonitor = touch MARK\n",
		"en-tête tab":   "\n[core]\tsshCommand=touch MARK\n",
		"casse":         "\n[CORE]\n\tFsMonitor = touch MARK\n",
		"espaces":       "\n[ filter \"x\" ]\n   CLEAN   =   touch MARK\n",
		"tab avant clé": "\n[core]\n\t\tsshCOMMAND\t=\ttouch MARK\n",
		"worktree":      "\n[core]\n\tworktree = /tmp\n",
	} {
		t.Run(name, func(t *testing.T) {
			d := cardRepo(t)
			mark := filepath.Join(d, "MARK")
			f, err := os.OpenFile(filepath.Join(d, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0o600)
			if err != nil {
				t.Fatal(err)
			}
			f.WriteString(strings.ReplaceAll(cfg, "MARK", mark))
			f.Close()
			if err := os.WriteFile(filepath.Join(d, "f.txt"), []byte("modifié\n"), 0o644); err != nil { // « stat-dirty » : git status relirait le fichier (filtre clean)
				t.Fatal(err)
			}
			out := cardRun(t, d)
			if _, err := os.Stat(mark); err == nil {
				t.Fatal("commande du .git/config exécutée")
			}
			if strings.Contains(out, "R\n") || strings.Contains(out, "S ") {
				t.Errorf("aucun git attendu sur un dépôt à configuration exécutable : %q", out)
			}
			if !strings.Contains(out, "F f.txt") {
				t.Errorf("la liste des fichiers reste affichée : %q", out)
			}
		})
	}
}

// .git redirigé (fichier gitdir, commondir) : jamais lu.
func TestV821CarteGitRedirectionRefusee416(t *testing.T) {
	d := cardRepo(t)
	if err := os.WriteFile(filepath.Join(d, ".git", "commondir"), []byte("../elsewhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := cardRun(t, d); strings.Contains(out, "R\n") {
		t.Errorf("commondir : git ne doit pas être lancé : %q", out)
	}
}

// .git FICHIER (worktree, submodule : « gitdir: … ») : carte sans git, sans erreur, liste des fichiers conservée.
func TestV821CarteGitFichierSansGitSansErreur416(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, ".git"), []byte("gitdir: /ailleurs/.git/worktrees/x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := cardRun(t, d) // cardRun échoue sur toute erreur du script
	if strings.Contains(out, "R\n") || !strings.Contains(out, "F .git") {
		t.Errorf("attendu : pas de git, fichiers listés : %q", out)
	}
}

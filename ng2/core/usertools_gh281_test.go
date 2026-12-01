package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// #281 gate scénario 15 : gh est fourni par le bootstrap comme tmux, git et curl — au mieux, séparément, idempotent.
func toolsBin281(t *testing.T, present ...string) (dir string, log string) {
	t.Helper()
	unixOnly(t) // scripts sh / gestionnaires de paquets : pas sous Windows
	dir = t.TempDir()
	log = filepath.Join(dir, "calls.log")
	for _, c := range []string{"chmod", "dirname", "mkdir", "date", "stat"} { // seul outil externe des faux gestionnaires de paquets
		if p, err := exec.LookPath(c); err == nil {
			_ = os.Symlink(p, filepath.Join(dir, c))
		}
	}
	for _, c := range present {
		_ = os.WriteFile(filepath.Join(dir, c), []byte("#!/bin/sh\nexit 0\n"), 0o755)
	}
	return dir, log
}

func runTools281(t *testing.T, dir string) string {
	t.Helper()
	c := exec.Command("/bin/sh", "-c", UserToolsScript+"\ntrue") // dans le bootstrap, la suite continue : seul le statut du dernier mot compte ici
	c.Env = []string{"PATH=" + dir, "CL_GH_TRIED=" + filepath.Join(dir, "state", "gh-tried")}
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("le bootstrap ne doit jamais échouer pour un outil : %v %s", err, out)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "calls.log"))
	return string(b)
}

func fakePM281(t *testing.T, dir, name, installBody string) {
	t.Helper()
	body := "#!/bin/sh\necho \"" + name + " $*\" >> " + filepath.Join(dir, "calls.log") + "\n" + installBody + "\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestBootstrapInstalleGh281(t *testing.T) {
	dir, _ := toolsBin281(t, "tmux", "git", "curl")
	fakePM281(t, dir, "apt-get", `case "$*" in *"install"*gh*) printf '#!/bin/sh\nexit 0\n' > `+dir+`/gh; chmod +x `+dir+`/gh ;; esac`)
	calls := runTools281(t, dir)
	if !strings.Contains(calls, "install -y -qq gh") {
		t.Errorf("gh non installé :\n%s", calls)
	}
	if _, err := os.Stat(filepath.Join(dir, "gh")); err != nil {
		t.Error("gh absent après le bootstrap")
	}
	// idempotent : une seconde passe n'appelle plus le gestionnaire de paquets
	_ = os.Remove(filepath.Join(dir, "calls.log"))
	if calls := runTools281(t, dir); calls != "" {
		t.Errorf("seconde passe : gestionnaire de paquets rappelé :\n%s", calls)
	}
}

// Hors ligne / paquet introuvable : le bootstrap continue (jamais d'échec), tmux, git et curl restent traités à part, gh reste absent (bandeau nommé à l'ouverture).
func TestBootstrapGhHorsLigneNeBloquePas281(t *testing.T) {
	dir, _ := toolsBin281(t) // rien : tmux, git, curl et gh à installer
	fakePM281(t, dir, "apt-get", `case "$*" in *update*) exit 100 ;; *"install"*gh*) exit 100 ;; esac`)
	calls := runTools281(t, dir)
	if !strings.Contains(calls, "update") {
		t.Errorf("rien tenté :\n%s", calls)
	}
	if _, err := os.Stat(filepath.Join(dir, "gh")); err == nil {
		t.Error("gh présent alors que l'installation a échoué")
	}
}

// Les trois requis sont installés ensemble, gh À PART : un dépôt sans « gh » ne fait pas échouer l'installation de tmux, git et curl.
func TestBootstrapGhSepareDesOutilsRequis281(t *testing.T) {
	dir, _ := toolsBin281(t)
	fakePM281(t, dir, "apt-get", `case "$*" in *"install"*tmux*) for c in tmux git curl; do printf '#!/bin/sh\nexit 0\n' > `+dir+`/$c; chmod +x `+dir+`/$c; done ;; *"install"*gh*) exit 100 ;; esac`)
	calls := runTools281(t, dir)
	if !strings.Contains(calls, "install -y -qq  tmux git curl") && !strings.Contains(calls, "install -y -qq tmux git curl") {
		t.Errorf("tmux, git et curl non installés ensemble :\n%s", calls)
	}
	if strings.Contains(calls, "tmux git curl gh") || strings.Contains(calls, "gh tmux") {
		t.Errorf("gh mêlé aux paquets requis :\n%s", calls)
	}
	for _, c := range []string{"tmux", "git", "curl"} {
		if _, err := os.Stat(filepath.Join(dir, c)); err != nil {
			t.Errorf("%s non installé alors que gh a échoué", c)
		}
	}
}

func TestBootstrapGhApkEtDnf281(t *testing.T) {
	dir, _ := toolsBin281(t, "tmux", "git", "curl")
	fakePM281(t, dir, "apk", "")
	if calls := runTools281(t, dir); !strings.Contains(calls, "add --no-cache github-cli") {
		t.Errorf("apk : github-cli attendu :\n%s", calls)
	}
	dir2, _ := toolsBin281(t, "tmux", "git", "curl")
	fakePM281(t, dir2, "dnf", "")
	if calls := runTools281(t, dir2); !strings.Contains(calls, "install -y -q gh") {
		t.Errorf("dnf : gh attendu :\n%s", calls)
	}
}

// Le script de démarrage du conteneur embarque la chaîne d'outils (même texte), sans changer l'abandon des privilèges.
func TestBootstrapEmbarqueLesOutils281(t *testing.T) {
	s := UserBootstrapScript(2000, 2000)
	if !strings.Contains(s, "command -v gh") || !strings.Contains(s, "github-cli") || strings.Contains(s, "%!") {
		t.Errorf("chaîne d'outils absente ou mal formatée du bootstrap")
	}
	if !strings.Contains(s, "setpriv --reuid=2000") {
		t.Error("abandon des privilèges absent")
	}
}

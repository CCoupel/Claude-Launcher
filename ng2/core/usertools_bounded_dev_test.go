package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Installation des outils bornée : un gestionnaire de paquets qui bloque (réseau injoignable) ne bloque jamais le bootstrap — il rend la main au délai, la liste des outils manquants est connue.
func TestToolsInstallBoundedAndMissingReported(t *testing.T) {
	tm, err := exec.LookPath("timeout")
	if err != nil {
		t.Skip("timeout absent")
	}
	dir, _ := toolsBin281(t, "curl") // tmux et git manquent
	_ = os.Symlink(tm, filepath.Join(dir, "timeout"))
	if sl, err := exec.LookPath("sleep"); err == nil {
		_ = os.Symlink(sl, filepath.Join(dir, "sleep"))
	}
	fakePM281(t, dir, "apt-get", "sleep 20")
	c := exec.Command("/bin/sh", "-c", UserToolsScript+"\necho MISS=$miss")
	c.Env = []string{"PATH=" + dir, "CL_PKG_TIMEOUT=1", "CL_PKG_TIMEOUT_GH=1", "CL_GH_TRIED=" + filepath.Join(dir, "state", "gh-tried")}
	start := time.Now()
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if d := time.Since(start); d > 8*time.Second {
		t.Errorf("le bootstrap a attendu %v un gestionnaire de paquets bloqué", d)
	}
	if !strings.Contains(string(out), "MISS= tmux git") {
		t.Errorf("outils manquants non rapportés : %q", out)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "calls.log"))
	if !strings.Contains(string(b), "Acquire::ForceIPv4=true") || !strings.Contains(string(b), "Acquire::http::Timeout=10") {
		t.Errorf("options apt bornées absentes :\n%s", b)
	}
}

// Ordre du script : contrôles de stockage et chown AVANT toute installation réseau ; ready après les outils.
func TestBootstrapOrderStorageBeforeTools(t *testing.T) {
	s := UserBootstrapScript(2000, 2000)
	idx := func(sub string) int { return strings.Index(s, sub) }
	chown, workdir, tools, ready := idx("chown -R -h 2000:2000"), idx(`W=$(pwd)`), idx(`command -v timeout`), idx("tools-missing")
	if !(chown >= 0 && chown < workdir && workdir < tools && tools < ready) {
		t.Errorf("ordre incorrect : chown=%d workdir=%d outils=%d ready=%d", chown, workdir, tools, ready)
	}
	if strings.Index(s, "StorageForeign") >= 0 || idx("find \"$D\"") > tools {
		t.Error("contrôle I1 après les outils")
	}
}

// Un « apt-get update » par bloc (tmux/git/curl puis gh) ; gh est installé APRÈS ready (en arrière-plan) dans le script du conteneur.
func TestToolsSingleAptUpdateAndGhAfterReady(t *testing.T) {
	dir, _ := toolsBin281(t) // rien de présent
	fakePM281(t, dir, "apt-get", `exit 0`)
	c := exec.Command("/bin/sh", "-c", UserToolsScript+"\ntrue")
	c.Env = []string{"PATH=" + dir, "CL_GH_TRIED=" + filepath.Join(dir, "state", "gh-tried")}
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "calls.log"))
	// un update pour tmux/git/curl, UN pour gh (après ready) : les images Debian/Ubuntu vident l'index apt après une installation, gh ne peut pas réutiliser le précédent
	if n := strings.Count(string(b), " update "); n != 2 {
		t.Errorf("%d « apt-get update » (2 attendus : un par bloc) :\n%s", n, b)
	}
	if !strings.Contains(string(b), "install -y -qq gh") || !strings.Contains(string(b), "install -y -qq tmux git curl") {
		t.Errorf("installations attendues absentes :\n%s", b)
	}
	s := UserBootstrapScript(2000, 2000)
	ready, gh := strings.Index(s, ": > /space/.claude-launcher/ready"), strings.Index(s, "gh-install-tried")
	if !(ready > 0 && gh > ready) {
		t.Errorf("gh doit venir APRÈS ready : ready=%d gh=%d", ready, gh)
	}
	if !strings.Contains(s, "</dev/null >/var/log/cl-gh-install.log 2>&1 &") {
		t.Error("gh non lancé en arrière-plan avec son journal /var/log/cl-gh-install.log")
	}
}

// gh : échec → marqueur d'échec horodaté, réessai après CL_GH_RETRY (jamais 24 h) ; succès → aucun marqueur ; l'installation survit au script (sous-shell détaché, journal).
func TestGhInstallMarkerOnlyOnFailureAndRetries(t *testing.T) {
	dir, _ := toolsBin281(t, "tmux", "git", "curl")
	if rm, err := exec.LookPath("rm"); err == nil {
		_ = os.Symlink(rm, filepath.Join(dir, "rm"))
	}
	state := filepath.Join(dir, "state", "gh-tried")
	run := func(retry string) {
		c := exec.Command("/bin/sh", "-c", UserToolsScript+"\ntrue")
		c.Env = []string{"PATH=" + dir, "CL_GH_TRIED=" + state, "CL_GH_RETRY=" + retry}
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	fakePM281(t, dir, "apt-get", `exit 1`) // échec
	run("900")
	if _, err := os.Stat(state); err != nil {
		t.Fatal("marqueur d'échec absent")
	}
	_ = os.Remove(filepath.Join(dir, "calls.log"))
	run("900") // dans le délai : pas de nouvel essai
	if b, _ := os.ReadFile(filepath.Join(dir, "calls.log")); len(b) != 0 {
		t.Errorf("réessai avant le délai :\n%s", b)
	}
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(state, old, old)
	fakePM281(t, dir, "apt-get", `case "$*" in *install*gh*) printf '#!/bin/sh\nexit 0\n' > `+dir+`/gh; chmod +x `+dir+`/gh ;; esac`)
	run("900") // délai écoulé : réessai, succès
	if _, err := os.Stat(filepath.Join(dir, "gh")); err != nil {
		t.Fatal("gh non installé au réessai")
	}
	if _, err := os.Stat(state); err == nil {
		t.Error("marqueur d'échec resté après un succès")
	}
}

// Sécurité (a1) : le bootstrap ROOT n'écrit jamais dans le dossier du volume en suivant un lien posé par l'utilisateur — marqueur gh écrit SOUS l'uid du traitement ($SP), journal sous /var/log, repli de ready en O_EXCL.
func TestBootstrapRootNeverWritesVolumeFollowingLinks(t *testing.T) {
	dir, _ := toolsBin281(t, "tmux", "git", "curl")
	fakePM281(t, dir, "apt-get", `exit 1`) // échec : marqueur posé
	splog := filepath.Join(dir, "sp.log")
	sp := filepath.Join(dir, "sp")
	_ = os.WriteFile(sp, []byte("#!/bin/sh\necho \"$*\" >> "+splog+"\nexec \"$@\"\n"), 0o755)
	state := filepath.Join(dir, "state", "gh-tried")
	c := exec.Command("/bin/sh", "-c", UserToolsScript+"\ntrue")
	c.Env = []string{"PATH=" + dir, "CL_GH_TRIED=" + state, "SP=" + sp}
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if _, err := os.Stat(state); err != nil {
		t.Fatal("marqueur absent")
	}
	if b, _ := os.ReadFile(splog); !strings.Contains(string(b), "sh -c") {
		t.Errorf("le marqueur n'a pas été écrit par l'intermédiaire de $SP (uid du traitement) : %q", b)
	}
	s := UserBootstrapScript(2000, 2000)
	if strings.Contains(s, "gh-install.log") && !strings.Contains(s, "/var/log/cl-gh-install.log") {
		t.Error("journal gh dans le volume")
	}
	if strings.Contains(s, `&& : > "$R"`) || strings.Contains(s, `: > "$gt"`) && !strings.Contains(s, "$SP /bin/sh -c") {
		t.Error("écriture ROOT suivant un lien dans le dossier du volume")
	}
	if !strings.Contains(s, `( set -C; : > "$R" )`) {
		t.Error("repli de ready non exclusif (O_EXCL)")
	}
}

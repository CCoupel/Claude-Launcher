package core

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Installation des outils bornée : un gestionnaire de paquets qui bloque (réseau injoignable) ne bloque jamais le bootstrap — il rend la main au délai, la liste des outils
// manquants est connue. Script complet (harnais bsRun) ; CL_PKG_TIMEOUT / CL_PKG_TIMEOUT_GH : crochets de test internes (contrat §5 bis, E6).
func TestToolsInstallBoundedAndMissingReported(t *testing.T) {
	if _, err := exec.LookPath("timeout"); err != nil {
		t.Skip("timeout absent")
	}
	realSleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("sleep absent")
	}
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Env: []string{"CL_PKG_TIMEOUT=1", "CL_PKG_TIMEOUT_GH=1"},
		Fake: map[string]string{"tmux": "-", "git": "-", "apt-get": `echo "apt-get $*" >> "$(dirname "$0")/../pm.log"; exec ` + realSleep + ` 20`}, Setup: ghSetup(nil)})
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.out)
	}
	if r.elapsed > 15*time.Second {
		t.Errorf("le bootstrap a attendu %v un gestionnaire de paquets bloqué", r.elapsed)
	}
	m := markerOf(r)
	if !strings.Contains(m, "tmux") || !strings.Contains(m, "git") {
		t.Errorf("outils manquants non rapportés : %q", m)
	}
	if l := pmLog(r); !strings.Contains(l, "Acquire::ForceIPv4=true") || !strings.Contains(l, "Acquire::http::Timeout=10") {
		t.Errorf("options apt bornées absentes :\n%s", l)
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

// Sécurité (a1) : le bootstrap ROOT n'écrit jamais dans le dossier du volume en suivant un lien posé par l'utilisateur — journal hors volume (/var/log), repli de « ready »
// exclusif (O_EXCL). (Le marqueur d'échec de gh n'existe plus : #304.)
func TestBootstrapRootNeverWritesVolumeFollowingLinks(t *testing.T) {
	s := UserBootstrapScript(2000, 2000)
	if strings.Contains(s, "/space/.claude-launcher/") && strings.Contains(s, `&& : > "$R"`) {
		t.Error("écriture ROOT suivant un lien dans le dossier du volume")
	}
	if strings.Contains(s, "/space/.claude-launcher/gh-install") || strings.Contains(s, "gh-install-tried") {
		t.Error("marqueur ou journal gh dans le volume")
	}
	if !strings.Contains(s, "/var/log/cl-install.log") {
		t.Error("journal hors volume absent")
	}
	if !strings.Contains(s, `( set -C; : > "$R" )`) {
		t.Error("repli de ready non exclusif (O_EXCL)")
	}
	_ = os.Getpid
}

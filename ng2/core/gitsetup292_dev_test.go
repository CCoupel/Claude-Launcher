package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// #292 : le marqueur du helper gh dans un dossier NON inscriptible ne fait pas échouer le setup (vrai sh) ; le retrait reconnaît l'ancien emplacement.
func TestGitSetupMarkerNotWritable292(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root écrit partout")
	}
	bin := t.TempDir()
	_ = os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\nexit 0\n"), 0o755)
	ro := t.TempDir()
	_ = os.Chmod(ro, 0o555)
	t.Cleanup(func() { _ = os.Chmod(ro, 0o755) })
	c := exec.Command("sh", "-c", ghSetupGitScript)
	c.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "CL_GH_MARKER="+filepath.Join(ro, "sub", "m"))
	c.Stdin = strings.NewReader("ghp_TOKEN12345678\n")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("setup en échec pour un marqueur non inscriptible : %v %s", err, out)
	}
	// retrait : seul l'ancien marqueur existe → helper retiré
	home := t.TempDir()
	cfg := filepath.Join(home, ".gitconfig")
	_ = os.WriteFile(cfg, []byte("[credential \"https://github.com\"]\n\thelper = !/usr/bin/gh auth git-credential\n"), 0o644)
	old := filepath.Join(t.TempDir(), "old")
	_ = os.WriteFile(old, nil, 0o644)
	u := exec.Command("sh", "-c", ghUnsetGitScript)
	u.Env = append(os.Environ(), "HOME="+home, "GIT_CONFIG_NOSYSTEM=1", "CL_GH_MARKER="+filepath.Join(t.TempDir(), "absent"), "CL_GH_MARKER_OLD="+old)
	if out, err := u.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if b, _ := os.ReadFile(cfg); strings.Contains(string(b), "gh auth git-credential") {
		t.Errorf("helper non retiré via l'ancien marqueur :\n%s", b)
	}
}

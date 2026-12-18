package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// audit sécurité J1/J2 (#281), mineur 1 : un jeton collé après « _ » (caractère de mot) est masqué aussi.
func TestScrubMessageApresUnderscore281(t *testing.T) {
	for _, in := range []string{"x_ghp_ABCDEFGH12345678 fin", "token_github_pat_ABCDEFGH12345678", "a_gho_ABCDEFGH12345678"} {
		if got := ScrubMessage(in); strings.Contains(got, "ABCDEFGH") {
			t.Errorf("%q → %q", in, got)
		}
	}
}

// mineur 2 : seules les entrées « !… gh auth git-credential » sont retirées du ~/.gitconfig ; les helpers de l'utilisateur restent.
func TestRetraitHelperGitSeulementGh281(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	home := t.TempDir()
	cfg := filepath.Join(home, ".gitconfig")
	seed := func(args ...string) {
		c := exec.Command("git", append([]string{"config", "--global"}, args...)...)
		c.Env = append(os.Environ(), "HOME="+home, "GIT_CONFIG_NOSYSTEM=1")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v : %s", err, out)
		}
	}
	for _, h := range []string{"github.com", "gist.github.com"} {
		k := "credential.https://" + h + ".helper"
		seed("--add", k, "store")
		seed("--add", k, "!/usr/bin/gh auth git-credential")
		seed("--add", k, "cache --timeout=60")
	}
	seed("user.name", "Alice")
	marker := filepath.Join(home, "gh-helper-set")
	run := func() {
		c := exec.Command("sh", "-c", ghUnsetGitScript)
		c.Env = append(os.Environ(), "HOME="+home, "GIT_CONFIG_NOSYSTEM=1", "CL_GH_MARKER="+marker)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v : %s", err, out)
		}
	}
	run() // pas de marqueur : les entrées ne sont pas à nous (gh auth login de l'utilisateur), rien n'est retiré
	if b, _ := os.ReadFile(cfg); !strings.Contains(string(b), "gh auth git-credential") {
		t.Fatalf("entrée retirée sans marqueur :\n%s", b)
	}
	_ = os.WriteFile(marker, nil, 0o644) // posé par notre setup-git
	run()
	if _, err := os.Stat(marker); err == nil {
		t.Error("marqueur resté")
	}
	b, _ := os.ReadFile(cfg)
	txt := string(b)
	if strings.Contains(txt, "gh auth git-credential") {
		t.Errorf("entrée du helper gh restée :\n%s", txt)
	}
	if strings.Count(txt, "helper = store") != 2 || strings.Count(txt, "cache --timeout=60") != 2 || !strings.Contains(txt, "name = Alice") {
		t.Errorf("helpers de l'utilisateur touchés :\n%s", txt)
	}
}

// mineur 3 : un jeton de la connexion dont l'expiration est prouvée (401 de GET /user) n'est plus injecté ; l'âge seul ne l'expire pas (#418).
func TestOAuthExpireNonInjecte281(t *testing.T) {
	sp := ghSpace281(t)
	if err := sp.SaveSettings(UserSettings{GithubToken: GithubTokenOAuth}); err != nil {
		t.Fatal(err)
	}
	var m MemToken
	m.Offer("gho_OAUTHCANARY123", time.Now().Add(-9*time.Hour))
	if tok, _, _ := sp.ResolveGithubToken(&m); tok == "" {
		t.Error("jeton vieux sans preuve : doit rester injecté")
	}
	m.MarkExpired()
	if tok, src, _ := sp.ResolveGithubToken(&m); tok != "" || src != GithubSourceNone {
		t.Errorf("jeton expiré injecté : %q %q", tok, src)
	}
	m.Offer("gho_OAUTHCANARY456", time.Now())
	if tok, _, _ := sp.ResolveGithubToken(&m); tok != "gho_OAUTHCANARY456" {
		t.Errorf("jeton valide refusé : %q", tok)
	}
}

// mineur 4 : meta.json lu avec Lstat — lien symbolique ou droits trop larges ignorés (login et expiration non repris).
func TestMetaPatLien281(t *testing.T) {
	unixOnly(t)
	ghFake281(t, 200, "alice", "2027-01-01 00:00:00 UTC")
	sp := ghSpace281(t)
	if _, err := sp.PatSet(context.Background(), canaryPAT, "alice", SecretWrite{Source: "test"}); err != nil {
		t.Fatal(err)
	}
	mf := filepath.Join(sp.VaultDir(), "_github", "meta.json")
	if info, _ := sp.PatStatus(); info.Login != "alice" {
		t.Fatalf("meta légitime non lue : %+v", info)
	}
	_ = os.Remove(mf)
	target := filepath.Join(t.TempDir(), "autre.json")
	_ = os.WriteFile(target, []byte(`{"login":"intrus"}`), 0o600)
	if err := os.Symlink(target, mf); err != nil {
		t.Skip("lien symbolique impossible")
	}
	if info, _ := sp.PatStatus(); info.Login != "" {
		t.Errorf("meta lue à travers un lien : %+v", info)
	}
	_ = os.Remove(mf)
	_ = os.WriteFile(mf, []byte(`{"login":"large"}`), 0o644)
	if info, _ := sp.PatStatus(); info.Login != "" {
		t.Errorf("meta 0644 lue : %+v", info)
	}
}

// Le marqueur n'est posé que si setup-git a réussi (jamais sur un échec).
func TestMarqueurHelperGitApresSetup281(t *testing.T) {
	bin := t.TempDir()
	marker := filepath.Join(t.TempDir(), "m", "gh-helper-set")
	run := func(ghExit string) {
		_ = os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\nexit "+ghExit+"\n"), 0o755)
		c := exec.Command("sh", "-c", ghSetupGitScript)
		c.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "CL_GH_MARKER="+marker)
		c.Stdin = strings.NewReader("ghp_TOKEN12345678\n")
		_ = c.Run()
	}
	run("1")
	if _, err := os.Stat(marker); err == nil {
		t.Error("marqueur posé malgré l'échec de setup-git")
	}
	run("0")
	if _, err := os.Stat(marker); err != nil {
		t.Error("marqueur absent après un setup-git réussi")
	}
}

package core

import (
	"path/filepath"
	"strings"
	"testing"
)

// LOT-1.1 (#296) — chemins et validation de l'identité, d'après contracts/v8-regle-unique.md §1.1 et §2.
// API visée (handoff test-writer-lot1.1) : ValidIdentity, IdentityDir, IdentityProjectDir, IdentityClaudeDir, IdentitySub, ProjectsSub, ProjectSub, ClaudeSub.

func TestIdentite296FormeVerifiee(t *testing.T) {
	ok := []string{"github-1", "github-501", "github-9223372036854775807", "github-1234567890123456789", "local-admin", "local-a", "local-jean-2", "local-" + strings.Repeat("a", 41)}
	bad := []string{"", "_admin", "admin", "github-0", "github-01", "github-", "github-12345678901234567890", "github--1", "github-1a", "GitHub-1", "github-1 ",
		"local-", "local--x", "local-Admin", "local-a_b", "local-" + strings.Repeat("a", 42), "local-admin/..", "github-1/../github-2", "github-1\n", "../github-1", "github-1/", "/github-1"}
	for _, id := range ok {
		if !ValidIdentity(id) {
			t.Errorf("%q : identité valide refusée", id)
		}
	}
	for _, id := range bad {
		if ValidIdentity(id) {
			t.Errorf("%q : identité invalide acceptée", id)
		}
	}
}

func TestIdentite296Chemins(t *testing.T) {
	st := filepath.Join(t.TempDir(), "stock") // absolu sur tout OS : « \stock » ne l'est pas sous Windows (sans lecteur)
	for _, id := range []string{"github-501", "local-admin"} {
		d, err := IdentityDir(st, id)
		if err != nil || d != filepath.Join(st, id) {
			t.Errorf("IdentityDir(%s) = %q, %v", id, d, err)
		}
		p, err := IdentityProjectDir(st, id, "cat", "proj")
		if err != nil || p != filepath.Join(st, id, "PROJETS", "cat", "proj") {
			t.Errorf("IdentityProjectDir(%s) = %q, %v", id, p, err)
		}
		c, err := IdentityClaudeDir(st, id)
		if err != nil || c != filepath.Join(st, id, ".claude") {
			t.Errorf("IdentityClaudeDir(%s) = %q, %v", id, c, err)
		}
	}
}

func TestIdentite296SousChemins(t *testing.T) {
	cases := []struct {
		name string
		got  func() (string, error)
		want string
	}{
		{"identité", func() (string, error) { return IdentitySub("github-501") }, "github-501"},
		{"PROJETS", func() (string, error) { return ProjectsSub("github-501") }, "github-501/PROJETS"},
		{"projet", func() (string, error) { return ProjectSub("github-501", "cat", "proj") }, "github-501/PROJETS/cat/proj"},
		{".claude", func() (string, error) { return ClaudeSub("local-admin") }, "local-admin/.claude"},
	}
	for _, c := range cases {
		if got, err := c.got(); err != nil || got != c.want {
			t.Errorf("%s : %q, %v (attendu %q)", c.name, got, err, c.want)
		}
	}
}

func TestIdentite296RefusDesEntreesDangereuses(t *testing.T) {
	st := filepath.Join(t.TempDir(), "stock") // absolu sur tout OS : « \stock » ne l'est pas sous Windows (sans lecteur)
	for _, id := range []string{"", "_admin", "github-1/../github-2", "..", "local-Admin"} {
		if _, err := IdentityDir(st, id); err == nil {
			t.Errorf("IdentityDir(%q) accepté", id)
		}
		if _, err := ProjectsSub(id); err == nil {
			t.Errorf("ProjectsSub(%q) accepté", id)
		}
		if _, err := ClaudeSub(id); err == nil {
			t.Errorf("ClaudeSub(%q) accepté", id)
		}
	}
	for _, seg := range [][2]string{{"..", "p"}, {"c", ".."}, {"c/d", "p"}, {"c", "p/q"}, {"", "p"}, {"c", ""}, {"-c", "p"}, {"../github-2/PROJETS/x", "p"}} {
		if _, err := ProjectSub("github-1", seg[0], seg[1]); err == nil {
			t.Errorf("ProjectSub(%q,%q) accepté (profondeur fixe, segments simples)", seg[0], seg[1])
		}
		if _, err := IdentityProjectDir(st, "github-1", seg[0], seg[1]); err == nil {
			t.Errorf("IdentityProjectDir(%q,%q) accepté", seg[0], seg[1])
		}
	}
	if _, err := IdentityDir("relatif/stock", "github-1"); err == nil {
		t.Error("stockage relatif accepté")
	}
}

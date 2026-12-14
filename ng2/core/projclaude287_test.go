package core

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #287 (test-writer) — complément du cycle de vie du jeton de projet : l'AAD du chiffré porte le chemin <pid> (donc le déplacement RÉÉCRIT les
// fichiers sous le nouvel identifiant), le dossier de l'ancien est retiré, la fiche suit (backend, projet), un renommage « à la main » du dossier
// rendrait le jeton illisible (preuve que le chemin est lié), aucun nom de projet en clair dans le coffre.
func TestProjClaude287MoveRewritesUnderNewPidAAD(t *testing.T) {
	v := newV279(t, keyA279)
	projSet287(t, v.sp.ClaudeProjectStore("d", "cat", "proj"), claudeProjTok287)
	oldID, newID := ProjectClaudeID("d", "cat", "proj"), ProjectClaudeID("d", "cat2", "neuf")
	if oldID == newID || len(newID) != 16 {
		t.Fatalf("identifiants : %q %q", oldID, newID)
	}
	if err := v.sp.ClaudeProjectMove("d", "cat", "proj", "d", "cat2", "neuf"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(v.path("_claude/projects/" + oldID)); err == nil {
		t.Error("ancien dossier <pid> resté")
	}
	for _, n := range []string{"token", "meta.json"} {
		rel := "_claude/projects/" + newID + "/" + n
		plain, _, err := open279(t, keyA279, "github-286", rel, v.read(rel))
		if err != nil {
			t.Fatalf("%s : non déchiffrable avec l'AAD du NOUVEAU chemin : %v", rel, err)
		}
		if n == "meta.json" && (!bytes.Contains(plain, []byte("cat2/neuf")) || bytes.Contains(plain, []byte("cat/proj"))) {
			t.Errorf("fiche non mise à jour : %s", plain)
		}
	}
	// aucun nom de projet en clair dans l'arborescence du coffre
	_ = filepath.Walk(v.sp.VaultDir(), func(p string, _ os.FileInfo, err error) error {
		if err == nil && (strings.Contains(p, "proj") && !strings.Contains(p, "projects") || strings.Contains(p, "neuf")) {
			t.Errorf("nom de projet en clair dans le chemin %s", p)
		}
		return nil
	})
}

// Dossier renommé à la main (sans réécriture) : illisible — l'AAD lie le chiffré à son chemin ; le jeton n'est jamais rendu.
func TestProjClaude287NaiveRenameUnreadable(t *testing.T) {
	v := newV279(t, keyA279)
	projSet287(t, v.sp.ClaudeProjectStore("d", "cat", "proj"), claudeProjTok287)
	from := v.path("_claude/projects/" + ProjectClaudeID("d", "cat", "proj"))
	to := v.path("_claude/projects/" + ProjectClaudeID("d", "cat", "autre"))
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	got, err := v.sp.ClaudeProjectStore("d", "cat", "autre").ReadClaudeToken()
	if err == nil || got != "" || !strings.Contains(err.Error(), "illisible") {
		t.Errorf("dossier renommé sans réécriture : %q %v", got, err)
	}
}

// Suppression : retire le dossier, idempotente, et ne touche pas le jeton d'un autre projet ni celui de l'utilisateur.
func TestProjClaude287DeleteLeavesOthers(t *testing.T) {
	v := newV279(t, keyA279)
	v.set() // jeton de l'utilisateur
	projSet287(t, v.sp.ClaudeProjectStore("d", "cat", "a"), claudeProjTok287)
	projSet287(t, v.sp.ClaudeProjectStore("d", "cat", "b"), claudeProjTok287)
	if err := v.sp.ClaudeProjectDelete("d", "cat", "a", SecretWrite{Source: "test"}); err != nil {
		t.Fatal(err)
	}
	if err := v.sp.ClaudeProjectDelete("d", "cat", "a", SecretWrite{Source: "test"}); err != nil {
		t.Errorf("2e suppression (idempotence) : %v", err)
	}
	if _, err := os.Stat(v.path("_claude/projects/" + ProjectClaudeID("d", "cat", "a"))); err == nil {
		t.Error("dossier de a resté")
	}
	if got, err := v.sp.ClaudeProjectStore("d", "cat", "b").ReadClaudeToken(); err != nil || got != claudeProjTok287 {
		t.Errorf("jeton de b : %q %v", got, err)
	}
	if got, err := v.sp.ReadClaudeToken(); err != nil || got != claudeTok286 {
		t.Errorf("jeton de l'utilisateur : %q %v", got, err)
	}
}

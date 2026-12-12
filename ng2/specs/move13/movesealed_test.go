// Package move13 : spécification LOT-1.3 (#381) du déplacement d'un projet avec reliure du sceau d'approbation (contrat v8 §5.4, §6).
// Paquet distinct de files13 : rouge « symbole absent » (core.MoveSealed) sans casser les tests de l'interface fichiers.
package move13

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"claude-launcher-ng2/core"
)

func mustWrite(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

type fixture struct {
	root, proj string
	pf         core.ProjectFiles
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	root := filepath.Join(t.TempDir(), "github-501")
	f := fixture{root: root, proj: filepath.Join(root, "PROJETS", "cat", "proj")}
	mustWrite(t, filepath.Join(f.proj, "env.yaml"), "image: debian:12\n")
	f.pf = core.NewLocalFiles(root)
	return f
}

// Le sceau d'approbation (HMAC lié au chemin du projet) est RELIÉ au NOUVEAU chemin après un déplacement ; le retour (undo) rétablit l'ancien.
// API proposée : core.MoveSealed (voir _work/handoff/test-writer-lot1.3-api.md) — rouge « symbole absent » jusqu'à l'implémentation.
func TestLocalFiles_DeplacementReliantLeSceauAuNouveauChemin(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	key := bytes.Repeat([]byte{7}, 32)
	files := map[string][]byte{"env.yaml": []byte("image: debian:12\n")}
	const uid, backend = "github-501", "d"
	seal, err := core.BuildTrust(key, uid, backend, core.UserProjectDir("cat", "proj"), files)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(f.proj, ".claude-launcher", "trust.json"), string(seal))
	if err := core.MoveSealed(ctx, f.pf, key, uid, backend, "cat", "proj", "autre", "renomme"); err != nil {
		t.Fatalf("MoveSealed : %v", err)
	}
	raw, _ := f.pf.Read(ctx, "autre", "renomme", ".claude-launcher/trust.json")
	if !core.VerifyTrust(key, uid, backend, core.UserProjectDir("autre", "renomme"), files, raw) {
		t.Error("le sceau n'est pas relié au nouveau chemin (approbation redemandée après un simple déplacement)")
	}
	if core.VerifyTrust(key, uid, backend, core.UserProjectDir("cat", "proj"), files, raw) {
		t.Error("le sceau vaut encore pour l'ancien chemin")
	}
	// undo : retour au chemin d'origine, sceau rétabli
	if err := core.MoveSealed(ctx, f.pf, key, uid, backend, "autre", "renomme", "cat", "proj"); err != nil {
		t.Fatalf("retour : %v", err)
	}
	raw, _ = f.pf.Read(ctx, "cat", "proj", ".claude-launcher/trust.json")
	if !core.VerifyTrust(key, uid, backend, core.UserProjectDir("cat", "proj"), files, raw) {
		t.Error("après le retour, le sceau n'est pas rétabli pour le chemin d'origine")
	}
	// un projet SANS sceau reste sans sceau (rien d'inventé) ; un sceau illisible ou forgé n'est jamais « réparé »
	mustWrite(t, filepath.Join(f.root, "PROJETS", "cat", "nu", "env.yaml"), "x")
	if err := core.MoveSealed(ctx, f.pf, key, uid, backend, "cat", "nu", "cat", "nu2"); err != nil {
		t.Fatalf("projet sans sceau : %v", err)
	}
	if _, err := f.pf.Read(ctx, "cat", "nu2", ".claude-launcher/trust.json"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("un sceau a été inventé : %v", err)
	}
	mustWrite(t, filepath.Join(f.root, "PROJETS", "cat", "forge", ".claude-launcher", "trust.json"), `{"files":{"env.yaml":"00"},"mac":"00"}`)
	mustWrite(t, filepath.Join(f.root, "PROJETS", "cat", "forge", "env.yaml"), "x")
	_ = core.MoveSealed(ctx, f.pf, key, uid, backend, "cat", "forge", "cat", "forge2")
	raw, _ = f.pf.Read(ctx, "cat", "forge2", ".claude-launcher/trust.json")
	if core.VerifyTrust(key, uid, backend, core.UserProjectDir("cat", "forge2"), map[string][]byte{"env.yaml": []byte("x")}, raw) {
		t.Error("un sceau forgé est devenu valide par le déplacement")
	}
}

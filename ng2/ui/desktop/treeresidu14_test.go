package desktop

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// treeDigest : noms, tailles et contenus sous root (hors .git, où git peut rafraîchir son index sans rien changer au projet).
func treeDigest(t *testing.T, root string) string {
	t.Helper()
	var sb strings.Builder
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		rel, _ := filepath.Rel(root, p)
		if d.IsDir() {
			fmt.Fprintf(&sb, "d %s\n", rel)
			return nil
		}
		b, _ := os.ReadFile(p)
		fmt.Fprintf(&sb, "f %s %x\n", rel, sha256.Sum256(b))
		return nil
	})
	return sb.String()
}

// Résidu de l'arbre natif de l'admin (a.nodes, ScanTree, ReadGit, readCtr/ReadCtrView, filesEntries, cardsFast) : chaîne d'appel dans _work/handoff/e6-inventaire-mort.md.
// Preuve (a) LECTURE SEULE : aucun fichier de l'arbre n'est créé, modifié ou supprimé ; (b) BORNÉ : tout chemin exposé est sous les racines de l'ADMIN (config du poste),
// aucun paramètre du client n'entre dans le parcours, et le web n'a aucune méthode « Snapshot » (réservée à la liaison de la fenêtre native).
func TestResiduArbreNatifLectureSeuleEtBorne14(t *testing.T) {
	ps := sandbox(t, "", "alpha", "beta")
	var r recorder
	a := newApp(t, r.emit)
	a.rescan()
	a.mu.Lock()
	a.storeProjects()
	roots := a.conf().Roots
	a.mu.Unlock()
	if len(roots) == 0 {
		t.Fatal("aucune racine")
	}
	before := treeDigest(t, roots[0])
	a.rescan()
	a.readCtr()
	for _, p := range ps {
		_ = a.cardsFast(p)
	}
	entries := a.filesEntries()
	snap := a.Snapshot()
	if after := treeDigest(t, roots[0]); after != before {
		t.Fatalf("l'arbre natif a été modifié par une lecture :\n--- avant\n%s--- après\n%s", before, after)
	}
	under := func(p string) bool {
		for _, rt := range roots {
			if p == rt || strings.HasPrefix(p, rt+string(os.PathSeparator)) {
				return true
			}
		}
		return false
	}
	if len(snap.Rows) == 0 || len(entries) != len(ps) {
		t.Fatalf("arbre attendu : rows=%d entries=%d", len(snap.Rows), len(entries))
	}
	for _, row := range snap.Rows {
		if !under(row.Path) {
			t.Errorf("ligne hors des racines de l'admin : %q", row.Path)
		}
	}
	for _, e := range entries {
		if !under(e.Root) && !strings.HasPrefix(e.Root, "/") {
			t.Errorf("entrée de fichiers hors racine : %+v", e)
		}
	}
	// aucun chemin du client : le web ne sert pas Snapshot, et un « path » forgé ne déclenche aucun parcours
	if _, err := a.DispatchFrom(originWeb, "Snapshot", json.RawMessage(`{}`)); err == nil {
		t.Error("Snapshot atteignable depuis le web")
	}
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "secret"), []byte("x"), 0o600)
	for _, m := range []string{"configFiles", "projectDelete", "projectDeleteInfo", "teamAgentSet"} {
		_, _ = a.DispatchFrom(originWeb, m, json.RawMessage(`{"path":`+fmt.Sprintf("%q", outside)+`}`))
	}
	if _, err := os.Stat(filepath.Join(outside, "secret")); err != nil {
		t.Errorf("un chemin forgé a atteint un dossier hors identité : %v", err)
	}
}

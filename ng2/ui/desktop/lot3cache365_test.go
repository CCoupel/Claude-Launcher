package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// LOT-3 (#365) I2 : les caches écrits par le poste (arborescence, état git) ne sont lisibles que par leur propriétaire (0600) — ils citent des chemins de projets.
func TestCachesDuPosteEn0600365(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("modes POSIX")
	}
	dir := t.TempDir()
	t.Setenv("CL_CACHE_DIR", dir)
	saveTree([]string{"/r"}, []core.Node{{Name: "p", Path: "/r/p", Project: true}})
	writeJSON(gitCachePath(), map[string]gitEntry{"/r/p": {}})
	for _, f := range []string{"desktop-tree.json", "desktop-git.json"} {
		fi, err := os.Stat(filepath.Join(dir, f))
		if err != nil {
			t.Fatalf("%s non écrit : %v", f, err)
		}
		if m := fi.Mode().Perm(); m&0o077 != 0 {
			t.Errorf("%s : mode %o (lisible par d'autres : 0600 attendu)", f, m)
		}
	}
	// réécriture par-dessus un ancien fichier 0644 : le mode est resserré
	old := filepath.Join(dir, "desktop-tree.json")
	_ = os.Chmod(old, 0o644)
	saveTree([]string{"/r"}, []core.Node{{Name: "q", Path: "/r/q", Project: true}})
	if fi, _ := os.Stat(old); fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("réécriture : mode %o conservé à 0644", fi.Mode().Perm())
	}
	if _, ok := cachedTree([]string{"/r"}); !ok {
		t.Error("le cache écrit doit rester relisible par son propriétaire")
	}
}

// 33 : arbre identique et cache relu après JSON ⇒ desktop-tree.json n'est PAS réécrit (pas de réécriture à chaque évènement du système de fichiers).
func TestRescanSansChangementNeReecritPasLeCache365(t *testing.T) {
	sandbox(t, "", "alpha", "beta")
	var r recorder
	a := newApp(t, r.emit)
	a.rescan()
	a.rescan()
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(treeCachePath(), old, old); err != nil {
		t.Fatalf("cache absent : %v", err)
	}
	for i := 0; i < 3; i++ {
		a.rescan()
	}
	fi, err := os.Stat(treeCachePath())
	if err != nil {
		t.Fatal(err)
	}
	if !fi.ModTime().Equal(old) {
		t.Errorf("desktop-tree.json réécrit alors que l'arbre n'a pas changé (mtime %v)", fi.ModTime())
	}
}

// I3 : la cible de suppression de l'administrateur porte Depth = profondeur du projet (nombre de segments sous la racine configurée : la sandbox range ses projets dans la catégorie TEST, donc 2, 3 et 4) — la garde refuse alors une catégorie entière.
func TestCibleSuppressionAdminPoseDepth365(t *testing.T) {
	ps := sandbox(t, "", "alpha")
	root := filepath.Dir(ps[0])
	for _, rel := range []string{"cat/proj", "A/B/proj3"} {
		_ = os.MkdirAll(filepath.Join(root, rel, ".git"), 0o755)
	}
	var r recorder
	a := newApp(t, r.emit)
	a.rescan()
	for path, want := range map[string]int{ps[0]: 2, filepath.Join(root, "cat/proj"): 3, filepath.Join(root, "A/B/proj3"): 4} {
		tg, ok := a.deleteTarget(path, "test")
		if !ok {
			t.Errorf("%s : projet inconnu de l'arbre", path)
			continue
		}
		if tg.Depth != want {
			t.Errorf("%s : Depth = %d (%d attendu)", path, tg.Depth, want)
		}
	}
}

// m-3 : writeJSON sur un ancien .tmp resté en 0644 (écriture interrompue d'une version précédente) : le résultat est en 0600, jamais lisible par d'autres.
func TestWriteJSONAncienTmp0644Resserre365(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("modes POSIX")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	if err := os.WriteFile(path+".tmp", []byte("ancien"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeJSON(path, map[string]int{"a": 1})
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("cache non écrit : %v", err)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("mode %o (0600 attendu) : l'ancien .tmp 0644 a conservé son mode", fi.Mode().Perm())
	}
}

// writeJSON : le temporaire est créé en exclusif (O_EXCL, 0600) — un lien posé en « .tmp » n'est pas suivi, sa cible reste intacte.
func TestWriteJSONTmpLienNonSuivi365(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("modes POSIX")
	}
	dir := t.TempDir()
	cible := filepath.Join(dir, "cible")
	if err := os.WriteFile(cible, []byte("INTACT"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "cache.json")
	if err := os.Symlink(cible, path+".tmp"); err != nil {
		t.Skip("liens indisponibles")
	}
	writeJSON(path, map[string]int{"a": 1})
	if b, _ := os.ReadFile(cible); string(b) != "INTACT" {
		t.Errorf("la cible du lien .tmp a été écrasée : %q", b)
	}
	if fi, err := os.Stat(path); err == nil && fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("cache final en mode %o (0600 attendu)", fi.Mode().Perm())
	}
}

// m3 : la garde admin impose la profondeur d'un projet CONNU : une catégorie entière est refusée, un projet connu accepté, un chemin inconnu de l'arbre refusé (échec fermé).
func TestGardeAdminCategorieEntiereRefusee365(t *testing.T) {
	ps := sandbox(t, canonTempRoot(t), "alpha")
	root := filepath.Dir(ps[0]) // PROJETS/TEST : catégorie contenant les projets
	_ = os.MkdirAll(filepath.Join(root, "cat", "proj", ".git"), 0o755)
	inconnu := filepath.Join(root, "inconnu")
	_ = os.MkdirAll(inconnu, 0o755)
	var r recorder
	a := newApp(t, r.emit)
	a.rescan()
	guard := func(path string) error {
		tg, ok := a.deleteTarget(path, "test")
		if !ok {
			return errors.New("cible refusée (inconnue de l'arbre)")
		}
		return core.GuardDeleteDirDepth(context.Background(), core.LocalDeleteFS{}, tg.Dir, tg.Roots, tg.Protect, tg.Depth)
	}
	if err := guard(ps[0]); err != nil {
		t.Errorf("projet connu refusé : %v", err)
	}
	if err := guard(filepath.Join(root, "cat", "proj")); err != nil {
		t.Errorf("projet connu en catégorie refusé : %v", err)
	}
	for name, p := range map[string]string{"catégorie entière": filepath.Join(root, "cat"), "racine de la catégorie TEST": root, "dossier inconnu": inconnu} {
		if err := guard(p); err == nil {
			t.Errorf("%s (%s) : suppression acceptée", name, p)
		}
	}
}

// Admin : un chemin hors des racines configurées n'a pas de cible. (Le cas « projet contenant un autre projet connu » n'est pas atteignable par le scan : un projet n'est jamais exploré en dessous de lui-même ; il reste couvert au niveau de la garde de core.)
func TestCibleAdminHorsRacines365(t *testing.T) {
	sandbox(t, "", "alpha")
	var r recorder
	a := newApp(t, r.emit)
	a.rescan()
	if _, ok := a.deleteTarget(filepath.Join(t.TempDir(), "ailleurs"), "test"); ok {
		t.Error("chemin hors des racines : cible acceptée")
	}
}

// Invariant Protect : un dossier qui contient un autre projet connu est refusé (message nommant « inner » et « protégé ») ; le dossier reste intact.
func TestSuppressionAdminProjetContenantUnAutre365(t *testing.T) {
	ps := sandbox(t, canonTempRoot(t), "alpha")
	root := filepath.Dir(ps[0])
	outer := filepath.Join(root, "outer")
	inner := filepath.Join(outer, "inner")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	var r recorder
	a := newApp(t, r.emit)
	a.projSet.Store(&map[string]bool{outer: true, inner: true})
	tg, ok := a.deleteTarget(outer, "test")
	if !ok {
		t.Fatal("projet connu sans cible")
	}
	err := core.GuardDeleteDirDepth(context.Background(), core.LocalDeleteFS{}, tg.Dir, tg.Roots, tg.Protect, tg.Depth)
	if err == nil {
		t.Fatal("dossier contenant un projet connu : suppression acceptée")
	}
	if !strings.Contains(err.Error(), "inner") || !strings.Contains(err.Error(), "protégé") {
		t.Errorf("message de refus à nommer le projet contenu : %v", err)
	}
	if _, serr := os.Stat(inner); serr != nil {
		t.Errorf("dossier touché : %v", serr)
	}
	// le projet intérieur, lui, reste supprimable (rien en dessous)
	ti, ok := a.deleteTarget(inner, "test")
	if !ok {
		t.Fatal("projet intérieur sans cible")
	}
	if err := core.GuardDeleteDirDepth(context.Background(), core.LocalDeleteFS{}, ti.Dir, ti.Roots, ti.Protect, ti.Depth); err != nil {
		t.Errorf("projet intérieur refusé : %v", err)
	}
}

// canonTempRoot : racine temporaire sous sa forme canonique (EvalSymlinks) — sous Windows, le dossier temporaire peut passer par un nom court 8.3
// (RUNNER~1) que les gardes de suppression, qui comparent le chemin à sa forme résolue, refusent à raison.
func canonTempRoot(t *testing.T) string {
	t.Helper()
	root, err := os.MkdirTemp("", sandboxDirPattern(t.Name()))
	if err != nil {
		t.Fatal(err)
	}
	c, err := filepath.EvalSymlinks(root)
	if err != nil || c == "" {
		t.Fatalf("racine temporaire non résolue par EvalSymlinks (%q) : %v", c, err)
	}
	return c
}

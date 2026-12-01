package core

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// #284 D1 : un dossier créé APRÈS le démarrage du handler est servi aussitôt (aucune liste ni cache négatif figé), y compris sous _work/test-plan et _work/mockup.
func TestFilesDossierCreeApresDemarrage284(t *testing.T) {
	root := t.TempDir()
	h := NewFilesHandler(func() []FilesEntry { return []FilesEntry{{Cat: "cat", Proj: "proj", Root: root}} })
	get := func(p string) int {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/files/_admin/cat/proj/"+p, nil))
		return rec.Code
	}
	for _, d := range []string{"_work/test-plan", "_work/mockup", "docs/nouveau", "_work/test-plan/sous"} {
		if c := get(d + "/"); c != 404 {
			t.Fatalf("%s avant création : %d", d, c)
		}
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
		if c := get(d + "/"); c != 200 {
			t.Errorf("%s créé après le démarrage : %d (attendu 200)", d, c)
		}
		_ = os.WriteFile(filepath.Join(root, d, "a.html"), []byte("x"), 0o644)
		if c := get(d + "/a.html"); c != 200 {
			t.Errorf("%s/a.html : %d", d, c)
		}
	}
	// sans « / » final : redirection vers la forme avec « / », puis 200
	_ = os.MkdirAll(filepath.Join(root, "_work", "test-plan", "z"), 0o755)
	if c := get("_work/test-plan/z"); c != 301 {
		t.Errorf("sans / final : %d", c)
	}
	// _work/autre reste refusé
	_ = os.MkdirAll(filepath.Join(root, "_work", "reports"), 0o755)
	if c := get("_work/reports/"); c != 404 {
		t.Errorf("_work/reports servi : %d", c)
	}
}

// Package serve13 — LOT-1.3 (#381, #284) : la route /files sert un projet par core.ServeProjectFile sur l'interface ProjectFiles, quel que soit
// l'adaptateur (ici le local, identique pour toute identité). Reprend les exigences des anciens tests exec-based (en-têtes, plage, cause nommée,
// refus de traversée) sans l'espace _admin ni app.nodes.
package serve13

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

func fixture(t *testing.T) core.ProjectFiles {
	t.Helper()
	root := t.TempDir()
	d := filepath.Join(root, "PROJETS", "cat", "proj")
	for f, c := range map[string]string{"doc/m.html": "<html>M</html>", "doc/sous/x.txt": "x", "data.bin": "0123456789", "CLAUDE.md": "# p", ".env": "SECRET=1"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(d, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, f), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return core.NewLocalFiles(root)
}

func get(pf core.ProjectFiles, sub string, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", "/files/x/", nil)
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	core.ServeProjectFile(w, r, pf, "cat", "proj", sub, nil, "local-admin")
	return w
}

func TestServe13FichierEnTetesDeSecurite(t *testing.T) {
	w := get(fixture(t), "doc/m.html", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "<html>M") {
		t.Fatalf("%d %q", w.Code, w.Body.String())
	}
	h := w.Header()
	if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Security-Policy") == "" || h.Get("Accept-Ranges") != "bytes" {
		t.Errorf("en-têtes : %v", h)
	}
}

func TestServe13PlageRenvoie206EtRefuse416(t *testing.T) {
	pf := fixture(t)
	w := get(pf, "data.bin", map[string]string{"Range": "bytes=2-4"})
	if w.Code != 206 || w.Body.String() != "234" || w.Header().Get("Content-Range") != "bytes 2-4/10" {
		t.Errorf("plage : %d %q %v", w.Code, w.Body.String(), w.Header())
	}
	if w := get(pf, "data.bin", map[string]string{"Range": "bytes=50-60"}); w.Code != 416 {
		t.Errorf("hors fichier : %d, 416 attendu", w.Code)
	}
}

func TestServe13ListeDeDossierSansCheminInterneNiCache(t *testing.T) {
	w := get(fixture(t), "doc/", nil)
	b := w.Body.String()
	if w.Code != 200 || !strings.Contains(b, `href="m.html"`) || !strings.Contains(b, `href="sous/"`) || strings.Contains(b, os.TempDir()) {
		t.Errorf("liste : %d %.300q", w.Code, b)
	}
	if r := get(fixture(t), "", nil); strings.Contains(r.Body.String(), ".env") {
		t.Errorf("la liste de la racine révèle .env : %q", r.Body.String())
	}
}

func TestServe13RienHorsDuProjetNiSensible(t *testing.T) {
	pf := fixture(t)
	for _, sub := range []string{"../../../etc/passwd", "doc/../../x", ".env", "doc/..%2f..%2fx"} {
		if w := get(pf, sub, nil); w.Code == 200 || strings.Contains(w.Body.String(), "SECRET") || strings.Contains(w.Body.String(), "root:") {
			t.Errorf("%q : %d %q", sub, w.Code, w.Body.String())
		}
	}
	if w := get(pf, "absent.txt", nil); w.Code != 404 {
		t.Errorf("absent : %d, 404 attendu", w.Code)
	}
	r := httptest.NewRequest("POST", "/files/x/data.bin", nil)
	w := httptest.NewRecorder()
	core.ServeProjectFile(w, r, pf, "cat", "proj", "data.bin", nil, "u")
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST : %d, 405 attendu (lecture seule)", w.Code)
	}
}

// Fichiers indisponibles (projet arrêté, compagnon en panne) : 503 nommé avec Retry-After, jamais un 404 trompeur ni un repli.
type down struct{ core.ProjectFiles }

func (down) Ready(context.Context) error { return errors.New("compagnon arrêté") }

func TestServe13IndisponibleEst503NommeAvecRetryAfter(t *testing.T) {
	w := get(down{fixture(t)}, "data.bin", nil)
	if w.Code != 503 || w.Header().Get("Retry-After") == "" || !strings.Contains(w.Body.String(), "compagnon arrêté") {
		t.Errorf("%d %v %q", w.Code, w.Header(), w.Body.String())
	}
}

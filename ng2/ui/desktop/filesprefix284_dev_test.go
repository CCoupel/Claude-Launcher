package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #284 : sous un sous-chemin public (/claude-qualif), toute redirection de /files garde la base — dossier sans « / » final, ancienne forme — et la liste d'un
// dossier ne porte que des liens relatifs (jamais un chemin interne ni la base en double).
func TestFilesSousLeSousChemin284(t *testing.T) {
	t.Skip("v8-RIEN-A-PERDRE LOT-1.4 : redirections sous sous-chemin de /files/_admin")
	px254Env(t)
	s := px254Start(t)
	root := filepath.Join(os.Getenv("CL_ROOTS"), "TEST", "alpha")
	_ = os.MkdirAll(filepath.Join(root, "doc", "sous"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "doc", "m.html"), []byte("<html>M284</html>"), 0o644)
	base := px254Base + "/files/_admin/TEST/alpha"
	get := func(p string) (int, string, string) {
		r, body := s.do("GET", p, px172Ext, admin254(nil), "")
		if r == nil {
			t.Fatalf("GET %s : pas de réponse", p)
		}
		return r.StatusCode, r.Header.Get("Location"), body
	}
	if c, loc, _ := get(base + "/doc"); c != 301 || loc != base+"/doc/" {
		t.Errorf("dossier sans / : %d %q, attendu 301 vers %s/doc/", c, loc, base)
	}
	if c, loc, _ := get(base); c != 301 || loc != base+"/" {
		t.Errorf("projet sans / : %d %q", c, loc)
	}
	if c, loc, _ := get(px254Base + "/files/TEST-alpha/doc/m.html"); c != 404 || loc != "" {
		t.Errorf("ancienne forme : %d %q, attendu 404 sans redirection (retirée en v7.2.0)", c, loc)
	}
	c, _, body := get(base + "/doc/")
	if c != 200 || !strings.Contains(body, `href="m.html"`) || !strings.Contains(body, `href="sous/"`) || !strings.Contains(body, `href="../"`) || strings.Contains(body, root) {
		t.Errorf("liste : %d %.300q", c, body)
	}
	if c, _, body := get(base + "/doc/m.html"); c != 200 || !strings.Contains(body, "M284") {
		t.Errorf("fichier : %d %.80q", c, body)
	}
}

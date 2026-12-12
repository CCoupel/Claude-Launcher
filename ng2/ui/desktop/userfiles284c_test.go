package desktop

// LOT-4 (#284), D5 — /files/<identité>/<catégorie>/<projet>/<chemin> (contracts/web-server.md « LOT-4 », auth.md §4). Tests de SPÉCIFICATION écrits avant
// le code (D2). ROUGES ATTENDUS tant que D2 n'est pas livré. BALISE DE BUILD `lot4` à retirer par dev-backend à la livraison de D2
// (`go test -tags lot4 -run 'Files284c' ./ui/desktop`). Fichier distinct de ceux de dev-backend (files174_*, browserfiles_new284_test.go).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func files284cGet(u *ub257, user, path string) (int, string, string) {
	hdr := map[string]string{"X-Forwarded-User": user, "X-Forwarded-For": "192.168.1.20", "Sec-Fetch-Site": "same-origin"}
	host := px172Ext
	if user == "admin@local" {
		host = px172Int // le compte local n'est admis que sur l'hôte interne
	}
	r, body := u.s.do("GET", path, host, hdr, "")
	if r == nil {
		return 0, "", ""
	}
	return r.StatusCode, body, r.Header.Get("Location")
}

// adminProject284c : projet « alpha » de l'admin (catégorie TEST) avec un fichier servi ; rend la racine.
func adminProject284c(t *testing.T) string {
	t.Helper()
	root := filepath.Join(os.Getenv("CL_ROOTS"), "TEST", "alpha")
	_ = os.MkdirAll(filepath.Join(root, "doc"), 0o755)
	if err := os.WriteFile(filepath.Join(root, "doc", "m.html"), []byte("<html>ADMIN-MAQUETTE-284</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// Pas de liste, segments réservés, traversée : toujours 404, sans nom de projet.
func TestFiles284cNoListingReservedTraversal(t *testing.T) {
	u := ub257Start(t)
	adminProject284c(t)
	for _, p := range []string{"/files/", "/files", "/files/_admin/", "/files/_admin/TEST/", "/files/alice/", "/files/alice/cat/", "/files/__x/TEST/alpha/doc/m.html",
		"/files/_admin/__x/alpha/doc/m.html", "/files/_admin/TEST/alpha/../../../etc/passwd", "/files/_admin/TEST/alpha/%2e%2e/%2e%2e/x", "/files/_admin/TEST/alpha/doc/..%2f..%2fx"} {
		for _, who := range []string{"ccoupel", "alice"} {
			code, body, _ := files284cGet(u, who, p)
			if code != 404 && code != 403 && code != 400 {
				t.Errorf("%s GET %s : %d, 404/403 attendu", who, p, code)
			}
			if strings.Contains(body, "alpha") || strings.Contains(body, "ADMIN-MAQUETTE") {
				t.Errorf("%s GET %s : le corps révèle un nom ou un contenu : %q", who, p, body)
			}
		}
	}
}

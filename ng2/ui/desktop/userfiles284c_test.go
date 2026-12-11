package desktop

// LOT-4 (#284), D5 — /files/<identité>/<catégorie>/<projet>/<chemin> (contracts/web-server.md « LOT-4 », auth.md §4). Tests de SPÉCIFICATION écrits avant
// le code (D2). ROUGES ATTENDUS tant que D2 n'est pas livré. BALISE DE BUILD `lot4` à retirer par dev-backend à la livraison de D2
// (`go test -tags lot4 -run 'Files284c' ./ui/desktop`). Fichier distinct de ceux de dev-backend (files174_*, browserfiles_new284_test.go).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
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

// Un segment d'identité qui n'est pas celui de la session → 403 « partage non disponible », y compris pour l'admin vers un utilisateur et pour un
// utilisateur vers _admin ; la réponse ne dépend pas de l'existence du projet visé (rien n'est révélé).
func TestFiles284cOtherSpaceForbiddenWithoutLeak(t *testing.T) {
	t.Skip("v8-RIEN-A-PERDRE LOT-1.4 : 403 sans fuite vers /files/_admin ; segment admin devenu local-admin")
	u := ub257Start(t)
	ub257DeclareDocker(t, "github-2222", "d", "tcp://93.184.216.34:2376", "")
	sp, _ := core.NewIdentity("github-2222")
	if err := sp.RecordTrace(core.Trace{Backend: "d", Kind: "docker", Object: "cl-proj", Project: "proj", Category: "cat"}); err != nil {
		t.Fatal(err)
	}
	adminProject284c(t)
	for _, c := range []struct{ who, path string }{
		{"alice", "/files/bob/cat/proj/readme.md"}, {"bob", "/files/alice/cat/proj/readme.md"}, {"ccoupel", "/files/bob/cat/proj/readme.md"},
		{"alice", "/files/_admin/TEST/alpha/doc/m.html"}, {"bob", "/files/_admin/TEST/alpha/doc/m.html"},
	} {
		code, body, _ := files284cGet(u, c.who, c.path)
		if code != 403 {
			t.Errorf("%s GET %s : %d, 403 attendu", c.who, c.path, code)
		}
		if strings.Contains(body, "ADMIN-MAQUETTE") || !strings.Contains(strings.ToLower(body), "partage") {
			t.Errorf("%s GET %s : corps %q (message « partage non disponible » attendu, sans contenu)", c.who, c.path, body)
		}
	}
	// pas de fuite d'existence : projet réel de bob et projet inexistant → même réponse pour alice
	_, existing, _ := files284cGet(u, "alice", "/files/bob/cat/proj/x")
	_, missing, _ := files284cGet(u, "alice", "/files/bob/cat/introuvable/x")
	if existing != missing {
		t.Errorf("la réponse dépend de l'existence du projet d'un autre :\n%q\n%q", existing, missing)
	}
}

// Espace de la session : alice sur SON segment → jamais 403 (404 « projet arrêté » : aucun projet en marche) ; l'admin sur _admin sert son projet.
func TestFiles284cOwnSpaceAndAdmin(t *testing.T) {
	t.Skip("v8-RIEN-A-PERDRE LOT-1.4 : admin servi sur _admin")
	u := ub257Start(t)
	root := adminProject284c(t)
	_ = root
	if code, body, _ := files284cGet(u, "alice", "/files/alice/cat/proj/x"); code != 404 || strings.Contains(strings.ToLower(body), "partage") {
		t.Errorf("alice sur son segment : %d %q, 404 attendu (projet arrêté), jamais 403", code, body)
	}
	if code, body, _ := files284cGet(u, "ccoupel", "/files/_admin/TEST/alpha/doc/m.html"); code != 200 || !strings.Contains(body, "ADMIN-MAQUETTE-284") {
		t.Errorf("admin sur _admin : %d %q, fichier du projet attendu", code, body)
	}
	if code, _, _ := files284cGet(u, "admin@local", "/files/_admin/TEST/alpha/doc/m.html"); code == 403 {
		t.Error("admin@local : _admin refusé (même espace que les autres admins)")
	}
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

// Anciennes formes (retirées en v7.2.0) : 404, jamais de redirection ni de 403 (rien n'est révélé) ; la forme courante répond toujours.
func TestFiles284cOldFormsRedirectOrNotFound(t *testing.T) {
	t.Skip("v8-RIEN-A-PERDRE LOT-1.4 : formes /files/_admin/ courantes")
	u := ub257Start(t)
	adminProject284c(t)
	code, _, loc := files284cGet(u, "ccoupel", "/files/TEST-alpha/doc/m.html")
	if code != 404 || loc != "" {
		t.Fatalf("ancienne forme de l'admin : %d Location=%q, attendu 404 sans redirection", code, loc)
	}
	if code, body, _ := files284cGet(u, "ccoupel", "/files/_admin/TEST/alpha/doc/m.html"); code != 200 || !strings.Contains(body, "ADMIN-MAQUETTE-284") {
		t.Fatalf("forme courante de l'admin : %d %.80q, attendu 200", code, body)
	}
	for _, p := range []string{"/files/inconnu/doc/m.html", "/files/TEST-inconnu/x", "/files/share/MFS/ROOT/x", "/files//evil.example/x", "/files/%2f%2fevil.example/x", "/files/http:%2f%2fevil.example/x"} {
		for _, who := range []string{"ccoupel", "alice"} {
			code, _, loc := files284cGet(u, who, p)
			if code == 301 || code == 302 || code == 307 || code == 308 {
				if !strings.HasPrefix(loc, "/files/") || strings.Contains(loc, "//") || strings.Contains(strings.ToLower(loc), "evil") {
					t.Errorf("%s GET %s : redirection vers %q (redirection ouverte)", who, p, loc)
				}
			}
		}
	}
	// un utilisateur n'est jamais redirigé vers l'espace de l'admin
	if code, _, loc := files284cGet(u, "alice", "/files/TEST-alpha/doc/m.html"); code == 301 || strings.Contains(loc, "_admin") {
		t.Errorf("alice : ancienne forme de l'admin redirigée vers %q (%d)", loc, code)
	}
	// forme courte /files/<projet>/ de l'utilisateur supprimée : 404 (jamais 301 vers un projet inconnu)
	if code, _, _ := files284cGet(u, "alice", "/files/proj/readme.md"); code != 404 {
		t.Errorf("forme courte /files/<projet>/ : %d, 404 attendu", code)
	}
}

// Repli de casse : un seul projet correspondant → servi ; l'exact gagne ; deux projets ne différant que par la casse et aucun exact → 404 sans chemin.
func TestFiles284cCaseFallbackAndAmbiguity(t *testing.T) {
	t.Skip("v8-RIEN-A-PERDRE LOT-1.4 : repli de casse dans app.nodes")
	u := ub257Start(t)
	adminProject284c(t)
	if code, body, _ := files284cGet(u, "ccoupel", "/files/_admin/test/ALPHA/doc/m.html"); code != 200 || !strings.Contains(body, "ADMIN-MAQUETTE-284") {
		t.Errorf("repli sans casse : %d %q", code, body)
	}
	other := filepath.Join(os.Getenv("CL_ROOTS"), "TEST", "Alpha") // second projet « Alpha » : ambiguïté pour « ALPHA »
	_ = os.MkdirAll(filepath.Join(other, "doc"), 0o755)
	_ = os.WriteFile(filepath.Join(other, "doc", "m.html"), []byte("AUTRE-ALPHA"), 0o644)
	// le launcher relit son arbre : on laisse le serveur le faire (rescan périodique) puis on interroge
	code, body, _ := files284cGet(u, "ccoupel", "/files/_admin/TEST/ALPHA/doc/m.html")
	if code == 200 && strings.Contains(body, "AUTRE-ALPHA") {
		t.Error("ambiguïté résolue arbitrairement")
	}
	if code != 404 && code != 200 {
		t.Errorf("ambiguïté : %d, 404 attendu", code)
	}
	if strings.Contains(body, os.Getenv("CL_ROOTS")) {
		t.Errorf("le corps divulgue un chemin : %q", body)
	}
}

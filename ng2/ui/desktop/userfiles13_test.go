package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// LOT-1.3 (#381, #284) — /files/<identité>/<catégorie>/<projet>/<chemin> d'une identité, servi par le compagnon (le dossier du faux = le projet), projet ouvert OU fermé.
// Réécrit sur la pile identité les exigences de userfiles284c / userlot4cov284 / filesprefix284 (la résolution pure est dans core.TestResolveFiles284).

func files13Fixture(t *testing.T) *ut4 {
	t.Helper()
	u := ut4Start(t)
	put13(t, u, "cat", "proj") // projet FERMÉ : le compagnon lit le stockage, pas le conteneur du projet
	for f, c := range map[string]string{"doc/m.html": "<html>ALICE-MAQUETTE</html>", "doc/sous/x.txt": "x", "data.bin": "0123456789"} {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(u.files, f)), 0o755)
		if err := os.WriteFile(filepath.Join(u.files, f), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	u.do(t, "alice", "init", map[string]any{}) // la découverte des projets remplit le cache que /files consulte
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if code, _, _ := files284cGet(u.ub257, "alice", "/files/alice/cat/proj/data.bin"); code == 200 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	return u
}

func TestUserFiles13SonEspaceServiProjetFerme(t *testing.T) {
	u := files284cFix(t)
	if code, body, _ := files284cGet(u.ub257, "alice", "/files/alice/cat/proj/doc/m.html"); code != 200 || !strings.Contains(body, "ALICE-MAQUETTE") {
		t.Errorf("fichier : %d %.100q", code, body)
	}
	code, body, _ := files284cGet(u.ub257, "alice", "/files/alice/cat/proj/doc/")
	if code != 200 || !strings.Contains(body, `href="m.html"`) || !strings.Contains(body, `href="sous/"`) || strings.Contains(body, u.files) {
		t.Errorf("liste : %d %.300q", code, body)
	}
	if code, _, loc := files284cGet(u.ub257, "alice", "/files/alice/cat/proj/doc?a=%2F%2Fevil"); code != 301 || loc != "/files/alice/cat/proj/doc/?a=%2F%2Fevil" && loc != "" {
		t.Errorf("dossier sans / : %d %q", code, loc)
	}
}

func files284cFix(t *testing.T) *ut4 { return files13Fixture(t) }

// Autre espace : 403 sans contenu ni fuite d'existence (même réponse projet réel ou inexistant) ; l'ancien espace _admin et les formes retirées : 404 sans redirection.
func TestUserFiles13AutreEspaceAnciennesFormesEtListes(t *testing.T) {
	u := files13Fixture(t)
	for _, c := range []struct{ who, path string }{{"alice", "/files/bob/cat/proj/doc/m.html"}, {"alice", "/files/local-admin/cat/proj/doc/m.html"}, {"bob", "/files/alice/cat/proj/doc/m.html"}} {
		code, body, _ := files284cGet(u.ub257, c.who, c.path)
		if code != 403 || strings.Contains(body, "ALICE-MAQUETTE") || !strings.Contains(strings.ToLower(body), "partage") {
			t.Errorf("%s GET %s : %d %q, 403 « partage non disponible » attendu", c.who, c.path, code, body)
		}
	}
	_, a, _ := files284cGet(u.ub257, "alice", "/files/bob/cat/proj/x")
	_, b, _ := files284cGet(u.ub257, "alice", "/files/bob/cat/introuvable/x")
	if a != b {
		t.Errorf("la réponse dépend de l'existence du projet d'un autre : %q / %q", a, b)
	}
	for _, p := range []string{"/files/_admin/cat/proj/doc/m.html", "/files/cat/proj/doc/m.html", "/files/alice/", "/files/alice/cat/", "/files/alice/cat/proj/../../x",
		"/files/alice/cat/proj/%2e%2e/x", "/files//evil.example/x", "/files/%2f%2fevil.example/x", "/files/__x/cat/proj/x"} {
		code, body, loc := files284cGet(u.ub257, "alice", p+"")
		if code != 404 || loc != "" || strings.Contains(body, "ALICE-MAQUETTE") {
			t.Errorf("GET %s : %d Location=%q, 404 sans redirection attendu", p, code, loc)
		}
	}
	for _, q := range []string{"a=%2F%2Fevil.example", "u=http://evil.example/x", "x=%0d%0aLocation:%20http://evil.example"} {
		if code, _, loc := files284cGet(u.ub257, "alice", "/files/cat/proj/doc/m.html?"+q); code != 404 || loc != "" {
			t.Errorf("ancienne forme <cat>/<proj> ?%s : %d %q", q, code, loc)
		}
	}
}

// Repli de casse : un seul projet correspondant → servi.
func TestUserFiles13RepliDeCasse(t *testing.T) {
	u := files13Fixture(t)
	if code, body, _ := files284cGet(u.ub257, "alice", "/files/alice/CAT/Proj/doc/m.html"); code != 200 || !strings.Contains(body, "ALICE-MAQUETTE") {
		t.Errorf("repli sans casse : %d %.100q", code, body)
	}
}

// teamAgentSet d'une identité (méthode commune) : écrit le compagnon .claude/agents/<agent>.md du projet par ProjectFiles, projet fermé.
func TestUserFiles13TeamAgentSetEcritLeCompagnonDuProjet(t *testing.T) {
	u := files13Fixture(t)
	ag := filepath.Join(u.files, ".claude", "agents")
	_ = os.MkdirAll(ag, 0o755)
	_ = os.WriteFile(filepath.Join(u.files, ".claude", "project-config.json"), []byte(`{"agents":{"registry":[{"name":"dev-backend","tag":"v5.16.0"}]}}`), 0o644)
	_ = os.WriteFile(filepath.Join(ag, "dev-backend.template.md"), []byte("---\nname: dev-backend\nmodel: sonnet\neffort: medium\n---\n\n# dev-backend\n"), 0o644)
	r := u.do(t, "alice", "teamAgentSet", map[string]any{"path": p4, "agent": "dev-backend", "model": "haiku"})
	if r["ok"] != true {
		t.Fatalf("teamAgentSet = %v", r)
	}
	b, err := os.ReadFile(filepath.Join(ag, "dev-backend.md"))
	if err != nil || !strings.Contains(string(b), "model: haiku") {
		t.Errorf("compagnon du projet : %q %v", b, err)
	}
	if r := u.do(t, "bob", "teamAgentSet", map[string]any{"path": p4, "agent": "dev-backend", "model": "opus"}); r["ok"] == true {
		t.Errorf("bob a réglé un agent d'un projet d'alice : %v", r)
	}
}

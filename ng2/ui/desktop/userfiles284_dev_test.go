package desktop

import (
	"strings"
	"testing"
)

// #284 (QUALIF 7.1.0.25) : l'ancienne forme /files/<cat>/<proj>/ de l'utilisateur répond 404 (plus de 301, retirée en v7.2.0) — même avec un cache de découverte vide,
// jamais prise pour le login d'un autre (403) parce que la catégorie « ressemble » à un login ; un projet arrêté répond 404 « projet arrêté » sur la nouvelle forme.
func TestFilesAncienneFormeUtilisateurCategorieProcheDUnLogin284(t *testing.T) {
	u := ut4Start(t)
	if r := u.do(t, "alice", "create", map[string]any{"backend": "d", "category": "toto", "name": "test"}); r["ok"] != true {
		t.Fatalf("create : %v", r)
	}
	get := func(p string) (int, string) {
		hdr := map[string]string{"X-Forwarded-User": "alice", "X-Forwarded-For": "192.168.1.20", "Sec-Fetch-Site": "same-origin"}
		r, body := u.s.do("GET", p, px172Ext, hdr, "")
		if r == nil {
			t.Fatalf("GET %s : pas de réponse", p)
		}
		if loc := r.Header.Get("Location"); loc != "" {
			return r.StatusCode, loc
		}
		return r.StatusCode, body
	}
	for _, cold := range []bool{false, true} {
		if cold { // cache de découverte vidé (relecture forcée, redémarrage du launcher)
			u.do(t, "alice", "rescan", map[string]any{})
		}
		if c, loc := get("/files/toto/test/"); c != 404 { // get rend Location s'il y en a une : un 301 serait vu ici
			t.Errorf("(cache vide : %v) ancienne forme : %d %q, attendu 404 sans redirection (retirée en v7.2.0)", cold, c, loc)
		}
		if c, loc := get("/files/toto/test/CLAUDE.md?x=1"); c != 404 {
			t.Errorf("(cache vide : %v) ancienne forme + query : %d %q, attendu 404", cold, c, loc)
		}
		if c, _ := get("/files/toto/inconnu/x"); c != 404 { // « toto » est une catégorie de l'espace : jamais un login
			t.Errorf("(cache vide : %v) catégorie existante, projet inconnu : %d, attendu 404", cold, c)
		}
		if c, _ := get("/files/tata/test/x"); c != 403 { // ni sa session, ni une de ses catégories : l'espace de quelqu'un d'autre
			t.Errorf("(cache vide : %v) premier segment inconnu : %d, attendu 403", cold, c)
		}
		if c, body := get("/files/alice/toto/test/CLAUDE.md"); c != 404 || strings.Contains(body, "root") {
			t.Errorf("(cache vide : %v) projet arrêté ou fichier absent : %d %.60q", cold, c, body)
		}
	}
}

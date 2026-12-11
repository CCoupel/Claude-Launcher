package desktop

import (
	"strings"
	"testing"
)

// LOT-1.3 (#381) — /files et méthodes communes, contrat v8 §10 et §11.

func files13Get(t *testing.T, s *px172, user, host, path string) (int, string, string) {
	t.Helper()
	hdr := map[string]string{"X-Forwarded-User": user, "X-Forwarded-For": "192.168.1.20", "Sec-Fetch-Site": "same-origin"}
	r, body := s.do("GET", path, host, hdr, "")
	if r == nil {
		t.Fatalf("GET %s : pas de réponse", path)
	}
	return r.StatusCode, r.Header.Get("Location"), body
}

// /files/_admin/… → 404, sans redirection ni contenu (décision P4) ; l'espace admin n'existe plus.
func TestFiles13AncienEspaceAdminRepond404(t *testing.T) {
	s := sp255Server(t)
	for _, who := range []struct{ user, host string }{{"ccoupel", px172Ext}, {"admin@local", px172Int}, {"alice", px172Ext}} {
		for _, p := range []string{"/files/_admin/TEST/alpha/CLAUDE.md", "/files/_admin/", "/files/_admin/TEST/alpha/"} {
			code, loc, body := files13Get(t, s, who.user, who.host, p)
			if code != 404 || loc != "" {
				t.Errorf("%s GET %s : %d (Location %q), attendu 404 sans redirection", who.user, p, code, loc)
			}
			if strings.Contains(body, "root:") {
				t.Errorf("%s GET %s : contenu servi", who.user, p)
			}
		}
	}
}

// Le segment d'un admin est son identité (`local-admin` pour admin@local) : jamais refusé comme « espace d'un autre » (403).
func TestFiles13SegmentDeLAdminLocalEstLocalAdmin(t *testing.T) {
	s := sp255Server(t)
	code, _, _ := files13Get(t, s, "admin@local", px172Int, "/files/local-admin/TEST/alpha/CLAUDE.md")
	if code != 404 { // projet inconnu : 404 ; 403 voudrait dire que local-admin n'est pas le segment de la session
		t.Errorf("GET /files/local-admin/… par admin@local : %d, attendu 404 (segment reconnu, projet absent)", code)
	}
}

// teamAgentSet est commune : l'utilisateur n'est plus refusé comme « méthode hors de son espace », l'admin non plus par une implémentation à part.
func TestFiles13TeamAgentSetCommuneEtExecApplyAbsente(t *testing.T) {
	s := sp255Server(t)
	for _, who := range []string{"alice", "ccoupel"} {
		_, errMsg, res := ed255Do(t, s, who, "teamAgentSet", map[string]any{"path": "/space/PROJETS/TEST/alpha", "agent": "dev-backend", "model": "sonnet"})
		if strings.Contains(errMsg, msgNoSpaceMethod) || res["forbidden"] != nil {
			t.Errorf("%s : teamAgentSet refusée (%q, %v) : méthode commune à toutes les identités, jamais réservée à l'admin", who, errMsg, res)
		}
		_, errMsg, res = ed255Do(t, s, who, "execApply", map[string]any{"path": "/space/PROJETS/TEST/alpha", "backend": "d"})
		if errMsg == "" && (res == nil || res["ok"] != false) {
			t.Errorf("%s : execApply répond sans refus (%v) : méthode retirée", who, res)
		}
	}
}

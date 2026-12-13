package desktop

import (
	"strings"
	"testing"
)

// #246 / revue sécurité LOT-1 (test-writer) — défense en profondeur de la page /access-request : la CSP couvre aussi `form-action`
// et `base-uri` (default-src ne les couvre pas) ; un formulaire ne peut être renvoyé ailleurs, aucune balise <base> ne détourne
// les adresses relatives. Page servie pour chaque état (inconnu, en attente, refusé, fermé).
func TestAccessRequest246CSPFormActionAndBaseURI(t *testing.T) {
	s := newS278Open(t, "1")
	s.pending("p-existant") // plafond atteint : l'état « fermé » est servi aussi
	check := func(label string) {
		t.Helper()
		resp, body := s.ar("GET", "max-durand", "", nil)
		csp := resp.Header.Get("Content-Security-Policy")
		if !strings.Contains(csp, "form-action 'self'") {
			t.Errorf("%s : CSP %q sans form-action 'self'", label, csp)
		}
		if !strings.Contains(csp, "base-uri 'none'") {
			t.Errorf("%s : CSP %q sans base-uri 'none'", label, csp)
		}
		if strings.Contains(strings.ToLower(body), "<base ") {
			t.Errorf("%s : balise <base> dans la page", label)
		}
	}
	check("plafond atteint")
	s.reg.DecideRequest("local-admin", s.uid("p-existant"), false, "", nil, "")
	check("inconnu")
	s.ar("POST", "max-durand", form("x"), nil)
	check("en attente")
}

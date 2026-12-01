package desktop

import (
	"strings"
	"testing"
)

// #311 : les notes d'ouverture d'un projet nomment le projet et portent son chemin (champ project) ; les alertes de compte n'en portent pas.
func TestProjectNoticesNameTheProject311(t *testing.T) {
	u := space291(t, "")
	u.setProjectNotices([]string{"`gh` absent de l'image debian:12 : git https sans jeton"}, "d/toto/test2", "toto/test2")
	var found bool
	for _, al := range u.githubAlerts() {
		if strings.Contains(al.Text, "gh") && strings.Contains(al.Text, "absent") {
			found = true
			if al.Project != "d/toto/test2" || !strings.HasPrefix(al.Text, "toto/test2 : ") {
				t.Errorf("alerte sans projet nommé : %+v", al)
			}
		}
	}
	if !found {
		t.Fatalf("alerte gh absente : %+v", u.githubAlerts())
	}
	u.setGithubNotices([]string{"`gh` absent de l'image debian:12 : x"}) // sans projet : rien de nommé
	for _, al := range u.githubAlerts() {
		if al.Project != "" {
			t.Errorf("projet porté par une alerte de compte : %+v", al)
		}
	}
}

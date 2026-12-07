package desktop

import (
	"strings"
	"testing"
)

// #349 : la note « environnement modifié non appliqué » (réponse N à la question d'ouverture) doit devenir une alerte du projet, qui survit à la fin de l'ouverture.
func TestEnvNotAppliedNoticeBecomesProjectAlert349(t *testing.T) {
	u := space291(t, "")
	u.setProjectNotices([]string{"environnement modifié non appliqué : Ferme puis Ouvre le projet"}, "d/cat/proj", "cat/proj")
	var found bool
	for _, al := range u.githubAlerts() {
		if strings.Contains(al.Text, "non appliqué") {
			found = true
			if al.Project != "d/cat/proj" || al.Kind == "" {
				t.Errorf("alerte sans projet : %+v", al)
			}
		}
	}
	if !found {
		t.Fatalf("alerte « non appliqué » absente : %+v", u.githubAlerts())
	}
	// l'ouverture suivante d'un AUTRE projet ne doit pas effacer l'alerte d'un projet dont l'environnement n'est pas appliqué
	u.setProjectNotices(nil, "d/cat/autre", "cat/autre")
	found = false
	for _, al := range u.githubAlerts() {
		if strings.Contains(al.Text, "non appliqué") {
			found = true
		}
	}
	if !found {
		t.Errorf("alerte effacée par l'ouverture d'un autre projet")
	}
}

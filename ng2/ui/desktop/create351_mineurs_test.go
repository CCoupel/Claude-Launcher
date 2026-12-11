//go:build !windows

package desktop

import (
	"testing"
)

// Revue #351 (mineurs 15 et 16) : l'étape « démarrage » existe aussi pour empty/template avec un conteneur ; l'annulation est refusée, avec un message clair, une fois le démarrage lancé.
func TestJobStepsAdminConteneurAjouteDemarrage351(t *testing.T) {
	for _, src := range []string{"empty", "template"} {
		s := jobSteps(src, false, true)
		if len(s) != 3 || s[2] != "démarrage" {
			t.Errorf("%s + conteneur : %v, attendu préparation, git init, démarrage", src, s)
		}
		if s := jobSteps(src, false, false); len(s) != 2 {
			t.Errorf("%s sans conteneur : %v", src, s)
		}
	}
}

package core

import (
	"strings"
	"testing"
)

// #286 : l'aide de la cadence de consommation de l'utilisateur dit la vérité depuis LOT-4 — le launcher lit SA consommation avec SON jeton claude ; plus aucun conteneur
// de backend, plus de relevé par backend dans aucun texte du modèle.
func TestAideConsommationDeLUtilisateur286(t *testing.T) {
	sp := confSpace281(t)
	m, err := sp.UserConfModel(IfaceDesktop)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range m.Settings {
		if s.Key == "USAGE_REFRESH_SEC" {
			found = true
			if !strings.Contains(s.Help, "jeton claude") || !strings.Contains(s.Help, "120") {
				t.Errorf("aide = %q", s.Help)
			}
		}
		for _, txt := range []string{s.Label, s.Help} {
			if strings.Contains(txt, "conteneur de ton backend") || strings.Contains(txt, "pour ce backend") || strings.Contains(txt, "par backend") {
				t.Errorf("%s : texte périmé (relevé par backend) : %q", s.Key, txt)
			}
		}
	}
	if !found {
		t.Error("USAGE_REFRESH_SEC absent du modèle de l'utilisateur")
	}
}

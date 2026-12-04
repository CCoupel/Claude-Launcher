package core

import (
	"strings"
	"testing"
)

// #345 — contrat entre le formulaire « Conteneurs » (global ET projet) et l'applicateur Go : un `delete` d'une clé absente du fichier chargé est REFUSÉ
// (« introuvable »), donc le formulaire ne doit jamais en émettre ; les changements qu'il émet pour une valeur valide aboutissent. Le côté JS (aucun delete de clé absente)
// est vérifié par ui/desktop/testdata/packages_timeouts328.js ; ce test fige le côté Go qui rendait l'enregistrement impossible.
func TestEnvFormChangesAcceptedForFileWithoutLegacyKey345(t *testing.T) {
	src := []byte("packages: [gh]\nsetup: [make]\n")
	for _, kind := range []ConfigKind{ConfLauncherEnv, ConfProjectEnv} {
		// ce que le formulaire émet pour une valeur valide (paquets réécrits + délai) : accepté
		out, err := ApplyConfigChanges(kind, src, []ConfigChange{
			{Op: "set", At: []string{"packages"}, Value: []any{"gh", "apt:jq"}},
			{Op: "set", At: []string{"timeouts"}, Value: map[string]any{"packages": 600}},
		})
		if err != nil || !strings.Contains(string(out), "apt:jq") || !strings.Contains(string(out), "600") {
			t.Errorf("%s : enregistrement valide refusé ou non écrit : %v\n%s", kind, err, out)
		}
		// un delete de la clé absente : refusé — raison pour laquelle le formulaire n'en émet pas
		if _, err := ApplyConfigChanges(kind, src, []ConfigChange{{Op: "delete", At: []string{"packages_by_manager"}}}); err == nil || !strings.Contains(err.Error(), "introuvable") {
			t.Errorf("%s : delete d'une clé absente accepté (%v) : le garde-fou du formulaire n'aurait plus de raison d'être", kind, err)
		}
		// la clé présente (fichier converti) se supprime
		if o2, err := ApplyConfigChanges(kind, []byte("packages_by_manager: {apt: [gh]}\npackages: [gh]\n"), []ConfigChange{{Op: "delete", At: []string{"packages_by_manager"}}}); err != nil || strings.Contains(string(o2), "packages_by_manager") {
			t.Errorf("%s : delete de la clé présente : %v\n%s", kind, err, o2)
		}
	}
}

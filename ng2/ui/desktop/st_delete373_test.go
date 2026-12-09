package desktop

import (
	"strings"
	"testing"
)

// #373 (LOT-2.3, maquette M2 A) : plus aucune trace du mode « fichiers » côté interface ; la zone Supprimer rend les écrans 2 et 3.
func TestInterfaceSansModeFichiers373(t *testing.T) {
	st, app := asset(t, "settings.js"), asset(t, "app.js")
	for _, k := range []string{"r.filesOp", "◐ lecture", "◐ écriture", "fichiers seulement", "Lecture des fichiers du projet", "Écriture dans le projet", "PJ_READ_HINT", "PJ_WRITE_MSG", "PJ_READ_MSG", "state files"} {
		if strings.Contains(st, k) || strings.Contains(app, k) {
			t.Errorf("%q devrait avoir disparu", k)
		}
	}
	for _, k := range []string{"function pjDelBlocked(", "Suppression indisponible : ", "Rien n\\'a été supprimé.", "'Voir le backend'", "'↻ Vérifier à nouveau'", "const PJ_DEL_STEP =", "vérifié par le compagnon (git, sous l\\'uid du projet)"} {
		if !strings.Contains(st, k) {
			t.Errorf("%q absent", k)
		}
	}
}

// la zone Supprimer ne passe jamais par innerHTML (messages du serveur).
func TestZoneSupprimerSansInnerHTML373(t *testing.T) {
	st := asset(t, "settings.js")
	a, b := strings.Index(st, "function pjDelBlocked("), strings.Index(st, "function pjFoot(")
	if a < 0 || b < a || strings.Contains(st[a:b], "innerHTML") {
		t.Error("zone Supprimer : innerHTML interdit")
	}
}

// Contrat user-backends.md §6 : env.yaml illisible ≠ absent — lien « Voir le backend » (envBackend), jamais « absent » sur lecture impossible.
func TestEnvIllisibleLienBackend372(t *testing.T) {
	st := asset(t, "settings.js")
	for _, k := range []string{"r.envUnreadable === true", "'pjf-env-backend'", "r.envBackend || r.backend", "r.envExists || r.envUnreadable === true ? ''"} {
		if !strings.Contains(st, k) {
			t.Errorf("%q absent", k)
		}
	}
}

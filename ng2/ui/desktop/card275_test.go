package desktop

import (
	"strings"
	"testing"
)

// #275 cycle 2 : init sans carte (espace utilisateur) -> le projet pointé est sélectionné d'office, la boucle de carte du serveur démarre.
func TestInitWithoutCardSelectsCursorProject275(t *testing.T) {
	js := asset(t, "app.js")
	i := strings.Index(js, "function applyInit(")
	if i < 0 {
		t.Fatal("applyInit absent")
	}
	w := js[i : i+1800]
	if !strings.Contains(w, "else { const row = S.cursor") || !strings.Contains(w, "select(S.cursor)") {
		t.Error("applyInit doit sélectionner le projet pointé quand l'init ne porte aucune carte")
	}
}

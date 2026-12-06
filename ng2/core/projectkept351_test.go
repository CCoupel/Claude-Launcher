package core

import (
	"errors"
	"testing"
)

// Revue #351 (mineur 12) : l'échec « projet conservé » est un type d'erreur, pas une sous-chaîne.
func TestErrProjectKeptType351(t *testing.T) {
	e := &ProjectKeptError{Msg: "x — le projet est conservé (arrêté)"}
	var got *ProjectKeptError
	if !errors.As(error(e), &got) || e.Error() != e.Msg {
		t.Error("ProjectKeptError : errors.As / Error")
	}
}

package core

import (
	"strings"
	"testing"
)

func TestBootRefusalSurfaced(t *testing.T) {
	// #317 (CHANGELOG [20261202], CHANGED) : un refus n'est repris qu'après le dernier marqueur « cl-boot » du journal
	log := "Reading package lists...\ncl-boot 2026-12-02T10:00:00Z\nLe stockage contient déjà des fichiers appartenant à un autre utilisateur (1000:1000) : le launcher ne change jamais le propriétaire. Pour le partager, déclare dans le backend run_as: {uid: 1000, gid: 1000}.\nautre ligne"
	if got := pickBootRefusal(log); !strings.Contains(got, "run_as: {uid: 1000, gid: 1000}") {
		t.Errorf("refus non repris : %q", got)
	}
	if got := pickBootRefusal("bruit\nsecret=hunter2\n"); got != "" {
		t.Errorf("ligne étrangère reprise : %q", got)
	}
	for _, m := range []string{`error: unable to upgrade connection: container not found ("main")`, "container is not running", "No such container: x"} {
		if !isContainerGone(m) {
			t.Errorf("%q non reconnu", m)
		}
	}
	if isContainerGone("git: exit status 128") {
		t.Error("erreur de commande prise pour un conteneur absent")
	}
}

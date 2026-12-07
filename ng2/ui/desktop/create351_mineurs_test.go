//go:build !windows

package desktop

import (
	"context"
	"strings"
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

func TestCreateCancelRefuseApresDemarrage351(t *testing.T) {
	sandbox(t, "", "alpha")
	var r recorder
	a := newApp(t, r.emit)
	ctx, cancel := context.WithCancel(context.Background())
	j := &createJob{NewJob: NewJob{ID: "j1", State: "running", Steps: newSteps("préparation", "git init", "démarrage")}, cancel: cancel, ctx: ctx}
	a.job = j
	a.setJob("j1", func(j *createJob) { j.noCancel = true })
	v, _ := a.createCancel("j1")
	m := v.(map[string]any)
	if m["ok"] != false || !strings.Contains(m["msg"].(string), "démarrage") {
		t.Errorf("annulation après démarrage : %v", m)
	}
	if ctx.Err() != nil {
		t.Error("contexte annulé malgré le refus")
	}
}

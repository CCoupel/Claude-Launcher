//go:build !windows

package desktop

// #216 (complément) : l'env.yaml d'un projet (formulaire, éditeur YAML, F2) est refusé tant que le projet est ouvert ou que
// son conteneur tourne — compléments boîte noire à envedit216_test.go : forme exacte du refus et liste des raisons,
// propriétaire / conteneur injoignables (borné, jamais bloquant), appels forgés en --web, F2 (execApply), réglages à chaud
// jamais refusés. Projets factices, propriétaire et conteneur injectés (setOwner216) : aucun vrai moteur.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

func blockersOf216(t *testing.T, r map[string]any) []string {
	t.Helper()
	var out []string
	l, _ := r["blockers"].([]any)
	for _, b := range l {
		out = append(out, b.(string))
	}
	return out
}

// F2 (execApply : backend / image dans l'env.yaml) : refusé projet ouvert ici (même consigne que les autres entrées),
// ouvert ailleurs, conteneur actif ; projet libre : écrit.
func TestExecApplyRefuseEtAutorise216(t *testing.T) {
	// moteurs factices en échec immédiat : la relecture des conteneurs qui suit un F2 réussi ne doit JAMAIS joindre le serveur
	// docker (10.0.0.1:2375) du backend de la fixture — sans cela ce test attendait 8 s un délai réseau
	engines := t.TempDir()
	for _, n := range []string{"podman", "docker"} {
		_ = os.WriteFile(filepath.Join(engines, n), []byte("#!/bin/sh\nexit 1\n"), 0o755)
	}
	t.Setenv("PATH", engines+string(os.PathListSeparator)+os.Getenv("PATH"))
	f := newProjFix(t)
	be, img := "srv1", "docker.io/library/alpine:3.20"
	for name, c := range map[string]struct {
		open         bool
		foreign, run string
		want         string
	}{
		"ouvert ici":      {true, "", "", "projet ouvert dans ce launcher — fermez le projet pour modifier son environnement"},
		"autre launcher":  {false, "pod-x", "", "autre launcher (pod-x)"},
		"conteneur actif": {false, "", "p-alpha sur srv1", "conteneur ou pod en cours d'exécution"},
	} {
		t.Run(name, func(t *testing.T) {
			g := newProjFix(t)
			setOwner216(t, c.foreign, c.run)
			if c.open {
				g.open()
			}
			envBefore, _ := os.ReadFile(core.EnvPath(g.proj))
			asBefore := core.Assigned(g.proj)
			_, err := g.a.execApply(g.proj, img, be, false)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("execApply = %v, attendu un refus contenant %q", err, c.want)
			}
			if after, _ := os.ReadFile(core.EnvPath(g.proj)); string(after) != string(envBefore) || core.Assigned(g.proj) != asBefore {
				t.Error("env.yaml ou affectation modifiés malgré le refus")
			}
		})
	}
	setOwner216(t, "", "")
	if _, err := f.a.execApply(f.proj, img, be, false); err != nil {
		t.Fatalf("projet libre : %v", err)
	}
	if got := core.ProjectBackend(f.proj).Name; got != be {
		t.Errorf("backend = %q, attendu %s", got, be)
	}
	if b, _ := os.ReadFile(core.EnvPath(f.proj)); !strings.Contains(string(b), "alpine:3.20") {
		t.Errorf("image non écrite dans l'env.yaml : %s", b)
	}
}

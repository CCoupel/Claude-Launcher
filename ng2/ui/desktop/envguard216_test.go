//go:build !windows

package desktop

// #216 (complément) : l'env.yaml d'un projet (formulaire, éditeur YAML, F2) est refusé tant que le projet est ouvert ou que
// son conteneur tourne — compléments boîte noire à envedit216_test.go : forme exacte du refus et liste des raisons,
// propriétaire / conteneur injoignables (borné, jamais bloquant), appels forgés en --web, F2 (execApply), réglages à chaud
// jamais refusés. Projets factices, propriétaire et conteneur injectés (setOwner216) : aucun vrai moteur.

import (
	"testing"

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

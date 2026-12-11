//go:build !windows

package desktop

// #216 (critical) : Dispatch projectMoveInfo / projectMove — compléments boîte noire à projectmove216_test.go : projet
// ouvert refusé sans rien écrire, appels forgés en --web, approbation d'environnement qui SUIT le projet (aucune
// nouvelle question), arbre relu. Fixture de create215 (faux claude, tmux isolé, moteurs de conteneurs en échec immédiat).

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

)

func world216d(t *testing.T, base string) map[string]string {
	t.Helper()
	w := map[string]string{}
	_ = filepath.Walk(base, func(p string, st os.FileInfo, err error) error {
		if err != nil || st == nil {
			return nil
		}
		rel, _ := filepath.Rel(base, p)
		if st.IsDir() {
			w[rel] = "dir"
		} else {
			b, _ := os.ReadFile(p)
			w[rel] = string(b)
		}
		return nil
	})
	return w
}

// stableWorld216 : instantané pris une fois l'arbre STABLE — l'ouverture d'un projet crée en arrière-plan des fichiers
// (.claude/commands/init-project.md…) après l'état « ready » ; l'instantané « avant » ne doit pas les ignorer (#270). Stable =
// quatre lectures espacées de 150 ms identiques, au plus 8 s ; le test garde sa garantie : le déplacement ne change rien.
func stableWorld216(t *testing.T, base string) map[string]string {
	t.Helper()
	prev := world216d(t, base)
	stable := 0
	for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); {
		time.Sleep(150 * time.Millisecond)
		cur := world216d(t, base)
		if fmt.Sprint(cur) == fmt.Sprint(prev) {
			if stable++; stable >= 4 {
				return cur
			}
		} else {
			stable = 0
		}
		prev = cur
	}
	t.Logf("arbre toujours en mouvement après 8 s : instantané pris tel quel")
	return prev
}

func sameWorld216(t *testing.T, what string, a, b map[string]string) {
	t.Helper()
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			t.Errorf("%s : %s modifié ou supprimé", what, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			t.Errorf("%s : %s créé", what, k)
		}
	}
}

func fmtMsg216(v any) string { s, _ := v.(string); return s }

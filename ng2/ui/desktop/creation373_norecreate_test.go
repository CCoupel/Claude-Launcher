package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Revue LOT-2.3 (TestArbreConformeAdmin275, trace _work/tmp/arbre275-trace.txt) : un projet qui vient d'être CRÉÉ (job « done ») ne doit jamais être retiré puis recréé par
// l'ouverture qui suit sans changement réel (env, image, version de démarrage identiques) — sinon il disparaît brièvement de l'arbre. Test négatif : après une création réussie,
// exactement UN `create` de l'objet et AUCUN `rm -f` / `stop` de cet objet, même quand l'état se stabilise (attente sur le calme du faux docker, jamais un délai fixe).

func TestCreation373AucunRmNiRecreationApresCreate(t *testing.T) {
	u := ub257Start(t)
	up275Docker(t, u.dir)
	ub257DeclareDocker(t, "github-1111", "d", "tcp://93.184.216.34:2376", "")
	if r := func() map[string]any {
		_, res, e := u.call(t, "alice", "create", map[string]any{"backend": "d", "category": "alpha", "name": "p1"})
		_ = e
		return res
	}(); r["ok"] != true {
		t.Fatalf("create : %v", r)
	}
	calls := func() []string {
		b, _ := os.ReadFile(filepath.Join(u.dir, "calls.log"))
		return strings.Split(strings.TrimSpace(string(b)), "\n")
	}
	// calme : plus aucun nouvel appel pendant 3 s consécutives (plafond 90 s) — l'ouverture en arrière-plan est terminée
	last, since := -1, time.Now()
	for end := time.Now().Add(90 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if n := len(calls()); n != last {
			last, since = n, time.Now()
		} else if time.Since(since) > 3*time.Second {
			break
		}
	}
	creates := 0
	for _, l := range calls() {
		if strings.HasPrefix(l, "create --name=") && strings.Contains(l, "-alpha-p1") {
			creates++
		}
		if (strings.HasPrefix(l, "rm -f cl-") || strings.HasPrefix(l, "stop cl-")) && strings.Contains(l, "-alpha-p1") && !strings.Contains(l, "--files-") {
			t.Errorf("l'objet du projet fraîchement créé est arrêté/retiré sans changement réel : %s", l)
		}
	}
	if creates != 1 {
		t.Errorf("l'objet du projet a été créé %d fois (1 attendu : jamais de recréation juste après la création)", creates)
	}
	if t.Failed() {
		var brief []string
		for _, l := range calls() {
			if strings.HasPrefix(l, "create ") || strings.HasPrefix(l, "rm ") || strings.HasPrefix(l, "stop ") || strings.HasPrefix(l, "start ") || strings.HasPrefix(l, "run ") {
				if len(l) > 120 {
					l = l[:120]
				}
				brief = append(brief, l)
			}
		}
		t.Logf("appels docker observés (create/rm/stop/start/run) :\n%s", strings.Join(brief, "\n"))
	}
}

package core

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// #348 (K2) : k8s, le conteneur a REDÉMARRÉ depuis le début de l'attente (restartCount > base) : le journal courant n'a que le marqueur du nouveau démarrage, le refus est dans --previous → rapporté.
// Sans redémarrage constaté (base = restartCount) ou base illisible (-1) : jamais de lecture de --previous (un refus ancien n'arrête pas un conteneur sain).
func TestBootstrapRefusalK8sPreviousAfterRestart348(t *testing.T) {
	refus := "setup en échec : exit 1 (code 1) — voir le journal ; le projet est conservé arrêté"
	for _, c := range []struct {
		name string
		base int
		want bool
	}{{"redémarré depuis le début", 0, true}, {"pas de redémarrage depuis le début", 1, false}, {"base illisible", -1, false}} {
		t.Run(c.name, func(t *testing.T) {
			e, _ := bootLogsKubectl(t, bootMark317+"\nnouveau démarrage\n", bootMark317+"\n"+refus+"\n")
			kc, err := exec.LookPath("kubectl")
			if err != nil {
				t.Fatal(err)
			}
			old, _ := os.ReadFile(kc)
			// « get pod … » : restartCount 1 ; le reste comme le faux d'origine
			wrapped := strings.Replace(string(old), "case \" $* \" in\n  *\" logs \"*)", "case \" $* \" in\n  *\" get pod \"*) printf 1 ;;\n  *\" logs \"*)", 1)
			if wrapped == string(old) {
				t.Fatal("faux kubectl non adaptable")
			}
			if err := os.WriteFile(kc, []byte(wrapped), 0o755); err != nil {
				t.Fatal(err)
			}
			got := e.bootstrapRefusalSince(context.Background(), "cl-x", c.base)
			if (got != "") != c.want {
				t.Errorf("refus = %q, rapporté attendu = %v", got, c.want)
			}
		})
	}
}

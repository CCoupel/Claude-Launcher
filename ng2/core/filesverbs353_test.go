package core

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// #353 : le cycle « fichiers » ne doit utiliser que des verbes kubectl couverts par le Role du compte de service (get, list, watch, patch statefulsets, scale, delete pod, exec, logs) — JAMAIS
// update/replace/apply/edit/set/rollout d'un StatefulSet. Parcours : démarrage, action, fermeture, retrait d'une variable restée, Fermer, ramasse-miettes.
func TestFilesCycleK8sVerbsWithinRole353(t *testing.T) {
	e, log := kubeFake340(t, `case "$*" in *"get statefulset"*) printf 'x|0|99' ;; *) : ;; esac`)
	defer SetFilesActionTimersForTest(2*time.Second, 300*time.Millisecond)()
	old := filesCloseRetryDelay
	filesCloseRetryDelay = time.Millisecond
	defer func() { filesCloseRetryDelay = old }()
	_ = e.WithFilesAction(context.Background(), "cat", "p", FilesRead, func(context.Context) error { return nil })
	e.clearStaleFilesVar(e.ObjectName("cat", "p"))
	_ = e.StopUserProject("cat", "p")
	e.CollectFilesMode()
	b, _ := os.ReadFile(log)
	allowed := map[string]bool{"get": true, "list": true, "watch": true, "patch": true, "scale": true, "delete": true, "exec": true, "logs": true, "version": true, "config": true, "auth": true}
	n := 0
	for _, l := range strings.Split(string(b), "\n") {
		args := strings.Fields(strings.TrimPrefix(l, "ARGV: "))
		verb := ""
		for _, a := range args {
			if strings.HasPrefix(a, "-") || a == "" {
				continue
			}
			if _, known := map[string]bool{"get": true, "patch": true, "scale": true, "delete": true, "exec": true, "logs": true, "replace": true, "apply": true, "edit": true, "set": true, "rollout": true, "update": true, "create": true, "cp": true, "list": true}[a]; known {
				verb = a
				break
			}
		}
		if verb == "" {
			continue
		}
		n++
		if !allowed[verb] {
			t.Errorf("verbe kubectl hors du Role : %q (%s)", verb, l)
		}
		if verb == "delete" && !strings.Contains(l, " pod ") {
			t.Errorf("delete d'autre chose qu'un pod : %s", l)
		}
	}
	if n == 0 {
		t.Fatalf("aucun appel kubectl enregistré :\n%s", b)
	}
}

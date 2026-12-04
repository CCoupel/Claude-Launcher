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
	bad, n := verbViolations353(string(b))
	for _, v := range bad {
		t.Error(v)
	}
	if n == 0 {
		t.Fatalf("aucun appel kubectl enregistré :\n%s", b)
	}
}

// verbViolations353 : verbes kubectl d'un journal « ARGV: … » hors du Role (et nombre d'appels reconnus).
func verbViolations353(log string) (bad []string, n int) {
	allowed := map[string]bool{"get": true, "list": true, "watch": true, "patch": true, "scale": true, "delete": true, "exec": true, "logs": true, "version": true, "config": true, "auth": true}
	for _, l := range strings.Split(log, "\n") {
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
			bad = append(bad, "verbe hors du Role "+verb+" : "+l)
		}
		if verb == "delete" && !strings.Contains(l, " pod ") {
			bad = append(bad, "delete d'autre chose qu'un pod : "+l)
		}
	}
	return bad, n
}

// Test MUTATIONNEL du canari : il DOIT détecter chaque verbe interdit introduit dans le cycle (sinon il ne garde rien).
func TestVerbCanaryDetectsForbiddenVerbs353(t *testing.T) {
	for _, l := range []string{"replace statefulset x -f -", "apply -f x.yaml", "edit statefulset x", "set env statefulset x A=b", "rollout restart statefulset x", "update statefulset x", "delete statefulset x", "delete pvc x", "create statefulset x"} {
		if bad, n := verbViolations353("ARGV: " + l); len(bad) == 0 || n != 1 {
			t.Errorf("verbe interdit non détecté : %q (n=%d, violations=%v)", l, n, bad)
		}
	}
	for _, l := range []string{"get statefulset x -o json", "patch statefulset x -p {}", "scale statefulset x --replicas=0", "delete pod x-0", "exec -i x-0 -- true", "logs x-0"} {
		if bad, n := verbViolations353("ARGV: " + l); len(bad) != 0 || n != 1 {
			t.Errorf("verbe permis refusé à tort : %q (n=%d, violations=%v)", l, n, bad)
		}
	}
}

package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #344 : projectDeleteInfo / projectDelete côté utilisateur — projet hors espace, jeton absent ou inventé : refus, aucune commande destructive.
func TestUserProjectDelete344Refus(t *testing.T) {
	u := ub257Start(t)
	up275Docker(t, u.dir)
	ub257DeclareDocker(t, "github-1111", "d", "tcp://93.184.216.34:2376", "")
	ub257Companion(t, u.dir, "github-1111")
	call := func(m string, args any) map[string]any {
		t.Helper()
		_, res, e := u.call(t, "alice", m, args)
		if e != "" {
			t.Fatalf("%s : %s", m, e)
		}
		return res
	}
	for _, m := range []string{"projectDeleteInfo", "projectDelete"} {
		if r := call(m, map[string]any{"path": "d/cat/inconnu", "token": "x"}); r["ok"] != false || r["msg"] != "projet introuvable" {
			t.Errorf("%s sur un projet hors de l'espace : %v", m, r)
		}
	}
	if r := call("create", map[string]any{"backend": "d", "category": "cat", "name": "proj"}); r["ok"] != true {
		t.Fatalf("create : %v", r)
	}
	up351Wait(t, u, "alice", "done") // la création asynchrone est finie (attente de l'état du job, jamais une pause fixe)
	if r := stopProject(func(m string, a map[string]any) map[string]any { return call(m, a) }, "d/cat/proj"); r["ok"] != true {
		t.Fatalf("close : %v", r)
	}
	for name, a := range map[string]map[string]any{
		"sans jeton":    {"path": "d/cat/proj"},
		"jeton inventé": {"path": "d/cat/proj", "token": "0123", "deleteStorage": true, "acceptUnverified": true, "confirmName": "proj"},
	} {
		r := call("projectDelete", a)
		if r["ok"] != false || !strings.Contains(r["msg"].(string), "vérifie à nouveau") {
			t.Errorf("%s : %v", name, r)
		}
	}
	cl, _ := os.ReadFile(filepath.Join(u.dir, "calls.log"))
	for _, l := range strings.Split(string(cl), "\n") {
		for _, bad := range []string{"rm -f cl", "rm -f -v", "volume rm"} {
			if strings.HasPrefix(l, bad) {
				t.Errorf("commande destructive sans jeton : %s", l)
			}
		}
	}
	// le projet est toujours là (l'info n'est pas rappelée : le faux docker n'a pas d'exec, la lecture git démarrerait le mode fichiers et attendrait son délai)
	if st, _ := os.ReadFile(filepath.Join(u.dir, "state")); !strings.Contains(string(st), "|exited|") {
		t.Errorf("le conteneur du projet a disparu ou n'est pas arrêté : %s", st)
	}
}

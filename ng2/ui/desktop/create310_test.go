package desktop

import (
	"strings"
	"testing"
	"time"
)

// #310 (v8.1.0, test-writer) — vérification de non-régression : pendant la CRÉATION d'un projet, l'étape « démarrage » de newJob porte la phase du
// démarrage du conteneur (« commun : installation des outils (tmux, git, curl, sudo, gh)… », desktop-dispatch.md, user-backends.md §5 bis) ;
// le flux de progression n'est plus jeté. Le faux docker annonce la phase « tools » dans le fichier de phase du conteneur.
func TestCreate310ToolsPhaseVisibleInNewJob(t *testing.T) {
	u := ut4StartWith(t, `      *" test -f "*"/ready"*) n=$(cat "$F/readyn" 2>/dev/null || echo 0); n=$((n+1)); echo $n > "$F/readyn"; [ $n -ge 8 ] || exit 1 ;; # prêt après quelques sondages : l'installation « dure »
      *"/phase"*) echo tools ;;`)
	u.raw = true // create asynchrone : on suit le job soi-même
	r := u.do(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": "proj"})
	id, _ := r["job"].(string)
	if r["ok"] != true || id == "" {
		t.Fatalf("create : %v", r)
	}
	seen := ""
	for dl := time.Now().Add(60 * time.Second); time.Now().Before(dl); time.Sleep(20 * time.Millisecond) {
		st, _ := u.do(t, "alice", "init", map[string]any{})["state"].(map[string]any)
		j, _ := st["newJob"].(map[string]any)
		if j == nil || j["id"] != id {
			continue
		}
		steps, _ := j["steps"].([]any)
		for _, x := range steps {
			if m, _ := x.(map[string]any); m != nil && m["name"] == "démarrage" {
				if ph, _ := m["phase"].(string); ph != "" {
					seen = ph
				}
			}
		}
		if j["state"] == "done" || j["state"] == "failed" {
			break
		}
	}
	if !strings.HasPrefix(seen, "commun : installation des outils") {
		t.Errorf("newJob.steps[démarrage].phase = %q, « commun : installation des outils… » attendu pendant la création", seen)
	}
}

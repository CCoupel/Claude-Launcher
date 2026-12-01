package desktop

// #284 (LOT-4, D2) : variables du navigateur dans la session d'un projet d'UTILISATEUR (parité avec l'admin). Repris de userclaude286c_test.go
// (test-writer) pour les livrer sans la balise `lot4`, qui reste sur les tests du jeton claude (D3).

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// claudeOpen286 / stdinLog286 : ouverture du projet de test et journal des entrées standard (partagés avec les tests du jeton claude).
func claudeOpen286(t *testing.T, u *ut4) {
	t.Helper()
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
}

func stdinLog286(u *ut4) string { return readStdinNorm(u) }

// fill286 : un état d'interface de l'instance (la lecture de la consommation part en tâche de fond).
func fill286(u *userSpace) Snapshot { var s Snapshot; u.fillUserUsage(&s); return s }

// setEnvRE : une ligne du fichier de commandes tmux reçu sur le stdin (« set-environment -t =cl NOM "valeur" ») — plus de variable en argv (audit sécurité LOT-4).
var setEnvRE = regexp.MustCompile(`(?m)^set-environment -t =cl ([A-Za-z_][A-Za-z0-9_]*) "(.*)"$`)

// readStdinNorm : le stdin.log du faux docker, rendu en lignes NOM=valeur (valeurs d'avant l'échappement tmux).
func readStdinNorm(u *ut4) string {
	b, _ := os.ReadFile(filepath.Join(u.files, "stdin.log"))
	return setEnvRE.ReplaceAllString(string(b), "$1=$2")
}

// Variables du navigateur dans la session de l'UTILISATEUR (parité admin) : CL_BROWSER_HINT et CL_BROWSER_PATH_MAP avec /files/<login>/<cat>/<proj>, par stdin.
func TestHint284cUserSessionGetsBrowserVars(t *testing.T) {
	t.Setenv("CL_IN_CLUSTER", "1") // les projets d'utilisateur n'existent qu'en cluster : l'adresse publique donne la base /files
	t.Setenv("CL_WEB_URL", "https://launcher.example.org")
	u := ut4Start(t)
	claudeOpen286(t, u)
	in := stdinLog286(u)
	for _, name := range []string{"CL_BROWSER_HINT=", "CL_BROWSER_PATH_MAP="} {
		if !strings.Contains(in, name) {
			t.Errorf("%s absent du stdin de la session de l'utilisateur", name)
		}
	}
	if !strings.Contains(in, "/files/alice/cat/proj") {
		t.Errorf("URL /files/<login>/<cat>/<proj> absente de la correspondance :\n%s", in)
	}
	if strings.Contains(in, "/files/_admin") {
		t.Error("l'espace de l'admin annoncé à un utilisateur")
	}
	if strings.Contains(u.calls(), "CL_BROWSER_PATH_MAP") {
		t.Errorf("variables du navigateur dans l'argv :\n%s", u.calls())
	}
}

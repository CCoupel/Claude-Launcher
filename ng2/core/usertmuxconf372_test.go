package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// LOT-2.2 (#372) — cl-tmux.conf n'est plus dans le volume du projet (/space/.claude) : il vit dans /tmp du conteneur du projet. Le compagnon ne monte jamais
// .claude (contrat §4 bis) ; un fichier du launcher dans le stockage de l'utilisateur n'a plus lieu d'être.

func TestUserTmuxConfDansTmpPasDansLeVolume(t *testing.T) {
	if UserTmuxConf != "/tmp/cl-tmux.conf" {
		t.Errorf("UserTmuxConf = %q, « /tmp/cl-tmux.conf » attendu", UserTmuxConf)
	}
	for _, bad := range []string{"/space", ".claude"} {
		if strings.Contains(UserTmuxConf, bad) {
			t.Errorf("UserTmuxConf ne doit plus être dans le stockage de l'utilisateur : %q", UserTmuxConf)
		}
	}
}

// Les commandes tmux d'un projet d'utilisateur lisent la configuration dans /tmp (ni /etc, ni le volume).
func TestUserExecArgvTmuxLitLaConfigDansTmp(t *testing.T) {
	e := ccEngine(t)
	argv := e.userExecArgv(UserObjName(ccUID, "perso", "p"), false, "tmux", "-u", "-f", "/etc/cl-tmux.conf", "new-session")
	s := strings.Join(argv, " ")
	if !strings.Contains(s, "-f /tmp/cl-tmux.conf") {
		t.Errorf("tmux -f /tmp/cl-tmux.conf attendu :\n%s", s)
	}
	for _, bad := range []string{"/etc/cl-tmux.conf", "/space/.claude/cl-tmux.conf"} {
		if strings.Contains(s, bad) {
			t.Errorf("%q ne doit plus apparaître :\n%s", bad, s)
		}
	}
}

// Plus aucune source de production ne référence l'ancien emplacement.
func TestAucuneSourceNeReferenceLAncienEmplacementTmuxConf(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "/space/.claude/cl-tmux.conf") {
			t.Errorf("%s référence encore /space/.claude/cl-tmux.conf", f)
		}
	}
}

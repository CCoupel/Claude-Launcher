package core

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #450 (H1) : « désactiver la souris » décochée sur une session tmux ouverte case cochée — la variable est retirée de la session (set-environment -r), jamais conservée ;
// case cochée : conservée (reposée). Un claude déjà lancé garde sa valeur : la note dit de le redémarrer.
func TestSessionEnvMouseRetireeSiDecochee450(t *testing.T) {
	for _, tc := range []struct {
		name     string
		env      []string
		stale    bool // la session porte déjà la variable
		wantDrop bool
	}{
		{"décochée, variable restée", nil, true, true},
		{"décochée, variable absente", nil, false, false},
		{"cochée, variable présente", []string{"CLAUDE_CODE_DISABLE_MOUSE=1"}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, e := lotFake281(t)
			_ = os.WriteFile(filepath.Join(dir, "session"), nil, 0o644)
			if tc.stale {
				_ = os.WriteFile(filepath.Join(dir, "env_CLAUDE_CODE_DISABLE_MOUSE"), []byte("CLAUDE_CODE_DISABLE_MOUSE=1\n"), 0o644)
			}
			sp, _ := NewIdentity("github-9")
			key, _ := sp.ApprovalKey()
			var out bytes.Buffer
			if _, err := e.OpenUserProject(key, "cat", "p", CtrOpenIO{SessionEnv: tc.env, Out: &out, Start: func() []byte { return []byte("x") }}); err != nil {
				t.Fatal(err)
			}
			calls := lotRead281(dir, "calls.log")
			dropped := strings.Contains(calls, "set-environment -r -t =cl CLAUDE_CODE_DISABLE_MOUSE")
			if dropped != tc.wantDrop {
				t.Errorf("retrait = %v, attendu %v :\n%s", dropped, tc.wantDrop, calls)
			}
			if said := strings.Contains(out.String(), "redémarre claude"); said != tc.wantDrop {
				t.Errorf("indication « redémarre claude » = %v, attendu %v :\n%s", said, tc.wantDrop, out.String())
			}
		})
	}
}

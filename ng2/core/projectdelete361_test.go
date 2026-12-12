package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #361 (mineurs de la revue LOT-5) : profondeur imposée par la garde, message « dossier vidé, conservé ».

func TestGuardDeleteDirDepth361(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir()) // chemin canonique (Windows : nom court 8.3 RUNNER~1, sinon « passe par un lien »)
	proj := filepath.Join(root, "cat", "p")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := GuardDeleteDirDepth(ctx, LocalDeleteFS{}, proj, []string{root}, nil, 2); err != nil {
		t.Errorf("projet à la profondeur 2 refusé : %v", err)
	}
	for _, d := range []string{filepath.Join(root, "cat"), filepath.Join(proj, "sous")} {
		_ = os.MkdirAll(d, 0o755)
		if err := GuardDeleteDirDepth(ctx, LocalDeleteFS{}, d, []string{root}, nil, 2); err == nil || !strings.Contains(err.Error(), "profondeur") {
			t.Errorf("%s accepté à une autre profondeur : %v", d, err)
		}
	}
	if err := GuardDeleteDirDepth(ctx, LocalDeleteFS{}, filepath.Join(root, "cat"), []string{root}, nil, 0); err != nil {
		t.Errorf("sans profondeur imposée, le comportement ne change pas : %v", err)
	}
}

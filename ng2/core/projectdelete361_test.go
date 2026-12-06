package core

import (
	"context"
	"os"
	"os/exec"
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
	if err := GuardDeleteDir(ctx, LocalDeleteFS{}, filepath.Join(root, "cat"), []string{root}, nil); err != nil {
		t.Errorf("sans profondeur imposée, le comportement ne change pas : %v", err)
	}
}

type keptFS struct{ LocalDeleteFS }

func (keptFS) KeptEmpty() bool { return true }

func TestDeleteStepDossierVideConserve361(t *testing.T) {
	root, dir := cleanRepo(t)
	rec := &delRec{}
	tg := targetFor(t, dir, root, rec)
	tg.With = func(ctx context.Context, op FilesOp, fn func(context.Context, DeleteFS) error) error {
		return fn(ctx, keptFS{})
	}
	info, _ := DeleteInfo(context.Background(), tg)
	r := Delete(context.Background(), tg, DeleteRequest{Token: info.Token, DeleteStorage: true})
	if !r.OK {
		t.Fatalf("suppression : %+v", r)
	}
	found := false
	for _, s := range r.Steps {
		if s.Name == "dossier" && s.Msg == "dossier vidé, conservé" {
			found = true
		}
	}
	if !found {
		t.Errorf("étape dossier sans « dossier vidé, conservé » : %+v", r.Steps)
	}
}

// Le script signale « kept-empty » quand le dossier reste (retrait impossible) et rien quand il est retiré.
func TestDeleteEmptyScriptSignaleLeDossierConserve361(t *testing.T) {
	unixOnly(t)
	if os.Geteuid() == 0 {
		t.Skip("root : un parent en lecture seule ne bloque pas rmdir")
	}
	run := func(p string) string {
		out, err := exec.Command("sh", "-c", deleteEmptyScript, "sh", p).Output()
		if err != nil {
			t.Fatalf("script : %v", err)
		}
		return strings.TrimSpace(string(out))
	}
	parent := t.TempDir()
	proj := filepath.Join(parent, "p")
	_ = os.MkdirAll(filepath.Join(proj, "x"), 0o755)
	if out := run(proj); out != "" {
		t.Errorf("dossier retiré : sortie %q", out)
	}
	proj2 := filepath.Join(parent, "q")
	_ = os.MkdirAll(proj2, 0o755)
	_ = os.WriteFile(filepath.Join(proj2, "f"), []byte("x"), 0o644)
	_ = os.Chmod(parent, 0o555)
	defer os.Chmod(parent, 0o755)
	if out := run(proj2); out != deleteKeptEmpty {
		t.Errorf("dossier conservé : sortie %q, attendu %q", out, deleteKeptEmpty)
	}
}

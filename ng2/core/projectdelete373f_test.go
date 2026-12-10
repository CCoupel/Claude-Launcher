package core

import (
	"bytes"
	"context"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Revue de l'audit sécurité LOT-2 (mineurs) : sortie de `git config --list` fermée (vide / sans nos clés épinglées ⇒ refus, status jamais lancé), trace2.* refusé bout en bout, discardProject
// sans propriété vérifiée ⇒ rien retiré et objet orphelin journalisé.

// cfgFS : DeleteFS local dont `git config --list` rend une sortie imposée ; journalise les sous-commandes git lancées.
type cfgFS struct {
	LocalDeleteFS
	out  []byte
	mu   sync.Mutex
	subs []string
}

func (f *cfgFS) Run(ctx context.Context, env []string, argv ...string) ([]byte, error) {
	sub := ""
	for _, a := range argv {
		if a == "config" || a == "status" || a == "for-each-ref" || a == "rev-parse" {
			sub = a
			break
		}
	}
	f.mu.Lock()
	f.subs = append(f.subs, sub)
	f.mu.Unlock()
	if sub == "config" && slices.Contains(argv, "--list") {
		return f.out, nil
	}
	return f.LocalDeleteFS.Run(ctx, env, argv...)
}

func TestCheckGitSortieConfigVideOuSansClesEpinglees373(t *testing.T) {
	for name, out := range map[string][]byte{
		"vide":                    nil,
		"sans nos clés épinglées": []byte("user.name\nx\x00core.bare\nfalse\x00"),
	} {
		t.Run(name, func(t *testing.T) {
			_, dir := cleanRepo(t)
			fs := &cfgFS{out: out}
			g := CheckGit(context.Background(), fs, dir)
			if g.Checked || !strings.Contains(g.Reason, "illisible") {
				t.Errorf("sortie %q : Checked=false « configuration git illisible » attendu, vu %+v", name, g)
			}
			if slices.Contains(fs.subs, "status") {
				t.Errorf("status lancé malgré une configuration effective non prouvée : %v", fs.subs)
			}
		})
	}
	// témoin : la vraie sortie passe (le refus ci-dessus vient bien de la sortie imposée)
	_, dir := cleanRepo(t)
	if g := CheckGit(context.Background(), LocalDeleteFS{}, dir); !g.Checked {
		t.Fatalf("témoin : dépôt propre refusé : %+v", g)
	}
}

func TestCheckGitTrace2RefuseSansExecution373(t *testing.T) {
	for _, key := range []string{"eventtarget", "normaltarget", "perftarget"} {
		t.Run(key, func(t *testing.T) {
			_, dir := cleanRepo(t)
			tr := filepath.Join(t.TempDir(), "trace2-"+key)
			cfg := filepath.Join(dir, ".git", "config")
			b, _ := os.ReadFile(cfg)
			if err := os.WriteFile(cfg, append(b, []byte("[trace2]\n\t"+key+" = "+tr+"\n")...), 0o644); err != nil {
				t.Fatal(err)
			}
			if g := CheckGit(context.Background(), LocalDeleteFS{}, dir); g.Checked {
				t.Errorf("trace2.%s accepté : %+v", key, g)
			}
			if _, err := os.Stat(tr); err == nil {
				t.Errorf("git a ÉCRIT dans la cible trace2 (%s) : la vérification a exécuté la configuration du dépôt", tr)
			}
		})
	}
}

// discardProject : propriété NON vérifiée (inspect en échec) ⇒ aucun rm/stop/suppression de dossier, et une ligne de journal nomme l'objet orphelin.
func TestDiscardProjectOwnerOfEnEchecJournaliseSansRienRetirer373(t *testing.T) {
	unixOnly(t)
	dir := t.TempDir()
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
echo "$*" >> "` + dir + `/calls.log"
` + compReadyDocker + `case "$1" in
  inspect) echo "Cannot connect to the Docker daemon" >&2; exit 1 ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	var jr bytes.Buffer
	log.SetOutput(&jr)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	e := Engine{rcBackend(t)}
	e.DiscardProject("cat", "p")
	b, _ := os.ReadFile(filepath.Join(dir, "calls.log"))
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "rm ") || strings.HasPrefix(l, "stop ") || strings.Contains(l, "-mindepth 1 -delete") {
			t.Errorf("suppression malgré une propriété non vérifiée : %s", l)
		}
	}
	if !strings.Contains(jr.String(), "objet orphelin à supprimer") || !strings.Contains(jr.String(), e.ObjectName("cat", "p")) {
		t.Errorf("l'objet orphelin doit être nommé dans le journal : %q", jr.String())
	}
}

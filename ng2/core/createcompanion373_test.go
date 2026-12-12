package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// LOT-2.3 (revue 3e passe) — création : le compagnon de fichiers est créé s'il manque puis ATTENDU prêt AVANT toute création de projet ; compagnon jamais prêt / état terminal ⇒ erreur
// nommée et RIEN créé (aucun objet de projet) ; annulable par le contexte. Faux docker à état : `run` du compagnon le fait exister, la lecture de ses marqueurs répond « ready » après N sondages.

type cc373 struct {
	dir string
	e   Engine
}

// newCC373 : mode "ready:N" (prêt au N-ième sondage), "never" (jamais prêt), "terminal" (prérequis manquant) ; compagnon présent d'emblée si pre.
func newCC373(t *testing.T, mode string, pre bool) cc373 {
	t.Helper()
	unixOnly(t)
	dir := t.TempDir()
	marks := `echo ready`
	switch {
	case mode == "never":
		marks = `:`
	case mode == "terminal":
		marks = `echo "prereq-missing=sh"`
	case strings.HasPrefix(mode, "ready:"):
		marks = `n=$(cat "` + dir + `/n" 2>/dev/null || echo 0); n=$((n+1)); echo $n > "` + dir + `/n"; [ $n -ge ` + strings.TrimPrefix(mode, "ready:") + ` ] && echo ready`
	}
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
echo "$*" >> "` + dir + `/calls.log"
case "$*" in
  ps*label=cl.companion=files*) [ -f "` + dir + `/comp" ] && echo "cl-96c3d93c--files-d|running|docker.io/library/debian:12|cl.companion=files,cl.backend=d,cl.user=github-9,cl.image=docker.io/library/debian:12,cl.companion.def=$(cat "` + dir + `/comp")"; exit 0 ;;
  run*--files-*) echo "$*" | sed -n 's/.*cl.companion.def=\([^ ]*\).*/\1/p' > "` + dir + `/comp"; echo cid; exit 0 ;; # le faux garde l'étiquette de définition posée par le launcher : jamais un « compagnon périmé » à remplacer
  exec*--files-d\ *) ` + marks + `; exit 0 ;;
esac
case "$1" in
  create) echo newid ;;
  inspect) echo true ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	e := Engine{rcBackend(t)}
	e.forgetCompanion()
	t.Cleanup(e.forgetCompanion)
	if pre { // compagnon déjà créé par le launcher (mêmes étiquettes que le vrai), avant le début de l'appel testé
		if err := e.EnsureCompanion(context.Background()); err != nil {
			t.Fatalf("compagnon préexistant : %v", err)
		}
		_ = os.WriteFile(filepath.Join(dir, "calls.log"), nil, 0o644)
	}
	return cc373{dir, e}
}

func (c cc373) calls(t *testing.T) []string {
	b, _ := os.ReadFile(filepath.Join(c.dir, "calls.log"))
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// index du 1er appel commençant par prefix (-1 absent).
func (c cc373) first(t *testing.T, prefix string) int {
	for i, l := range c.calls(t) {
		if strings.HasPrefix(l, prefix) {
			return i
		}
	}
	return -1
}

func (c cc373) create(ctx context.Context) error {
	sp, _ := NewIdentity("github-9")
	return sp.CreateProjectFull(ctx, c.e, "cat", "p1", CreateOpts{Source: "empty"})
}

func TestCreationCompagnonAbsentCreePuisAttendu373(t *testing.T) {
	defer SetCompanionCreateWaitForTest(30*time.Second, 20*time.Millisecond)()
	c := newCC373(t, "ready:3", false)
	err := c.create(context.Background())
	if err != nil && strings.Contains(err.Error(), "compagnon de fichiers") {
		t.Fatalf("compagnon créé puis attendu : aucune erreur de compagnon attendue (%v)", err)
	}
	run, create := c.first(t, "run "), c.first(t, "create --name=")
	if run < 0 || create < 0 || run > create {
		t.Errorf("le compagnon doit être créé (run=%d) AVANT l'objet du projet (create=%d) :\n%s", run, create, strings.Join(c.calls(t), "\n"))
	}
	n := 0
	for _, l := range c.calls(t) {
		if strings.HasPrefix(l, "run ") && strings.Contains(l, "--files-") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("compagnon créé %d fois (1 attendu)", n)
	}
}

func TestCreationCompagnonLentAttenduSansRecreation373(t *testing.T) {
	defer SetCompanionCreateWaitForTest(30*time.Second, 20*time.Millisecond)()
	c := newCC373(t, "ready:5", true) // présent mais prêt seulement au 5e sondage
	err := c.create(context.Background())
	if err != nil && strings.Contains(err.Error(), "compagnon de fichiers") {
		t.Fatalf("compagnon lent : attente sans erreur de compagnon attendue (%v)", err)
	}
	if c.first(t, "run ") >= 0 && strings.Contains(strings.Join(c.calls(t), "\n"), "--files-") && c.first(t, "rm -f cl-96c3d93c--files") >= 0 {
		t.Errorf("compagnon présent recréé/supprimé pendant l'attente :\n%s", strings.Join(c.calls(t), "\n"))
	}
	if c.first(t, "create --name=") < 0 {
		t.Errorf("aucune création après l'attente :\n%s", strings.Join(c.calls(t), "\n"))
	}
}

func TestCreationCompagnonJamaisPretRienCree373(t *testing.T) {
	defer SetCompanionCreateWaitForTest(700*time.Millisecond, 20*time.Millisecond)()
	c := newCC373(t, "never", true)
	err := c.create(context.Background())
	if err == nil || !strings.Contains(err.Error(), "compagnon de fichiers du backend") {
		t.Fatalf("erreur nommée « compagnon de fichiers du backend … » attendue : %v", err)
	}
	for _, l := range c.calls(t) {
		if strings.HasPrefix(l, "create ") || strings.HasPrefix(l, "stop cl-") || (strings.HasPrefix(l, "rm ") && strings.Contains(l, "cl-")) {
			t.Errorf("rien ne doit être créé ni retiré quand le compagnon n'est pas prêt : %s", l)
		}
	}
}

func TestCreationCompagnonEtatTerminalImmediat373(t *testing.T) {
	defer SetCompanionCreateWaitForTest(time.Minute, 20*time.Millisecond)()
	c := newCC373(t, "terminal", true)
	start := time.Now()
	err := c.create(context.Background())
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("état terminal : refus attendu tout de suite, obtenu après %v", d)
	}
	if err == nil || !strings.Contains(err.Error(), "compagnon de fichiers du backend") {
		t.Fatalf("erreur nommée attendue : %v", err)
	}
	if c.first(t, "create ") >= 0 {
		t.Errorf("objet de projet créé malgré l'état terminal :\n%s", strings.Join(c.calls(t), "\n"))
	}
}

func TestCreationCompagnonAnnulableParContexte373(t *testing.T) {
	defer SetCompanionCreateWaitForTest(time.Minute, 20*time.Millisecond)()
	c := newCC373(t, "never", true)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { // annulation dès que l'attente a commencé (un sondage des marqueurs a eu lieu) — condition, pas délai fixe
		for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if c.first(t, "exec ") >= 0 {
				break
			}
		}
		cancel()
	}()
	start := time.Now()
	err := c.create(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("context.Canceled attendu : %v", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("annulation rendue après %v (immédiate attendue)", d)
	}
	if c.first(t, "create ") >= 0 {
		t.Errorf("objet de projet créé malgré l'annulation :\n%s", strings.Join(c.calls(t), "\n"))
	}
}

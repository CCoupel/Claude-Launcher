package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Revue 6.2 (majeur 23) : annulation pendant la création alors que le nom est DÉJÀ pris par un autre objet — l'objet préexistant n'est jamais retiré.
func TestAnnulationNomPrisNeRetirePasLObjetExistant351(t *testing.T) {
	unixOnly(t)
	dir := t.TempDir()
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
echo "$*" >> "` + dir + `/calls.log"
` + compReadyDocker + `case "$1" in
  ps) : ;;
  inspect) echo github-9 ;;
  create) sleep 0.4; echo "Conflict. The container name is already in use by container abc" >&2; exit 1 ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	e := Engine{rcBackend(t)}
	sp, _ := NewIdentity("github-9")
	ctx, cancel := context.WithCancel(context.Background())
	go func() { // annulation PENDANT le `create` (le compagnon est vérifié avant : on attend l'appel, jamais un délai fixe)
		for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if b, _ := os.ReadFile(filepath.Join(dir, "calls.log")); strings.Contains(string(b), "\ncreate ") || strings.HasPrefix(string(b), "create ") {
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()
	err := sp.CreateProjectFull(ctx, e, "cat", "p", CreateOpts{Source: "empty"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("erreur = %v, attendu context.Canceled", err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "calls.log"))
	if regexp.MustCompile(`(?m)^(rm -f|stop) cl-`).Match(b) {
		t.Errorf("objet préexistant retiré après une annulation sur « nom pris » (err=%v) :\n%s", err, b)
	}
	if !strings.Contains(string(b), "create ") {
		t.Errorf("création jamais tentée :\n%s", b)
	}
}

// Revue 6.2 (mineur 25) : le refus « nom pris » de CreateProjectFull est typé — l'appelant n'en purge ni objet ni trace.
func TestCreateNomPrisRefusType351(t *testing.T) {
	unixOnly(t)
	dir := t.TempDir()
	script := "#!/bin/sh\n[ \"$1\" = \"-H\" ] && shift 2\n" + compReadyDocker + "case \"$1\" in\n  ps) echo \"cl-96c3d93c-cat-p cl.launcher=ng2,cl.user=github-9,cl.category=cat,cl.project=p\" ;;\n  inspect) echo github-9 ;;\nesac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	sp, _ := NewIdentity("github-9")
	err := sp.CreateProjectFull(context.Background(), Engine{rcBackend(t)}, "cat", "p", CreateOpts{Source: "empty"})
	if err == nil || !IsNameTaken(err) {
		t.Errorf("err = %v, attendu un refus « nom pris » typé", err)
	}
}

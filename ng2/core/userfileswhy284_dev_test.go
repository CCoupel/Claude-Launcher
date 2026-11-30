package core

import (
	"bytes"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// #284 (QUALIF) : un 404 de /files d'un projet en marche dit sa cause au journal du launcher (jamais dans la réponse, jamais un chemin) — résolution à sortie
// inattendue, ou refus de la commande.
func TestFiles404DitSaCauseAuJournal284(t *testing.T) {
	dir, e := hostileFake(t)
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	g := NewUserGate()
	_ = os.WriteFile(filepath.Join(dir, "resolve.out"), []byte("d\n/space/PROJETS/cat/p\n"), 0o644) // 2 lignes au lieu de 3
	rec := serveOnce(e, g, "")
	if rec.Code != 404 || strings.Contains(rec.Body.String(), "/space") {
		t.Errorf("réponse : %d %q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(logs.String(), "sortie inattendue") || strings.Contains(logs.String(), "/space/PROJETS") {
		t.Errorf("journal : %q", logs.String())
	}
}

// QUALIF 7.1.0.29 : la commande de résolution sortait en code 1. Sortie complète et cohérente malgré un code non nul : acceptée (journalisée) ; code 1 sans sortie : 404 et
// la sortie d'erreur est au journal ; le script n'emploie plus « realpath -e » (absent de busybox).
func TestFilesResolutionCodeDeSortie284(t *testing.T) {
	unixOnly(t)
	if strings.Contains(userResolveScript, "realpath -e") {
		t.Error("« realpath -e » n'est pas portable (busybox)")
	}
	dir := t.TempDir()
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
M=$(cat "` + dir + `/mode" 2>/dev/null)
case "$1" in
  inspect) echo github-9 ;;
  exec)
    case "$*" in
      *realpath*)
        if [ "$M" = valid1 ]; then printf 'd\n/space/PROJETS/cat/p\n/space/PROJETS/cat/p\n'; exit 1; fi
        echo "boom: pas de realpath" >&2; exit 1 ;;
      *"ls -1Ap"*) echo "a.txt" ;;
    esac ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	e := Engine{rcBackend(t)}
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	g := NewUserGate()
	setMode(dir, "valid1")
	if rec := serveOnce(e, g, ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "a.txt") {
		t.Errorf("sortie complète, code 1 : %d %q", rec.Code, rec.Body.String())
	}
	logs.Reset()
	setMode(dir, "fail")
	if rec := serveOnce(e, g, ""); rec.Code != 404 || strings.Contains(rec.Body.String(), "boom") {
		t.Errorf("échec : %d %q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(logs.String(), "boom: pas de realpath") || !strings.Contains(logs.String(), "exit status 1") {
		t.Errorf("journal sans la sortie d'erreur : %q", logs.String())
	}
}

// Le script de résolution exécuté pour de vrai (sh local) : dossier, fichier, absent, lien sortant.
func TestScriptResolutionReel284(t *testing.T) {
	unixOnly(t)
	root, outside := t.TempDir(), t.TempDir()
	proj := filepath.Join(root, "p")
	_ = os.MkdirAll(filepath.Join(proj, "d"), 0o755)
	_ = os.WriteFile(filepath.Join(proj, "f.txt"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(outside, "s.txt"), []byte("s"), 0o644)
	_ = os.Symlink(filepath.Join(outside, "s.txt"), filepath.Join(proj, "lien.txt"))
	run := func(abs string) (string, int) {
		out, err := exec.Command("sh", "-c", userResolveScript, "sh", abs, proj).Output()
		rc := 0
		if ee, ok := err.(*exec.ExitError); ok {
			rc = ee.ExitCode()
		}
		return string(out), rc
	}
	real, _ := filepath.EvalSymlinks(proj)
	if out, rc := run(proj); rc != 0 || out != "d\n"+real+"\n"+real+"\n" {
		t.Errorf("dossier : %d %q", rc, out)
	}
	if out, rc := run(filepath.Join(proj, "f.txt")); rc != 0 || !strings.HasPrefix(out, "f\n"+real+"/f.txt\n") {
		t.Errorf("fichier : %d %q", rc, out)
	}
	if _, rc := run(filepath.Join(proj, "absent")); rc != 5 && rc != 3 {
		t.Errorf("absent : %d", rc)
	}
	if _, rc := run(filepath.Join(proj, "lien.txt")); rc != 4 {
		t.Errorf("lien sortant : %d, attendu 4", rc)
	}
}

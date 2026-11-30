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

// Un échec de la commande de résolution reste un 404, et sa sortie d'erreur est au journal (jamais dans la réponse) ; le script n'emploie plus « realpath -e » (busybox).
func TestFilesResolutionEchecDitSaCause284(t *testing.T) {
	unixOnly(t)
	if strings.Contains(userResolveScript, "realpath -e") {
		t.Error("« realpath -e » n'est pas portable (busybox)")
	}
	dir := t.TempDir()
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
case "$1" in
  inspect) echo github-9 ;;
  exec)
    case "$*" in
      *realpath*) printf 'd\n/space/PROJETS/cat/p\n/space/PROJETS/cat/p\n'; echo "boom: pods introuvable" >&2; exit 1 ;;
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
	if rec := serveOnce(e, NewUserGate(), ""); rec.Code != 404 || strings.Contains(rec.Body.String(), "boom") {
		t.Errorf("échec : %d %q (une sortie complète avec un code non nul n'est PAS acceptée : elle masquait un vrai échec)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(logs.String(), "boom: pods introuvable") || !strings.Contains(logs.String(), "exit status 1") {
		t.Errorf("journal sans la sortie d'erreur : %q", logs.String())
	}
}

// k8s : « kubectl exec » vise le POD (…-0), jamais le nom logique du StatefulSet (« pods "cl-…" not found » en QUALIF) — pour /files comme pour tout exec d'un backend d'utilisateur.
func TestExecDUtilisateurK8sVisePodNomme284(t *testing.T) {
	s15Setup(t)
	sp := s15Space(t, s15Alice, s15Yaml("mon-k8s"))
	s15Vault(t, sp, "mon-k8s", s15Kubeconfig("k"))
	b, ok := s15Backend(t, sp, "mon-k8s")
	if !ok {
		t.Fatal("backend k8s non chargé")
	}
	e := Engine{b}
	obj := e.ObjectName("toto", "test")
	for _, c := range []struct{ in, want string }{{obj, obj + "-0"}, {obj + "-0", obj + "-0"}} {
		argv := e.ExecArgv(c.in, false, false, "echo", "x")
		j := " " + strings.Join(argv, " ") + " "
		if !strings.Contains(j, " exec -i "+c.want+" -c main ") {
			t.Errorf("exec sur %q : cible %q absente de %v", c.in, c.want, argv)
		}
		if c.in == obj && strings.Contains(j, " "+obj+" ") {
			t.Errorf("le nom logique du StatefulSet est visé : %v", argv)
		}
	}
	if UserPodName("a") != "a-0" || UserPodName("a-0") != "a-0" {
		t.Error("UserPodName")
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

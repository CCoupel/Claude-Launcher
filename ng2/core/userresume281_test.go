package core

// LOT-3.3 (#281) cycle 2, C4 — reprise de session de l'utilisateur : cas HOSTILES et limites (contracts/user-backends.md §7 bis « Reprise de session »),
// en complément de userresume_c2b_test.go (dev-backend) : le contenu du conteneur d'un utilisateur est une entrée non fiable ; la lecture est faite DANS
// son conteneur en marche (jamais en démarrant), bornée, et seul un identifiant validé peut être tapé dans un terminal.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const rid281b = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"

func lastSessionRun281(t *testing.T, d, dir string) (string, Resumable, bool) {
	t.Helper()
	unixOnly(t)
	out, err := exec.Command("sh", "-c", userLastSessionScript, "sh", d, ProjectDirName(dir)).CombinedOutput()
	if err != nil {
		t.Fatalf("%v : %s", err, out)
	}
	r, ok := ParseLastSession(string(out))
	return string(out), r, ok
}

// Nom de fichier hostile : seule une conversation dont l'identifiant a la forme d'un UUID peut être reprise ; rien n'est exécuté.
func TestResume281HostileFileNameNeverTyped(t *testing.T) {
	d := t.TempDir()
	dir := "/space/PROJETS/cat/p"
	pd := filepath.Join(d, "projects", ProjectDirName(dir))
	_ = os.MkdirAll(pd, 0o755)
	canary := filepath.Join(d, "PWNED")
	for _, n := range []string{"$(touch " + canary + ").jsonl", "x; touch " + canary + ".jsonl", "`touch " + canary + "`.jsonl", "trop-court.jsonl", "../../etc/passwd.jsonl"} {
		_ = os.WriteFile(filepath.Join(pd, strings.ReplaceAll(n, "/", "_")), []byte("{}\n"), 0o644)
	}
	_, r, ok := lastSessionRun281(t, d, dir)
	if ok {
		t.Errorf("identifiant non UUID accepté : %+v", r)
	}
	if _, err := os.Stat(canary); err == nil {
		t.Fatal("une commande a été exécutée à partir d'un nom de fichier")
	}
	// la commande tapée n'a jamais de « --resume » sans identifiant validé, même en mode always
	for _, id := range []string{"$(id)", "a b", "x'; rm -rf /; '", "", strings.Repeat("a", 37)} {
		cmd := UserStartCommandResume("cat", "p", "", Config{ResumeMode: "always", ResumeMaxAgeH: 24}, Resumable{ID: id, Mod: time.Now()}, true)
		if strings.Contains(cmd, "--resume") {
			t.Errorf("id %q : reprise tapée : %s", id, cmd)
		}
	}
}

// Teammates : noms bornés (64), 50 au plus, « team-lead » exclu ; un nom hostile est quoté dans la consigne tapée (jamais interprété par le shell).
func TestResume281TeammatesBoundedAndQuoted(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("S " + rid281b + " " + fmt.Sprint(time.Now().Unix()) + "\n")
	for i := 0; i < 80; i++ {
		fmt.Fprintf(&sb, "T mate-%d\n", i)
	}
	sb.WriteString("T team-lead\nT " + strings.Repeat("n", 200) + "\nT $(touch /tmp/PWN281)\nL0\n")
	r, ok := ParseLastSession(sb.String())
	if !ok {
		t.Fatal("conversation non lue")
	}
	if len(r.Teammates) > 50 {
		t.Errorf("%d teammates, attendu 50 au plus", len(r.Teammates))
	}
	for _, n := range r.Teammates {
		if len(n) > 64 || n == "team-lead" {
			t.Errorf("nom de teammate non borné ou interdit : %q", n)
		}
	}
	r.Teammates = []string{"a'; touch /tmp/PWN281; '", "$(touch /tmp/PWN281)", "ok"}
	r.Crashed = true
	cmd := UserStartCommandResume("cat", "p", "", Config{ResumeMode: "always", ResumeMaxAgeH: 24}, r, true)
	if strings.Contains(cmd, "touch /tmp/PWN281") && !strings.Contains(cmd, "'\\''") && !strings.Contains(cmd, `\"`) {
		t.Errorf("nom de teammate non quoté dans la commande tapée :\n%s", cmd)
	}
	if out, err := exec.Command("bash", "-n", "-c", cmd).CombinedOutput(); err != nil {
		t.Errorf("commande tapée invalide pour bash : %v %s", err, out)
	}
}

// Marque /end-session et sortie propre : rien à reprendre (Ended) ; un crash (pas de marqueur de sortie propre) reste reprenable.
func TestResume281EndedAndCleanExit(t *testing.T) {
	d := t.TempDir()
	dir := "/space/PROJETS/cat/p"
	pd := filepath.Join(d, "projects", ProjectDirName(dir))
	_ = os.MkdirAll(pd, 0o755)
	f := filepath.Join(pd, rid281b+".jsonl")
	_ = os.WriteFile(f, []byte("{\"type\":\"user\"}\n"), 0o644)
	if _, r, ok := lastSessionRun281(t, d, dir); !ok || r.Ended {
		t.Fatalf("crash (sans marqueur) : %+v %v, attendu reprenable", r, ok)
	}
	_ = os.WriteFile(f, []byte("{\"message\":\"<command-name>/end-session</command-name>\"}\n"), 0o644)
	if _, r, ok := lastSessionRun281(t, d, dir); !ok || !r.Ended {
		t.Errorf("/end-session : %+v %v, attendu Ended", r, ok)
	}
	// sortie propre de claude : marqueur plus récent que la conversation
	_ = os.WriteFile(f, []byte("{}\n"), 0o644)
	x := filepath.Join(d, "claude-launcher-ng2", "clean-exit", ProjectDirName(dir))
	_ = os.MkdirAll(filepath.Dir(x), 0o755)
	_ = os.WriteFile(x, nil, 0o644)
	later := time.Now().Add(time.Minute)
	_ = os.Chtimes(x, later, later)
	if _, r, ok := lastSessionRun281(t, d, dir); !ok || !r.Ended {
		t.Errorf("sortie propre : %+v %v, attendu Ended", r, ok)
	}
}

// Moteur : la lecture est un exec dans le conteneur en marche — jamais de démarrage — et rien du contenu n'est dans argv ; sortie > 64 Kio tolérée.
func TestResume281EngineNeverStartsReadsBounded(t *testing.T) {
	dir, e := lotFake281(t)
	obj := e.ObjectName("cat", "p")
	b, _ := os.ReadFile(filepath.Join(dir, "docker"))
	s := strings.Replace(string(b), `case "$*" in
      *"command -v gh"*)`, `case "$*" in
      *"leadSessionId"*) head -c 200000 /dev/zero | tr '\0' 'x'; exit 0 ;;
      *"command -v gh"*)`, 1)
	_ = os.WriteFile(filepath.Join(dir, "docker"), []byte(s), 0o755)
	if _, _, err := e.UserLastSession(obj, "/space/PROJETS/cat/p"); err != nil {
		t.Errorf("sortie > 64 Kio : %v, attendu tolérée", err)
	}
	for _, l := range strings.Split(lotRead281(dir, "calls.log"), "\n") {
		if f := strings.Fields(l); len(f) > 0 && !strings.Contains(l, "set -e; cd /space; I=") { // « run --rm » de préparation du stockage (#296) : pas un démarrage
			switch f[0] {
			case "start", "run", "create", "restart", "unpause":
				t.Errorf("commande de démarrage lancée pour lire la dernière conversation : %s", l)
			}
		}
	}
}

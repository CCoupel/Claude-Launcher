package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Création d'un projet : un exec sur un conteneur pas encore en marche (« is not running » / « container not found ») est repris, borné, puis réussit ; il n'est JAMAIS rejoué quand la
// commande a tourné (échec ordinaire). Vrai argv sur un faux docker.
func TestRunInRetriesContainerGone(t *testing.T) {
	r, _, e := ptools(t)
	oldF, oldG := goneRetryFor, goneRetryGap
	goneRetryFor, goneRetryGap = 5*time.Second, 10*time.Millisecond
	defer func() { goneRetryFor, goneRetryGap = oldF, oldG }()
	count := filepath.Join(r.dir, "execs")
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
echo "$*" >> "` + r.log + `"
case "$1" in
  exec) n=$(cat "` + count + `" 2>/dev/null || echo 0); n=$((n+1)); echo $n > "` + count + `"
    if [ -f "` + r.dir + `/ordinary" ]; then echo "fatal: not a git repository" >&2; exit 128; fi
    if [ "$n" -le "$(cat "` + r.dir + `/failn")" ]; then echo "Error response from daemon: container abc is not running" >&2; exit 1; fi ;;
  inspect) echo true ;;
  *) : ;;
esac
`
	_ = os.WriteFile(filepath.Join(r.dir, "docker"), []byte(script), 0o755)
	execs := func() int {
		b, _ := os.ReadFile(count)
		return strings.Count(string(b), "\n")*0 + atoi(strings.TrimSpace(string(b)))
	}
	_ = os.WriteFile(filepath.Join(r.dir, "failn"), []byte("3"), 0o644)
	if err := e.runInCtx(t.Context(), 5*time.Second, "cl-x", "true"); err != nil {
		t.Fatalf("pas de reprise sur un conteneur pas encore en marche : %v", err)
	}
	if execs() != 4 {
		t.Errorf("%d exec(s), attendu 4 (3 échecs puis le succès)", execs())
	}
	// toujours absent : borné
	_ = os.Remove(count)
	_ = os.WriteFile(filepath.Join(r.dir, "failn"), []byte("100000"), 0o644)
	goneRetryFor = 200 * time.Millisecond
	if err := e.runInCtx(t.Context(), 5*time.Second, "cl-x", "true"); err == nil || !strings.Contains(err.Error(), "commande dans le conteneur impossible") {
		t.Errorf("attendu un échec nommé après le délai borné : %v", err)
	}
	// échec ordinaire de la commande : une seule exécution
	_ = os.Remove(count)
	_ = os.WriteFile(filepath.Join(r.dir, "ordinary"), nil, 0o644)
	if err := e.runInCtx(t.Context(), 5*time.Second, "cl-x", "git", "init"); err == nil || execs() != 1 {
		t.Errorf("échec ordinaire : err=%v, %d exécution(s), attendu 1 sans reprise", err, execs())
	}
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return n
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// L'écriture dans le stockage dit la vraie raison (errno de l'outil), jamais le contenu écrit.
func TestSafeWriteSaysErrno(t *testing.T) {
	r, _, e := ptools(t)
	script := "#!/bin/sh\n[ \"$1\" = \"-H\" ] && shift 2\ncase \"$1\" in exec) cat >/dev/null; echo \"mktemp: failed to create file via template '/space/.claude/.cl-tmp.XXXXXX': Permission denied\" >&2; exit 2 ;; *) : ;; esac\n"
	_ = os.WriteFile(filepath.Join(r.dir, "docker"), []byte(script), 0o755)
	err := e.safeWrite("cl-x", UserTmuxConf, []byte("SECRETCONTENT"), 4<<10)
	if err == nil || !strings.Contains(err.Error(), "Permission denied") || strings.Contains(err.Error(), "SECRETCONTENT") {
		t.Errorf("errno non dit : %v", err)
	}
}

// L'écriture du stockage reprend, bornée, sur « conteneur absent / pas en marche » (rollout, pod en démarrage) puis réussit ; une erreur de permission est dite, sans reprise.
func TestSafeWriteRetriesContainerGone(t *testing.T) {
	r, _, e := ptools(t)
	oldF, oldG := goneRetryFor, goneRetryGap
	goneRetryFor, goneRetryGap = 5*time.Second, 10*time.Millisecond
	defer func() { goneRetryFor, goneRetryGap = oldF, oldG }()
	count := filepath.Join(r.dir, "n")
	script := "#!/bin/sh\n[ \"$1\" = \"-H\" ] && shift 2\ncase \"$1\" in exec) cat >/dev/null; n=$(cat " + count + " 2>/dev/null || echo 0); n=$((n+1)); echo $n > " + count + "\n" +
		"[ -f " + r.dir + "/perm ] && { echo \"mktemp: Permission denied\" >&2; exit 2; }\n" +
		"[ $n -le 3 ] && { echo \"Error response from daemon: container abc is not running\" >&2; exit 1; }; exit 0 ;; *) : ;; esac\n"
	_ = os.WriteFile(filepath.Join(r.dir, "docker"), []byte(script), 0o755)
	if err := e.safeWrite("cl-x", UserTmuxConf, []byte("x"), 4<<10); err != nil {
		t.Fatalf("pas de reprise : %v", err)
	}
	if b, _ := os.ReadFile(count); strings.TrimSpace(string(b)) != "4" {
		t.Errorf("exec = %q, attendu 4 (3 absents puis le succès)", b)
	}
	_ = os.Remove(count)
	_ = os.WriteFile(filepath.Join(r.dir, "perm"), nil, 0o644)
	err := e.safeWrite("cl-x", UserTmuxConf, []byte("x"), 4<<10)
	if b, _ := os.ReadFile(count); err == nil || !strings.Contains(err.Error(), "Permission denied") || strings.TrimSpace(string(b)) != "1" {
		t.Errorf("permission : err=%v, exec=%q (nommée, sans reprise attendu)", err, b)
	}
}

// Échec de démarrage lié à l'environnement (outils manquants) : le projet est CONSERVÉ — objet arrêté (stop), jamais supprimé (aucun rm), cause nommée, « rouvre » proposé.
func TestCreateKeepsProjectOnToolsMissing(t *testing.T) {
	r, sp, e := ptools(t)
	script := "#!/bin/sh\n[ \"$1\" = \"-H\" ] && shift 2\necho \"$*\" >> " + r.log + "\n" +
		"case \"$1\" in\n  exec) case \"$*\" in *tools-missing*) echo 'tools-missing: tmux git' ;; esac ;;\n  create) echo newid ;;\n  ps) : ;;\n  inspect) echo true ;;\n  *) : ;;\nesac\nexit 0\n"
	_ = os.WriteFile(filepath.Join(r.dir, "docker"), []byte(script), 0o755)
	err := sp.CreateProjectFull(t.Context(), e, "cat", "outils", CreateOpts{Source: "empty"})
	if err == nil || !strings.Contains(err.Error(), "outils manquants") || !strings.Contains(err.Error(), "conservé") {
		t.Fatalf("erreur attendue nommée et « conservé » : %v", err)
	}
	var stopped, removed bool
	for _, c := range r.calls() {
		if strings.HasPrefix(c, "stop ") {
			stopped = true
		}
		if strings.HasPrefix(c, "rm ") && strings.Contains(c, "cl-") {
			removed = true
		}
	}
	if !stopped || removed {
		t.Errorf("objet arrêté=%v supprimé=%v (arrêté sans suppression attendu) :\n%v", stopped, removed, r.calls())
	}
}

// Sécurité (b1) : la cause d'un échec d'écriture est une LISTE BLANCHE — jamais la ligne brute (IP d'API, compte de service, nom de pod, chemin).
func TestWriteCauseWhitelist(t *testing.T) {
	for line, want := range map[string]string{
		"mktemp: failed to create file via template '/space/.claude/.cl-tmp.XXXXXX': Permission denied": "Permission denied",
		"tee: /space/x: Read-only file system":                                               "Read-only file system",
		"tee: write error: No space left on device":                                          "No space left on device",
		"tee: Disk quota exceeded":                                                           "Disk quota exceeded",
		"error: unable to upgrade connection: container not found (\"main\")":                "conteneur absent ou pas en marche",
		"error: cannot exec into a container in a completed pod; current phase is Succeeded": "conteneur absent ou pas en marche",
		"Error from server (Forbidden): pods \"cl-abc-0\" is forbidden: User \"system:serviceaccount:ns:sa\" cannot create 10.1.2.3:6443": "",
	} {
		got := WriteCause(line)
		if got != want {
			t.Errorf("%q → %q, attendu %q", line, got, want)
		}
		for _, bad := range []string{"10.1.2.3", "serviceaccount", "cl-abc-0", "/space/"} {
			if strings.Contains(got, bad) {
				t.Errorf("cause brute reprise (%s) : %q", bad, got)
			}
		}
	}
	r, _, e := ptools(t)
	script := "#!/bin/sh\n[ \"$1\" = \"-H\" ] && shift 2\ncase \"$1\" in exec) cat >/dev/null; echo 'Error from server (Forbidden): pods \"cl-abc-0\" forbidden: serviceaccount ns:sa 10.1.2.3:6443' >&2; exit 3 ;; esac\n"
	_ = os.WriteFile(filepath.Join(r.dir, "docker"), []byte(script), 0o755)
	err := e.safeWrite("cl-x", UserTmuxConf, []byte("x"), 4<<10)
	if err == nil || strings.Contains(err.Error(), "10.1.2.3") || strings.Contains(err.Error(), "serviceaccount") || strings.Contains(err.Error(), "cl-abc-0") || !strings.Contains(err.Error(), "code de sortie 3") {
		t.Errorf("message : %v (cause non classée avec code de sortie, sans texte brut attendu)", err)
	}
}

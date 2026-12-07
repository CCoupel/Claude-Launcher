package core

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// v7.1.1 LOT-2 rév. 3 (#330, P5') — modèle `sudo` : l'uid du traitement dispose de `sudo` sans mot de passe ; no_new_privs retiré (docker/podman, k8s, setpriv) ;
// sudo outil requis ; entrée passwd/group de l'uid ; /etc/sudoers.d/cl-user vérifié par visudo ; l'admin inchangé. Contrat : user-backends.md §5 bis étapes 4 et 7,
// §8 « Risque accepté : sudo » ; CHANGELOG [20261202] rév. 3. Script exécuté sous `sh` (harnais bsRun : faux outils, /etc détourné).

// ── manifestes et commandes ────────────────────────────────────────────────────────────────────────────────────────────

// k8s : allowPrivilegeEscalation true ; le reste du securityContext inchangé (cinq capacités, root du bootstrap, seccomp, pas de jeton SA, pas de privileged).
func TestK8sManifestAllowsPrivilegeEscalationOnly330(t *testing.T) {
	m, err := e2Manifest(t, e2K8s(t), UserDefaultImage())
	if err != nil {
		t.Fatal(err)
	}
	spec := m["spec"].(map[string]any)["template"].(map[string]any)["spec"].(map[string]any)
	ctr := spec["containers"].([]any)[0].(map[string]any)
	sc, _ := ctr["securityContext"].(map[string]any)
	psc, _ := spec["securityContext"].(map[string]any)
	if sc["allowPrivilegeEscalation"] != true {
		t.Errorf("allowPrivilegeEscalation = %v (true attendu : sudo)", sc["allowPrivilegeEscalation"])
	}
	if sc["privileged"] == true {
		t.Error("privileged: true")
	}
	if sc["runAsUser"] != float64(0) && psc["runAsUser"] != float64(0) {
		t.Errorf("runAsUser = %v / %v (0 attendu : bootstrap root)", sc["runAsUser"], psc["runAsUser"])
	}
	seccomp, _ := sc["seccompProfile"].(map[string]any)
	if seccomp == nil {
		seccomp, _ = psc["seccompProfile"].(map[string]any)
	}
	if seccomp["type"] != "RuntimeDefault" {
		t.Errorf("seccompProfile = %v (RuntimeDefault attendu)", seccomp)
	}
	if spec["automountServiceAccountToken"] != false {
		t.Errorf("automountServiceAccountToken = %v (false attendu)", spec["automountServiceAccountToken"])
	}
	caps, _ := sc["capabilities"].(map[string]any)
	if fmt.Sprint(caps["drop"]) != "[ALL]" || fmt.Sprint(caps["add"]) != "[CHOWN DAC_OVERRIDE FOWNER SETUID SETGID]" {
		t.Errorf("capacités = %v (drop ALL + exactement les cinq)", caps)
	}
}

// docker et podman : plus de --security-opt (no-new-privileges), --cap-drop=ALL + cinq cap-add inchangés.
func TestDockerPodmanNoNewPrivilegesRemoved330(t *testing.T) {
	for _, typ := range []string{"docker", "podman"} {
		args, err := e2Args(t, e2Docker(t, typ), UserDefaultImage())
		if err != nil {
			t.Fatalf("%s : %v", typ, err)
		}
		j := strings.Join(args, "\x00")
		if strings.Contains(j, "no-new-privileges") || strings.Contains(j, "--security-opt") {
			t.Errorf("%s : option de sécurité no-new-privileges encore posée : %v", typ, args)
		}
		if !strings.Contains(j, "--cap-drop=ALL\x00") {
			t.Errorf("%s : --cap-drop=ALL absent", typ)
		}
		for _, c := range userFiveCaps {
			if !strings.Contains(j, "--cap-add="+c+"\x00") {
				t.Errorf("%s : --cap-add=%s absent", typ, c)
			}
		}
		if strings.Contains(j, "SETPCAP") || strings.Contains(j, "AUDIT_WRITE") || strings.Contains(j, "--privileged") {
			t.Errorf("%s : capacité ou option en plus des cinq : %v", typ, args)
		}
	}
}

// setpriv partout (pid 1 final, execs de session) : sans --no-new-privs, avec --clear-groups --inh-caps=-all, jamais --bounding-set.
func TestSetprivWithoutNoNewPrivs330(t *testing.T) {
	for name, s := range map[string]string{"préfixe": SetprivPrefix(2000, 2000), "script du bootstrap": UserBootstrapScript(2000, 2000)} {
		if strings.Contains(s, "--no-new-privs") {
			t.Errorf("%s : --no-new-privs encore présent", name)
		}
		for _, want := range []string{"--clear-groups", "--inh-caps=-all", "--reuid=2000", "--regid=2000"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s : %s absent", name, want)
			}
		}
		if strings.Contains(s, "bounding-set") {
			t.Errorf("%s : --bounding-set", name)
		}
	}
	// execs de session k8s : préfixe setpriv, jamais root ni --no-new-privs
	e := Engine{e2K8s(t)}
	a := strings.Join(e.userExecArgv("cl-x", false, "tmux", "ls"), " ")
	if !strings.Contains(a, "setpriv") || strings.Contains(a, "--no-new-privs") || !strings.Contains(a, "--reuid=2000") {
		t.Errorf("exec k8s : %s", a)
	}
}

// docker/podman : chaque exec sous --user=<uid>:<gid> (id -u = uid), jamais root.
func TestDockerExecAlwaysUnderTreatmentUID330(t *testing.T) {
	e := Engine{e2Docker(t, "docker")}
	a := e.userExecArgv("cl-x", false, "tmux", "ls")
	j := strings.Join(a, " ")
	if !strings.Contains(j, "--user=2000:2000") || strings.Contains(j, "--user=0") || strings.Contains(j, "-u 0") || strings.Contains(j, "--user=root") {
		t.Errorf("exec docker : %s", j)
	}
}

// ── script du bootstrap sous sh ────────────────────────────────────────────────────────────────────────────────────────

func etcFile(r bs313Res, name string) string {
	b, _ := os.ReadFile(filepath.Join(r.root, "etc", name))
	return string(b)
}

func putEtc(t *testing.T, b bs313, name, content string) {
	t.Helper()
	putFile(t, filepath.Join(b.root, "etc", name), content)
}

func countLinesMatching(s string, re *regexp.Regexp) int {
	n := 0
	for _, l := range strings.Split(s, "\n") {
		if re.MatchString(l) {
			n++
		}
	}
	return n
}

// Entrée passwd / group de l'uid créée si absente (nom cl, HOME /space/.claude/home, shell /bin/sh).
func TestBootstrapCreatesPasswdGroupEntry330(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: func(b bs313) {
		putEtc(t, b, "passwd", "root:x:0:0:root:/root:/bin/bash\n")
		putEtc(t, b, "group", "root:x:0:\n")
	}})
	if r.err != nil {
		t.Fatalf("démarrage refusé : %v\n%s", r.err, r.out)
	}
	pw, gr := etcFile(r, "passwd"), etcFile(r, "group")
	home := filepath.Join(r.root, "space", ".claude", "home")
	if !regexp.MustCompile(`(?m)^cl:[^:]*:2000:2000:[^:]*:` + regexp.QuoteMeta(home) + `:/bin/sh$`).MatchString(pw) {
		t.Errorf("entrée passwd de l'uid 2000 absente ou erronée :\n%s", pw)
	}
	if !regexp.MustCompile(`(?m)^cl:[^:]*:2000:`).MatchString(gr) {
		t.Errorf("entrée group du gid 2000 absente :\n%s", gr)
	}
	if !strings.Contains(pw, "root:x:0:0:") || !strings.Contains(gr, "root:x:0:") {
		t.Error("entrées existantes perdues")
	}
}

// Entrée déjà présente (image qui a un utilisateur 2000) : pas de doublon, aucune modification de l'uid.
func TestBootstrapNoDuplicatePasswdEntry330(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: func(b bs313) {
		putEtc(t, b, "passwd", "root:x:0:0:root:/root:/bin/bash\nnode:x:2000:2000::/home/node:/bin/bash\n")
		putEtc(t, b, "group", "root:x:0:\nnode:x:2000:\n")
	}})
	if r.err != nil {
		t.Fatalf("démarrage refusé : %v\n%s", r.err, r.out)
	}
	if n := countLinesMatching(etcFile(r, "passwd"), regexp.MustCompile(`^[^:]*:[^:]*:2000:`)); n != 1 {
		t.Errorf("%d entrées passwd pour l'uid 2000 (1 attendue)\n%s", n, etcFile(r, "passwd"))
	}
	if n := countLinesMatching(etcFile(r, "group"), regexp.MustCompile(`^[^:]*:[^:]*:2000:`)); n != 1 {
		t.Errorf("%d entrées group pour le gid 2000 (1 attendue)\n%s", n, etcFile(r, "group"))
	}
	// sudo résout l'uid par son NOM : la règle doit viser le nom réel de l'entrée (ou #2000), pas un « cl » que l'entrée n'a pas
	first := strings.Fields(etcFile(r, "sudoers.d/cl-user"))
	if len(first) == 0 || (first[0] != "node" && first[0] != "#2000") {
		t.Errorf("règle sudoers pour un utilisateur nommé node : %q (node ou #2000 attendu)", etcFile(r, "sudoers.d/cl-user"))
	}
}

// sudoers : contenu exact, 0440, visudo -cf appelé s'il existe.
func TestBootstrapWritesSudoersFile330(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: func(b bs313) {
		putEtc(t, b, "passwd", "root:x:0:0:root:/root:/bin/bash\n")
		putEtc(t, b, "group", "root:x:0:\n")
	}})
	if r.err != nil {
		t.Fatalf("démarrage refusé : %v\n%s", r.err, r.out)
	}
	p := filepath.Join(r.root, "etc", "sudoers.d", "cl-user")
	if got := strings.TrimSpace(etcFile(r, "sudoers.d/cl-user")); got != "cl ALL=(ALL) NOPASSWD: ALL" {
		t.Errorf("contenu de cl-user = %q", got)
	}
	if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != 0o440 {
		t.Errorf("droits de cl-user : %v %v (0440 attendu)", fi, err)
	}
	vl, _ := os.ReadFile(filepath.Join(r.root, "visudo.log"))
	if !strings.Contains(string(vl), "-cf") {
		t.Errorf("visudo -cf non appelé : %q", vl)
	}
	// aucun fichier temporaire laissé dans sudoers.d (sudo lit tout le dossier)
	ents, _ := os.ReadDir(filepath.Join(r.root, "etc", "sudoers.d"))
	for _, e := range ents {
		if e.Name() != "cl-user" {
			t.Errorf("fichier en trop dans sudoers.d : %s", e.Name())
		}
	}
}

// visudo absent : le fichier est quand même posé (vérification « s'il existe »).
func TestBootstrapSudoersWithoutVisudo330(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: map[string]string{"visudo": "-"}, Setup: func(b bs313) {
		putEtc(t, b, "passwd", "root:x:0:0:root:/root:/bin/bash\n")
		putEtc(t, b, "group", "root:x:0:\n")
	}})
	if r.err != nil {
		t.Fatalf("démarrage refusé sans visudo : %v\n%s", r.err, r.out)
	}
	if !strings.Contains(etcFile(r, "sudoers.d/cl-user"), "NOPASSWD: ALL") {
		t.Error("cl-user non posé sans visudo")
	}
}

// visudo échoue : refus nommé, projet non démarré (exit 1).
func TestBootstrapVisudoFailureRefused330(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: map[string]string{"visudo": `echo "syntax error" >&2; exit 1`}, Setup: func(b bs313) {
		putEtc(t, b, "passwd", "root:x:0:0:root:/root:/bin/bash\n")
		putEtc(t, b, "group", "root:x:0:\n")
	}})
	if !r.exit1() || !strings.Contains(r.out, "sudo inutilisable dans l'image") {
		t.Errorf("refus nommé attendu (exit 1) : err=%v\n%s", r.err, r.out)
	}
	if _, e := os.Stat(filepath.Join(r.markDir(), "ready")); e == nil {
		t.Error("ready posé malgré un sudoers invalide")
	}
}

// Écriture sans suivre de lien : cl-user est un lien vers un fichier de la victime → la victime n'est pas modifiée.
func TestBootstrapSudoersNeverFollowsLink330(t *testing.T) {
	var victim string
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: func(b bs313) {
		putEtc(t, b, "passwd", "root:x:0:0:root:/root:/bin/bash\n")
		putEtc(t, b, "group", "root:x:0:\n")
		victim = filepath.Join(b.root, "victime")
		putFile(t, victim, "INTACT\n")
		if err := os.Symlink(victim, filepath.Join(b.root, "etc", "sudoers.d", "cl-user")); err != nil {
			t.Skip("liens symboliques indisponibles")
		}
	}})
	if b, _ := os.ReadFile(victim); string(b) != "INTACT\n" {
		t.Errorf("la cible du lien a été écrite : %q", b)
	}
	if r.err == nil && !strings.Contains(etcFile(r, "sudoers.d/cl-user"), "NOPASSWD: ALL") {
		t.Error("cl-user non remplacé par un fichier ordinaire")
	}
}

// sudo outil requis : absent de l'image → marqueur tools-missing nommant sudo.
func TestBootstrapSudoRequiredTool330(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: map[string]string{"sudo": "-"}, Setup: func(b bs313) {
		putEtc(t, b, "passwd", "root:x:0:0:root:/root:/bin/bash\n")
		putEtc(t, b, "group", "root:x:0:\n")
	}})
	b, _ := os.ReadFile(filepath.Join(r.markDir(), "tools-missing"))
	if !strings.HasPrefix(string(b), "tools-missing:") || !strings.Contains(string(b), "sudo") {
		t.Errorf("tools-missing sans sudo : %q (err=%v)\n%s", b, r.err, r.out)
	}
}

// Sudo présent, tout installé : aucun tools-missing.
func TestBootstrapAllToolsPresentNoMissingMarker330(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: func(b bs313) {
		putEtc(t, b, "passwd", "root:x:0:0:root:/root:/bin/bash\n")
		putEtc(t, b, "group", "root:x:0:\n")
	}})
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.out)
	}
	if _, e := os.Stat(filepath.Join(r.markDir(), "tools-missing")); e == nil {
		b, _ := os.ReadFile(filepath.Join(r.markDir(), "tools-missing"))
		t.Errorf("tools-missing posé alors que tmux git curl gh sudo sont présents : %q", b)
	}
	if _, e := os.Stat(filepath.Join(r.markDir(), "ready")); e != nil {
		t.Errorf("ready absent : %v", e)
	}
}

// Le pid 1 final et les execs du script passent par setpriv sans --no-new-privs (trace du faux setpriv).
func TestBootstrapSetprivCallsWithoutNoNewPrivs330(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: func(b bs313) {
		putEtc(t, b, "passwd", "root:x:0:0:root:/root:/bin/bash\n")
		putEtc(t, b, "group", "root:x:0:\n")
	}})
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.out)
	}
	b, _ := os.ReadFile(filepath.Join(r.root, "setpriv.log"))
	if len(b) == 0 {
		t.Fatal("aucun appel de setpriv")
	}
	if strings.Contains(string(b), "no-new-privs") {
		t.Errorf("--no-new-privs dans un appel setpriv :\n%s", b)
	}
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if !strings.Contains(l, "--reuid="+strconv.Itoa(2000)) || !strings.Contains(l, "--clear-groups") || !strings.Contains(l, "--inh-caps=-all") {
			t.Errorf("appel setpriv incomplet : %s", l)
		}
	}
}

// Les gardes du stockage restent en place avec sudo (utiles au démarrage) : #313 refuse toujours un marqueur d'un autre uid, sans chown.
func TestSudoModelKeepsStorageGuards330(t *testing.T) {
	r := bsRun(t, bsOpts{U: 2000, G: 2000, Setup: func(b bs313) {
		putEtc(t, b, "passwd", "root:x:0:0:root:/root:/bin/bash\n")
		putEtc(t, b, "group", "root:x:0:\n")
		putFile(t, filepath.Join(b.space, ".claude", ".cl-owner"), "3000:3000")
		putFile(t, filepath.Join(b.space, "PROJETS", "c", "p", "f.txt"), "x")
	}})
	if !r.exit1() || !strings.Contains(r.out, refusOwner313) {
		t.Errorf("garde #313 disparue : err=%v\n%s", r.err, r.out)
	}
	if strings.Contains(r.chownLog, "-R") {
		t.Errorf("chown -R :\n%s", r.chownLog)
	}
}

// ── l'administrateur est inchangé (non-régression) ─────────────────────────────────────────────────────────────────────

// Le conteneur de l'admin garde son modèle (v7.0.0) : bootstrap.sh, ctr.go, k8s.go non touchés par le modèle sudo des utilisateurs ; le manifeste de l'admin ne reçoit pas
// de securityContext d'utilisateur, et le script d'utilisateur ne fuit pas dans le bootstrap de l'admin.
func TestAdminBootstrapUntouched330(t *testing.T) {
	b, err := os.ReadFile("bootstrap.sh")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if strings.Contains(s, "cl-boot") || strings.Contains(s, "cl-user") || strings.Contains(s, "/var/lib/claude-launcher") || strings.Contains(s, "cl-install.log") {
		t.Error("bootstrap.sh de l'admin contient du modèle des utilisateurs")
	}
	if !strings.Contains(s, "sudo") {
		t.Error("bootstrap.sh de l'admin a perdu sa configuration sudo (v7.0.0)")
	}
	a, _ := os.ReadFile("backend.go")
	if strings.Contains(string(a), "allowPrivilegeEscalation") {
		t.Error("backend.go (admin docker/podman) : securityContext des utilisateurs mêlé au code de l'admin")
	}
}

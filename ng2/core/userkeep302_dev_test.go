package core

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// #302 : un faux kubectl STRICT (vrai argv). Sortie des commandes : outils manquants lus par « cat …/tools-missing » ; tout le reste réussit.
func keep302Kubectl(t *testing.T, env s15Env, execBody string) {
	t.Helper()
	bin := filepath.Dir(env.log)
	script := `#!/bin/sh
echo "ARGV: $*" >> "` + env.log + `"
case "$*" in
` + compReadyKubectl + `  *" get statefulsets"*) echo '{"items":[]}' ;;
  *" exec "*) ` + execBody + ` ;;
  *" apply "*|*" create "*) cat >/dev/null; echo ok ;;
  *) echo "{}" ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(bin, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func keepKubectlCalls(env s15Env) (scale0, deletes []string) {
	for _, l := range strings.Split(env.calls(), "\n") {
		if !strings.HasPrefix(l, "ARGV: ") {
			continue
		}
		switch {
		case strings.Contains(l, " delete "):
			deletes = append(deletes, l)
		case strings.Contains(l, " scale ") && strings.Contains(l, "--replicas=0"):
			scale0 = append(scale0, l)
		}
	}
	return
}

// Création k8s : outils manquants → StatefulSet mis à 0 réplique, AUCUN delete (ni statefulset, ni pod, ni pvc), erreur nommée « conservé ».
func TestCreateK8sKeepsOnToolsMissing302(t *testing.T) {
	env := s15Setup(t)
	sp := s15Space(t, e2UID, "backends:\n  k:\n    type: k8s\n    namespace: ns-u\n    pvc: projets\n    kubeconfig: true\n")
	s15Vault(t, sp, "k", s15Kubeconfig("CANARY-keep302"))
	bs, err := sp.LoadBackends()
	if err != nil || len(bs) == 0 {
		t.Fatal(err)
	}
	keep302Kubectl(t, env, `case "$*" in *tools-missing*) echo 'tools-missing: tmux git' ;; esac`)
	oldF, oldG := goneRetryFor, goneRetryGap
	goneRetryFor, goneRetryGap = time.Second, 10*time.Millisecond
	defer func() { goneRetryFor, goneRetryGap = oldF, oldG }()
	err = sp.CreateProjectFull(context.Background(), Engine{bs[0]}, "cat", "outils", CreateOpts{Source: "empty"})
	if err == nil || !strings.Contains(err.Error(), "outils manquants") || !strings.Contains(err.Error(), "conservé") {
		t.Fatalf("erreur nommée attendue : %v", err)
	}
	if strings.Contains(err.Error(), "image qui les contient") || !strings.Contains(err.Error(), "dépôts de la distribution") || !strings.Contains(err.Error(), "rouvre-le") {
		t.Errorf("message : %v (plus de recommandation d'image préinstallée ; dépôts + rouvrir attendus)", err)
	}
	scale0, deletes := keepKubectlCalls(env)
	if len(scale0) == 0 || !strings.Contains(scale0[0], "statefulset") {
		t.Errorf("kubectl scale --replicas=0 statefulset non émis :\n%s", env.calls())
	}
	if len(deletes) != 0 {
		t.Errorf("kubectl delete émis alors que le projet doit être conservé : %v", deletes)
	}
	if strings.Contains(err.Error(), "CANARY") {
		t.Errorf("canari du kubeconfig dans l'erreur : %v", err)
	}
}

// Ouverture k8s (attente du démarrage) : outils manquants → arrêté (scale 0), jamais supprimé.
func TestOpenK8sKeepsOnToolsMissing302(t *testing.T) {
	env := s15Setup(t)
	sp := s15Space(t, e2UID, "backends:\n  k:\n    type: k8s\n    namespace: ns-u\n    pvc: projets\n    kubeconfig: true\n")
	s15Vault(t, sp, "k", s15Kubeconfig("CANARY-keep302b"))
	bs, _ := sp.LoadBackends()
	keep302Kubectl(t, env, `case "$*" in *tools-missing*) echo 'tools-missing: tmux' ;; esac`)
	e := Engine{bs[0]}
	err := e.waitUserReady(context.Background(), "cl-x", io.Discard, 5*time.Second)
	if err == nil || !strings.Contains(err.Error(), "outils manquants") {
		t.Fatalf("outils manquants attendu : %v", err)
	}
	scale0, deletes := keepKubectlCalls(env)
	if len(scale0) != 1 || len(deletes) != 0 {
		t.Errorf("scale0=%v delete=%v (1 arrêt sans suppression attendu)", scale0, deletes)
	}
	if strings.Contains(err.Error(), "CANARY") {
		t.Errorf("canari du kubeconfig dans l'erreur : %v", err)
	}
}

// Échec du clone ou du git init (entrée de l'utilisateur) : ce que l'appel a créé est DÉFAIT (objet supprimé), contrairement aux échecs d'environnement.
func TestCreateUndoneOnCloneAndInitFailure302(t *testing.T) {
	for name, opts := range map[string]CreateOpts{
		"clone":    {Source: "git", URL: "https://github.com/x/y.git"},
		"git init": {Source: "empty"},
	} {
		t.Run(name, func(t *testing.T) {
			r, sp, e := ptools(t)
			script := "#!/bin/sh\n[ \"$1\" = \"-H\" ] && shift 2\necho \"$*\" >> " + r.log + "\n" + compReadyDocker +
				"case \"$1\" in\n  exec) case \"$*\" in *\" git \"*) echo 'fatal: échec' >&2; exit 128 ;; esac ;;\n  create) echo newid ;;\n  ps) : ;;\n  inspect) case \"$*\" in *cl.user*) echo github-9 ;; *) echo true ;; esac ;;\nesac\nexit 0\n"
			_ = os.WriteFile(filepath.Join(r.dir, "docker"), []byte(script), 0o755)
			if err := sp.CreateProjectFull(t.Context(), e, "cat", "rate", opts); err == nil {
				t.Fatal("échec attendu")
			} else if strings.Contains(err.Error(), "conservé") {
				t.Errorf("projet « conservé » pour une erreur de saisie : %v", err)
			}
			removed := false
			for _, c := range r.calls() {
				if strings.HasPrefix(c, "rm ") && strings.Contains(c, "cl-") {
					removed = true
				}
			}
			if !removed {
				t.Errorf("objet non supprimé après l'échec du %s :\n%v", name, r.calls())
			}
		})
	}
}

// Remplacement d'un pod (changement d'image) : l'ancien pod garde « ready » mais est Succeeded / en suppression — l'ouverture n'est PAS prête tant que le nouveau n'est pas en marche (faux kubectl strict), et
// « completed pod » est reconnu comme un conteneur absent (reprise bornée, journal lu).
func TestWaitReadySkipsCompletedPod305(t *testing.T) {
	env := s15Setup(t)
	sp := s15Space(t, e2UID, "backends:\n  k:\n    type: k8s\n    namespace: ns-u\n    pvc: projets\n    kubeconfig: true\n")
	s15Vault(t, sp, "k", s15Kubeconfig("CANARY-305"))
	bs, _ := sp.LoadBackends()
	bin := filepath.Dir(env.log)
	cnt := filepath.Join(bin, "phase.n")
	script := `#!/bin/sh
echo "ARGV: $*" >> "` + env.log + `"
case "$*" in
  *" get pod "*) n=$(cat ` + cnt + ` 2>/dev/null || echo 0); n=$((n+1)); echo $n > ` + cnt + `
     if [ "$n" -le 2 ]; then printf 'Succeeded 2026-12-01T10:00:00Z'; else printf 'Running '; fi ;;
  *" exec "*) : ;;
  *) echo "{}" ;;
esac
exit 0
`
	_ = os.WriteFile(filepath.Join(bin, "kubectl"), []byte(script), 0o755)
	e := Engine{bs[0]}
	if err := e.waitUserReady(context.Background(), "cl-x", io.Discard, 20*time.Second); err != nil {
		t.Fatalf("attente : %v", err)
	}
	b, _ := os.ReadFile(cnt)
	if strings.TrimSpace(string(b)) != "3" {
		t.Errorf("phase lue %q fois, attendu 3 (2 × Succeeded/en suppression, puis Running)", strings.TrimSpace(string(b)))
	}
	for _, m := range []string{"error: cannot exec into a container in a completed pod; current phase is Succeeded", "pod is terminating"} {
		if !isContainerGone(m) {
			t.Errorf("%q non reconnu comme conteneur absent", m)
		}
	}
}

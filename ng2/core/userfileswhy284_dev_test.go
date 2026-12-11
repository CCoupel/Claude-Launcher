package core

import (
	"strings"
	"testing"
)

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

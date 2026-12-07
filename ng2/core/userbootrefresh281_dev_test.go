package core

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #281 (QUALIF 7.1.0.32) : le script de démarrage d'un StatefulSet est celui de la version qui l'a créé — « gh » n'était jamais installé pour un projet créé avant. Un projet ARRÊTÉ
// d'une version plus ancienne reçoit le script courant avant son démarrage ; un projet en marche n'est jamais patché (le pod redémarrerait).
func TestBootstrapRafraichiPourUnProjetArrete281(t *testing.T) {
	s15Setup(t)
	sp := s15Space(t, s15Alice, s15Yaml("mon-k8s"))
	s15Vault(t, sp, "mon-k8s", s15Kubeconfig("k"))
	b, ok := s15Backend(t, sp, "mon-k8s")
	if !ok {
		t.Fatal("backend k8s non chargé")
	}
	e := Engine{b}
	uid, gid := b.runAs()
	want := bootHash(UserBootstrapScript(int(uid), int(gid)))
	bin := t.TempDir()
	log := filepath.Join(bin, "calls.log")
	state := filepath.Join(bin, "state")
	script := `#!/bin/sh
echo "ARGV: $*" >> "` + log + `"
case "$*" in
  *"get statefulset"*) cat "` + state + `" ;;
esac
exit 0
`
	_ = os.WriteFile(filepath.Join(bin, "kubectl"), []byte(script), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	obj := e.ObjectName("toto", "test")
	run := func(st string) (string, string) {
		_ = os.WriteFile(state, []byte(st), 0o644)
		_ = os.Remove(log)
		var out bytes.Buffer
		e.refreshUserBootstrap(obj, &out)
		c, _ := os.ReadFile(log)
		return string(c), out.String()
	}
	// ancien script (annotation absente), arrêté : patché avec le script courant
	calls, out := run("|0")
	if !strings.Contains(calls, "patch statefulset "+obj) || !strings.Contains(calls, "cl.boot") || !strings.Contains(calls, want) || !strings.Contains(calls, "allowPrivilegeEscalation") || strings.Contains(calls, "gh-install-tried") {
		t.Errorf("patch attendu pour un projet arrêté d'une version plus ancienne :\n%s", calls)
	}
	if out != "" {
		t.Errorf("sortie : %q", out)
	}
	// en marche : jamais patché sans accord (rév. 3 : la question [o/N] est posée par l'ouverture, #327), une note le dit
	calls, out = run("ancien|1")
	if strings.Contains(calls, "patch") || !(strings.Contains(out, "version plus ancienne") || strings.Contains(out, "gh absent")) {
		t.Errorf("projet en marche : %s / %q", calls, out)
	}
	// déjà à jour : rien
	if calls, _ := run(want + "|0"); strings.Contains(calls, "patch") {
		t.Errorf("projet à jour patché :\n%s", calls)
	}
	// le gabarit neuf porte l'empreinte du script
	e.B.PVC = "projets" // le gabarit exige un PVC déclaré
	m, err := e.userManifest("/space/PROJETS/toto/test", EnvSpec{Image: "debian:12"})
	if err != nil || !strings.Contains(string(m), `"cl.boot":"`+want+`"`) {
		t.Errorf("manifeste sans cl.boot : %v", err)
	}
}

func k8sEngine281(t *testing.T) Engine {
	t.Helper()
	s15Setup(t)
	sp := s15Space(t, s15Alice, s15Yaml("mon-k8s"))
	s15Vault(t, sp, "mon-k8s", s15Kubeconfig("k"))
	b, ok := s15Backend(t, sp, "mon-k8s")
	if !ok {
		t.Fatal("backend k8s non chargé")
	}
	return Engine{b}
}

// docker et podman : la commande d'un conteneur ne se change pas — jamais de « kubectl patch » (ni aucun appel kubectl) pour eux.
func TestBootstrapJamaisDePatchPourDockerEtPodman281(t *testing.T) {
	for _, typ := range []string{"docker", "podman"} {
		s15Setup(t)
		sp := s15Space(t, s15Alice, "backends:\n  d:\n    type: "+typ+"\n    host: tcp://93.184.216.34:2376\n    volume: vol\n")
		bs, err := sp.LoadBackends()
		if err != nil || len(bs) == 0 {
			t.Fatalf("%s : backend : %v", typ, err)
		}
		e := Engine{bs[0]}
		if e.B.K8s() {
			t.Fatalf("%s pris pour k8s", typ)
		}
		bin := t.TempDir()
		log := filepath.Join(bin, "calls.log")
		fake := "#!/bin/sh\necho \"ARGV: $*\" >> \"" + log + "\"\nexit 0\n"
		for _, n := range []string{"kubectl", "docker", "podman"} {
			_ = os.WriteFile(filepath.Join(bin, n), []byte(fake), 0o755)
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		var out bytes.Buffer
		e.refreshUserBootstrap(e.ObjectName("toto", "test"), &out)
		if c, _ := os.ReadFile(log); len(c) != 0 || out.Len() != 0 {
			t.Errorf("%s : commande lancée ou sortie : %q / %q", typ, c, out.String())
		}
	}
}

// Échec du « kubectl patch » : l'ouverture CONTINUE (refreshUserBootstrap ne rend aucune erreur, le démarrage suit), une note nommée est dite, rien n'est cassé.
func TestBootstrapEchecDuPatchNeBloquePas281(t *testing.T) {
	e := k8sEngine281(t)
	bin := t.TempDir()
	log := filepath.Join(bin, "calls.log")
	script := `#!/bin/sh
echo "ARGV: $*" >> "` + log + `"
case "$*" in
  *"get statefulset"*) printf '|0' ;;
  *patch*) echo "Error from server (Forbidden)" >&2; exit 1 ;;
esac
exit 0
`
	_ = os.WriteFile(filepath.Join(bin, "kubectl"), []byte(script), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	var out bytes.Buffer
	e.refreshUserBootstrap(e.ObjectName("toto", "test"), &out)
	c, _ := os.ReadFile(log)
	if !strings.Contains(string(c), "patch statefulset") {
		t.Fatalf("patch non tenté :\n%s", c)
	}
	if !strings.Contains(out.String(), "mise à jour du script de démarrage impossible") || strings.Contains(out.String(), "Forbidden") {
		t.Errorf("note attendue, sans le message brut de kubectl : %q", out.String())
	}
}

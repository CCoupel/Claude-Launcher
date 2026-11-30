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
	if !strings.Contains(calls, "patch statefulset "+obj) || !strings.Contains(calls, "cl.boot") || !strings.Contains(calls, want) || !strings.Contains(calls, "gh-install-tried") {
		t.Errorf("patch attendu pour un projet arrêté d'une version plus ancienne :\n%s", calls)
	}
	if out != "" {
		t.Errorf("sortie : %q", out)
	}
	// en marche : jamais patché, une note le dit
	calls, out = run("ancien|1")
	if strings.Contains(calls, "patch") || !strings.Contains(out, "version plus ancienne") {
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

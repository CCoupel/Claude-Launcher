package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// F16 : « get pods/log » est un droit exigé (lecture du refus nommé du démarrage) — son absence est nommée par backendTest (admin : sous-ressource sondée à part) ; scale est contrôlé par patch ET update.
func TestMissingPodsLogAndScaleUpdateAreNamed353(t *testing.T) {
	twClusterEnv(t)
	dir, _ := twFakeKubectlSubresource(t)
	_ = os.WriteFile(filepath.Join(dir, "deny"), []byte("get pods/log\nupdate statefulsets/scale\n"), 0o644)
	got := twDetails(twSteps(twHealthyBackend()))
	for _, want := range []string{"droit manquant : get pods/log", "droit manquant : update statefulsets/scale"} {
		if !strings.Contains(got, want) {
			t.Errorf("« %s » absent :\n%s", want, got)
		}
	}
	if strings.Contains(got, "droit manquant : create pods/exec") || strings.Contains(got, "droit manquant : patch statefulsets/scale") {
		t.Errorf("droit accordé déclaré manquant :\n%s", got)
	}
}

// Les listes de droits (utilisateur et admin) et la Role minimale disent pods/log et les deux verbes de scale.
func TestRightsListsCoverLogsAndScale353(t *testing.T) {
	has := func(verb, res string) bool {
		for _, r := range requiredVerbs {
			if r.verb == verb && r.resource == res {
				return true
			}
		}
		return false
	}
	for _, r := range [][2]string{{"get", "pods/log"}, {"patch", "statefulsets/scale"}, {"update", "statefulsets/scale"}} {
		if !has(r[0], r[1]) {
			t.Errorf("requiredVerbs sans %s %s", r[0], r[1])
		}
	}
	adm := map[string]bool{}
	for _, r := range k8sRequiredRights {
		adm[rightLabel(r)] = true
	}
	for _, l := range []string{"get pods/log", "patch statefulsets/scale", "update statefulsets/scale"} {
		if !adm[l] {
			t.Errorf("k8sRequiredRights sans %s", l)
		}
	}
	role := MinimalRole("ns")
	for _, w := range []string{"pods/log (get)", "statefulsets/scale (patch update)"} {
		if !strings.Contains(role, w) {
			t.Errorf("MinimalRole sans « %s » : %s", w, role)
		}
	}
	// forme --subresource pour l'utilisateur aussi (jamais « pods/log » lu comme « le pod nommé log »)
	if a := strings.Join(canIUserArgs("get", "pods/log"), " "); a != "auth can-i get pods --subresource=log" {
		t.Errorf("can-i utilisateur : %s", a)
	}
}

// F16 : journal illisible (logs refusé) après un redémarrage du conteneur → refus générique nommé ; sans redémarrage → rien (jamais d'arrêt sur une simple erreur de lecture).
func TestBootRefusalUnreadableLogsAfterRestart353(t *testing.T) {
	e, _ := bootLogsKubectl(t, "", "")
	kc, err := exec.LookPath("kubectl")
	if err != nil {
		t.Fatal(err)
	}
	old, _ := os.ReadFile(kc)
	wrapped := strings.Replace(string(old), "case \" $* \" in\n  *\" logs \"*)", "case \" $* \" in\n  *\" get pod \"*) printf 1 ;;\n  *\" logs \"*) echo 'forbidden: cannot get pods/log' >&2; exit 1 ;;\n  *\" logsX \"*)", 1)
	if wrapped == string(old) {
		t.Fatal("faux kubectl non adaptable")
	}
	_ = os.WriteFile(kc, []byte(wrapped), 0o755)
	if got := e.bootstrapRefusalSince(context.Background(), "cl-x", 0); !strings.HasPrefix(got, refusalStartFailed) {
		t.Errorf("refus générique attendu après redémarrage : %q", got)
	}
	if got := e.bootstrapRefusalSince(context.Background(), "cl-x", 1); got != "" {
		t.Errorf("rien attendu sans redémarrage : %q", got)
	}
}

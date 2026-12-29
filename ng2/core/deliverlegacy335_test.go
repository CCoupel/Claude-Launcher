package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Revue T6 (majeur 18) : livraison vers un conteneur d'avant les groupes (cl.boot < 6) — tout est fusionné dans CL_PKGS / CL_SETUP, rien dans les variables *_COMMON.
func TestDeliverFormatAncienPourBootInferieur6_335(t *testing.T) {
	unixOnly(t)
	for _, c := range []struct {
		label  string
		legacy bool
	}{{"5", true}, {"3", true}, {"6", false}, {"7", false}, {"FAIL", true}} {
		e := Engine{rcBackend(t)}
		dir := t.TempDir()
		bootOut := "echo " + c.label
		if c.label == "FAIL" { // lecture de la version impossible : traité comme un ancien conteneur, le setup n'est jamais perdu (mineur 22)
			bootOut = "echo illisible"
		}
		script := "#!/bin/sh\n[ \"$1\" = \"-H\" ] && shift 2\ncase \"$1\" in\n inspect) case \"$*\" in *cl.boot*) " + bootOut + " ;; *) echo true ;; esac ;;\n exec) case \"$*\" in *env.new*) cat > \"" + dir + "/stdin\" ;; esac ;;\nesac\nexit 0\n"
		if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
		g := envGroups{Common: EnvSpec{Packages: []string{"curl"}, Setup: StepsOf("echo commun")}, Project: EnvSpec{Packages: []string{"jq"}, Setup: StepsOf("echo projet")}}
		t.Cleanup(func() { userEnvDelivered.Delete("cl-x") }) // deliverUserEnv range l'environnement pour l'attente suivante : sans elle, l'entrée fuit vers les tests de progression (plan complet affiché dès le départ, #466)
		if err := e.deliverUserEnv(context.Background(), "cl-x", g); err != nil {
			t.Fatalf("cl.boot=%s : %v", c.label, err)
		}
		b, _ := os.ReadFile(filepath.Join(dir, "stdin"))
		got := string(b)
		hasCommon := strings.Contains(got, "CL_PKGS_COMMON=curl")
		if c.legacy && (hasCommon || !strings.Contains(got, "CL_PKGS=curl jq") || strings.Contains(got, "CL_SETUP_COMMON=Z") || !strings.Contains(got, "CL_SETUP_COMMON=\n")) {
			t.Errorf("cl.boot=%s : format ancien attendu, reçu :\n%s", c.label, got)
		}
		if !c.legacy && !hasCommon {
			t.Errorf("cl.boot=%s : groupes attendus, reçu :\n%s", c.label, got)
		}
	}
}

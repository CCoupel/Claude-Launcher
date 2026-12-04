package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeKubectl352 : faux kubectl à gabarit d'env tenu dans un fichier (une variable par ligne). strategicFails : le patch stratégique (« $patch ») est refusé ; jsonFails : le patch JSON l'est aussi.
func fakeKubectl352(t *testing.T, envLines string, strategicFails, jsonFails bool) (e Engine, envFile string) {
	t.Helper()
	e, _ = bootLogsKubectl(t, "", "")
	kc, err := exec.LookPath("kubectl")
	if err != nil {
		t.Fatal(err)
	}
	envFile = filepath.Join(filepath.Dir(kc), "env352.txt")
	if err := os.WriteFile(envFile, []byte(envLines), 0o644); err != nil {
		t.Fatal(err)
	}
	b := func(v bool) string {
		if v {
			return "1"
		}
		return ""
	}
	script := `#!/bin/sh
F="` + envFile + `"
case " $* " in
  *" patch "*)
    case " $* " in
      *"--type=json"*)
        if [ -n "` + b(jsonFails) + `" ]; then echo "Error from server (Forbidden): https://10.9.9.9:6443 ns-secret" >&2; exit 1; fi
        i=$(printf '%s' "$*" | sed -n 's#.*env/\([0-9][0-9]*\)".*#\1#p')
        awk -v n="$i" 'NR-1!=n' "$F" > "$F.n" && mv "$F.n" "$F" ;;
      *)
        if [ -n "` + b(strategicFails) + `" ]; then echo "Error from server (Invalid): https://10.9.9.9:6443 ns-secret" >&2; exit 1; fi
        grep -v '^CL_START_MODE$' "$F" > "$F.n"; mv "$F.n" "$F" ;;
    esac ;;
  *"get statefulset"*) cat "$F" ;;
  *) echo "{}" ;;
esac
exit 0
`
	if err := os.WriteFile(kc, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return e, envFile
}

func hasVar352(t *testing.T, f string) bool {
	b, _ := os.ReadFile(f)
	return strings.Contains(string(b), "CL_START_MODE")
}

// #352 : retrait de CL_START_MODE du gabarit k8s — patch stratégique ; repli JSON s'il est refusé ; variable absente = succès ; env réduit à la seule variable ; échec total = message fixe sans texte de kubectl.
func TestLeaveFilesModeK8sRemovesVar352(t *testing.T) {
	cases := []struct {
		name          string
		env           string
		strat, jsonF  bool
		wantErr       bool
		wantRemaining bool
	}{
		{"patch stratégique accepté", "HOME\nCL_START_MODE\nLANG\n", false, false, false, false},
		{"patch stratégique refusé : repli JSON", "HOME\nCL_START_MODE\nLANG\n", true, false, false, false},
		{"variable absente du gabarit", "HOME\nLANG\n", false, false, false, false},
		{"env réduit à la variable, stratégique refusé", "CL_START_MODE\n", true, false, false, false},
		{"les deux refusés", "HOME\nCL_START_MODE\n", true, true, true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, f := fakeKubectl352(t, c.env, c.strat, c.jsonF)
			err := e.removeFilesModeVar("cl-x")
			if (err != nil) != c.wantErr {
				t.Fatalf("erreur = %v, attendue = %v", err, c.wantErr)
			}
			if hasVar352(t, f) != c.wantRemaining {
				t.Errorf("variable restante = %v, attendu %v", hasVar352(t, f), c.wantRemaining)
			}
		})
	}
	// message affiché : fixe, jamais le texte de kubectl (adresse, namespace)
	e, _ := fakeKubectl352(t, "HOME\nCL_START_MODE\n", true, true)
	var out strings.Builder
	err := e.leaveFilesMode("cl-x", &out)
	if err == nil || strings.Contains(err.Error()+out.String(), "10.9.9.9") || strings.Contains(err.Error()+out.String(), "ns-secret") {
		t.Errorf("erreur affichée absente ou fuyant le texte de kubectl : %v / %q", err, out.String())
	}
}

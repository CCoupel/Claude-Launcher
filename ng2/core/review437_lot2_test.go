package core

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// extractStext : la fonction stext() du script d'amorçage (deux lignes : de « stext() { » à son printf final).
func extractStext(t *testing.T) string {
	t.Helper()
	i := strings.Index(userEnvPhasesHead, "stext() {")
	j := strings.Index(userEnvPhasesHead[i:], `printf %s "$s"; }`)
	if i < 0 || j < 0 {
		t.Fatal("stext introuvable dans le script")
	}
	return userEnvPhasesHead[i : i+j+len(`printf %s "$s"; }`)]
}

// M2 : la longueur v2 est en OCTETS (comme Go), sous sh comme sous bash, même dans une locale UTF-8.
func TestStextLongueurOctets437(t *testing.T) {
	unixOnly(t)
	nom := "Étape é日本" // non ASCII : len() Go en octets != nombre de caractères
	tok := "0:" + base64.StdEncoding.EncodeToString([]byte(nom))
	want := "cl.steps.v2" + strconv.Itoa(len(nom)) + ":" + nom
	for _, sh := range []string{"sh", "bash", "dash"} {
		p, err := exec.LookPath(sh)
		if err != nil {
			continue
		}
		cmd := exec.Command(p, "-c", extractStext(t)+`; stext "$T"`)
		cmd.Env = append(os.Environ(), "T="+tok, "CL_STEPS_V2=1", "LC_ALL=C.UTF-8", "LANG=C.UTF-8")
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s : %v", sh, err)
		}
		if string(out) != want {
			t.Errorf("%s : %q, attendu %q", sh, out, want)
		}
	}
}

// M3 : un échec de lecture de version n'est pas mis en cache ; la lecture suivante réussit.
func TestApparmorFieldEchecNonCache437(t *testing.T) {
	unixOnly(t)
	dir := t.TempDir()
	script := `#!/bin/sh
D="` + dir + `"
if [ ! -f "$D/ok" ]; then echo boom >&2; exit 1; fi
echo '{"serverVersion":{"major":"1","minor":"31+"}}'
`
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	e := Engine{csK8s(t, nil)}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH")) // après csK8s (qui pose son propre PATH)
	apiMinorMu.Lock()
	apiMinorCache = map[string]apiMinorEntry{} // isole des autres tests (même clé uid|nom|namespace)
	apiMinorMu.Unlock()
	if e.apparmorField() {
		t.Fatal("lecture en échec : faux attendu")
	}
	_ = os.WriteFile(filepath.Join(dir, "ok"), nil, 0o644)
	if !e.apparmorField() {
		t.Error("l'échec précédent a été mis en cache : vrai attendu à la relecture réussie")
	}
}

// M4 : les caractères de contrôle sont retirés du libellé affiché (chaîne et objet).
func TestStepLabelSansControle437(t *testing.T) {
	for _, s := range []Step{
		{Str: "echo \x1b[31mrouge\x07\r"},
		{Obj: true, Name: "ec\x1bho\x00 rouge\x7f\n"},
	} {
		l := s.Label()
		for _, r := range l {
			if r < 0x20 || r == 0x7f {
				t.Errorf("caractère de contrôle %q dans %q", r, l)
			}
		}
	}
	if got := (Step{Str: "echo \x1b[31mx"}).Label(); got != "echo [31mx" {
		t.Errorf("libellé = %q", got)
	}
}

package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// T1 (#466) : la liste affichable ne diverge jamais du script de démarrage — la boucle de filtrage de userEnvPkgsTpl est EXÉCUTÉE sur la même table d'entrées.
func TestDisplayPackagesMiroirDuScript466(t *testing.T) {
	unixOnly(t)
	i := strings.Index(userEnvPkgsTpl, `pk=""`)
	j := strings.Index(userEnvPkgsTpl, "set +f")
	if i < 0 || j < 0 {
		t.Fatal("boucle de filtrage introuvable dans userEnvPkgsTpl")
	}
	loop := strings.ReplaceAll(userEnvPkgsTpl[i:j+len("set +f")], "@PKGS@", "CL_P")
	many := make([]string, 70)
	for k := range many {
		many[k] = "pkg" + strings.Repeat("a", k%5) + string(rune('a'+k%26)) + string(rune('a'+k/26))
	}
	table := [][]string{
		{"jq", "apt:curl", "apk:jq", "dnf:rpm", "yum:wget", "microdnf:zip", "zypper:vim", "apt-get:git", "foo:bar"},
		{"a.deb", "x.RPM", "apt:y.apk", "z.Deb", "ok.debx", "-evil", "x=1", "+x", "x+", "x-", ".x", "a:b:c", "apt:", ":x"},
		{"dup", "apt:dup", "dnf:dup", "dup", "apk:other", "other"},
		many,
		{"A", "a1", "libc6-dev", "g++", "libstdc++6", "x_y", "a.b"},
	}
	for _, pm := range []string{"apt", "apk", "dnf"} {
		for ti, entries := range table {
			c := exec.Command("sh", "-c", `L=/dev/null; PM=`+pm+`; `+loop+`; printf %s "$pk"`)
			c.Env = append(os.Environ(), "CL_P="+strings.Join(entries, " "))
			out, err := c.Output()
			if err != nil {
				t.Fatalf("script : %v", err)
			}
			want := strings.Fields(string(out))
			got := DisplayPackages(entries, pm)
			if len(want) == 0 && len(got) == 0 {
				continue
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("pm=%s table %d : Go %v ≠ script %v", pm, ti, got, want)
			}
		}
	}
}

// Gestionnaire encore inconnu : les entrées d'un gestionnaire courant sont gardées, zypper jamais ; « none » : seules les entrées sans préfixe.
func TestDisplayPackagesGestionnaireInconnu466(t *testing.T) {
	in := []string{"a", "apt:b", "apk:c", "zypper:d", "yum:e"}
	if got := DisplayPackages(in, ""); !reflect.DeepEqual(got, []string{"a", "b", "c", "e"}) {
		t.Errorf("pm inconnu : %v", got)
	}
	if got := DisplayPackages(in, "none"); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("pm none : %v", got)
	}
}

func TestParseProbe466(t *testing.T) {
	out := []byte("pm apt\njq 1\ncurl 0\nintrus 1\nbad line here\njq 1 extra\nvim 2\n")
	r := parseProbe(out, []string{"jq", "curl", "vim"})
	if r.PM != "apt" || !r.Installed["jq"] || r.Installed["curl"] || len(r.Installed) != 2 {
		t.Errorf("parse : %+v", r)
	}
	if _, ok := r.Installed["intrus"]; ok {
		t.Error("nom non envoyé pris en compte")
	}
	if r := parseProbe([]byte("pm weird\n"), nil); r.PM != "" {
		t.Errorf("gestionnaire inconnu accepté : %q", r.PM)
	}
	big := []byte("pm apk\n" + strings.Repeat("x 1\n", 10000) + "jq 1\n") // « jq » est au-delà des 8 Kio
	if r := parseProbe(big, []string{"jq"}); r.Installed["jq"] {
		t.Error("sortie non bornée")
	}
}

// Le script de la sonde, EXÉCUTÉ avec de faux dpkg-query / apk / rpm : « install ok installed » seulement (pas « unpacked »), un gestionnaire à la fois, jamais d'interpolation des noms.
func TestScriptSonde466(t *testing.T) {
	unixOnly(t)
	run := func(tools map[string]string, names ...string) probeResult {
		dir := t.TempDir()
		for n, body := range tools {
			if err := os.WriteFile(filepath.Join(dir, n), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		for _, n := range []string{"sh", "echo", "command"} { // le sh du système, PATH réduit au dossier des faux outils
			_ = n
		}
		sh, _ := exec.LookPath("sh")
		c := exec.Command(sh, append([]string{"-c", pkgProbeScript, "cl-probe"}, names...)...)
		c.Env = []string{"PATH=" + dir}
		out, err := c.Output()
		if err != nil {
			t.Fatalf("sonde : %v", err)
		}
		return parseProbe(out, names)
	}
	dpkg := `case "$3" in jq) printf %s "install ok installed" ;; half) printf %s "install ok unpacked" ;; esac`
	r := run(map[string]string{"apt-get": "", "dpkg-query": dpkg}, "jq", "half", "none")
	if r.PM != "apt" || !r.Installed["jq"] || r.Installed["half"] || r.Installed["none"] {
		t.Errorf("apt : %+v", r)
	}
	r = run(map[string]string{"apk": `[ "$1" = info ] && [ "$3" = jq ]`}, "jq", "vim")
	if r.PM != "apk" || !r.Installed["jq"] || r.Installed["vim"] {
		t.Errorf("apk : %+v", r)
	}
	r = run(map[string]string{"dnf": "", "rpm": `[ "$2" = jq ]`}, "jq", "vim")
	if r.PM != "dnf" || !r.Installed["jq"] || r.Installed["vim"] {
		t.Errorf("dnf : %+v", r)
	}
	if r = run(map[string]string{}, "jq"); r.PM != "none" || r.Installed["jq"] {
		t.Errorf("none : %+v", r)
	}
}

// Sécurité : l'argv de la sonde = script CONSTANT + noms revalidés ; un nom hors liste fermée n'atteint jamais l'argv, le script ne contient aucun nom.
func TestArgvSondeConstanteEtNomsValides466(t *testing.T) {
	unixOnly(t)
	dir := t.TempDir()
	logf := filepath.Join(dir, "argv")
	script := "#!/bin/sh\n[ \"$1\" = \"-H\" ] && shift 2\nprintf '%s\\n' \"$@\" > " + logf + "\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	e := Engine{rcBackend(t)}
	e.probePackages(context.Background(), "cl-x", []string{"jq", "$(touch /tmp/x)", "a b", "x;y", "-rf", "ok.deb", "libc6-dev"})
	b, _ := os.ReadFile(logf)
	got := string(b)
	if !strings.Contains(got, pkgProbeScript) {
		t.Errorf("le script de la sonde n'est pas passé tel quel :\n%s", got)
	}
	rest := got[strings.Index(got, "cl-probe\n")+len("cl-probe\n"):]
	if rest != "jq\nlibc6-dev\n" {
		t.Errorf("noms envoyés = %q, attendu seulement les noms valides", rest)
	}
	if strings.Contains(pkgProbeScript, "jq") || strings.Contains(got, "--user=0") || strings.Contains(got, "-u 0") {
		t.Error("script non constant, ou exec en root")
	}
}

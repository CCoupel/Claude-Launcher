package core

// v8.5.0 (#466, T1/T2) — liste affichable des paquets et sonde groupée (contracts/user-backends.md §5 bis « Liste à coches »).
// Cible : DisplayPackages, pkgProbeScript, parseProbe, Engine.probePackages (core/userpkgprobe.go).

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// ── T1 : filtrage miroir de l'étape 4 bis ─────────────────────────────────────

var displayCases466 = []struct {
	name string
	pm   string
	in   []string
	want []string
}{
	{"apt : noms simples, ordre conservé", "apt", []string{"jq", "make", "git"}, []string{"jq", "make", "git"}},
	{"préfixe du gestionnaire courant retiré", "apt", []string{"apt:jq", "make"}, []string{"jq", "make"}},
	{"yum:/microdnf: valent dnf:", "dnf", []string{"yum:jq", "microdnf:make", "dnf:git"}, []string{"jq", "make", "git"}},
	{"autre gestionnaire masqué (P2)", "apt", []string{"apk:jq", "dnf:make", "zypper:vim", "git"}, []string{"git"}},
	{"préfixe inconnu refusé donc masqué", "apt", []string{"brew:jq", "pip:requests", "git"}, []string{"git"}},
	{"nom invalide masqué", "apt", []string{"a b", "-x", "x;rm", "$(id)", "a/b", "ok"}, []string{"ok"}},
	{"fichier de paquet masqué (.deb/.rpm/.apk en minuscules ou majuscules ; casse mêlée = comme le script)", "apt", []string{"x.deb", "y.RPM", "z.APK", "w"}, []string{"w"}},
	{"dédoublonné (premier gardé, y compris via préfixe)", "apt", []string{"jq", "apt:jq", "make", "jq"}, []string{"jq", "make"}},
	{"nom de 100 caractères accepté, 101 refusé", "apt", []string{strings.Repeat("a", 100), strings.Repeat("b", 101)}, []string{strings.Repeat("a", 100)}},
	{"bornes de la regex : fin en + admis, fin en . refusée", "apt", []string{"g++", "libx.", "a"}, []string{"g++", "a"}},
	{"liste vide", "apk", nil, nil},
	{"apk : préfixe apk: retiré, dnf: masqué", "apk", []string{"apk:jq", "dnf:make", "git"}, []string{"jq", "git"}},
}

func TestListeAffichable466(t *testing.T) {
	for _, c := range displayCases466 {
		t.Run(c.name, func(t *testing.T) {
			got := DisplayPackages(c.in, c.pm)
			if len(got) == 0 && len(c.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("DisplayPackages(%q, %q) = %q, attendu %q", c.in, c.pm, got, c.want)
			}
		})
	}
}

func TestListeAffichablePlafond64466(t *testing.T) {
	var in []string
	for i := 0; i < 70; i++ {
		in = append(in, fmt.Sprintf("pkg%02d", i))
	}
	got := DisplayPackages(in, "apt")
	if len(got) != 64 || got[63] != "pkg63" {
		t.Errorf("64 paquets au plus par groupe : %d éléments, dernier %q", len(got), got[len(got)-1])
	}
	// les refusés ne comptent pas dans les 64 (le script compte après refus)
	in = append([]string{"bad name"}, in...)
	if got = DisplayPackages(in, "apt"); len(got) != 64 || got[0] != "pkg00" {
		t.Errorf("un refusé ne consomme pas de place : %d éléments, premier %q", len(got), got[0])
	}
}

// Table commune Go / script : le script RÉEL (userEnvPkgsTpl, jusqu'à la fin du filtrage) et displayPackages donnent la même liste.
func TestListeAffichableMiroirDuScript466(t *testing.T) {
	cut := strings.Index(userEnvPkgsTpl, "  if [ -n \"$pk\" ]; then")
	if cut < 0 {
		t.Fatal("repère de fin de filtrage absent de userEnvPkgsTpl : mettre à jour ce test avec le script")
	}
	filter := strings.NewReplacer("@PKGS@", "CL_PKGS", "@PHPK@", "packages", "@LABEL@", "test").Replace(userEnvPkgsTpl[:cut])
	var in []string
	for _, c := range displayCases466 {
		in = append(in, c.in...)
	}
	for i := 0; i < 70; i++ {
		in = append(in, fmt.Sprintf("many%02d", i))
	}
	for _, pm := range []string{"apt", "apk", "dnf"} {
		prog := "PM=" + pm + "; L=/dev/null; CL_PKGS='" + strings.Join(in, " ") + "'\n" + filter + "\nprintf '%s\\n' $pk\n"
		// les entrées contenant $ ou ; restent des mots inertes : `for w in $CL_PKGS` sous set -f ne les évalue pas
		out, err := exec.Command("sh", "-c", prog).CombinedOutput()
		if err != nil {
			t.Fatalf("pm=%s : le filtre du script a échoué : %v\n%s", pm, err, out)
		}
		want := strings.Fields(string(out))
		got := DisplayPackages(strings.Fields(strings.Join(in, " ")), pm)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("pm=%s : Go %q ≠ script %q (la liste affichable ne doit JAMAIS diverger de l'étape 4 bis)", pm, got, want)
		}
	}
}

// ── T2 : parseur ──────────────────────────────────────────────────────────────

// trues466 : les seuls paquets installés (la sonde peut aussi rapporter les non installés à faux).
func trues466(m map[string]bool) map[string]bool {
	out := map[string]bool{}
	for k, v := range m {
		if v {
			out[k] = true
		}
	}
	return out
}

func TestParseSonde466(t *testing.T) {
	sent := []string{"jq", "make", "git"}
	cases := []struct {
		name   string
		out    string
		wantPM string
		want   map[string]bool
	}{
		{"apt : 1 = installé, 0 = non", "pm apt\njq 1\nmake 0\ngit 1\n", "apt", map[string]bool{"jq": true, "git": true}},
		{"nom non envoyé ignoré", "pm apk\njq 1\nevil 1\nmake 1\n", "apk", map[string]bool{"jq": true, "make": true}},
		{"dnf", "pm dnf\ngit 1\n", "dnf", map[string]bool{"git": true}},
		{"none : rien d'installé déduit", "pm none\njq 0\nmake 0\ngit 0\n", "none", map[string]bool{}},
		{"sortie vide : gestionnaire inconnu, aucun état", "", "", map[string]bool{}},
		{"gestionnaire inattendu : pm ignoré", "pm zypper\njq 1\n", "", map[string]bool{"jq": true}},
		{"lignes mal formées ignorées", "pm apt\njq\njq 1 2\n 1\nmake x\ngit 1\n", "apt", map[string]bool{"git": true}},
		{"fins de ligne CRLF", "pm apt\r\njq 1\r\n", "apt", map[string]bool{"jq": true}},
		{"valeur autre que 0/1 : non installé", "pm apt\njq 2\nmake yes\n", "apt", map[string]bool{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := parseProbe([]byte(c.out), sent)
			pm, inst := r.PM, r.Installed
			if pm != c.wantPM {
				t.Errorf("pm = %q, attendu %q", pm, c.wantPM)
			}
			inst = trues466(inst)
			if !reflect.DeepEqual(inst, c.want) {
				t.Errorf("installés = %v, attendu %v", inst, c.want)
			}
		})
	}
}

func TestParseSondeBornee466(t *testing.T) {
	// la sortie est lue sur 8 Kio au plus (contrat) : un flot de lignes ne fait ni paniquer ni dépasser, et le début reste lu
	big := "pm apt\njq 1\n" + strings.Repeat("junk 1\n", 5000)
	r := parseProbe([]byte(big), []string{"jq"})
	pm, inst := r.PM, trues466(r.Installed)
	if pm != "apt" || !inst["jq"] || len(inst) != 1 {
		t.Errorf("sortie énorme : pm=%q installés=%v", pm, inst)
	}
}

// ── T2 : script de sonde sur de faux dpkg-query / apk / rpm dans le PATH ──────

// fakeBin466 : un répertoire de faux binaires (sh) ; PATH = ce répertoire SEUL, donc aucun vrai gestionnaire n'est vu.
// statusFile : « <nom> <statut>… » par ligne (dpkg-query) ; instFile : « <nom> » installés (apk/rpm).
func fakeBin466(t *testing.T, tools ...string) (dir string) {
	dir = t.TempDir()
	w := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, tool := range tools {
		switch tool {
		case "apt-get", "dnf":
			w(tool, "exit 0\n")
		case "dpkg-query": // dpkg-query -W -f='${Status}' <nom> : statut sur stdout, code 1 si inconnu
			w(tool, `for a; do n=$a; done
while IFS=' ' read -r k s; do [ "$k" = "$n" ] && { printf '%s' "$s"; exit 0; }; done < "$FAKE_STATUS"
echo "dpkg-query: aucun paquet ne correspond à $n" >&2; exit 1
`)
		case "apk": // apk info -e <nom>
			w(tool, `for a; do n=$a; done
while read -r k; do [ "$k" = "$n" ] && exit 0; done < "$FAKE_INST"; exit 1
`)
		case "rpm": // rpm -q <nom>
			w(tool, `for a; do n=$a; done
while read -r k; do [ "$k" = "$n" ] && { echo "$n-1.0"; exit 0; }; done < "$FAKE_INST"; echo "le paquet $n n'est pas installé"; exit 1
`)
		}
	}
	return dir
}

func runProbe466(t *testing.T, bin, status, inst string, names ...string) (string, map[string]bool) {
	t.Helper()
	st, in := filepath.Join(t.TempDir(), "status"), filepath.Join(t.TempDir(), "inst")
	os.WriteFile(st, []byte(status), 0o644)
	os.WriteFile(in, []byte(inst), 0o644)
	c := exec.Command("/bin/sh", append([]string{"-c", pkgProbeScript, "cl-probe"}, names...)...)
	c.Env = []string{"PATH=" + bin, "FAKE_STATUS=" + st, "FAKE_INST=" + in, "HOME=" + t.TempDir()}
	out, err := c.Output()
	if err != nil {
		t.Fatalf("la sonde doit sortir 0 même sans résultat : %v\n%s", err, out)
	}
	r := parseProbe(out, names)
	return r.PM, trues466(r.Installed)
}

func TestSondeApt466(t *testing.T) {
	bin := fakeBin466(t, "apt-get", "dpkg-query")
	status := "jq install ok installed\nmake install ok unpacked\ngit unpacked\nvim install ok half-configured\nlibx deinstall ok config-files\nnano install ok installed\n"
	pm, inst := runProbe466(t, bin, status, "", "jq", "make", "git", "vim", "libx", "ghost", "nano")
	if pm != "apt" {
		t.Fatalf("pm = %q, attendu apt", pm)
	}
	want := map[string]bool{"jq": true, "nano": true} // « unpacked » / « half-configured » / config-files / inconnu : PAS installés
	if !reflect.DeepEqual(inst, want) {
		t.Errorf("apt : installés = %v, attendu %v (seul « install ok installed » compte)", inst, want)
	}
}

func TestSondeApk466(t *testing.T) {
	bin := fakeBin466(t, "apk")
	pm, inst := runProbe466(t, bin, "", "jq\ngit\n", "jq", "make", "git")
	if pm != "apk" || !reflect.DeepEqual(inst, map[string]bool{"jq": true, "git": true}) {
		t.Errorf("apk : pm=%q installés=%v", pm, inst)
	}
}

func TestSondeDnf466(t *testing.T) {
	bin := fakeBin466(t, "dnf", "rpm")
	pm, inst := runProbe466(t, bin, "", "make\n", "jq", "make")
	if pm != "dnf" || !reflect.DeepEqual(inst, map[string]bool{"make": true}) {
		t.Errorf("dnf : pm=%q installés=%v", pm, inst)
	}
}

func TestSondeAucunGestionnaire466(t *testing.T) {
	bin := fakeBin466(t) // PATH vide de gestionnaire
	pm, inst := runProbe466(t, bin, "", "", "jq", "make")
	if pm != "none" || len(inst) != 0 {
		t.Errorf("none : pm=%q installés=%v (aucune coche déduite, jamais d'erreur)", pm, inst)
	}
}

// Même détection que le démarrage (userbootstrap.go : apt-get, puis apk, puis dnf).
func TestSondeOrdreDeDetection466(t *testing.T) {
	bin := fakeBin466(t, "apt-get", "dpkg-query", "apk", "dnf", "rpm")
	pm, _ := runProbe466(t, bin, "jq install ok installed\n", "jq\n", "jq")
	if pm != "apt" {
		t.Errorf("apt-get présent : pm = %q, attendu apt (priorité du script de démarrage)", pm)
	}
	bin = fakeBin466(t, "apk", "dnf", "rpm")
	if pm, _ = runProbe466(t, bin, "", "jq\n", "jq"); pm != "apk" {
		t.Errorf("apk et dnf présents sans apt-get : pm = %q, attendu apk", pm)
	}
}

// Les noms sont des arguments positionnels INERTES : jamais évalués par le shell.
func TestSondeNomsInertes466(t *testing.T) {
	bin := fakeBin466(t, "apt-get", "dpkg-query")
	marker := filepath.Join(t.TempDir(), "pwned")
	evil := []string{"$(touch " + marker + ")", "`touch " + marker + "`", "a;touch " + marker, "x && touch " + marker, "-f", "*"}
	runProbe466(t, bin, "", "", evil...)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("un nom a été évalué par le shell de la sonde (injection)")
	}
}

// ── CRITICAL : argv de la sonde = script constant + noms validés seulement ───

func probeCalls466(t *testing.T, names []string) (calls string, e Engine) {
	t.Helper()
	dir, e := uctrFake(t)
	e.probePackages(context.Background(), e.ObjectName("cat", "p"), names) // faux docker sans sortie : ok faux, jamais une erreur
	return uctrCalls(dir), e
}

func TestCriticalSondeArgvConstant466(t *testing.T) {
	calls, _ := probeCalls466(t, []string{"jq", "make"})
	line := ""
	for _, l := range strings.Split(calls, "\nexec ") { // l'écho du faux docker coupe sur les retours à la ligne du script
		if strings.Contains(l, "cl-probe") {
			line = l
		}
	}
	if line == "" {
		t.Fatalf("aucun exec de sonde dans les appels :\n%s", calls)
	}
	if !strings.Contains(line, "sh -c "+pkgProbeScript+" cl-probe jq make") {
		t.Errorf("argv attendu « sh -c <script constant> cl-probe jq make » :\n%s", line)
	}
	if strings.Count(calls, pkgProbeScript) != 1 {
		t.Errorf("le script constant doit apparaître exactement une fois (un exec par appel)")
	}
	for _, root := range []string{" -u 0 ", " --user=0", "--user 0", "-u root"} {
		if strings.Contains(line, root) {
			t.Errorf("la sonde ne s'exécute jamais en root (%q) : %s", root, line)
		}
	}
	if strings.Contains(pkgProbeScript, "jq") || strings.Contains(pkgProbeScript, "make") {
		t.Error("le script de sonde ne contient aucune valeur variable (noms)")
	}
}

func TestCriticalSondeNomsRevalides466(t *testing.T) {
	calls, _ := probeCalls466(t, []string{"ok", "bad name", "$(x)", "x;y", "-rf", "a.deb", "", "good+", "p.RPM"})
	if !strings.Contains(calls, " cl-probe ok good+\n") {
		t.Errorf("seuls les noms valides partent en argument (ok, good+) :\n%s", calls)
	}
	for _, bad := range []string{"$(x)", "x;y", "a.deb", "p.RPM", "bad name"} {
		if strings.Contains(calls, bad) {
			t.Errorf("le nom refusé %q ne doit pas atteindre l'argv", bad)
		}
	}
}

func TestSondeIllisiblePasUneErreur466(t *testing.T) {
	_, e := uctrFake(t)
	r, ok := e.probePackages(context.Background(), e.ObjectName("cat", "p"), []string{"jq"})
	if ok || len(r.Installed) != 0 {
		t.Errorf("exec sans sortie : ok=%v installés=%v, attendu ok=false (aucun état ne change)", ok, r.Installed)
	}
}

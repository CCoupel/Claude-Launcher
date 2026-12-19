package core

import (
	"fmt"
	"sort"
	"strings"
	"testing"
)

// v7.1.1 LOT-4 (#328) — ParsePackages : UN analyseur, deux profils (contrat user-backends.md §7 bis « Format des paquets »).
//
// API réelle (packages.go de dev-backend) : ParsePackages(entries, byManager, profile) (PkgParsed{Entries, Warnings, Converted}, error), profils PkgStrict / PkgLoose.
// Forme canonique : « nom » ou « gestionnaire:nom » (alias yum/microdnf → dnf), dédoublonnée ; d'abord `entries`, puis les entrées converties de `byManager`
// (clés triées : l'empreinte doit être déterministe).

func pp328(entries []string, legacy map[string][]string, p PkgProfile) ([]string, []string, error) {
	r, err := ParsePackages(entries, legacy, p)
	return r.Entries, r.Warnings, err
}

func parsePkgs328(t *testing.T, p PkgProfile, entries ...string) ([]string, []string, error) {
	t.Helper()
	return pp328(entries, nil, p)
}

// Profil strict (utilisateur) — formes admises et forme canonique.
func TestParsePackages328StrictCanonical(t *testing.T) {
	cases := []struct {
		in   []string
		want string
	}{
		{[]string{"gh"}, "gh"},
		{[]string{"apt:gh"}, "apt:gh"},
		{[]string{"apk:github-cli"}, "apk:github-cli"},
		{[]string{"dnf:gh"}, "dnf:gh"},
		{[]string{"yum:gh"}, "dnf:gh"},      // alias
		{[]string{"microdnf:gh"}, "dnf:gh"}, // alias
		{[]string{"zypper:gh"}, "zypper:gh"},
		{[]string{"python3.11"}, "python3.11"},
		{[]string{"libstdc++6"}, "libstdc++6"},
		{[]string{"a"}, "a"},
		{[]string{"7zip"}, "7zip"},
		{[]string{"gh", "apt:gh"}, "gh,apt:gh"},             // deux entrées : résolues en un seul paquet à l'installation
		{[]string{"gh", "gh"}, "gh"},                        // doublon retiré
		{[]string{"yum:x", "dnf:x", "microdnf:x"}, "dnf:x"}, // doublon après alias
		{[]string{"b", "a", "c"}, "b,a,c"},                  // ordre d'apparition conservé
		{nil, ""},
	}
	for _, c := range cases {
		got, warns, err := parsePkgs328(t, PkgStrict, c.in...)
		if err != nil {
			t.Errorf("%q refusé : %v", c.in, err)
			continue
		}
		if strings.Join(got, ",") != c.want {
			t.Errorf("%q → %q, attendu %q", c.in, strings.Join(got, ","), c.want)
		}
		if len(warns) != 0 {
			t.Errorf("%q : avertissements inattendus %v", c.in, warns)
		}
	}
}

// Profil strict — refus nommés. Le refus cite l'entrée fautive ; certains textes sont imposés par le contrat.
func TestParsePackages328StrictRefusals(t *testing.T) {
	long := strings.Repeat("a", 100) // 100 caractères : borne haute admise
	if _, _, err := parsePkgs328(t, PkgStrict, long); err != nil {
		t.Errorf("nom de 100 caractères refusé : %v", err)
	}
	cases := []struct {
		in   string
		frag string // fragment imposé du message ("" : seulement un refus qui cite l'entrée)
	}{
		{"foo:bar", "gestionnaire"},
		{"libc6:i386", "gestionnaire"}, // le profil souple l'admet, pas le strict
		{"apt:gh tot titi", "une entrée = un paquet"},
		{"gh tot", "une entrée = un paquet"},
		{"jq=1.6", ""},
		{"apt:jq=1.6", ""},
		{"-oDPkg::Pre-Invoke::=touch /tmp/x", ""}, // vecteur d'injection en root
		{"-o", ""},
		{"--allow-unauthenticated", ""},
		{"foo-", ""}, // « - » final : suffixe « retirer » d'apt
		{"+foo", ""}, // « + » initial refusé ; le « + » final est admis depuis #426 (libstdc++, g++)
		{"/tmp/x.deb", ""},
		{"./x.deb", ""},
		{"http://x/y.deb", ""},
		{"*", ""},
		{"lib*", ""},
		{"pkg?", ""},
		{"pkg@1", ""},
		{"~pkg", ""},
		{"pkg/stable", ""},
		{"apt:", ""},
		{":gh", ""},
		{"APT:gh", ""}, // préfixes en minuscules
		{".hidden", ""},
		{"$(id)", ""},
		{"a;b", ""},
		{"a\nb", ""},
		{long + "a", ""}, // 101 caractères
	}
	for _, c := range cases {
		_, _, err := parsePkgs328(t, PkgStrict, c.in)
		if err == nil {
			t.Errorf("%q accepté", c.in)
			continue
		}
		if c.frag != "" && !strings.Contains(err.Error(), c.frag) {
			t.Errorf("%q : message %q sans %q", c.in, err.Error(), c.frag)
		}
		if c.frag == "gestionnaire" && !strings.Contains(err.Error(), "inconnu") {
			t.Errorf("%q : message %q sans « inconnu »", c.in, err.Error())
		}
		if len(c.in) <= 60 && strings.TrimSpace(c.in) != "" && !strings.Contains(err.Error(), strings.TrimSpace(strings.SplitN(c.in, "\n", 2)[0])) {
			t.Errorf("%q : le refus ne nomme pas l'entrée : %q", c.in, err.Error())
		}
	}
}

// 64 entrées au plus (utilisateur) ; le plafond vaut après dédoublonnage.
func TestParsePackages328StrictMax64(t *testing.T) {
	mk := func(n int) []string {
		var e []string
		for i := 0; i < n; i++ {
			e = append(e, fmt.Sprintf("pkg%d", i))
		}
		return e
	}
	if got, _, err := pp328(mk(64), nil, PkgStrict); err != nil || len(got) != 64 {
		t.Errorf("64 entrées : %d, %v", len(got), err)
	}
	if _, _, err := pp328(mk(65), nil, PkgStrict); err == nil {
		t.Error("65 entrées acceptées")
	}
	dup := append(mk(64), "pkg0", "pkg1")
	if got, _, err := pp328(dup, nil, PkgStrict); err != nil || len(got) != 64 {
		t.Errorf("64 distinctes + doublons : %d, %v (le plafond vaut après dédoublonnage)", len(got), err)
	}
}

// La forme canonique est stable : la rejouer ne change rien (transport CL_PKGS et empreinte).
func TestParsePackages328CanonicalIsStable(t *testing.T) {
	in := []string{"yum:x", "gh", "apt:jq", "microdnf:y", "zypper:z", "gh"}
	once, _, err := pp328(in, nil, PkgStrict)
	if err != nil {
		t.Fatal(err)
	}
	twice, _, err := pp328(once, nil, PkgStrict)
	if err != nil || strings.Join(once, ",") != strings.Join(twice, ",") {
		t.Errorf("canon instable : %v → %v (%v)", once, twice, err)
	}
}

// packages_by_manager (obsolète) : converti à la suite des `packages` du MÊME niveau, clés triées (déterministe), yum/microdnf → dnf ;
// avertissement « obsolète » ; mêmes contrôles de nom ensuite.
func TestParsePackages328LegacyConversion(t *testing.T) {
	legacy := map[string][]string{"apt": {"jq", "curl"}, "yum": {"x"}, "apk": {"github-cli"}, "microdnf": {"y"}}
	var first string
	for i := 0; i < 30; i++ { // l'ordre d'itération d'une map Go varie : la sortie ne doit pas
		got, warns, err := pp328([]string{"gh"}, legacy, PkgStrict)
		if err != nil {
			t.Fatal(err)
		}
		if got[0] != "gh" {
			t.Fatalf("les `packages` du niveau passent d'abord : %v", got)
		}
		set := append([]string(nil), got[1:]...)
		sort.Strings(set)
		if strings.Join(set, ",") != "apk:github-cli,apt:curl,apt:jq,dnf:x,dnf:y" {
			t.Fatalf("conversion = %v", got)
		}
		joined := strings.Join(got, ",")
		if i == 0 {
			first = joined
		} else if joined != first {
			t.Fatalf("sortie non déterministe : %q puis %q", first, joined)
		}
		if !strings.Contains(strings.Join(warns, "\n"), "est obsolète") || !strings.Contains(strings.Join(warns, "\n"), "packages_by_manager") {
			t.Fatalf("avertissement « obsolète » absent : %v", warns)
		}
	}
	// ordre des noms d'un même gestionnaire conservé
	got, _, _ := pp328(nil, map[string][]string{"apt": {"b", "a"}}, PkgStrict)
	if strings.Join(got, ",") != "apt:b,apt:a" {
		t.Errorf("ordre d'un gestionnaire = %v", got)
	}
}

func TestParsePackages328LegacyDedupAndControls(t *testing.T) {
	// `dnf:x` des packages et `yum: [x]` du legacy : une seule entrée
	got, _, err := pp328([]string{"dnf:x"}, map[string][]string{"yum": {"x"}}, PkgStrict)
	if err != nil || strings.Join(got, ",") != "dnf:x" {
		t.Errorf("doublon legacy/packages : %v, %v", got, err)
	}
	// clé inconnue : refus pour l'utilisateur, avertissement pour l'admin
	if _, _, err := pp328(nil, map[string][]string{"pacman": {"x"}}, PkgStrict); err == nil || !strings.Contains(err.Error(), "pacman") {
		t.Errorf("clé inconnue (strict) : %v", err)
	}
	if _, w, err := pp328(nil, map[string][]string{"pacman": {"x"}}, PkgLoose); err != nil || !strings.Contains(strings.Join(w, "\n"), "pacman") {
		t.Errorf("clé inconnue (souple) : err=%v warnings=%v", err, w)
	}
	// mêmes contrôles de nom : un nom légacy invalide est refusé (strict)
	if _, _, err := pp328(nil, map[string][]string{"apt": {"-oBad"}}, PkgStrict); err == nil {
		t.Error("nom legacy invalide accepté")
	}
	if _, _, err := pp328(nil, map[string][]string{"apt": {"a b"}}, PkgStrict); err == nil {
		t.Error("nom legacy à espace accepté")
	}
}

// Profil souple (admin, de confiance) : aucun BREAKING — le préfixe n'est reconnu que s'il est un gestionnaire connu, sinon toute l'entrée est le nom.
func TestParsePackages328LaxKeepsAdminCompatibility(t *testing.T) {
	cases := []struct{ in, want string }{
		{"jq=1.6", "jq=1.6"},
		{"libc6:i386", "libc6:i386"}, // préfixe inconnu : l'entrée est le nom
		{"foo:bar", "foo:bar"},
		{"apt:jq=1.6", "apt:jq=1.6"},
		{"yum:x", "dnf:x"},
		{"microdnf:x", "dnf:x"},
		{"gh", "gh"},
		{"lib*", "lib*"},
	}
	for _, c := range cases {
		got, _, err := parsePkgs328(t, PkgLoose, c.in)
		if err != nil || strings.Join(got, ",") != c.want {
			t.Errorf("%q → %v, %v ; attendu %q", c.in, got, err, c.want)
		}
	}
}

// Entrée à espaces : l'admin est découpé (le préfixe ne vaut que pour son mot) avec un avertissement ; l'utilisateur est refusé (voir StrictRefusals).
func TestParsePackages328LaxSplitsSpaces(t *testing.T) {
	got, warns, err := parsePkgs328(t, PkgLoose, "apt:gh tot titi")
	if err != nil || strings.Join(got, ",") != "apt:gh,tot,titi" {
		t.Fatalf("découpage = %v, %v", got, err)
	}
	if len(warns) == 0 {
		t.Error("découpage sans avertissement")
	}
	got, _, _ = parsePkgs328(t, PkgLoose, "a  b", "yum:c d")
	if strings.Join(got, ",") != "a,b,dnf:c,d" {
		t.Errorf("découpage multiple = %v", got)
	}
}

// Le profil souple n'a pas le plafond de 64 (compatibilité de l'admin).
func TestParsePackages328LaxHasNoCap(t *testing.T) {
	var e []string
	for i := 0; i < 100; i++ {
		e = append(e, fmt.Sprintf("p%d", i))
	}
	if got, _, err := pp328(e, nil, PkgLoose); err != nil || len(got) != 100 {
		t.Errorf("admin, 100 entrées : %d, %v", len(got), err)
	}
}

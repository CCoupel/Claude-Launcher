package core

import (
	"strings"
	"testing"
)

// Hotfix v8.2.2 (#426) — un nom de paquet peut FINIR par « + » (libstdc++, g++ : noms réels Alpine/Fedora/Debian).
// Le dernier caractère reste alphanumérique ou « + » ; « - », « . », « _ » finaux, options, versions, architectures : toujours refusés.
// Deux côtés : Go (pkgNameStrict, ParsePackages) ET script de bootstrap (regex rejouée). Régression : ROUGE avant le correctif.

var pkgFinalPlus426 = []string{"libstdc++", "g++", "foo+", "a+", "libx++"}

func TestParsePackages426FinalPlusAdmitted(t *testing.T) {
	for _, n := range pkgFinalPlus426 {
		for _, in := range []string{n, "apt:" + n, "apk:" + n, "dnf:" + n} {
			got, _, err := parsePkgs328(t, PkgStrict, in)
			if err != nil {
				t.Errorf("%q refusé : %v", in, err)
				continue
			}
			if len(got) != 1 || got[0] != in {
				t.Errorf("%q : forme canonique %v, attendu [%s]", in, got, in)
			}
		}
	}
}

func TestParsePackages426StillRefused(t *testing.T) {
	for _, bad := range []string{"foo-", "a.", "a_", "-foo", "-oFoo", "jq=1.6", "libc6:i386", "foo bar", "+foo", "a+-", "a+."} {
		if _, _, err := parsePkgs328(t, PkgStrict, bad); err == nil {
			t.Errorf("%q accepté", bad)
		}
	}
}

func TestPkgNameStrict426Regex(t *testing.T) {
	for _, n := range pkgFinalPlus426 {
		if !pkgNameStrict.MatchString(n) {
			t.Errorf("pkgNameStrict refuse %q", n)
		}
	}
	for _, bad := range []string{"foo-", "a.", "a_", "-foo", "+foo", ""} {
		if pkgNameStrict.MatchString(bad) {
			t.Errorf("pkgNameStrict admet %q", bad)
		}
	}
}

// Script : les noms finissant par « + » atteignent l'installateur ; les autres refus gardent leur ligne « nom invalide ».
func TestUserScript426FinalPlusAdmitted(t *testing.T) {
	repo := `case "$1" in pkgnames) printf 'libstdc++\ng++\nfoo+\na+\nlibx++\njq\n' ;; *) exit 0 ;; esac; exit 0`
	r := run328{pkgs: "libstdc++ g++ foo+ a+ libx++ foo- a. a_", fakes: map[string]string{"apt-cache": repo}}.do(t)
	names, _ := installed328(t, r)
	eq328(t, "mots passés à apt-get (« + » final admis, « - » « . » « _ » finaux refusés)", names, "a+", "foo+", "g++", "libstdc++", "libx++")
	for _, bad := range []string{"foo-", "a.", "a_"} {
		if !strings.Contains(logs328(r), "nom invalide) : "+bad) {
			t.Errorf("« paquet refusé (nom invalide) : %s » absent du journal", bad)
		}
	}
	for _, ok := range pkgFinalPlus426 {
		if strings.Contains(logs328(r), "nom invalide) : "+ok) {
			t.Errorf("%q refusé par le script", ok)
		}
	}
}

func TestUserScript426FinalPlusApk(t *testing.T) {
	r := run328{pm: "apk", pkgs: "apk:libstdc++ libstdc++ g++ foo-"}.do(t)
	names, _ := installed328(t, r)
	eq328(t, "mots passés à apk add", names, "g++", "libstdc++")
	if !strings.Contains(logs328(r), "nom invalide) : foo-") {
		t.Errorf("refus de foo- absent du journal")
	}
}

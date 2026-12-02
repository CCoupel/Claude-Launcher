package core

import (
	"strings"
	"testing"
)

// #285 puis rév. 3 (#304, CHANGELOG [20261202] BREAKING) : la règle « un échec de gh n'est pas rejoué avant 24 h » (marqueur gh-install-tried) est RETIRÉE — gh est un outil
// requis : un démarrage qui le trouve absent le réinstalle, et le launcher refuse tant qu'il manque. Aucun marqueur d'échec n'est posé.
func TestBootstrapGhEchecRejoueAChaqueDemarrage285(t *testing.T) {
	fake := map[string]string{"gh": "-", "apt-get": `echo "apt-get $*" >> "$(dirname "$0")/../pm.log"; case "$*" in *install*gh*) exit 100 ;; esac; exit 0`}
	for i := 1; i <= 2; i++ {
		r := bsRun(t, bsOpts{U: 2000, G: 2000, Fake: fake, Setup: ghSetup(nil)})
		if r.err != nil {
			t.Fatalf("démarrage %d : %v\n%s", i, r.err, r.out)
		}
		if !strings.Contains(pmLog(r), "install") || !strings.Contains(pmLog(r), "gh") {
			t.Errorf("démarrage %d : tentative d'installation de gh absente :\n%s", i, pmLog(r))
		}
		if !strings.Contains(markerOf(r), "gh") {
			t.Errorf("démarrage %d : tools-missing sans gh : %q", i, markerOf(r))
		}
	}
}

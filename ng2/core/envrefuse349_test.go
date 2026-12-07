package core

import (
	"strings"
	"testing"
)

// #349 (K3) : cl.boot=5, session PRÉSENTE (« ok »), environnement modifié, refus « n », Entrée ou pas d'entrée → aucun redémarrage, une seule question, et le bandeau « environnement modifié non appliqué » est rendu.
func TestEnvChangedSessionRefusedGivesBanner349(t *testing.T) {
	for name, input := range map[string]string{"n": "n\n", "vide": "\n", "pas d'entrée": "<none>"} {
		t.Run(name, func(t *testing.T) {
			u := envChanged328(t, "ok")
			o, calls, out := u.open(t, input)
			if restarted328(calls) {
				t.Errorf("redémarré sans accord :\n%s", short328(calls))
			}
			if strings.Count(out, "[o/N]") > 1 {
				t.Errorf("plus d'une question :\n%s", out)
			}
			if !strings.Contains(strings.Join(o.Notices, "\n"), "environnement modifié non appliqué") {
				t.Errorf("bandeau absent (Notices = %q)\n%s", o.Notices, out)
			}
		})
	}
}

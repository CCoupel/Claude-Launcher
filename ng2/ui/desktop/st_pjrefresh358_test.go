package desktop

import (
	"strings"
	"testing"
)

// #358 : l'ouverture des réglages et le retour sur la page « projet » relisent projectSettings (pas de cache) ; jamais avec un brouillon.
func TestProjetRelitALEntree358(t *testing.T) {
	st := asset(t, "settings.js")
	for _, k := range []string{"if (k === 'projet') pjRefreshOnEnter();", "async function pjRefreshOnEnter()", "p.saving || pjDirty()", "ST.pj = null; ST.docs = {}"} {
		if !strings.Contains(st, k) {
			t.Errorf("%q absent", k)
		}
	}
}

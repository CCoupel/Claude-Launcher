package desktop

import (
	"strings"
	"testing"
)

// #275 cycle 2 : un onglet fermé / détaché reste masqué tant que le serveur le liste (pas de vue « ⏳ » ressuscitée par un instantané).
func TestClosedTabStaysHiddenUntilServerDrops275(t *testing.T) {
	js := asset(t, "app.js")
	for _, want := range []string{
		"const detaching = new Map()",
		"filter((t) => !isDetaching(t.path))",
		"if (isDetaching(data.path)) break;",
		"detaching.delete(path);\n  const r = await call('open'",
		"await closeHiding('closeConfirm', path)",
		"const c = await closeHiding('forceCloseConfirm', path)",
		"if (r && r.ok === false) { detaching.delete(path); if (S.snap) applyState(S.snap); }", // refus du serveur : onglet rétabli
	} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js : %q absent", want)
		}
	}
}

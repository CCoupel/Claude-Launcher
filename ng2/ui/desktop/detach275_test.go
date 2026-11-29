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
		"detachTab0(path); await call('closeConfirm'",
		"detachTab0(path); const c = await call('forceCloseConfirm'",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js : %q absent", want)
		}
	}
}

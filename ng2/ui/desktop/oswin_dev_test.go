package desktop

import (
	"runtime"
	"testing"
)

// unixOnly : le mode serveur multi-utilisateur (coffres 0600/0700, scripts POSIX, tmux, setpriv, apt) ne tourne pas sous Windows — ces tests n'y ont pas de sens.
func unixOnly(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("mode serveur utilisateur : Linux/macOS seulement (droits POSIX, scripts sh, tmux)")
	}
}

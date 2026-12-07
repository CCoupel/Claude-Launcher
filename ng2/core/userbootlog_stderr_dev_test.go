package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Cycle 2 LOT-1 (#317) : « docker logs » rejoue le stderr du conteneur sur le STDERR du client — le refus du bootstrap (écrit sur sa sortie d'erreur) n'y est que là.
// Faux docker : marqueur et refus sur stderr ; la fin du journal est gardée même au-delà de la fenêtre.
func TestBootstrapRefusalReadsStderrOfLogs(t *testing.T) {
	unixOnly(t)
	e := Engine{rcBackend(t)}
	dir := t.TempDir()
	pad := strings.Repeat("x", 100)
	var b strings.Builder
	for i := 0; i < 600; i++ { // > 32 Kio de bruit AVANT le dernier démarrage
		b.WriteString(pad + "\n")
	}
	b.WriteString(bootMark317 + "\n" + bootRefus317 + "\n")
	_ = os.WriteFile(filepath.Join(dir, "logs.err"), []byte(b.String()), 0o644)
	script := "#!/bin/sh\n[ \"$1\" = \"-H\" ] && shift 2\ncase \"$1\" in\n  logs) cat \"" + filepath.Join(dir, "logs.err") + "\" >&2 ;;\nesac\nexit 0\n"
	_ = os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if got := e.bootstrapRefusal("cl-x"); !strings.Contains(got, "run_as: {uid: 1000, gid: 1000}") {
		t.Errorf("refus écrit sur stderr non rapporté : %q", got)
	}
}

package core

import (
	"os"
	"path/filepath"
	"testing"
)

// #340 k8s (F8, F9) — faux kubectl : jamais de cluster ; le journal des appels dit ce qui a été demandé.

func kubeFake340(t *testing.T, body string) (Engine, string) {
	t.Helper()
	unixOnly(t)
	e := k8sEngine281(t)
	bin := t.TempDir()
	log := filepath.Join(bin, "calls.log")
	own := "case \"$*\" in *'labels.cl\\.user'*) printf '" + e.B.uid + "'; exit 0 ;; esac\n" // l'objet appartient à l'utilisateur
	script := "#!/bin/sh\necho \"ARGV: $*\" >> \"" + log + "\"\n" + own + body + "\nexit 0\n"
	_ = os.WriteFile(filepath.Join(bin, "kubectl"), []byte(script), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return e, log
}

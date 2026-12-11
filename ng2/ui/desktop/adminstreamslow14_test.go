package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Un backend lent (kubectl 3 s) ne retient pas le PREMIER état d'un flux admin : l'émetteur de la coque n'attend pas la découverte au-delà de emitRowsWait (les lignes suivent par un état complet).
func TestFluxAdminEtatSansAttendreUnBackendLent14(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("faux kubectl POSIX")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "kubectl"), []byte("#!/bin/sh\nsleep 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	s := ed255Start(t)
	if _, errMsg, res := ed255Do(t, s, "ccoupel", "clientInfo", map[string]any{}); errMsg != "" || res == nil {
		t.Fatalf("clientInfo : %s", errMsg)
	}
	time.Sleep(300 * time.Millisecond)
	ev, cancel := streamOf285(t, s, "ccoupel")
	defer cancel()
	if len(ev.wait("state", 1500*time.Millisecond)) == 0 {
		t.Errorf("aucun état dans les 1,5 s : l'émetteur attend la découverte du backend lent (évènements : %v)", ev.evs)
	}
}

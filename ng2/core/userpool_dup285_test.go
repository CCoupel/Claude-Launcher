package core

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func askLines285(lines ...string) Asker {
	var out strings.Builder
	return Asker{Out: &out, In: bufio.NewReader(strings.NewReader(strings.Join(lines, "\n") + "\n"))}
}

// Revue cycle 3 : doublon — le choix de la machine à garder ne suffit pas : la suppression de l'autre conteneur demande une confirmation explicite (« non » : rien n'est supprimé).
func TestPoolDoublonSuppressionConfirmee285(t *testing.T) {
	line := poolLine(uid285, "cat", "dup", true)
	f := newPoolFake(t, "", map[string]string{pm1: line, pm2: line})
	removed := filepath.Join(f.dir, "removed.log")
	if _, _, err := f.e.PlaceUser("cat", "dup", askLines285("1", "n")); err == nil || !strings.Contains(err.Error(), "rien n'a été supprimé") {
		t.Fatalf("réponse non : %v", err)
	}
	if b, _ := os.ReadFile(removed); len(b) != 0 {
		t.Fatalf("suppression sans confirmation : %s", b)
	}
	if _, _, err := f.e.PlaceUser("cat", "dup", askLines285("1", "")); err == nil {
		t.Error("confirmation vide acceptée")
	}
	if b, _ := os.ReadFile(removed); len(b) != 0 {
		t.Fatalf("suppression sans confirmation : %s", b)
	}
	pe, unlock, err := f.e.PlaceUser("cat", "dup", askLines285("1", "o"))
	unlock()
	if err != nil || pe.B.Host != "tcp://"+pm1+":2376" {
		t.Fatalf("confirmation : %v %q", err, pe.B.Host)
	}
}

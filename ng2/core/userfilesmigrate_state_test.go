package core

import (
	"os"
	"path/filepath"
	"testing"
)

// Revue LOT-2.3 m3 : la migration relit l'état du projet juste avant de toucher au gabarit — ouvert (ou illisible) = jamais touché.
func TestMigrationRelitEtatAvantDeToucher(t *testing.T) {
	unixOnly(t)
	dir := t.TempDir()
	script := "#!/bin/sh\n[ \"$1\" = \"-H\" ] && shift 2\ncase \"$1\" in inspect) [ -f '" + dir + "/down' ] && { echo boom >&2; exit 1; }; cat '" + dir + "/state' ;; esac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	e := Engine{rcBackend(t)}
	set := func(s string) { _ = os.WriteFile(filepath.Join(dir, "state"), []byte(s+"\n"), 0o644) }
	set("6|false")
	if !e.stillClosed("cl-x") {
		t.Error("fermé : la migration peut agir")
	}
	set("6|true")
	if e.stillClosed("cl-x") {
		t.Error("ouvert entre la découverte et le patch : jamais touché")
	}
	_ = os.WriteFile(filepath.Join(dir, "down"), nil, 0o644)
	if e.stillClosed("cl-x") {
		t.Error("état illisible : jamais touché")
	}
}

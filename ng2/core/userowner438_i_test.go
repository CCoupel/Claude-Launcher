package core

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// I1 (sécurité LOT-3) : étiquette cl.uid illisible → les commandes d'exec échouent avec un message nommé, jamais sous l'uid désiré.
func TestOwner438I1UidIllisibleEchecNomme(t *testing.T) {
	unixOnly(t)
	execUIDFallbackForTests = false
	defer func() { execUIDFallbackForTests = true }()
	e := Engine{rcBackend(t)}
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "docker"), []byte("#!/bin/sh\nexit 1\n"), 0o755)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	argv := strings.Join(e.userExecArgv("cl-i1-test", false, "id"), " ")
	if !strings.Contains(argv, errUIDUnreadable) || strings.Contains(argv, "--user=") {
		t.Errorf("échec nommé attendu, jamais d'exec sous un uid : %s", argv)
	}
	if _, _, ok := e.execUID("cl-i1-test"); ok {
		t.Error("execUID illisible doit rendre ok faux")
	}
}

// I2 (sécurité LOT-3) : la phase « owner » qui dure au-delà de la borne du launcher donne un échec nommé (le conteneur est arrêté).
func TestOwner438I2AttenteBornee(t *testing.T) {
	e := fakeDocker335(t, "8", []string{"owner"}, false)
	old := ownerWaitMax
	ownerWaitMax = func() time.Duration { return 50 * time.Millisecond }
	defer func() { ownerWaitMax = old }()
	var out bytes.Buffer
	_, err := e.waitUserReadyEnv(context.Background(), "cl-x", &out, 60*time.Second, true)
	if err == nil || !strings.Contains(err.Error(), "dépasse le délai prévu") {
		t.Fatalf("échec nommé attendu : %v", err)
	}
}

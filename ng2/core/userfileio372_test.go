package core

import (
	"os"
	"strings"
	"testing"
)

// #372 / GATE 2 P5 : le launcher n'ÉCRIT jamais hors compagnon — compagnon arrêté : refus nommé, aucune commande dans le conteneur du projet, aucune création.
func TestRepliAucuneEcritureHorsCompagnon372(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC") // état du faux docker posé par ccEngine ; le compagnon y est posé arrêté
	ccPut(t, d, ccHost(e), e.CompanionName(), "exited", CompanionLabel+"=files,cl.user="+ccUID+",cl.backend="+e.B.Name)
	err := e.writeProjectFile(UserEnvPathOf("cat", "p", "env.yaml"), []byte("image: x\n"), maxUserEnvFile, "")
	if err == nil || !strings.Contains(err.Error(), "compagnon") {
		t.Fatalf("refus nommé du compagnon attendu, vu %v", err)
	}
	for _, l := range ccCalls(t, d, "") {
		if strings.Contains(l, e.ObjectName("cat", "p")) && (strings.Contains(l, " exec ") || strings.Contains(l, " cp ")) {
			t.Errorf("aucune écriture dans le conteneur du projet : %q", l)
		}
	}
}

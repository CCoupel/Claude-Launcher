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

// Revue LOT-2.2 M2 : compagnon en pause/erreur/refusé → AUCUNE lecture de repli (refus nommé), même si le conteneur du projet tournait.
func TestLectureSansRepliQuandCompagnonEnPause372(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	ccPut(t, d, ccHost(e), e.CompanionName(), "exited", CompanionLabel+"=files,cl.user="+ccUID+",cl.backend="+e.B.Name)
	if _, _, err := e.readUserFile(UserEnvPathOf("cat", "p", "env.yaml"), maxUserEnvFile); err == nil || !strings.Contains(err.Error(), "compagnon") {
		t.Fatalf("refus nommé attendu, vu %v", err)
	}
	for _, l := range ccCalls(t, d, e.ObjectName("cat", "p")) {
		if strings.Contains(l, " exec ") || strings.Contains(l, " cp ") {
			t.Errorf("aucune lecture de repli : %q", l)
		}
	}
}

// Revue LOT-2.2 M1 : sans lecture réussie de .git/info/exclude, MarkUserInitProposed n'écrit jamais ce fichier.
func TestMarqueurInitSansEcraserExcludeSiLectureEchoue372(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	ccPut(t, d, ccHost(e), e.CompanionName(), "exited", CompanionLabel+"=files,cl.user="+ccUID+",cl.backend="+e.B.Name)
	_ = e.MarkUserInitProposed("cat", "p")
	for _, l := range ccCalls(t, d, "") {
		if strings.Contains(l, "info/exclude") || strings.Contains(l, " tee ") {
			t.Errorf("aucune écriture sans lecture réussie : %q", l)
		}
	}
}

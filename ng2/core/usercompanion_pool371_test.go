package core

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// LOT-2.1 (#371) — volume partagé des pools (décision P2/P3) : repère écrit sur la 1re machine, lu en lecture seule sur les autres.
// Refus nommé à l'enregistrement/au test ; machine injoignable ≠ non partagé ; pool d'une machine conforme d'office ; un seul compagnon.

var ccToken = regexp.MustCompile(`^[0-9a-f]{32}$`)

func TestPoolSharedVolumePartage(t *testing.T) {
	e := ccPool(t)
	d := os.Getenv("FAKE_CC")
	ccTouch(t, d, "shared")
	r := e.PoolShared(ccCtx(t))
	if r.Kind != "shared" {
		t.Fatalf("volume partagé : Kind = %q (%s), « shared » attendu", r.Kind, r.Msg)
	}
	b, err := os.ReadFile(filepath.Join(d, "space", "PROJETS", ".cl-companion", "id"))
	if err != nil {
		t.Fatalf("le repère n'a pas été écrit : %v", err)
	}
	if !ccToken.MatchString(strings.TrimSpace(string(b))) {
		t.Errorf("repère = %q : jeton aléatoire de 128 bits (32 hex) attendu", b)
	}
	runs := ccRuns(t, d)
	if len(runs) < 2 {
		t.Fatalf("un conteneur éphémère par machine attendu, %d vu(s)", len(runs))
	}
	for _, l := range runs {
		if !strings.Contains(l, "--rm") || !strings.Contains(l, "--network none") {
			t.Errorf("conteneur éphémère sans réseau et supprimé après usage : %q", l)
		}
	}
	if !strings.Contains(runs[len(runs)-1], "readonly") && !strings.Contains(runs[len(runs)-1], ":ro") {
		t.Errorf("la lecture du repère sur les autres machines est en lecture seule : %q", runs[len(runs)-1])
	}
	if n := len(ccVerb(t, d, "exec")); n != 0 {
		t.Errorf("aucun projet n'est démarré ni touché par la vérification : %d exec", n)
	}
}

func TestPoolSharedVolumeLocalRefuseEtNomme(t *testing.T) {
	e := ccPool(t)
	d := os.Getenv("FAKE_CC") // pas de fichier « shared » : chaque machine a son dossier
	r := e.PoolShared(ccCtx(t))
	if r.Kind != "refused" {
		t.Fatalf("volume local : Kind = %q, « refused » attendu", r.Kind)
	}
	m2 := e.B.machine(e.B.Hosts[1])
	for _, want := range []string{"maison", "projets-alice", "n'est pas partagé", m2} {
		if !strings.Contains(r.Msg, want) {
			t.Errorf("message de refus : %q attendu dans %q", want, r.Msg)
		}
	}
	if r.Remedy == "" || !strings.Contains(strings.ToLower(r.Remedy), "partagé") {
		t.Errorf("le remède (volume partagé NFS, MooseFS…) doit être nommé : %q", r.Remedy)
	}
	if n := len(ccRuns(t, d)); n == 0 {
		t.Error("le repère est vérifié par conteneurs éphémères")
	}
}

// Machine injoignable : l'état est « injoignable », JAMAIS un faux refus « non partagé ».
func TestPoolSharedMachineInjoignablePasDeFauxRefus(t *testing.T) {
	e := ccPool(t)
	d := os.Getenv("FAKE_CC")
	if err := os.WriteFile(filepath.Join(d, "down"), []byte(e.B.Hosts[1]+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := e.PoolShared(ccCtx(t))
	if r.Kind != "unreachable" {
		t.Fatalf("machine injoignable : Kind = %q (%s), « unreachable » attendu", r.Kind, r.Msg)
	}
	if strings.Contains(r.Msg, "n'est pas partagé") {
		t.Errorf("faux refus : %q", r.Msg)
	}
}

func TestPoolSharedUneSeuleMachineConformeDOffice(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	if r := e.PoolShared(ccCtx(t)); r.Kind != "single" {
		t.Errorf("une machine : Kind = %q, « single » attendu", r.Kind)
	}
	if n := len(ccCalls(t, d, "")); n != 0 {
		t.Errorf("aucun appel docker pour une machine : %d", n)
	}
}

// Pool refusé : le compagnon n'est JAMAIS créé ; pool conforme : UN seul compagnon, sur une machine.
func TestPoolCompagnonRefuseOuUnique(t *testing.T) {
	e := ccPool(t)
	d := os.Getenv("FAKE_CC")
	if err := e.ReconcileCompanion(ccCtx(t), true, false, false); !errors.Is(err, ErrCompanionRefused) {
		t.Errorf("pool non partagé : ErrCompanionRefused attendu, vu %v", err)
	}
	for _, l := range ccVerb(t, d, "run") {
		if strings.Contains(l, "--name "+CompanionObjName(ccUID, e.B.Name)) {
			t.Errorf("compagnon créé sur un pool refusé : %q", l)
		}
	}
	ccTouch(t, d, "shared")
	for i := 0; i < 3; i++ {
		if err := e.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
			t.Fatalf("pool partagé : %v", err)
		}
	}
	n := 0
	for _, l := range ccVerb(t, d, "run") {
		if strings.Contains(l, "--name "+CompanionObjName(ccUID, e.B.Name)) {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d compagnon(s) créé(s) pour le pool, 1 attendu", n)
	}
}

// Repli du compagnon de pool : si sa machine devient injoignable, il est recréé ailleurs ; deux compagnons au même moment sont sans danger
// (l'ancien est supprimé à son retour).
func TestPoolCompagnonRecreeSurAutreMachine(t *testing.T) {
	e := ccPool(t)
	d := os.Getenv("FAKE_CC")
	ccTouch(t, d, "shared")
	h0, h1 := e.B.Hosts[0], e.B.Hosts[1]
	ccPut(t, d, h0, CompanionObjName(ccUID, e.B.Name), "running", "cl.companion=files,cl.user="+ccUID+",cl.backend="+e.B.Name+",cl.companion.def="+e.companionDef(e.companionImage(), true))
	if err := os.WriteFile(filepath.Join(d, "down"), []byte(h0+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
		t.Fatalf("machine du compagnon injoignable : recréation ailleurs attendue : %v", err)
	}
	if _, err := os.Stat(filepath.Join(d, "h", sanitizeHost(h1), CompanionObjName(ccUID, e.B.Name))); err != nil {
		t.Errorf("compagnon attendu sur %s : %v", h1, err)
	}
}

func sanitizeHost(h string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, h)
}

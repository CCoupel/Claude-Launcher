package core

import "testing"

// #444 : l'uid ne fait plus partie de l'empreinte du compagnon, et les recréations automatiques sont plafonnées.

func TestCompanion444DefIndependanteDeLUid(t *testing.T) {
	e := ccEngine(t)
	im := e.companionImage()
	want := e.companionDef(im)
	for _, u := range []int64{1000, 2000, 3000} {
		b := e.B
		b.usr = &UserRes{RunAs: &RunAsConf{UID: u, GID: u}}
		if got := (Engine{b}).companionDef(im); got != want {
			t.Errorf("uid %d : empreinte %q ≠ %q (un changement d'uid ne doit pas recréer le compagnon)", u, got, want)
		}
	}
}

func TestCompanion444PlafondDeRecreations(t *testing.T) {
	e := ccEngine(t)
	c := e.supervisor()
	c.mu.Lock()
	c.recreated, c.loopOn, c.cfgKick = nil, false, false
	c.mu.Unlock()
	for i := 0; i < companionRecreateMax; i++ {
		if !e.recreateAllowed(c, "2.old") {
			t.Fatalf("recréation %d refusée avant le plafond", i+1)
		}
	}
	if e.recreateAllowed(c, "2.old") {
		t.Fatal("4e recréation « obsolete » dans l'heure acceptée")
	}
	if !(CompanionState{Kind: "error", ErrKind: "loop"}).Usable() {
		t.Error("l'état loop doit rester utilisable (compagnon en marche)")
	}
	c.mu.Lock()
	c.cfgKick = true
	c.mu.Unlock()
	if !e.recreateAllowed(c, "2.old") { // passe « config » : ne compte pas
		t.Error("une recréation « config » ne doit pas être plafonnée")
	}
	c.mu.Lock()
	c.cfgKick, c.recreated, c.loopOn = false, nil, false
	c.mu.Unlock()
}

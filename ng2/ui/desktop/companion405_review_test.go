package desktop

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// #405 — réserves de la revue LOT-1 : ancien site retenté, passe qui panique, arrêt avec le serveur.

// Ancien site injoignable au changement d'adresse : l'ancien compagnon est retenté à la passe suivante (jamais orphelin tant que le site revient).
func TestAncienSiteRetenteALaPasseSuivante405(t *testing.T) {
	c := co405Start(t)
	if _, res, e := c.add(t, c.be, host405a); e != "" || res["ok"] != true {
		t.Fatalf("ajout : %v %s", res, e)
	}
	c.wait(t, "compagnon sur l'ancien site", 10*time.Second, func() bool { return len(c.objs(host405a)) == 1 })
	if err := os.WriteFile(filepath.Join(c.d, "down"), []byte(host405a+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changeHost405(t, c, host405b)
	c.wait(t, "nouveau site créé", 15*time.Second, func() bool { return len(c.objs(host405b)) == 1 })
	if n := len(c.objs(host405a)); n != 1 {
		t.Fatalf("ancien site injoignable : son compagnon reste en place pour l'instant, %d vu(s)", n)
	}
	if err := os.Remove(filepath.Join(c.d, "down")); err != nil { // l'ancien site répond de nouveau
		t.Fatal(err)
	}
	changeHost405(t, c, host405b) // nouvelle écriture : nouvelle passe
	c.wait(t, "ancien compagnon enfin supprimé", 15*time.Second, func() bool { return len(c.objs(host405a)) == 0 })
	if n := len(c.objs(host405b)); n != 1 {
		t.Errorf("le compagnon du nouveau site reste unique : %d", n)
	}
}

// Une panique dans une passe ne bloque pas les suivantes de l'identité.
func TestPassePaniqueNeBloquePasLIdentite405(t *testing.T) {
	s := newCompanionSup(nil, func() []knownIdentity { return nil }) // hub nil : la passe panique
	id, err := core.NewIdentity("github-1111")
	if err != nil {
		t.Fatal(err)
	}
	k := knownIdentity{sp: id}
	s.request(context.Background(), k, true) // ne propage pas la panique
	s.mu.Lock()
	st := s.state[id.ID]
	s.mu.Unlock()
	st.ctl.Lock()
	running, again := st.running, st.again
	st.ctl.Unlock()
	if running || again {
		t.Fatalf("après une panique la passe doit être libérée : running=%v again=%v", running, again)
	}
	s.request(context.Background(), k, false) // la suivante part (et panique à son tour, sans rien bloquer)
}

// Les passes s'arrêtent avec le serveur.
func TestPassesArretentAvecLeServeur405(t *testing.T) {
	s := newCompanionSup(&spaceHub{}, func() []knownIdentity { return nil })
	stop := make(chan struct{})
	s.bind(stop)
	ctx := s.baseCtx()
	if ctx.Err() != nil {
		t.Fatal("contexte actif tant que le serveur tourne")
	}
	close(stop)
	select {
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("le contexte des passes doit s'arrêter avec le serveur")
	}
}

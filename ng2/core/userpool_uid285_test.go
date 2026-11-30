package core

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

// Audit sécurité delta cycle 3, n1 : les plafonds d'appels de pool sont PAR utilisateur — sans identité, refus ; un utilisateur qui sature ses places ne gêne pas un autre.
func TestPoolSlotRefuseSansIdentite285(t *testing.T) {
	if _, err := (BackendConf{}).poolSlot(); err == nil || !strings.Contains(err.Error(), "identité") {
		t.Errorf("sans uid : %v", err)
	}
}

func TestPoolSlotsParUtilisateur285(t *testing.T) {
	a, b := BackendConf{uid: "github-501"}, BackendConf{uid: "github-502"}
	var held []func()
	for i := 0; i < poolProcPerUser; i++ {
		rel, err := a.poolSlot()
		if err != nil {
			t.Fatalf("place %d de l'utilisateur A : %v", i, err)
		}
		held = append(held, rel)
	}
	defer func() {
		for _, r := range held {
			r()
		}
	}()
	// B passe tout de suite pendant que A a saturé ses places
	done := make(chan error, 1)
	go func() {
		rel, err := b.poolSlot()
		if err == nil {
			rel()
		}
		done <- err
	}()
	if err := <-done; err != nil {
		t.Errorf("l'utilisateur B est gêné par A : %v", err)
	}
	// A, lui, attend : une 7e place n'est pas donnée tant qu'une des 6 n'est pas rendue
	got := make(chan struct{})
	go func() {
		if rel, err := a.poolSlot(); err == nil {
			rel()
		}
		close(got)
	}()
	select {
	case <-got:
		t.Error("A a obtenu plus de places que son plafond")
	default:
	}
	held[0]()
	held = held[1:]
	<-got
}

// backendTest : l'identité du pool testé est celle de l'espace qui le teste (jamais un sémaphore commun), donc deux utilisateurs ne se gênent pas.
func TestPoolBackendTestPorteLUID285(t *testing.T) {
	f := poolCounterFake(t, 3)
	sp := f.e.B.spaceForTest()
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			steps := sp.TestBackend(BackendEntry{Name: "d", Type: "docker", Pool: "big", Host: "tcp://{}:2376"})
			for _, s := range steps {
				if strings.Contains(s.Detail, "identité de l'utilisateur absente") {
					t.Errorf("uid non renseigné dans TestBackend : %s", fmt.Sprint(s))
				}
			}
		}()
	}
	wg.Wait()
}

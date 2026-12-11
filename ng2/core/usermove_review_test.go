package core

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestUserMoveCtrVraieErreurDeCreationGardeLAncienObjet(t *testing.T) {
	for _, msg := range []string{"namespace n'existe pas", "image inexistante", "pvc n'existe pas"} {
		removed := false
		err := ctrStep(false, func() error { return errors.New(msg) }, func() error { return nil }, func() error { return nil }, func() error { removed = true; return nil })
		if err == nil || removed {
			t.Errorf("%q : err=%v, ancien objet retiré=%v (jamais retiré sur une vraie erreur)", msg, err, removed)
		}
	}
	// nom pris par un objet qui n'est pas le nôtre : échec, ancien conservé
	removed := false
	if err := ctrStep(false, func() error { return ErrNameTaken }, func() error { return errors.New("autre") }, func() error { return nil }, func() error { removed = true; return nil }); err == nil || removed {
		t.Errorf("objet tiers : err=%v retiré=%v", err, removed)
	}
	// reprise : l'objet existant est le nôtre → l'ancien est retiré
	removed = false
	if err := ctrStep(false, func() error { return ErrNameTaken }, func() error { return nil }, func() error { return nil }, func() error { removed = true; return nil }); err != nil || !removed {
		t.Errorf("reprise : err=%v retiré=%v", err, removed)
	}
}

func TestUserMoveReservationAtomique(t *testing.T) {
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	sp, err := NewIdentity("github-77")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	wins := 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ent := MoveEntry{ID: newMoveID(), From: "cat/p", To: "cat/q", Backend: "d", Done: []string{}}
			if busy, err := sp.claimMove(ent); err == nil && busy == nil {
				mu.Lock()
				wins++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if n := len(sp.PendingMoves()); wins != 1 || n != 1 {
		t.Errorf("réservations gagnantes %d, entrées %d (une seule attendue)", wins, n)
	}
}

func TestUserFilesParseRangeFichierVide(t *testing.T) {
	if _, _, ok := parseRange("bytes=-5", 0); ok {
		t.Error("bytes=-5 sur un fichier vide doit être refusé (416)")
	}
	if o, n, ok := parseRange("bytes=-5", 3); !ok || o != 0 || n != 3 {
		t.Errorf("bytes=-5 sur 3 octets = %d,%d,%v", o, n, ok)
	}
}

func TestUserMoveDestinationExistanteRefuseSansEffet(t *testing.T) {
	f := cf13Start(t)
	dst := filepath.Join(f.d, "space", ccUID, "PROJETS", "cat", "autre")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dst, "a.txt"), []byte("dest"), 0o644)
	if err := f.pf.Move(f.ctx, "cat", "proj", "cat", "autre"); err == nil {
		t.Fatal("déplacement vers une destination existante accepté")
	}
	if b, _ := os.ReadFile(filepath.Join(f.proj, "env.yaml")); len(b) == 0 {
		t.Error("source modifiée")
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "a.txt")); string(b) != "dest" {
		t.Error("destination modifiée")
	}
}

// Un backend de la PLATEFORME (uid posé par LoadBackends) avec hôte garde sa ligne de commande d'origine : ni environnement nettoyé, ni TLS cherché dans un coffre vide.
func TestPlateformeDockerAvecHoteInchangee(t *testing.T) {
	b := BackendConf{Name: "d", Type: "docker", Host: "tcp://10.1.2.3:2376", uid: "github-9"}
	got := Engine{b}.cli("ps")
	want := append(engineArgv("docker", "", "tcp://10.1.2.3:2376"), "ps")
	if len(got) != len(want) {
		t.Fatalf("argv = %v, attendu %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("argv = %v, attendu %v", got, want)
		}
	}
	if err := b.userHostGate(); err != nil {
		t.Errorf("hôte de la plateforme soumis au contrôle réseau d'un utilisateur : %v", err)
	}
}

// Retour arrière après « nom pris par un objet qui n'est pas à nous » : l'objet étranger de la destination n'est JAMAIS retiré.
func TestUserMoveRetourArriereNeRetirePasUnObjetEtranger(t *testing.T) {
	removed := false
	err := ctrStep(true, func() error { return nil }, func() error { return nil }, func() error { return errors.New("cl.user d'un autre") }, func() error { removed = true; return nil })
	if err != nil || removed {
		t.Errorf("undo sur objet étranger : err=%v retiré=%v", err, removed)
	}
	removed = false
	if err := ctrStep(true, func() error { return nil }, func() error { return nil }, func() error { return nil }, func() error { removed = true; return nil }); err != nil || !removed {
		t.Errorf("undo sur objet à nous : err=%v retiré=%v", err, removed)
	}
}

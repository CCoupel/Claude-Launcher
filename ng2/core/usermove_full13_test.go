package core

import (
	"os"
	"path/filepath"
	"testing"
)

// LOT-1.3 (#381) — déplacement COMPLET d'un projet d'identité sur le faux docker : dossier (compagnon) + objet recréé aux nouveaux labels, journal vidé ; refus sans effet.
func TestUserMoveComplet13(t *testing.T) {
	f := cf13Start(t)
	sp, err := NewIdentity(ccUID)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.e.CreateUserProject("cat", "proj", "docker.io/library/debian:12"); err != nil {
		t.Fatalf("création : %v", err)
	}
	r := sp.MoveProjectJournaled(f.ctx, f.e, "cat", "proj", "autre", "renomme")
	if !r.OK {
		t.Fatalf("déplacement : %+v", r)
	}
	dst := filepath.Join(f.d, "space", ccUID, "PROJETS", "autre", "renomme", "env.yaml")
	if _, err := os.Stat(dst); err != nil {
		t.Errorf("dossier absent de la destination : %v", err)
	}
	if _, err := os.Stat(f.proj); err == nil {
		t.Error("la source existe encore")
	}
	if len(sp.PendingMoves()) != 0 {
		t.Errorf("journal non vide : %+v", sp.PendingMoves())
	}
	if err := f.e.ownerOf(f.e.ObjectName("cat", "proj")); err == nil {
		if objs, _ := f.e.listObjects(); len(objs) > 0 {
			for _, o := range objs {
				if o.Name == f.e.ObjectName("cat", "proj") {
					t.Error("objet d'origine encore présent")
				}
			}
		}
	}
	found := false
	objs, _ := f.e.listObjects()
	for _, o := range objs {
		if o.Name == f.e.ObjectName("autre", "renomme") {
			found = true
		}
	}
	if !found {
		t.Errorf("objet de destination absent : %+v", objs)
	}
	// refus : même emplacement, nom invalide — aucun effet, aucune entrée
	for _, c := range [][2]string{{"autre", "renomme"}, {"..", "x"}, {"a", "../b"}} {
		if r := sp.MoveProjectJournaled(f.ctx, f.e, "autre", "renomme", c[0], c[1]); r.OK || r.Msg == "" {
			t.Errorf("%v : %+v, refus nommé attendu", c, r)
		}
	}
	if len(sp.PendingMoves()) != 0 {
		t.Errorf("un refus a laissé une entrée : %+v", sp.PendingMoves())
	}
}

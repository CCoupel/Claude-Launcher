package core

// LOT-3.3 cycle 3, C9 (#285) — placement des projets d'un utilisateur sur un pool : isolement, création et question (complète userpool_run285_test.go, sans le dupliquer).
// Fixture : newPoolFake (faux docker par machine).

import (
	"os"
	"strings"
	"testing"
)

const otherUID285 = "github-88"

// Isolement : le conteneur d'un AUTRE utilisateur, de même catégorie et nom, sur une machine du pool n'est jamais « le mien » : ni gardé, ni compté comme doublon,
// ni listé ; il pèse seulement dans la charge brute de la machine.
func TestPoolIsolationOtherUserNeverMine285(t *testing.T) {
	foreign := poolLine(otherUID285, "cat", "mine", true)
	f := newPoolFake(t, "", map[string]string{pm1: foreign, pm2: ""})
	ps, _, err := f.e.DiscoverUserProjectsPool()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		if p.Project == "mine" {
			t.Errorf("projet d'un autre utilisateur listé : %+v", p)
		}
	}
	// un nouveau projet « mine » n'est pas un doublon et n'est pas gardé sur la machine du conteneur étranger
	if _, unlock, err := f.e.PlaceUser("cat", "mine", Asker{}); err != nil {
		t.Errorf("placement refusé à cause du conteneur d'un autre : %v", err)
	} else {
		unlock()
	}
	// le même nom sur deux machines pour DEUX utilisateurs différents n'est pas un doublon
	f2 := newPoolFake(t, "", map[string]string{pm1: poolLine(uid285, "cat", "same", true), pm2: poolLine(otherUID285, "cat", "same", true)})
	pe, unlock, err := f2.e.PlaceUser("cat", "same", Asker{})
	if err != nil || pe.B.Host != "tcp://"+pm1+":2376" {
		t.Errorf("deux utilisateurs, même nom : %v %q, attendu la machine du MIEN (m1) sans doublon", err, pe.B.Host)
	} else {
		unlock()
	}
}

// Création : le nom est unique sur TOUTES les machines du pool ; le quota de projets compte tous les projets du pool.
func TestPoolCreateNameUniqueAcrossMachines285(t *testing.T) {
	f := newPoolFake(t, "", map[string]string{pm1: "", pm2: poolLine(uid285, "cat", "pris", false)})
	if err := f.e.poolCreatePrecheck("cat", "pris"); err == nil || !strings.Contains(err.Error(), "déjà") {
		t.Errorf("nom déjà pris sur m2 : %v", err)
	}
	if err := f.e.poolCreatePrecheck("cat", "libre"); err != nil {
		t.Errorf("nom libre refusé : %v", err)
	}
	t.Setenv(UsersMaxProjectsVar, "1")
	if err := f.e.poolCreatePrecheck("cat", "libre"); err == nil {
		t.Error("quota de projets non appliqué à l'ensemble du pool")
	}
}

// Question « démarrer quand même ? » : seul « o » (ou « y ») démarre ; non, vide ou erreur de lecture annulent ; rien n'est supprimé ni créé.
func TestPoolUnreachableQuestionAnswers285(t *testing.T) {
	for answer, wantErr := range map[string]bool{"o": false, "y": false, "n": true, "": true, "oui peut-etre": true} {
		f := newPoolFake(t, "", map[string]string{pm1: "-", pm2: ""})
		pe, unlock, err := f.e.PlaceUser("cat", "nouveau", ask285(answer))
		if (err != nil) != wantErr {
			t.Errorf("réponse %q : %v (erreur attendue : %v)", answer, err, wantErr)
		}
		if err == nil {
			unlock()
			if pe.B.Host != "tcp://"+pm2+":2376" {
				t.Errorf("réponse %q : machine %q, attendu la joignable (m2)", answer, pe.B.Host)
			}
		} else if !strings.Contains(err.Error(), "ouverture annulée") {
			t.Errorf("réponse %q : message %q", answer, err)
		}
	}
	// sans terminal : la réponse est non
	f := newPoolFake(t, "", map[string]string{pm1: "-", pm2: ""})
	if _, _, err := f.e.PlaceUser("cat", "x", Asker{}); err == nil {
		t.Error("sans terminal : démarrage accepté sur une machine douteuse")
	}
}

// La trace de l'utilisateur ne change pas de forme : aucun champ de machine, ni après un placement.
func TestPoolTraceHasNoMachineField285(t *testing.T) {
	f := newPoolFake(t, "", map[string]string{pm1: "", pm2: ""})
	sp := f.e.B.spaceForTest()
	if err := sp.RecordTrace(Trace{Backend: "d", Category: "cat", Project: "p"}); err != nil {
		t.Fatal(err)
	}
	if _, unlock, err := f.e.PlaceUser("cat", "p", Asker{}); err == nil {
		unlock()
	}
	b, _ := readFileString285(sp.TracesPath())
	for _, bad := range []string{"machine", "host", pm1, pm2} {
		if strings.Contains(b, bad) {
			t.Errorf("traces.json contient « %s » : la machine n'est jamais enregistrée (règle v6)\n%s", bad, b)
		}
	}
}

func readFileString285(p string) (string, error) { b, err := os.ReadFile(p); return string(b), err }

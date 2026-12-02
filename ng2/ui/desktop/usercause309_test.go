package desktop

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// #309 (M1 B) — la ligne du projet porte failKind / failMsg / failAt (affichage seulement) ; absents quand il n'y a pas de cause (omitempty : snapshot inchangé pour les projets sains).
func TestUserRowCarriesFailFields309(t *testing.T) {
	typ := reflect.TypeOf(userRow{})
	want := map[string]bool{"failKind": false, "failMsg": false, "failAt": false}
	for i := 0; i < typ.NumField(); i++ {
		tag := typ.Field(i).Tag.Get("json")
		name, opts, _ := strings.Cut(tag, ",")
		if _, ok := want[name]; ok {
			want[name] = true
			if !strings.Contains(opts, "omitempty") {
				t.Errorf("%s sans omitempty (snapshot alourdi pour les projets sains)", name)
			}
		}
	}
	for k, found := range want {
		if !found {
			t.Errorf("champ json %q absent de userRow", k)
		}
	}
	b, _ := json.Marshal(userRow{})
	if strings.Contains(string(b), "fail") {
		t.Errorf("projet sain : champs de cause présents : %s", b)
	}
}

// côté client (app.js RÉEL) : pastille, carte ÉTAT, échappement (nit 6 de #320 inclus).
func TestClientCauseArret309(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "cause_arret309.js"), filepath.Join(wd, "frontend", "app.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("simulation : %v\n%s", err, out)
	}
}

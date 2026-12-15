package core

import "testing"

// #408 : la conversion YAML → JSON ne change pas l'empreinte du bootstrap (aucun conteneur ne rejoue son setup).
func TestConf408EmpreinteBootstrapInchangeeParLaConversion(t *testing.T) {
	d := proj408(t, "image: debian:12\npackages: [jq]\nsetup:\n  - echo ok # commentaire\n", projTpl408)
	approve408(t, d)
	before, err := LoadEnv(d) // lit et convertit
	if err != nil {
		t.Fatal(err)
	}
	if !exists408(EnvPath(d)) {
		t.Fatal("converti")
	}
	after, err := LoadEnv(d)
	if err != nil || before.hash() != after.hash() {
		t.Fatalf("empreinte stable après conversion : %v", err)
	}
}

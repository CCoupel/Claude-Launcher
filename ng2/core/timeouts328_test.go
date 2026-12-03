package core

import (
	"strings"
	"testing"
)

// v7.1.1 LOT-4 (#328) — `timeouts` (contrat §7 bis, P6) sur l'API réelle : EnvSpec.Timeouts (EnvTimeouts), TimeoutsEffective(), CheckTimeouts(), UserReadyCeiling().
// Validation par niveau à l'analyse (parseEnvFileStrict) ; règle setup ≥ setup_command sur l'effectif fusionné.

func TestTimeouts328Defaults(t *testing.T) {
	p, sc, s := EnvSpec{}.TimeoutsEffective()
	if p != 300 || sc != 300 || s != 900 {
		t.Errorf("défauts = %d/%d/%d, attendu 300/300/900", p, sc, s)
	}
}

// « Le plus précis l'emporte, clé par clé » : projet, sinon template, sinon commun, sinon défaut.
func TestTimeouts328MergeKeyByKey(t *testing.T) {
	common := lvl328(t, "timeouts: {packages: 600, setup: 1200, setup_command: 100}\n")
	tmpl := lvl328(t, "timeouts: {packages: 700}\n")
	proj := lvl328(t, "timeouts: {setup_command: 60}\n")
	p, sc, s := MergeUserEnv(common, tmpl.withProject(proj)).TimeoutsEffective()
	if p != 700 || s != 1200 || sc != 60 {
		t.Errorf("packages=%d setup=%d setup_command=%d, attendu 700/1200/60 (projet > template > commun)", p, s, sc)
	}
	// une clé absente d'un niveau ne remet pas le défaut : le niveau moins précis s'applique
	p, _, s = MergeUserEnv(lvl328(t, "timeouts: {packages: 600}\n"), lvl328(t, "setup: [x]\n")).TimeoutsEffective()
	if p != 600 || s != 900 {
		t.Errorf("commun seul : packages=%d setup=%d", p, s)
	}
	// le projet seul remplace le template pour une même clé
	p, _, _ = lvl328(t, "timeouts: {packages: 100}\n").withProject(lvl328(t, "timeouts: {packages: 200}\n")).TimeoutsEffective()
	if p != 200 {
		t.Errorf("template 100 + projet 200 = %d", p)
	}
}

// Chaque niveau est validé (bornes, clés, entiers) AVANT la fusion : refus nommés à l'ouverture (template, projet).
func TestTimeouts328PerLevelValidation(t *testing.T) {
	for _, c := range []struct{ y, frag string }{
		{"timeouts: {packages: 5}", "timeouts.packages"},
		{"timeouts: {packages: 99999}", "timeouts.packages"},
		{"timeouts: {foo: 10}", "timeouts.foo"},
		{"timeouts: {setup_command: 5}", "timeouts.setup_command"},
		{"timeouts: {setup: 29, setup_command: 10}", "timeouts.setup"},
		{"timeouts: {packages: 1.5}", "timeouts.packages"},
		{"timeouts: {packages: abc}", "timeouts.packages"},
		{"timeouts: {setup: 100}", "timeouts.setup"}, // setup_command effectif = 300 par défaut
	} {
		for _, file := range []string{"env.yaml", "env-template.yaml"} {
			_, err := userEnvFromFiles(map[string][]byte{file: []byte(c.y + "\n")})
			if err == nil || !strings.Contains(err.Error(), c.frag) {
				t.Errorf("%s dans %s : %v (attendu un refus citant %s)", c.y, file, err, c.frag)
			}
		}
	}
	if _, err := userEnvFromFiles(map[string][]byte{"env.yaml": []byte("timeouts: {packages: 30}\n"), "env-template.yaml": []byte("timeouts: {setup: 3600}\n")}); err != nil {
		t.Errorf("bornes incluses refusées : %v", err)
	}
}

// setup ≥ setup_command vaut sur l'EFFECTIF fusionné (commun setup_command 600, projet setup 300 → refus), pas seulement par fichier.
func TestTimeouts328CheckMergedOrder(t *testing.T) {
	merged := MergeUserEnv(lvl328(t, "timeouts: {setup_command: 600, setup: 900}\n"), lvl328(t, "timeouts: {setup: 700, setup_command: 650}\n"))
	if err := merged.CheckTimeouts(); err != nil {
		t.Errorf("700 ≥ 650 refusé : %v", err)
	}
	// chaque niveau valide seul, mais l'effectif fusionné ne l'est pas : commun {setup_command: 600} (setup 900), projet {setup: 300, setup_command: 100}... construit à la main
	a := EnvSpec{Timeouts: EnvTimeouts{"setup_command": 600}}
	b := EnvSpec{Timeouts: EnvTimeouts{"setup": 300}}
	if err := MergeUserEnv(a, b).CheckTimeouts(); err == nil {
		t.Error("setup effectif (300) < setup_command effectif (600) accepté")
	}
}

// Plafond d'attente du launcher = 60 + 120 + 90 + packages + setup + 60 : 1 530 s avec les défauts, 5 730 s au maximum.
func TestTimeouts328ReadyCeiling(t *testing.T) {
	if got := (EnvSpec{}).UserReadyCeiling(); got != 1530 {
		t.Errorf("plafond par défaut = %d, attendu 1530", got)
	}
	max := EnvSpec{Timeouts: EnvTimeouts{"packages": 1800, "setup": 3600}}
	if got := max.UserReadyCeiling(); got != 5730 {
		t.Errorf("plafond maximal = %d, attendu 5730", got)
	}
	if got := (EnvSpec{Timeouts: EnvTimeouts{"packages": 30, "setup": 30, "setup_command": 10}}).UserReadyCeiling(); got != 390 {
		t.Errorf("plafond minimal = %d, attendu 390", got)
	}
}

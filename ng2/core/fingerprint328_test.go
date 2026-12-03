//go:build lot4api

package core

import (
	"strings"
	"testing"
)

// v7.1.1 LOT-4 (#328) — empreinte `cl.env`. Sous le tag `lot4api` tant que `UserEnvFingerprint` n'existe pas (à retirer à la livraison).
//
// API supposée : func UserEnvFingerprint(env EnvSpec) string — 16 hex, sur la forme canonique FUSIONNÉE (paquets canoniques, setup, on_start, watch,
// timeouts effectifs), jamais sur les octets des fichiers. Annotation k8s / label docker `cl.env=<empreinte>` sur l'objet (§5 bis).

// Empreinte cl.env : convertir `packages_by_manager` en forme unique ne la change PAS (ni recréation, ni re-jeu du setup).
func TestUserEnvFingerprint328StableOnConversion(t *testing.T) {
	old := MergeUserEnv(EnvSpec{}, lvl328(t, "packages_by_manager:\n  apt: [gh]\n  yum: [x]\nsetup: [s]\n"))
	neu := MergeUserEnv(EnvSpec{}, lvl328(t, "# écrit par l'interface\npackages:\n  - apt:gh\n  - dnf:x\nsetup:\n  - s\n"))
	if a, b := UserEnvFingerprint(old), UserEnvFingerprint(neu); a != b {
		t.Errorf("la conversion change l'empreinte : %s ≠ %s", a, b)
	}
	// forme canonique, pas octets : commentaires, alias yum → dnf, ordre des clés YAML
	a := UserEnvFingerprint(MergeUserEnv(EnvSpec{}, lvl328(t, "packages: [yum:x]\nsetup: [s]\n")))
	b := UserEnvFingerprint(MergeUserEnv(EnvSpec{}, lvl328(t, "setup: [s]\n# note\npackages: [dnf:x]\n")))
	if a != b {
		t.Errorf("l'empreinte dépend des octets : %s ≠ %s", a, b)
	}
	if len(a) != 16 {
		t.Errorf("empreinte = %q, attendu 16 hex", a)
	}
}

// Tout ce qui change le démarrage change l'empreinte (un champ oublié laisserait un conteneur périmé sans le signaler).
func TestUserEnvFingerprint328CoversStartup(t *testing.T) {
	base := "packages: [gh]\nsetup: [s1]\nwatch: [a.txt]\ntimeouts: {packages: 600}\n"
	fp := func(y string) string { return UserEnvFingerprint(MergeUserEnv(EnvSpec{}, lvl328(t, y))) }
	ref := fp(base)
	if fp(base) != ref {
		t.Fatal("empreinte non déterministe")
	}
	for name, y := range map[string]string{
		"paquet ajouté":    strings.Replace(base, "[gh]", "[gh, jq]", 1),
		"préfixe changé":   strings.Replace(base, "[gh]", "[apt:gh]", 1),
		"setup changé":     strings.Replace(base, "[s1]", "[s2]", 1),
		"setup ajouté":     strings.Replace(base, "[s1]", "[s1, s2]", 1),
		"watch changé":     strings.Replace(base, "a.txt", "b.txt", 1),
		"timeouts changés": strings.Replace(base, "600", "601", 1),
		"timeouts retirés": strings.Replace(base, "timeouts: {packages: 600}\n", "", 1),
		"timeout ajouté":   base + "",
	} {
		if name == "timeout ajouté" {
			y = strings.Replace(base, "{packages: 600}", "{packages: 600, setup: 1000}", 1)
		}
		if fp(y) == ref {
			t.Errorf("%s : l'empreinte ne change pas", name)
		}
	}
	// on_start ne relance rien (rejoué à chaque session) mais fait partie de l'environnement : seul le démarrage compte — pas d'assertion
}

// Les niveaux sont fusionnés AVANT l'empreinte : un paquet déplacé du projet vers le commun ne change pas le conteneur voulu.
func TestUserEnvFingerprint328OnMergedForm(t *testing.T) {
	a := UserEnvFingerprint(MergeUserEnv(lvl328(t, "packages: [a]\n"), lvl328(t, "packages: [b]\n")))
	b := UserEnvFingerprint(MergeUserEnv(lvl328(t, "packages: [a, b]\n"), EnvSpec{}))
	if a != b {
		t.Errorf("même fusion, empreintes différentes : %s ≠ %s", a, b)
	}
}

// Transport (§5 bis) : l'empreinte est posée en `cl.env` sur l'objet (annotation k8s, label docker), et les valeurs ne figurent jamais dans le manifeste ni l'argv.
func TestUserEnvFingerprint328OnObjects(t *testing.T) {
	e := k8sEngine281(t)
	e.B.PVC = "projets"
	e.B.Volume = "vol328"
	env := EnvSpec{Image: "debian:12", Packages: []string{"gh", "apt:jq"}, Setup: []string{"echo s"}}
	fp := UserEnvFingerprint(env)
	m, err := e.userManifest("/space/PROJETS/toto/test", env)
	if err != nil || !strings.Contains(string(m), `"cl.env":"`+fp+`"`) {
		t.Errorf("annotation cl.env absente du manifeste (%v)", err)
	}
	args, err := e.userRunArgs("cl-test328", "/space/PROJETS/toto/test", env)
	if err != nil || !strings.Contains(strings.Join(args, "\x00"), "--label=cl.env="+fp) {
		t.Errorf("label cl.env absent des arguments docker (%v)", err)
	}
}

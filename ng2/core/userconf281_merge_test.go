package core

// LOT-3.3 (#281) cycle 2, C4 — fusion des environnements et variables de session de l'utilisateur (contracts/user-backends.md §7 bis) :
// commun de l'utilisateur → template → projet (le projet l'emporte, les listes s'ajoutent dans cet ordre) ; EXTRA_ENVS par stdin seulement.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Fusion commun → projet : image du projet gagnante, listes concaténées commun d'abord, paquets sans doublon, mounts dédoublonnés (projet gagnant) ;
// le commun seul ne porte jamais d'image (refusée à l'enregistrement, voir ValidateUserEnv).
func TestMergeUserEnv281Order(t *testing.T) {
	ro, rw := true, false
	common := EnvSpec{Packages: []string{"jq", "git"}, Setup: StepsOf("c1", "c2"), OnStart: StepsOf("cs"), Mounts: []EnvMount{{Path: "/m", RO: &ro}}}
	project := EnvSpec{Image: "img:p", Packages: []string{"git", "curl"}, Setup: StepsOf("p1"), OnStart: StepsOf("ps"), Mounts: []EnvMount{{Path: "/m", RO: &rw}}}
	got := MergeUserEnv(common, project)
	if got.Image != "img:p" {
		t.Errorf("image = %q, attendu celle du projet", got.Image)
	}
	if strings.Join(StepTexts(got.Setup), ",") != "c1,c2,p1" || strings.Join(StepTexts(got.OnStart), ",") != "cs,ps" {
		t.Errorf("ordre setup/on_start = %v / %v, attendu commun puis projet", got.Setup, got.OnStart)
	}
	if strings.Join(got.Packages, ",") != "jq,git,curl" {
		t.Errorf("paquets = %v, attendu union sans doublon", got.Packages)
	}
	if len(got.Mounts) != 1 || got.Mounts[0].RO == nil || *got.Mounts[0].RO != false {
		t.Errorf("mounts = %+v, attendu un seul, celui du projet gagnant", got.Mounts)
	}
}

// Commun seul (projet sans env.yaml) : le commun s'applique tel quel, sans image.
func TestMergeUserEnv281CommonAlone(t *testing.T) {
	got := MergeUserEnv(EnvSpec{Setup: StepsOf("c1")}, EnvSpec{})
	if strings.Join(StepTexts(got.Setup), ",") != "c1" || got.Image != "" {
		t.Errorf("fusion = %+v", got)
	}
}

// L'env.yaml commun d'un utilisateur : image, mounts et clés inconnues refusés à la validation (même code qu'à l'enregistrement).
func TestMergeUserEnv281CommonRefusesImage(t *testing.T) {
	for name, y := range map[string]string{"image": "image: x/y:1\n", "mounts": "mounts:\n  - path: /etc\n", "inconnue": "autre: 1\n"} {
		if ps := ValidateUserEnv([]byte(y)); len(ps) == 0 {
			t.Errorf("%s : accepté", name)
		}
	}
	if ps := ValidateUserEnv([]byte("setup:\n  - echo hi\n")); len(ps) != 0 {
		t.Errorf("env.yaml valide refusé : %v", ps)
	}
}

const envCanary281 = "CANARYEXTRAENV281"

// EXTRA_ENVS : la valeur arrive par le stdin de l'exec seulement — jamais dans l'argv de docker/kubectl — à la création de session comme sur une
// session déjà ouverte (set-environment).
func TestSessionEnv281ValueOnlyInStdin(t *testing.T) {
	for _, existing := range []bool{false, true} {
		dir, e := lotFake281(t)
		if existing {
			_ = os.WriteFile(filepath.Join(dir, "session"), nil, 0o644)
		}
		sp, _ := NewIdentity("github-9")
		key, _ := sp.ApprovalKey()
		_, err := e.OpenUserProject(key, "cat", "p", CtrOpenIO{SessionEnv: []string{"MON_REGLAGE=" + envCanary281, "AUTRE=1"},
			Start: func() []byte { return []byte("x") }})
		if err != nil {
			t.Fatalf("existing=%v : %v", existing, err)
		}
		calls := lotRead281(dir, "calls.log")
		if strings.Contains(calls, envCanary281) {
			t.Errorf("existing=%v : valeur d'EXTRA_ENVS dans l'argv :\n%s", existing, calls)
		}
		if !strings.Contains(lotRead281(dir, "stdin.log"), envCanary281) {
			t.Errorf("existing=%v : valeur absente du stdin de l'exec (canal attendu)", existing)
		}
	}
}

// Sans variable ajoutée : aucune ligne NOM=valeur dans le stdin (le jeton GitHub, lui, garde son propre canal).
func TestSessionEnv281NoneNoLines(t *testing.T) {
	dir, e := lotFake281(t)
	sp, _ := NewIdentity("github-9")
	key, _ := sp.ApprovalKey()
	if _, err := e.OpenUserProject(key, "cat", "p", CtrOpenIO{Start: func() []byte { return []byte("x") }}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(lotRead281(dir, "stdin.log"), "=") {
		t.Errorf("stdin inattendu sans EXTRA_ENVS :\n%s", lotRead281(dir, "stdin.log"))
	}
}

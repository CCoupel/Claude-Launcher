package core

import (
	"os"
	"strings"
	"testing"
	"time"
)

// Socles de l'utilisateur : images: (≤ 20) et defaults:{backend,image} dans SON backends.yaml ; liste blanche pour create et env.yaml.

func imgSpace(t *testing.T, yaml string) Identity {
	t.Helper()
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	sp, _ := NewIdentity("github-9")
	if err := sp.Ensure(); err != nil {
		t.Fatal(err)
	}
	if yaml != "" {
		if err := os.WriteFile(sp.BackendsPath(), []byte(yaml), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return sp
}

const imgBackend = "backends:\n  d:\n    type: docker\n    host: tcp://93.184.216.34:2376\n    volume: v\n"

func TestSocles275Liste(t *testing.T) {
	plat := UserDefaultImage()
	sp := imgSpace(t, "")
	if ims, def, be := sp.ImageChoices(); len(ims) != 1 || ims[0] != plat || def != 0 || be != "" {
		t.Errorf("sans fichier : %v %d %q", ims, def, be)
	}
	sp = imgSpace(t, imgBackend+"images:\n  - docker.io/library/alpine:3\n  - ghcr.io/me/base:1\ndefaults:\n  backend: d\n  image: ghcr.io/me/base:1\n")
	ims, def, be := sp.ImageChoices()
	if len(ims) != 3 || ims[def] != "ghcr.io/me/base:1" || be != "d" || ims[len(ims)-1] != plat {
		t.Errorf("liste : %v def=%d be=%q (images de l'utilisateur, défaut présélectionné, plateforme en dernier)", ims, def, be)
	}
	// defaults.image hors liste : ajouté en tête, comme l'admin
	sp = imgSpace(t, imgBackend+"images:\n  - docker.io/library/alpine:3\ndefaults:\n  image: ghcr.io/me/autre:2\n")
	if ims, def, _ := sp.ImageChoices(); ims[def] != "ghcr.io/me/autre:2" || ims[0] != "ghcr.io/me/autre:2" {
		t.Errorf("défaut hors liste : %v %d", ims, def)
	}
	if !sp.ImageAllowed("docker.io/library/alpine:3") || sp.ImageAllowed("docker.io/library/debian:11") || sp.ImageAllowed("-v /:/h") {
		t.Error("liste blanche")
	}
}

func TestSocles275Validation(t *testing.T) {
	sp := imgSpace(t, "")
	var many strings.Builder
	for i := 0; i < 21; i++ {
		many.WriteString("  - docker.io/library/i" + string(rune('a'+i)) + ":1\n")
	}
	for name, y := range map[string]string{
		"21 images":                 imgBackend + "images:\n" + many.String(),
		"image hostile":             imgBackend + "images:\n  - \"-v /:/h\"\n",
		"image avec espace":         imgBackend + "images:\n  - \"a b\"\n",
		"image non texte":           imgBackend + "images:\n  - 3\n",
		"defaults.backend inconnu":  imgBackend + "defaults:\n  backend: zz\n",
		"defaults.browser_paths":    imgBackend + "defaults:\n  browser_paths: []\n",
		"defaults.desktop_web":      imgBackend + "defaults:\n  desktop_web: {enabled: true}\n",
		"defaults.image hostile":    imgBackend + "defaults:\n  image: \"x;y\"\n",
		"defaults.image sans liste": imgBackend + "defaults:\n  image: ghcr.io/me/zzz:1\n",
		"pool machine hostile":      imgBackend + "pools:\n  p: {hosts: ['a;b']}\n", // « pools » est ouverte à l'utilisateur depuis #285 : seule une machine hostile est refusée
	} {
		if !UserAdminFields([]byte(y)) && !HasErrors(sp.ValidateBackends([]byte(y))) { // refus R1 (rubrique hors liste blanche) ou erreur de validation
			t.Errorf("%s : ni refus R1 ni erreur de validation", name)
		}
	}
	ok := imgBackend + "images:\n  - docker.io/library/alpine:3\ndefaults:\n  backend: d\n  image: docker.io/library/alpine:3\n"
	if UserAdminFields([]byte(ok)) {
		t.Error("liste de socles valide refusée (R1)")
	}
	var mt time.Time
	if st, err := os.Stat(sp.BackendsPath()); err == nil {
		mt = st.ModTime()
	}
	if _, err := sp.SaveBackends([]byte(ok), mt); err != nil {
		t.Errorf("enregistrement valide : %v", err)
	}
}

func TestSocles275EnvYaml(t *testing.T) {
	allowed := []string{"docker.io/library/alpine:3"}
	if ps := CheckUserEnvAllowed(EnvSpec{Image: "docker.io/library/alpine:3"}, allowed); len(ps) != 0 {
		t.Errorf("image de la liste refusée : %v", ps)
	}
	if ps := CheckUserEnvAllowed(EnvSpec{Image: "docker.io/library/debian:12"}, allowed); len(ps) != 1 || ps[0].Code != "forbidden" {
		t.Errorf("image hors liste : %v", ps)
	}
	if ps := CheckUserEnvAllowed(EnvSpec{Image: "-v /:/h"}, allowed); len(ps) != 1 || ps[0].Code != "invalid" {
		t.Errorf("image hostile : %v", ps)
	}
	if ps := CheckUserEnvAllowed(EnvSpec{Mounts: []EnvMount{{Path: "/etc"}}}, allowed); len(ps) != 1 {
		t.Errorf("mounts : %v", ps)
	}
}

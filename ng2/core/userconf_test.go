//go:build s275conf

package core

import (
	"fmt"
	"strings"
	"testing"
)

// LOT-3.2 conformité UI (#275) — socles de l'utilisateur côté core (ordre D de _work/tasks/lot3.2-conformite-ui.md) : images: (≤ 20, syntaxe
// stricte, liste blanche) et defaults:{backend,image}. Étiquette « s275conf » ; API PROPOSÉE (à adopter ou renommer) :
//
//	const MaxUserImages = 20
//	func CheckUserImage(image string) error                                        // syntaxe stricte (jamais un « - » initial, ni espace, ≤ 255)
//	func (sp Space) AllowedImages() []string                                       // images de l'utilisateur ∪ image par défaut de la plateforme
//	func CheckUserEnvIn(env EnvSpec, allowed []string) []OptionProblem             // image d'env.yaml dans la liste (ferme m7) ; mounts / local refusés

func TestConfD275SyntaxeDesImages(t *testing.T) {
	for _, bad := range []string{"", " ", "-v /:/host", "--privileged", "a b", "x;y", "$(id)", "A/B:1", strings.Repeat("a", 256), "a@sha256:xyz", "ghcr.io//x", "x:", ":1", "a\nb", "a\x00b"} {
		if CheckUserImage(bad) == nil {
			t.Errorf("image %q acceptée", bad)
		}
	}
	for _, ok := range []string{"debian:12", "docker.io/library/debian:12", "ghcr.io/ccoupel/base:1.0", "registry.example.org:5000/team/app:v1", "ubuntu@sha256:" + strings.Repeat("a", 64)} {
		if err := CheckUserImage(ok); err != nil {
			t.Errorf("image %q refusée : %v", ok, err)
		}
	}
}

func TestConfD275ListeBlancheEnvYAML(t *testing.T) {
	allowed := []string{UserDefaultImage(), "ghcr.io/ccoupel/base:1"}
	if ps := CheckUserEnvIn(EnvSpec{Image: "ghcr.io/ccoupel/base:1"}, allowed); len(ps) != 0 {
		t.Errorf("image de la liste refusée : %+v", ps)
	}
	if ps := CheckUserEnvIn(EnvSpec{}, allowed); len(ps) != 0 {
		t.Errorf("env.yaml sans image refusé : %+v", ps)
	}
	ps := CheckUserEnvIn(EnvSpec{Image: "docker.io/library/ubuntu:24.04"}, allowed)
	if len(ps) == 0 || ps[0].Field != "env.image" || !strings.Contains(ps[0].Msg, "image non autorisée") {
		t.Errorf("image hors liste : %+v (refus nommé env.image)", ps)
	}
	if ps := CheckUserEnvIn(EnvSpec{Image: "ghcr.io/ccoupel/base:1", Mounts: []EnvMount{{Path: "/etc"}}}, allowed); len(ps) == 0 {
		t.Error("mounts accepté")
	}
}

func TestConfD275SoclesDansLeBackendsYAML(t *testing.T) {
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	sp, _ := UserSpace("github-5")
	base := "backends:\n  d:\n    type: docker\n    host: tcp://93.184.216.34:2376\n    volume: v\n"
	if ms := errMsgs(sp.ValidateBackends([]byte(base + "images:\n  - ghcr.io/ccoupel/base:1\ndefaults:\n  backend: d\n  image: ghcr.io/ccoupel/base:1\n"))); len(ms) != 0 {
		t.Errorf("socles valides refusés : %v", ms)
	}
	var many strings.Builder
	many.WriteString("images:\n")
	for i := 1; i <= 20; i++ {
		fmt.Fprintf(&many, "  - ghcr.io/ccoupel/i%d:1\n", i)
	}
	if ms := errMsgs(sp.ValidateBackends([]byte(base + many.String()))); len(ms) != 0 {
		t.Errorf("20 images refusées : %v", ms)
	}
	if ms := errMsgs(sp.ValidateBackends([]byte(base + many.String() + "  - ghcr.io/ccoupel/i21:1\n"))); len(ms) == 0 || !strings.Contains(strings.Join(ms, " "), "20") {
		t.Errorf("21e image : %v (refus nommant la limite de 20)", ms)
	}
	for name, extra := range map[string]string{"image invalide": "images:\n  - \"-v /:/host\"\n", "défaut hors liste": "images:\n  - a.io/a:1\ndefaults:\n  image: a.io/zzz:1\n",
		"backend inconnu": "defaults:\n  backend: inconnu\n", "clé inconnue": "defaults:\n  shell: bash\n", "doublon": "images:\n  - a.io/a:1\n  - a.io/a:1\n"} {
		if ms := errMsgs(sp.ValidateBackends([]byte(base + extra))); len(ms) == 0 {
			t.Errorf("%s accepté", name)
		}
	}
}

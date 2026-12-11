package core

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// LOT-1.4 (#299) — l'approbation SUIT le projet déplacé (sceau relié au nouveau chemin) ; remplace TestApprobationSuitLeProjet216 / TestMoveTrustEntry (registre commun).

func TestDeplacement14ApprobationSuitLeProjet(t *testing.T) {
	ResetStationForTest()
	t.Cleanup(ResetStationForTest)
	t.Setenv("CL_ROOT_BASE", t.TempDir())
	t.Setenv(IdentityVar, "local-admin")
	tg := func(f *mvFix) MoveTarget { return MoveTarget{Base: f.base, Category: "AUTRE", Name: "beta"} }

	f := newMvFix(t) // approuvé
	if EnvTrust(f.proj) != TrustAccepted {
		t.Fatalf("fixture : %s", EnvTrust(f.proj))
	}
	r := MoveProject(f.env, f.proj, tg(f))
	if !r.OK || EnvTrust(r.Path) != TrustAccepted {
		t.Fatalf("approuvé : %+v état=%s (le sceau doit suivre)", r, EnvTrust(r.Path))
	}

	g := newMvFix(t) // en attente
	_ = setTrust(g.proj, nil)
	r = MoveProject(g.env, g.proj, tg(g))
	if !r.OK || EnvTrust(r.Path) != TrustPending {
		t.Errorf("non approuvé : %+v état=%s (jamais approuvé par le déplacement)", r, EnvTrust(r.Path))
	}

	h := newMvFix(t) // sceau forgé : jamais réparé
	_ = os.WriteFile(filepath.Join(h.proj, ".claude-launcher", "trust.json"), []byte("{forgé"), 0o600)
	r = MoveProject(h.env, h.proj, tg(h))
	if !r.OK || EnvTrust(r.Path) != TrustPending {
		t.Errorf("sceau forgé : %+v état=%s", r, EnvTrust(r.Path))
	}

	k := newMvFix(t) // échec à l'étape conteneur : retour arrière, l'approbation reste valable à l'origine
	k.env.Fail = func(s string, undo bool) error {
		if s == MoveStepCtr && !undo {
			return errors.New("échec injecté")
		}
		return nil
	}
	if r = MoveProject(k.env, k.proj, tg(k)); r.OK || !r.RolledBack || EnvTrust(k.proj) != TrustAccepted {
		t.Errorf("échec ctr : %+v état à l'origine=%s", r, EnvTrust(k.proj))
	}
}

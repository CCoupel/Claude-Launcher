package core

import (
	"os"
	"path/filepath"
	"testing"
)

// LOT-1.4 (#299) — « Ouvrir sans l'environnement » : la décision « ignoré » est PERSISTANTE et portée par le même sceau HMAC ; jamais un état hors sceau.
func TestIgnoreEstScelleEtPersistant(t *testing.T) {
	ResetStationForTest()
	t.Cleanup(ResetStationForTest)
	t.Setenv("CL_ROOT_BASE", t.TempDir())
	t.Setenv(IdentityVar, "local-admin")
	f := newMvFix(t)
	_ = setTrust(f.proj, nil)
	if EnvTrust(f.proj) != TrustPending {
		t.Fatalf("départ : %s", EnvTrust(f.proj))
	}
	info, _ := EnvTrustInfoFor(f.proj)
	if _, err := AnswerEnvTrust(f.proj, "ignore", info.SHA); err != nil {
		t.Fatal(err)
	}
	if EnvTrust(f.proj) != TrustIgnored {
		t.Fatalf("ignoré non persistant : %s", EnvTrust(f.proj))
	}
	if ok, _ := sealedApprovedFor(f.proj, envFileBytes(f.proj)); ok {
		t.Error("« ignoré » ne vaut jamais approbation (l'environnement n'est pas appliqué)")
	}
	// l'environnement change : la question revient
	env := filepath.Join(f.proj, ".claude-launcher", "env.yaml")
	old, _ := os.ReadFile(env)
	_ = os.WriteFile(env, append(old, []byte("# changé\n")...), 0o644)
	if EnvTrust(f.proj) != TrustPending {
		t.Errorf("env changé : %s", EnvTrust(f.proj))
	}
	_ = os.WriteFile(env, old, 0o644)
	if EnvTrust(f.proj) != TrustIgnored {
		t.Errorf("env rétabli : %s", EnvTrust(f.proj))
	}
	// sceau forgé : pending (échec fermé)
	_ = os.WriteFile(sealedTrustPath(f.proj), []byte("{forgé"), 0o600)
	if EnvTrust(f.proj) != TrustPending {
		t.Errorf("sceau forgé : %s", EnvTrust(f.proj))
	}
}

func TestIgnoreSuitLeProjetDeplace(t *testing.T) {
	ResetStationForTest()
	t.Cleanup(ResetStationForTest)
	t.Setenv("CL_ROOT_BASE", t.TempDir())
	t.Setenv(IdentityVar, "local-admin")
	f := newMvFix(t)
	_ = setTrust(f.proj, nil)
	info, _ := EnvTrustInfoFor(f.proj)
	if _, err := AnswerEnvTrust(f.proj, "ignore", info.SHA); err != nil {
		t.Fatal(err)
	}
	r := MoveProject(f.env, f.proj, MoveTarget{Base: f.base, Category: "AUTRE", Name: "beta"})
	if !r.OK || EnvTrust(r.Path) != TrustIgnored {
		t.Fatalf("%+v état=%s", r, EnvTrust(r.Path))
	}
}

// F2 sur un projet « ignoré » : l'image du DÉPÔT n'entre jamais dans le socle ; seul un changement explicite d'image par le launcher le fait évoluer.
func TestF2SurIgnoreNeReprendJamaisLImageDuDepot(t *testing.T) {
	ResetStationForTest()
	t.Cleanup(ResetStationForTest)
	t.Setenv("CL_ROOT_BASE", t.TempDir())
	t.Setenv(IdentityVar, "local-admin")
	d := sealedProject(t, "image: repo-image:1\nsetup:\n  - evil\n")
	if _, err := MarkEnvPending(d, "https://github.com/a/b.git", "ubuntu:24.04"); err != nil {
		t.Fatal(err)
	}
	info, _ := EnvTrustInfoFor(d)
	if _, err := AnswerEnvTrust(d, "ignore", info.SHA); err != nil {
		t.Fatal(err)
	}
	// F2 qui laisse l'image du dépôt telle quelle (même valeur) : le socle du sceau reste
	if err := ApplyExec(d, "repo-image:1", "srv1"); err != nil {
		t.Fatal(err)
	}
	if e, err := LoadEnv(d); err != nil || EnvTrust(d) != TrustIgnored || e.Image != "ubuntu:24.04" || len(e.Setup) != 0 {
		t.Errorf("socle altéré par l'image du dépôt : %s %+v %v", EnvTrust(d), e, err)
	}
	// choix explicite d'une autre image : le socle suit
	if err := ApplyExec(d, "fedora:40", "srv1"); err != nil {
		t.Fatal(err)
	}
	if e, err := LoadEnv(d); err != nil || EnvTrust(d) != TrustIgnored || e.Image != "fedora:40" {
		t.Errorf("choix explicite non suivi : %s %+v %v", EnvTrust(d), e, err)
	}
}

package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var (
	stBase = filepath.Join(os.TempDir(), "cl-station-data")
	stHome = filepath.Join(os.TempDir(), "cl-station-home")
)

// LOT-1.4 (#299) — identité du mode poste, contrat v8 §7. Mode A : déduite du dossier racine ou local-<utilisateur> ; mode B : déclarée (--identity > CL_IDENTITY > IDENTITY) ;
// valeur invalide ou sans racine de base : refus nommé (valeur ET source).

func TestStationOfModeA(t *testing.T) {
	for _, c := range []struct {
		name, rootBase, home, user, id, root string
	}{
		{"dossier github-<id>", filepath.Join(stBase, "github-1234"), stHome, "bob", "github-1234", filepath.Join(stBase, "github-1234")},
		{"dossier local-<nom>", filepath.Join(stBase, "local-admin"), stHome, "bob", "local-admin", filepath.Join(stBase, "local-admin")},
		{"racine sans forme d'identité : local-<utilisateur>", filepath.Join(stBase, "stockage"), stHome, "Bob", "local-bob", filepath.Join(stBase, "stockage")},
		{"sans racine de base : local-<utilisateur>, racine = $HOME", "", stHome, "bob", "local-bob", stHome},
		{"utilisateur Windows", "", `C:\Users\Jean Dupont`, "Jean Dupont", "local-jean-dupont", `C:\Users\Jean Dupont`},
		{"nom d'utilisateur inutilisable", "", stHome, "___", "local-utilisateur", stHome},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, err := StationOf("", "", "", c.rootBase, c.home, c.user)
			if err != nil {
				t.Fatal(err)
			}
			if st.Mode != "A" || st.Identity.ID != c.id || st.Root != c.root {
				t.Errorf("= mode %s, identité %s, racine %s ; attendu A, %s, %s", st.Mode, st.Identity.ID, st.Root, c.id, c.root)
			}
			if !st.Identity.IsAdmin() {
				t.Error("l'identité du poste porte les capacités admin")
			}
		})
	}
}

func TestStationOfModeBPrioriteEtRacine(t *testing.T) {
	st, err := StationOf("local-opt", "local-env", "local-conf", stBase, stHome, "bob")
	if err != nil || st.Identity.ID != "local-opt" || st.Mode != "B" || st.Root != filepath.Join(stBase, "local-opt") || !strings.Contains(st.Source, "--identity") {
		t.Errorf("option : %+v %v", st, err)
	}
	if st, _ = StationOf("", "local-env", "local-conf", stBase, stHome, "bob"); st.Identity.ID != "local-env" || !strings.Contains(st.Source, "CL_IDENTITY") {
		t.Errorf("variable : %+v", st)
	}
	if st, _ = StationOf("", "", "github-42", stBase, stHome, "bob"); st.Identity.ID != "github-42" || !strings.Contains(st.Source, "IDENTITY") || st.Root != filepath.Join(stBase, "github-42") {
		t.Errorf("config.conf : %+v", st)
	}
	// le dossier de la racine de base est ignoré en mode B : l'identité déclarée l'emporte
	if st, _ = StationOf("", "local-env", "", filepath.Join(stBase, "github-7"), stHome, "bob"); st.Identity.ID != "local-env" || st.Mode != "B" {
		t.Errorf("déclarée vs dossier : %+v", st)
	}
}

func TestStationOfRefusNommes(t *testing.T) {
	for _, c := range []struct{ opt, env, conf, want string }{
		{"Alice", "", "", "--identity"},
		{"", "../x", "", "CL_IDENTITY"},
		{"", "", "github-abc", "config.conf"},
		{"", "", "_admin", "config.conf"},
		{"", "local-", "", "CL_IDENTITY"},
		{"", "local-" + strings.Repeat("a", 60), "", "CL_IDENTITY"},
	} {
		_, err := StationOf(c.opt, c.env, c.conf, stBase, stHome, "bob")
		v := c.opt + c.env + c.conf
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), v) {
			t.Errorf("%q : %v (la source %q et la valeur doivent être nommées)", v, err, c.want)
		}
	}
	if _, err := StationOf("", "local-ok", "", "", stHome, "bob"); err == nil || !strings.Contains(err.Error(), "racine de base") {
		t.Errorf("mode B sans racine de base : %v", err)
	}
	// l'option VIDE ne masque pas une variable invalide
	if _, err := StationOf("", "BAD!", "", stBase, stHome, "bob"); err == nil {
		t.Error("variable invalide acceptée")
	}
}

func TestResolveStationLitOptionEtEnvironnement(t *testing.T) {
	ResetStationForTest()
	t.Cleanup(ResetStationForTest)
	base := t.TempDir()
	t.Setenv("CL_ROOT_BASE", base)
	t.Setenv(IdentityVar, "local-env")
	st, err := ResolveStation()
	if err != nil || st.Identity.ID != "local-env" || st.Root != filepath.Join(base, "local-env") {
		t.Fatalf("variable : %+v %v", st, err)
	}
	if StationIdentity().ID != "local-env" {
		t.Errorf("StationIdentity = %s", StationIdentity().ID)
	}
	ResetStationForTest()
	SetIdentityOption("local-opt")
	if st, err = ResolveStation(); err != nil || st.Identity.ID != "local-opt" {
		t.Errorf("--identity l'emporte sur la variable : %+v %v", st, err)
	}
	ResetStationForTest()
	t.Setenv(IdentityVar, "pas valide")
	if _, err = ResolveStation(); err == nil || !strings.Contains(err.Error(), "pas valide") {
		t.Errorf("valeur invalide : %v", err)
	}
	if StationIdentity().ID == "" {
		t.Error("StationIdentity sans repli")
	}
}

// Mode B : une racine de projets hors de la racine d'identité est REFUSÉE (nommée) ; la racine par défaut suit l'identité ; aucune autre identité n'est atteignable.
func TestStation299RacinesModeB(t *testing.T) {
	base := t.TempDir()
	st, _ := StationOf("local-admin", "", "", base, stHome, "bob")
	got, err := stationRoots(st, []string{filepath.Join(base, "PROJETS")}, base)
	want := filepath.Join(base, "local-admin", "PROJETS")
	if err != nil || len(got) != 1 || got[0] != want {
		t.Errorf("racine par défaut : %v %v, attendu [%s]", got, err, want)
	}
	if _, err = stationRoots(st, []string{filepath.Join(base, "github-9", "PROJETS")}, base); err == nil || !strings.Contains(err.Error(), "github-9") {
		t.Errorf("racine d'une autre identité : %v", err)
	}
	if _, err = stationRoots(st, []string{"/etc"}, base); err == nil {
		t.Error("/etc accepté")
	}
	if got, err = stationRoots(st, nil, base); err != nil || len(got) != 1 || got[0] != want {
		t.Errorf("sans racine : %v %v", got, err)
	}
	a, _ := StationOf("", "", "", filepath.Join(base, "github-3"), stHome, "bob") // mode A : inchangées
	if got, err = stationRoots(a, []string{stBase}, base); err != nil || got[0] != stBase {
		t.Errorf("mode A : %v %v", got, err)
	}
}

// Jetons (§7.1) : le poste ne lit JAMAIS GITHUB_TOKEN de l'environnement ni de config.conf ; seul le coffre de l'identité compte.
func TestStationGithubTokenIgnoreLEnvironnement(t *testing.T) {
	ResetStationForTest()
	t.Cleanup(ResetStationForTest)
	t.Setenv("CL_ROOT_BASE", t.TempDir())
	t.Setenv(IdentityVar, "local-admin")
	t.Setenv("GITHUB_TOKEN", "CANARY-gh")
	t.Setenv("GH_TOKEN", "CANARY-gh2")
	if tok := StationGithubToken(); strings.Contains(tok, "CANARY") {
		t.Errorf("jeton d'environnement lu : %q", tok)
	}
}

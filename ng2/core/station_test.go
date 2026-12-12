package core

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestStationOfModeADeduit(t *testing.T) {
	cases := []struct{ rb, user, id, root, mode string }{
		{filepath.Join(stBase, "github-42"), "bob", "github-42", filepath.Join(stBase, "github-42"), "A"},
		{filepath.Join(stBase, "local-admin"), "bob", "local-admin", filepath.Join(stBase, "local-admin"), "A"},
		{filepath.Join(stBase, "PROJETS-base"), "Jean Dupont", "local-jean-dupont", filepath.Join(stBase, "PROJETS-base"), "A"},
		{"", "Bob_X", "local-bob-x", stHome, "A"},
	}
	for _, c := range cases {
		st, err := StationOf("", "", "", c.rb, stHome, c.user)
		if err != nil || st.Identity.ID != c.id || st.Root != c.root || st.Mode != c.mode {
			t.Errorf("rb=%q user=%q : %+v, %v ; attendu %s %s %s", c.rb, c.user, st, err, c.id, c.root, c.mode)
		}
		if !st.Identity.IsAdmin() {
			t.Errorf("l'identité du poste a les capacités admin du poste : %+v", st.Identity)
		}
	}
}

func TestStationOfModeBPriorite(t *testing.T) {
	st, err := StationOf("local-admin", "github-5", "github-6", stBase, stHome, "bob")
	if err != nil || st.Identity.ID != "local-admin" || st.Root != filepath.Join(stBase, "local-admin") || st.Mode != "B" || st.Source != "--identity" {
		t.Errorf("option : %+v %v", st, err)
	}
	st, _ = StationOf("", "github-5", "github-6", stBase, stHome, "bob")
	if st.Identity.ID != "github-5" || st.Source != IdentityVar {
		t.Errorf("env : %+v", st)
	}
	st, _ = StationOf("", "", "github-6", stBase, stHome, "bob")
	if st.Identity.ID != "github-6" || !strings.HasPrefix(st.Source, "IDENTITY") {
		t.Errorf("conf : %+v", st)
	}
}

func TestStationOfRefuse(t *testing.T) {
	for _, bad := range []string{"_admin", "github-0", "Local-x", "../x", "github-12a", "local-"} {
		_, err := StationOf("", "", bad, stBase, stHome, "u")
		if err == nil || !strings.Contains(err.Error(), bad) || !strings.Contains(err.Error(), "IDENTITY") {
			t.Errorf("%q : %v (refus nommant la valeur et sa source attendu)", bad, err)
		}
	}
	if _, err := StationOf("", "", "local-admin", "", stHome, "u"); err == nil {
		t.Error("mode B sans racine de base accepté")
	}
}

func TestStationRootsModeB(t *testing.T) {
	st, _ := StationOf("local-admin", "", "", stBase, stHome, "u")
	got, err := stationRoots(st, []string{filepath.Join(stBase, "PROJETS")}, stBase)
	if err != nil || len(got) != 1 || got[0] != filepath.Join(stBase, "local-admin", "PROJETS") {
		t.Errorf("racine par défaut : %v %v", got, err)
	}
	if got, err = stationRoots(st, []string{filepath.Join(stBase, "local-admin", "PROJETS", "x")}, stBase); err != nil || len(got) != 1 {
		t.Errorf("racine dans l'identité : %v %v", got, err)
	}
	sep := string(os.PathSeparator) // la forme avec « .. » est construite par CONCATÉNATION (filepath.Join la nettoierait avant la garde)
	for _, bad := range []string{filepath.Join(stBase, "github-5", "PROJETS"), filepath.Join(stBase, "local-admin2"), "/etc", stBase + sep + "local-admin" + sep + ".." + sep + "github-5"} {
		if _, err := stationRoots(st, []string{bad}, stBase); err == nil {
			t.Errorf("racine %q hors de l'identité acceptée en mode B", bad)
		} else if !strings.Contains(err.Error(), "refusée") || !strings.Contains(err.Error(), fmt.Sprintf("%q", bad)) { // le message cite la racine avec %q : les « \ » de Windows y sont doublés
			t.Errorf("racine %q : refus non nommé : %v", bad, err)
		}
	}
	a, _ := StationOf("", "", "", filepath.Join(stBase, "github-5"), stHome, "u")
	if got, err := stationRoots(a, []string{stBase}, filepath.Join(stBase, "github-5")); err != nil || got[0] != stBase {
		t.Errorf("mode A inchangé : %v %v", got, err)
	}
}

// Un lien symbolique sous la racine d'identité vers une autre identité : refusé (chemin RÉEL comparé, pas seulement lexical).
func TestStationRootsRefuseUnLienVersUneAutreIdentite(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("liens symboliques : droits propres à Windows")
	}
	base := t.TempDir()
	mine, other := filepath.Join(base, "local-admin"), filepath.Join(base, "github-5")
	for _, d := range []string{filepath.Join(mine, "PROJETS"), filepath.Join(other, "PROJETS")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(mine, "volé")
	if err := os.Symlink(filepath.Join(other, "PROJETS"), link); err != nil {
		t.Fatal(err)
	}
	st, _ := StationOf("local-admin", "", "", base, "/h", "u")
	if _, err := stationRoots(st, []string{link}, base); err == nil || !strings.Contains(err.Error(), "refusée") {
		t.Errorf("lien vers une autre identité accepté : %v", err)
	}
	if _, err := stationRoots(st, []string{filepath.Join(mine, "PROJETS")}, base); err != nil {
		t.Errorf("racine réelle de l'identité refusée : %v", err)
	}
	if _, err := stationRoots(st, []string{filepath.Join(mine, "PROJETS", "pas-encore")}, base); err != nil {
		t.Errorf("sous-dossier à créer refusé : %v", err)
	}
}

// Identifiant d'un projet du backend local : les noms réels du poste (majuscules, underscores) passent, les noms dangereux non.
func TestIdentifiantDeProjetDuBackendHost(t *testing.T) {
	for _, ok := range []string{"host/CLAUDE_LAUNCHER/Claude-Launcher", "host/INFRA/alpha", "host/a b/é"} {
		if _, _, _, err := ParseUserProjectID(ok); err != nil {
			t.Errorf("%q refusé : %v", ok, err)
		}
	}
	for _, bad := range []string{"host/../x", "host/a/..", "host/.cache/x", "host//x", "host/a\\b/c", "host/C:/x", "host/a/b/c", "host/a/b\x00"} {
		if _, _, _, err := ParseUserProjectID(bad); err == nil {
			t.Errorf("%q accepté", bad)
		}
	}
	if _, _, _, err := ParseUserProjectID("srv1/CLAUDE_LAUNCHER/x"); err == nil {
		t.Error("les noms stricts restent exigés hors du backend local")
	}
}

// Le nom « host » est réservé au backend local : un backend déclaré de ce nom (autre type) est refusé, pour toute identité.
func TestNomHostReserveAuBackendLocal(t *testing.T) {
	for _, id := range []Identity{AdminIdentity(), mustIdentity(t, "github-4242")} {
		if ps := id.ValidateBackends([]byte("backends:\n  host: { type: k8s }\n")); !HasErrors(ps) {
			t.Errorf("%s : backend « host » k8s accepté : %v", id.ID, ps)
		}
	}
}

func mustIdentity(t *testing.T, id string) Identity {
	t.Helper()
	i, err := NewIdentity(id)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

// Mode poste : une affectation v7 d'un dossier à un backend conteneur est signalée (le hub la refuse comme la fenêtre) ; « host » et l'absence d'affectation non.
func TestAffectationHeriteeDuPoste(t *testing.T) {
	ResetStationForTest()
	t.Cleanup(ResetStationForTest)
	t.Setenv("CL_ROOT_BASE", t.TempDir())
	t.Setenv(IdentityVar, "local-admin")
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	dir := filepath.Join(t.TempDir(), "PROJETS", "C", "p")
	if got := StationLegacyAssignment(dir); got != "" {
		t.Fatalf("sans affectation : %q", got)
	}
	if err := WriteAssignment(dir, "podman1"); err != nil {
		t.Fatal(err)
	}
	if got := StationLegacyAssignment(dir); got != "podman1" {
		t.Errorf("affecté : %q", got)
	}
	if err := WriteAssignment(dir, "host"); err != nil {
		t.Fatal(err)
	}
	if got := StationLegacyAssignment(dir); got != "" {
		t.Errorf("affecté à host : %q", got)
	}
}

package core

import (
	"strings"
	"testing"
)

func TestStationOfModeADeduit(t *testing.T) {
	cases := []struct{ rb, user, id, root, mode string }{
		{"/data/github-42", "bob", "github-42", "/data/github-42", "A"},
		{"/data/local-admin", "bob", "local-admin", "/data/local-admin", "A"},
		{"/data/PROJETS-base", "Jean Dupont", "local-jean-dupont", "/data/PROJETS-base", "A"},
		{"", "Bob_X", "local-bob-x", "/home/h", "A"},
	}
	for _, c := range cases {
		st, err := StationOf("", "", "", c.rb, "/home/h", c.user)
		if err != nil || st.Identity.ID != c.id || st.Root != c.root || st.Mode != c.mode {
			t.Errorf("rb=%q user=%q : %+v, %v ; attendu %s %s %s", c.rb, c.user, st, err, c.id, c.root, c.mode)
		}
		if !st.Identity.IsAdmin() {
			t.Errorf("l'identité du poste a les capacités admin du poste : %+v", st.Identity)
		}
	}
}

func TestStationOfModeBPriorite(t *testing.T) {
	st, err := StationOf("local-admin", "github-5", "github-6", "/mnt/base", "/home/h", "bob")
	if err != nil || st.Identity.ID != "local-admin" || st.Root != "/mnt/base/local-admin" || st.Mode != "B" || st.Source != "--identity" {
		t.Errorf("option : %+v %v", st, err)
	}
	st, _ = StationOf("", "github-5", "github-6", "/mnt/base", "/home/h", "bob")
	if st.Identity.ID != "github-5" || st.Source != IdentityVar {
		t.Errorf("env : %+v", st)
	}
	st, _ = StationOf("", "", "github-6", "/mnt/base", "/home/h", "bob")
	if st.Identity.ID != "github-6" || !strings.HasPrefix(st.Source, "IDENTITY") {
		t.Errorf("conf : %+v", st)
	}
}

func TestStationOfRefuse(t *testing.T) {
	for _, bad := range []string{"_admin", "github-0", "Local-x", "../x", "github-12a", "local-"} {
		_, err := StationOf("", "", bad, "/mnt/base", "/h", "u")
		if err == nil || !strings.Contains(err.Error(), bad) || !strings.Contains(err.Error(), "IDENTITY") {
			t.Errorf("%q : %v (refus nommant la valeur et sa source attendu)", bad, err)
		}
	}
	if _, err := StationOf("", "", "local-admin", "", "/h", "u"); err == nil {
		t.Error("mode B sans racine de base accepté")
	}
}

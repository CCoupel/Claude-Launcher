package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"claude-launcher-ng2/core"
)

// #405 — une identité admin DÉCLARÉE PAR LE REGISTRE des comptes (hors CL_AUTH_ADMINS) est réconciliée avec les capacités admin dès le démarrage, sans que l'interface ait été ouverte :
// sans elles, son backends.yaml (hôte interne, backends de la plateforme) est refusé à la lecture et la passe ne fait rien (QUALIF 8.2.0.3).
func TestIdentitesCompagnonAdminDuRegistre405(t *testing.T) {
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	const uid = "github-10201362"
	dir := filepath.Join(core.UsersDir(), uid)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "backends.yaml"), []byte("backends: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := `{"version":1,"accounts":{"` + uid + `":{"login":"ccoupel","state":"active","role":"admin"},"github-2222":{"login":"bob","state":"active","role":"user"},"github-3333":{"login":"eve","state":"suspended","role":"admin"}}}`
	if err := os.WriteFile(core.RegistryPath(), []byte(reg), 0o600); err != nil {
		t.Fatal(err)
	}
	find := func(ids []knownIdentity, id string) (knownIdentity, bool) {
		for _, k := range ids {
			if k.sp.ID == id {
				return k, true
			}
		}
		return knownIdentity{}, false
	}
	// sans registre : le dossier users/ donne une identité SANS capacité admin (comportement d'avant)
	k, ok := find(companionIdentities(core.AuthConf{}, nil), uid)
	if !ok || k.sp.IsAdmin() {
		t.Fatalf("sans registre : identité sans capacités admin attendue : %v %v", ok, k.sp.IsAdmin())
	}
	// avec le registre : administrateur actif → capacités admin (et son login pour l'audit) ; utilisateur ou compte suspendu → rien d'admin
	ids := companionIdentities(core.AuthConf{}, core.NewAccountRegistry(core.AuthConf{}))
	k, ok = find(ids, uid)
	if !ok || !k.sp.IsAdmin() || k.login != "ccoupel" {
		t.Fatalf("admin du registre : capacités admin attendues dès le démarrage : ok=%v admin=%v login=%q", ok, k.sp.IsAdmin(), k.login)
	}
	for _, other := range []string{"github-2222", "github-3333"} {
		if k, ok := find(ids, other); ok && k.sp.IsAdmin() {
			t.Errorf("%s ne doit pas recevoir les capacités admin", other)
		}
	}
}

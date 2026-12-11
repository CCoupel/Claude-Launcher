package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #288 : l'identité admin (local-admin ou github-<id> admin) a le MÊME jeton GitHub que toute identité : PAT dans SON coffre, ordre de résolution, jamais la valeur dans l'état.
func TestGithub288AdminPATDansSonCoffre(t *testing.T) {
	spec281OK(t)
	for _, sp := range []Identity{AdminIdentity(), mustIdentity288(t, "github-3333").WithCaps(AdminCaps)} {
		t.Setenv("CL_CONFIG_DIR", t.TempDir())
		t.Setenv("CL_CACHE_DIR", t.TempDir())
		if _, err := spec281Set(sp); err != nil {
			t.Fatalf("%s : %v", sp.ID, err)
		}
		f := filepath.Join(Ng2ConfigDir(), "users", sp.ID, "vault", "_github", "token")
		if st, err := os.Stat(f); err != nil || userVaultPermsChecked && st.Mode().Perm() != 0o600 { // Windows : pas de droits Unix, coffre protégé par l'ACL du dossier
			t.Errorf("%s : coffre %v %v", sp.ID, st, err)
		}
		tok, src, err := sp.ResolveGithubToken(nil)
		if err != nil || tok != specPAT281 || src != GithubSourcePAT {
			t.Errorf("%s : résolution %q %v %v", sp.ID, src, err, tok == specPAT281)
		}
		if info, err := sp.PatStatus(); err != nil || strings.Contains(info.SHA256, specPAT281) {
			t.Errorf("%s : état %+v %v", sp.ID, info, err)
		}
		// un autre compte ne voit pas le jeton
		other := mustIdentity288(t, "github-1")
		if tk, _, _ := other.ResolveGithubToken(nil); tk != "" {
			t.Errorf("le jeton de %s est visible d'une autre identité", sp.ID)
		}
	}
}

func mustIdentity288(t *testing.T, id string) Identity {
	t.Helper()
	sp, err := NewIdentity(id)
	if err != nil {
		t.Fatal(err)
	}
	return sp
}

// Sous Unix un jeton lisible par d'autres reste refusé (coffre non conforme) ; la garde n'est levée que là où les droits Unix n'existent pas (Windows).
func TestGithub288JetonTropOuvertRefuseSousUnix(t *testing.T) {
	unixOnly(t)
	spec281OK(t)
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	t.Setenv("CL_CACHE_DIR", t.TempDir())
	sp := AdminIdentity()
	if _, err := spec281Set(sp); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(Ng2ConfigDir(), "users", sp.ID, "vault", "_github", "token")
	if err := os.Chmod(f, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := sp.ResolveGithubToken(nil); err == nil || !strings.Contains(err.Error(), "coffre non conforme") {
		t.Errorf("jeton 0644 accepté : %v", err)
	}
	// Windows simulé : les droits ne sont pas lus
	old := userVaultPermsChecked
	userVaultPermsChecked = false
	defer func() { userVaultPermsChecked = old }()
	if tok, _, err := sp.ResolveGithubToken(nil); err != nil || tok != specPAT281 {
		t.Errorf("Windows simulé : %v", err)
	}
}

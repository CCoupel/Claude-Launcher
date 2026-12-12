package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// LOT-1.2 (#297) — l'admin est une identité avec des droits. Contrat v8 §1, §2, §3, §6.
// Les tests n'utilisent que l'API actuelle (ils compilent avant le livrable) et échouent sur l'assertion, tant que #297 n'est pas livré.

// adminLocalSpace297 : l'espace de admin@local — principal obtenu par Identify (indépendant du nom du type), puis IdentityOf.
func adminLocalSpace297(t *testing.T) Identity {
	t.Helper()
	id, refusal := AuthConf{LocalHosts: []string{"localhost"}}.Identify([]string{LocalAdminLogin}, "localhost")
	if refusal != "" {
		t.Fatalf("admin@local refusé : %s", refusal)
	}
	sp, err := IdentityOf(id)
	if err != nil {
		t.Fatal(err)
	}
	return sp
}

// admin@local = local-admin, avec un espace sous users/<identité>/ comme tout le monde (plus d'espace « racine »).
func TestIdentite297AdminLocalEstLocalAdminAvecSonEspace(t *testing.T) {
	s15Setup(t)
	sp := adminLocalSpace297(t)
	if sp.ID != "local-admin" {
		t.Errorf("identité de admin@local = %q (attendu local-admin)", sp.ID)
	}
	want := filepath.Join(UsersDir(), "local-admin")
	if sp.Dir() != want {
		t.Errorf("dossier d'état de local-admin = %q (attendu %q)", sp.Dir(), want)
	}
	if got := sp.VaultDir(); got != filepath.Join(want, "vault") {
		t.Errorf("coffre de local-admin = %q (attendu %s/vault) : un seul coffre d'identité", got, want)
	}
	if got := sp.BackendsPath(); got != filepath.Join(want, "backends.yaml") {
		t.Errorf("backends.yaml de local-admin = %q (attendu sous %s)", got, want)
	}
}

// Coffre unique : le jeton claude de l'admin est dans users/<identité>/vault/_claude (plus admins/<compte>/).
func TestIdentite297CoffreDuJetonClaudeDeLAdminEstCeluiDeSonIdentite(t *testing.T) {
	s15Setup(t)
	sp := adminLocalSpace297(t)
	st := sp.ClaudeStore()
	if st.err != nil {
		t.Fatalf("coffre claude de local-admin indisponible : %v", st.err)
	}
	if want := filepath.Join(UsersDir(), "local-admin", "vault"); st.vaultDir != want {
		t.Errorf("coffre claude = %q (attendu %q)", st.vaultDir, want)
	}
	if _, err := os.Stat(filepath.Join(Ng2ConfigDir(), "admins")); err == nil {
		t.Error("<config>/admins/ existe : l'ancien coffre de compte admin ne doit plus être créé")
	}
}

// Approbation : plus de registre commun. Une entrée « acceptée » du registre <config>/trust.json ne vaut PLUS approbation (le sceau est par projet).
func TestIdentite297RegistreCommunDApprobationNEstPlusLu(t *testing.T) {
	s15Setup(t)
	proj := filepath.Join(t.TempDir(), "PROJETS", "cat", "proj")
	if err := os.MkdirAll(filepath.Join(proj, ".claude-launcher"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(EnvPath(proj), []byte("image: debian:12\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// registre commun résiduel (v7) : une entrée « acceptée » pour ce projet
	residual := `{"` + RemotePath(proj) + `":{"state":"accepted","sha":"` + EnvFilesSHA(proj) + `"}}`
	if err := os.WriteFile(filepath.Join(Ng2ConfigDir(), "trust.json"), []byte(residual), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := EnvTrust(proj); got != TrustPending {
		t.Errorf("projet approuvé par le registre commun : état %q (attendu pending : le registre n'est plus lu, approbation scellée par projet)", got)
	}
	if _, err := LoadEnv(proj); !errors.Is(err, ErrEnvNotApproved) {
		t.Errorf("LoadEnv applique l'environnement sur la foi du registre résiduel : %v", err)
	}
}

// Une identité admin (backend de la plateforme, sans drapeau « utilisateur ») passe par LE constructeur commun : mêmes noms, labels, sous-chemins, uid 2000.
func TestIdentite297ConstructeurCommunPourLAdminPlateforme(t *testing.T) {
	e := Engine{BackendConf{Name: "plateforme", Type: "k8s", Namespace: "claude", PVC: "claude-projets", uid: "local-admin"}}
	m, err := e.userManifest("/space/PROJETS/cat/proj", EnvSpec{Image: "debian:12"})
	if err != nil {
		t.Fatalf("l'admin n'a pas accès au constructeur commun : %v", err)
	}
	s := string(m)
	for _, want := range []string{`"cl.user":"local-admin"`, `"subPath":"local-admin/PROJETS/cat/proj"`, `"subPath":"local-admin/.claude"`,
		UserObjName("local-admin", "cat", "proj"), `"runAsUser":0`} { // démarrage root du bootstrap, puis setpriv vers 2000 : le uid cible figure dans le script
		if !strings.Contains(s, want) {
			t.Errorf("manifeste admin : %s absent", want)
		}
	}
	if !strings.Contains(s, "2000") {
		t.Error("manifeste admin : uid/gid 2000 par défaut absents (jamais root pour le traitement)")
	}
	if u, g := e.B.runAs(); u != 2000 || g != 2000 {
		t.Errorf("run_as par défaut = %d:%d (attendu 2000:2000)", u, g)
	}
}

// Découverte : seuls les objets `cl.user=<identité>` de l'appelant, jamais ceux d'une autre identité du même backend.
func TestIdentite297DecouverteNeRetientQueLesObjetsDeLIdentite(t *testing.T) {
	d := ccFake(t)
	e := Engine{BackendConf{Name: "d", Type: "docker", Volume: "vol", uid: "local-admin"}}
	lab := func(uid, cat, proj string) string {
		return "cl.launcher=ng2,cl.backend=d,cl.user=" + uid + ",cl.category=" + cat + ",cl.project=" + proj
	}
	ccPut(t, d, "local", UserObjName("local-admin", "cat", "mien"), "running", lab("local-admin", "cat", "mien"))
	ccPut(t, d, "local", UserObjName("github-501", "cat", "autre"), "running", lab("github-501", "cat", "autre"))
	ccPut(t, d, "local", "cat-ancien", "running", "cl.launcher=ng2,cl.backend=d,cl.category=cat,cl.project=ancien") // ancien format : jamais lu
	ps, err := e.DiscoverUserProjects()
	if err != nil {
		t.Fatalf("découverte de l'admin : %v", err)
	}
	if len(ps) != 1 || ps[0].Project != "mien" {
		t.Errorf("projets découverts = %+v (attendu : seulement cat/mien de local-admin)", ps)
	}
}

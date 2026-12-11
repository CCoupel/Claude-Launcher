package core

import (
	"strings"
	"testing"
)

// #284 : les variables du navigateur d'un projet d'UTILISATEUR sont calculées à chaque appel (un login renommé reçoit sa nouvelle URL), ne portent
// ni le jeton d'appariement, ni le deviceId, ni l'espace de l'admin ; hors cluster : aucune variable.
func TestBrowserEnvPourUnProjetDUtilisateur284(t *testing.T) {
	withHome(t)
	t.Setenv("CL_CACHE_DIR", t.TempDir())
	t.Setenv("CL_IN_CLUSTER", "1")
	t.Setenv("CL_WEB_URL", "https://launcher.example.org/claude")
	get := func(login string) string { return strings.Join(UserBrowserSessionEnv(login, "cat", "proj"), "\n") }
	a, b := get("Alice"), get("alice-2")
	if !strings.Contains(a, "https://launcher.example.org/claude/files/alice/cat/proj") || strings.Contains(a, "/files/_admin") {
		t.Errorf("URL de l'utilisateur : %s", a)
	}
	if !strings.Contains(b, "/files/alice-2/cat/proj") || strings.Contains(b, "/files/alice/") {
		t.Errorf("login renommé : %s", b)
	}
	for _, bad := range []string{"token=", "deviceId d", "pair?device", BrowserPairToken()} {
		if bad != "" && strings.Contains(a, bad) {
			t.Errorf("l'environnement d'un utilisateur contient %q (jeton d'appariement ou navigateur de l'admin) : %s", bad, a)
		}
	}
	if !strings.Contains(a, "/space/PROJETS/cat/proj") {
		t.Errorf("racine du projet dans son conteneur absente : %s", a)
	}
	t.Setenv("CL_IN_CLUSTER", "0")
	if got := UserBrowserSessionEnv("alice", "cat", "proj"); len(got) != 0 {
		t.Errorf("hors cluster : %v", got)
	}
}

// ResolveFiles : table de la résolution (admin et utilisateur) — exact, casse, ambiguïté, anciennes formes, autre espace, listes interdites.
func TestResolveFiles284(t *testing.T) {
	adm := []FilesEntry{{Cat: "TEST", Proj: "alpha", Root: "/r/TEST/alpha", Legacy: "test-alpha"}, {Cat: "TEST", Proj: "Beta", Root: "/r/TEST/Beta", Legacy: "test-beta"},
		{Cat: "X", Proj: "dup", Root: "/a/X/dup", Legacy: "x-dup"}, {Cat: "X", Proj: "dup", Root: "/b/X/dup", Legacy: "x-dup"}}
	usr := []FilesEntry{{Cat: "cat", Proj: "proj"}, {Cat: "Cat", Proj: "Autre"}}
	type c struct {
		id, path string
		es       []FilesEntry
		status   int
		loc, sub string
	}
	for _, x := range []c{
		{FilesAdminID, "/files/_admin/TEST/alpha/doc/m.html", adm, 0, "", "doc/m.html"},
		{FilesAdminID, "/files/_admin/TEST/alpha/", adm, 0, "", ""},
		{FilesAdminID, "/files/_admin/TEST/alpha", adm, 301, "/files/_admin/TEST/alpha/", ""},
		{FilesAdminID, "/files/_admin/test/ALPHA/x/", adm, 0, "", "x/"}, // repli sans casse
		{FilesAdminID, "/files/_admin/TEST/beta/x", adm, 0, "", "x"},
		{FilesAdminID, "/files/_admin/X/dup/x", adm, 404, "", ""}, // ambigu
		{FilesAdminID, "/files/_admin/", adm, 404, "", ""},
		{FilesAdminID, "/files/_admin/TEST/", adm, 404, "", ""},
		{FilesAdminID, "/files/_admin/TEST/inconnu/x", adm, 404, "", ""},
		{FilesAdminID, "/files/TEST-alpha/doc/m.html", adm, 404, "", ""}, // ancienne forme retirée en v7.2.0
		{FilesAdminID, "/files/TEST-alpha", adm, 404, "", ""},
		{FilesAdminID, "/files/test-alpha/a/b/c", adm, 404, "", ""}, // jamais 403 « autre espace » : rien n'est révélé
		{FilesAdminID, "/files/x-dup/y", adm, 404, "", ""},
		{FilesAdminID, "/files/alice/cat/proj/x", adm, 403, "", ""},
		{FilesAdminID, "/files/_admin/TEST/alpha/../../etc", adm, 404, "", ""},
		{FilesAdminID, "/files/__claude-launcher__/pair", adm, 404, "", ""},
		{"alice", "/files/alice/cat/proj/readme.md", usr, 0, "", "readme.md"},
		{"alice", "/files/Alice/cat/proj/", usr, 0, "", ""},
		{"alice", "/files/alice/cat/proj", usr, 301, "/files/alice/cat/proj/", ""},
		{"alice", "/files/alice/CAT/PROJ/x", usr, 0, "", "x"},
		{"alice", "/files/cat/proj/readme.md", usr, 404, "", ""},  // ancienne forme de l'utilisateur retirée en v7.2.0
		{"alice", "/files/proj/readme.md", usr, 404, "", ""},      // forme courte supprimée
		{"alice", "/files/_admin/TEST/alpha/x", usr, 404, "", ""}, // l'espace _admin n'existe plus (v8, P4)
		{"alice", "/files/bob/cat/proj/x", usr, 403, "", ""},
		{"alice", "/files/TEST-alpha/x", usr, 404, "", ""}, // jamais l'espace de l'admin
		{"alice", "/files/alice/", usr, 404, "", ""},
		{"alice", "/files/alice/cat/", usr, 404, "", ""},
		{"alice", "/files//evil.example/x", usr, 404, "", ""},
	} {
		got := ResolveFiles(x.path, x.id, x.es)
		if got.Status != x.status || got.Location != x.loc || got.Sub != x.sub {
			t.Errorf("%s %s : %d loc=%q sub=%q, attendu %d loc=%q sub=%q", x.id, x.path, got.Status, got.Location, got.Sub, x.status, x.loc, x.sub)
		}
	}
}

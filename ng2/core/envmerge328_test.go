package core

import (
	"fmt"
	"strings"
	"testing"
)

// v7.1.1 LOT-4 (#328) — fusion des niveaux, validation à l'enregistrement et à l'ouverture, bornes de `timeouts`, bandeau d'ouverture.
// Contrat : user-backends.md §7 bis « Ordre de fusion et d'exécution » et « Format des paquets ». N'utilise que des identifiants EXISTANTS
// (parseEnvFile, withProject, withLauncher, MergeUserEnv, CheckUserEnvAllowed, ValidateUserEnv, ValidateConfig) : ROUGE tant que dev-backend n'a pas livré.
// Hypothèse : le résultat d'une fusion porte des `Packages` en forme canonique (alias résolus, `packages_by_manager` converti à la suite des `packages` de son
// niveau, doublons retirés sur la forme canonique) et un `PackagesByManager` vide.

// lvl328 : un niveau de l'espace d'un utilisateur (profil strict) ; lvlAdmin328 : un niveau de l'admin (profil souple).
func lvl328(t *testing.T, y string) EnvSpec {
	t.Helper()
	e, err := parseEnvFileStrict([]byte(y), "env.yaml")
	if err != nil {
		t.Fatalf("parse : %v\n%s", err, y)
	}
	return e
}

func lvlAdmin328(t *testing.T, y string) EnvSpec {
	t.Helper()
	e, err := parseEnvFile([]byte(y), "env.yaml")
	if err != nil {
		t.Fatalf("parse : %v\n%s", err, y)
	}
	return e
}

// Utilisateur : commun → template → projet, niveau par niveau (chaque niveau est analysé seul, son packages_by_manager à la suite de ses packages).
func TestMerge328UserCommonTemplateProject(t *testing.T) {
	common := lvl328(t, "packages: [a, yum:c]\npackages_by_manager:\n  apt: [b]\nsetup: [c1]\non_start: [o1]\n")
	tmpl := lvl328(t, "packages: [dnf:c, t]\nsetup: [t1]\non_start: [ot]\n")
	proj := lvl328(t, "packages: [p, a]\nsetup: [p1, c1]\non_start: [o1]\n")
	got := MergeUserEnv(common, tmpl.withProject(proj))
	if want := "a,dnf:c,apt:b,t,p"; strings.Join(got.Packages, ",") != want {
		t.Errorf("packages = %v, attendu %s (union dans l'ordre commun, template, projet ; doublons sur la forme canonique)", got.Packages, want)
	}
	if len(got.PackagesByManager) != 0 {
		t.Errorf("packages_by_manager subsiste après fusion : %v", got.PackagesByManager)
	}
	// setup et on_start : concaténation, doublons GARDÉS (une ligne répétée est jouée deux fois)
	if want := "c1,t1,p1,c1"; strings.Join(StepTexts(got.Setup), ",") != want {
		t.Errorf("setup = %v, attendu %s", got.Setup, want)
	}
	if want := "o1,ot,o1"; strings.Join(StepTexts(got.OnStart), ",") != want {
		t.Errorf("on_start = %v, attendu %s", got.OnStart, want)
	}
}

// Fusion additive : un niveau plus précis n'enlève jamais un paquet ni une ligne d'un niveau plus général.
func TestMerge328Additive(t *testing.T) {
	common := lvl328(t, "packages: [a, b]\nsetup: [c1]\n")
	proj := lvl328(t, "packages: [c]\n")
	got := MergeUserEnv(common, proj)
	if strings.Join(got.Packages, ",") != "a,b,c" || strings.Join(StepTexts(got.Setup), ",") != "c1" {
		t.Errorf("fusion = packages %v setup %v", got.Packages, got.Setup)
	}
	// `gh` et `apt:gh` restent deux entrées (résolues en un seul paquet à l'installation)
	got = MergeUserEnv(lvl328(t, "packages: [gh]\n"), lvl328(t, "packages: [apt:gh]\n"))
	if strings.Join(got.Packages, ",") != "gh,apt:gh" {
		t.Errorf("gh + apt:gh = %v", got.Packages)
	}
	// yum:x (commun) et dnf:x (projet) : une seule entrée
	got = MergeUserEnv(lvl328(t, "packages: [yum:x]\n"), lvl328(t, "packages: [dnf:x]\n"))
	if strings.Join(got.Packages, ",") != "dnf:x" {
		t.Errorf("yum:x + dnf:x = %v", got.Packages)
	}
}

// Admin : env.yaml du launcher → template → projet (withLauncher), launcher en tête, ses étapes d'abord ; profil souple (entrées de l'admin telles quelles).
func TestMerge328AdminLauncherTemplateProject(t *testing.T) {
	launcher := lvlAdmin328(t, "packages: [l, libc6:i386]\npackages_by_manager:\n  apk: [lk]\nsetup: [l1]\non_start: [lo]\n")
	tmpl := lvlAdmin328(t, "packages: [t]\nsetup: [t1]\n")
	proj := lvlAdmin328(t, "packages: [p, l]\nsetup: [p1]\non_start: [po]\n")
	got := tmpl.withProject(proj).withLauncher(launcher)
	if want := "l,libc6:i386,apk:lk,t,p"; strings.Join(got.Packages, ",") != want {
		t.Errorf("packages = %v, attendu %s (launcher, template, projet)", got.Packages, want)
	}
	if want := "l1,t1,p1"; strings.Join(StepTexts(got.Setup), ",") != want {
		t.Errorf("setup = %v, attendu %s", got.Setup, want)
	}
	if want := "lo,po"; strings.Join(StepTexts(got.OnStart), ",") != want {
		t.Errorf("on_start = %v, attendu %s", got.OnStart, want)
	}
	if len(got.PackagesByManager) != 0 {
		t.Errorf("packages_by_manager subsiste : %v", got.PackagesByManager)
	}
}

func mkPkgs328(prefix string, from, to int) string {
	var b strings.Builder
	b.WriteString("packages:\n")
	for i := from; i < to; i++ {
		fmt.Fprintf(&b, "  - %s%d\n", prefix, i)
	}
	return b.String()
}

// 64 entrées au plus APRÈS fusion et dédoublonnage (utilisateur) ; vérifié à l'ouverture sur template + projet (userEnvFromFiles) — ouverture refusée.
func TestMerge328Cap64AfterMerge(t *testing.T) {
	open := func(tmpl, proj string) error {
		_, err := userEnvFromFiles(map[string][]byte{"env-template.yaml": []byte(tmpl), "env.yaml": []byte(proj)})
		return err
	}
	if err := open(mkPkgs328("p", 0, 40), mkPkgs328("p", 30, 60)); err != nil {
		t.Errorf("60 entrées distinctes après fusion (10 communes) refusées : %v", err)
	}
	err := open(mkPkgs328("p", 0, 40), mkPkgs328("q", 0, 30))
	if err == nil || !strings.Contains(err.Error(), "64") {
		t.Errorf("70 entrées après fusion acceptées ou sans « 64 » : %v", err)
	}
}

// Ouverture (template, projet) : refus nommés par le profil strict (ouverture refusée, comme `mounts`), sans lire le disque.
func TestOpenUserEnv328PackagesStrict(t *testing.T) {
	for _, c := range []struct{ name, y, frag string }{
		{"espaces", "packages: ['apt:gh tot titi']\n", "une entrée = un paquet"},
		{"version", "packages: ['jq=1.6']\n", "jq=1.6"},
		{"option", "packages: ['-oDPkg::Pre-Invoke::=x']\n", "-oDPkg"},
		{"préfixe inconnu", "packages: ['libc6:i386']\n", "inconnu"},
		{"clé legacy inconnue", "packages_by_manager:\n  pacman: [x]\n", "pacman"},
	} {
		for _, file := range []string{"env.yaml", "env-template.yaml"} {
			_, err := userEnvFromFiles(map[string][]byte{file: []byte(c.y)})
			if err == nil || !strings.Contains(err.Error(), c.frag) {
				t.Errorf("%s dans %s : %v (attendu un refus citant %q)", c.name, file, err, c.frag)
			}
		}
	}
	e, err := userEnvFromFiles(map[string][]byte{"env.yaml": []byte("packages: [gh, apt:jq, yum:x, zypper:z]\n")})
	if err != nil || strings.Join(e.Packages, ",") != "gh,apt:jq,dnf:x,zypper:z" {
		t.Errorf("entrées valides : %v, %v", e.Packages, err)
	}
}

func hasSev328(ps []ConfigProblem, sev, frag string) bool {
	for _, p := range ps {
		if p.Severity == sev && strings.Contains(p.Message, frag) {
			return true
		}
	}
	return false
}

func errCount328(ps []ConfigProblem) (n int) {
	for _, p := range ps {
		if p.Severity == SevError {
			n++
		}
	}
	return n
}

// Enregistrement du commun de l'utilisateur : le format unique est validé, l'ancien avertissement « pas encore installé » est RETIRÉ.
func TestValidateUserEnv328Packages(t *testing.T) {
	if ps := ValidateUserEnv([]byte("packages:\n  - gh\n  - apt:jq\n  - yum:x\n")); len(ps) != 0 {
		t.Errorf("liste valide : problèmes %v (l'avertissement « packages non installés » est retiré)", ps)
	}
	for _, c := range []struct{ y, frag string }{
		{"packages:\n  - apt:gh tot titi\n", "une entrée = un paquet"},
		{"packages:\n  - jq=1.6\n", "jq=1.6"},
		{"packages:\n  - foo:bar\n", "gestionnaire inconnu"},
		{"packages_by_manager:\n  pacman: [x]\n", "pacman"},
	} {
		ps := ValidateUserEnv([]byte(c.y))
		if !hasSev328(ps, SevError, c.frag) {
			t.Errorf("%q : %v (attendu une erreur citant %q)", c.y, ps, c.frag)
		}
	}
	// 64 entrées au plus dès l'enregistrement du commun
	if ps := ValidateUserEnv([]byte(mkPkgs328("p", 0, 65))); errCount328(ps) == 0 {
		t.Error("65 entrées enregistrées")
	}
	if ps := ValidateUserEnv([]byte(mkPkgs328("p", 0, 64))); errCount328(ps) != 0 {
		t.Errorf("64 entrées refusées : %v", ps)
	}
}

// packages_by_manager : encore LU (converti), jamais refusé pour une clé connue ; avertissement « obsolète » dans les réglages (pas une erreur).
func TestValidateUserEnv328LegacyIsWarning(t *testing.T) {
	ps := ValidateUserEnv([]byte("packages_by_manager:\n  apt: [gh]\n  yum: [x]\n"))
	if errCount328(ps) != 0 {
		t.Errorf("packages_by_manager lu refusé : %v", ps)
	}
	if !hasSev328(ps, SevWarning, "est obsolète") {
		t.Errorf("avertissement « obsolète » absent : %v", ps)
	}
	if !hasSev328(ps, SevWarning, "apt:gh") && !hasSev328(ps, SevWarning, "packages: [apt:gh") {
		t.Errorf("l'avertissement ne montre pas la forme unique à utiliser : %v", ps)
	}
}

// Admin (profil souple, compatibilité) : libc6:i386, jq=1.6 et les chaînes à espaces ne sont PAS des erreurs ; clé legacy inconnue = avertissement.
func TestValidateConfig328AdminLax(t *testing.T) {
	ps := ValidateConfig(ConfLauncherEnv, []byte("packages:\n  - libc6:i386\n  - jq=1.6\n  - apt:gh tot\npackages_by_manager:\n  pacman: [x]\n"))
	if errCount328(ps) != 0 {
		t.Errorf("env.yaml de l'admin refusé : %v", ps)
	}
	if !hasSev328(ps, SevWarning, "pacman") {
		t.Errorf("clé legacy inconnue sans avertissement : %v", ps)
	}
}

// Onglet Conteneurs de l'utilisateur : `watch`, `env` et `image` sont refusés NOMMÉMENT au niveau commun.
func TestValidateUserEnv328CommonRefusals(t *testing.T) {
	for _, c := range []struct{ key, y string }{
		{"watch", "watch: [a.txt]\n"}, {"env", "env:\n  A: b\n"}, {"image", "image: x/y:1\n"}, {"prefer", "prefer: srv\n"},
	} {
		ps := ValidateUserEnv([]byte(c.y))
		if !hasSev328(ps, SevError, c.key) {
			t.Errorf("%s au commun : %v (attendu un refus qui nomme la clé)", c.key, ps)
		}
	}
}

// timeouts — bornes et refus nommés, à l'enregistrement du commun (contrat : tableau des clés, défauts 300/300/900).
func TestValidateUserEnv328TimeoutsBounds(t *testing.T) {
	ok := []string{
		"timeouts: {packages: 30}", "timeouts: {packages: 1800}", "timeouts: {packages: 600, setup: 1200}",
		"timeouts: {setup_command: 10, setup: 30}", "timeouts: {setup_command: 1800, setup: 3600}", "timeouts: {setup: 300}",
		"timeouts: {setup_command: 50, setup: 100}",
	}
	for _, y := range ok {
		if ps := ValidateUserEnv([]byte(y + "\n")); errCount328(ps) != 0 {
			t.Errorf("%s refusé : %v", y, ps)
		}
	}
	bad := []struct{ y, frag string }{
		{"timeouts: {packages: 29}", "`timeouts.packages` : entre 30 et 1800 secondes"},
		{"timeouts: {packages: 1801}", "`timeouts.packages` : entre 30 et 1800 secondes"},
		{"timeouts: {packages: 0}", "`timeouts.packages`"},
		{"timeouts: {packages: -5}", "`timeouts.packages`"},
		{"timeouts: {setup_command: 9}", "`timeouts.setup_command` : entre 10 et 1800 secondes"},
		{"timeouts: {setup_command: 1801, setup: 3600}", "`timeouts.setup_command` : entre 10 et 1800 secondes"},
		{"timeouts: {setup: 29, setup_command: 10}", "`timeouts.setup` : entre 30 et 3600 secondes"},
		{"timeouts: {setup: 3601}", "`timeouts.setup` : entre 30 et 3600 secondes"},
		{"timeouts: {foo: 10}", "`timeouts.foo` : clé inconnue (packages, setup_command, setup)"},
		{"timeouts: {packages: abc}", "`timeouts.packages`"},
		{"timeouts: {packages: 1.5}", "`timeouts.packages`"},
		{"timeouts: {packages: '60'}", "`timeouts.packages`"},
		{"timeouts: {setup_command: 600, setup: 300}", "`timeouts.setup`"}, // setup < setup_command
		{"timeouts: {setup: 100}", "`timeouts.setup`"},                     // setup_command effectif = défaut 300
	}
	for _, c := range bad {
		ps := ValidateUserEnv([]byte(c.y + "\n"))
		if !hasSev328(ps, SevError, c.frag) {
			t.Errorf("%s : %v (attendu une erreur « %s »)", c.y, ps, c.frag)
		}
	}
}

// timeouts chez l'admin : refusé nommément dans l'env.yaml du launcher (sans effet sur ses conteneurs) ; admis dans l'espace d'un utilisateur.
func TestValidateConfig328TimeoutsReservedToUsers(t *testing.T) {
	ps := ValidateConfig(ConfLauncherEnv, []byte("timeouts: {packages: 600}\n"))
	if !hasSev328(ps, SevError, "`timeouts` : réservé aux conteneurs d'utilisateur") {
		t.Errorf("env.yaml du launcher de l'admin : %v", ps)
	}
	if ps := ValidateUserEnv([]byte("timeouts: {packages: 600}\n")); errCount328(ps) != 0 {
		t.Errorf("espace de l'utilisateur : %v", ps)
	}
}

// Bandeau d'ouverture : ni `packages` ni `packages_by_manager` ne produisent de note à l'ouverture (l'avertissement « obsolète » est dans les réglages seulement).
func TestUserHooksNotes328NoOpeningBanner(t *testing.T) {
	for name, y := range map[string]string{"packages": "packages: [gh, apt:jq]\n", "legacy": "packages_by_manager:\n  apt: [gh]\n"} {
		notes := Engine{}.userHooksNotes(lvl328(t, y))
		if len(notes) != 0 {
			t.Errorf("%s : notes d'ouverture %v (aucun bandeau : l'utilisateur ne peut pas corriger un env-template.yaml)", name, notes)
		}
	}
}

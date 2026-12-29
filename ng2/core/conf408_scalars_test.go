package core

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Audit sécurité M1 : la conversion ne change JAMAIS une valeur — texte des nombres conservé, ce qui ne se convertit pas fidèlement est refusé (le YAML reste la source).
func TestConf408ConversionNeChangeAucuneValeur(t *testing.T) {
	// conservés à l'identique (le texte source se retrouve tel quel dans le JSON)
	for _, c := range []struct{ yaml, want string }{
		{"env:\n  GO_VERSION: 1.20\n", `"GO_VERSION": 1.20`},
		{"packages: [3.10]\n", "3.10"},
		{"timeouts:\n  start: 1e3\n", "1e3"},
		{"a: ~\nb: null\n", `"a": null`},
		{"setup: |\n  echo a\n  echo b\n", `"setup": "echo a\necho b\n"`},
		{"s: \"yes\"\nt: 'no'\n", `"s": "yes"`},
		{"base: &b {x: 1}\nuse: *b\n", `"use": {`},
	} {
		jb, err := ConfToJSON([]byte(c.yaml))
		if err != nil || !strings.Contains(string(jb), c.want) {
			t.Errorf("%q : %q attendu dans %s (%v)", c.yaml, c.want, jb, err)
			continue
		}
		if !confEquivalent([]byte(c.yaml), jb) {
			t.Errorf("%q : équivalence attendue", c.yaml)
		}
		if again, err := ConfToJSON(jb); err != nil || string(again) != string(jb) {
			t.Errorf("%q : le JSON produit se reconvertit à l'identique : %s / %v", c.yaml, again, err)
		}
	}
	// refusés : la conversion changerait la valeur ou le type (repli sur le YAML lu en mémoire)
	for _, y := range []string{
		"v: 0x1F\n", "v: 0o17\n", "v: 012\n", "v: 1_000\n", "v: .5\n", "v: +1\n", "v: .inf\n",
		"flag: yes\n", "flag: No\n", "flag: on\n", "flag: OFF\n", "flag: y\n",
		"a: 1\na: 2\n", "m: {<<: {x: 1}}\n",
	} {
		if jb, err := ConfToJSON([]byte(y)); err == nil {
			t.Errorf("%q : conversion refusée attendue, obtenu %s", y, jb)
		}
	}
	// l'équivalence voit la dérive d'un nombre (1.20 → 1.2)
	if confEquivalent([]byte("v: 1.20\n"), []byte("{\"v\": 1.2}")) {
		t.Error("1.20 et 1.2 ne sont pas équivalents")
	}
}

// Un env dont une valeur ne se convertit pas fidèlement reste en YAML (lu en mémoire) : rien n'est déplacé, la valeur effective et l'empreinte sont celles de la 8.1.x.
func TestConf408EnvAvecValeurNonConvertibleResteEnYAML(t *testing.T) {
	d := proj408(t, "image: debian:12\nenv:\n  N: 0x1F\n", "")
	approve408(t, d)
	e, err := LoadEnv(d)
	if err != nil {
		t.Fatal(err)
	}
	if e.Env["N"] != "0x1F" {
		t.Errorf("valeur effective inchangée : %q", e.Env["N"])
	}
	if exists408(d + "/.claude-launcher/env.json") {
		t.Error("env.json ne doit pas être créé")
	}
	if !exists408(d + "/.claude-launcher/env.yaml") {
		t.Error("env.yaml gardé en place")
	}
}

// Audit m2 : la reprise d'un verrou périmé a un seul gagnant ; un verrou frais n'est jamais volé.
func TestConf408VerrouPerimeReprisUneSeuleFois(t *testing.T) {
	jp := t.TempDir() + "/x.json"
	lp := jp + ".lock"
	if err := os.WriteFile(lp, []byte("1 h t\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(lp, old, old)
	rel, ok := confLock(jp)
	if !ok {
		t.Fatal("verrou périmé repris")
	}
	if _, ok2 := confLock(jp); ok2 {
		t.Error("un verrou frais n'est pas repris")
	}
	rel()
	if _, err := os.Stat(lp); err == nil {
		t.Error("verrou libéré")
	}
	if m, _ := filepath.Glob(lp + ".stale-*"); len(m) != 0 {
		t.Errorf("fichiers .stale-* laissés : %v", m)
	}
}

// Audit m4 : la conversion d'un env de projet d'utilisateur porte l'identité et le nom logique du projet (pas de chemin).
func TestConf408AuditConversionProjetUtilisateurPorteIdentiteEtProjet(t *testing.T) {
	var got [][3]string
	SetConfAuditHook(func(ev, file, id string) { got = append(got, [3]string{ev, file, id}) })
	t.Cleanup(func() { SetConfAuditHook(nil) })
	confAuditUser("config.converted", "github-9", "cat", "p", "env")
	if len(got) != 1 || got[0][2] != "github-9" || got[0][1] != "cat/p : env.yaml" || strings.Contains(got[0][1], "/files/") {
		t.Errorf("audit : %v", got)
	}
}

// Audit M1 (b) : un texte non convertible en JSON est signalé à la validation, avec sa ligne et la consigne ; jamais un échec muet à l'enregistrement.
func TestConf408ValeurNonConvertibleSignaleeALaValidationEtAlEnregistrement(t *testing.T) {
	txt := []byte("image: debian:12\nenv:\n  A: x\n  B: 0x1F\n")
	for name, ps := range map[string][]ConfigProblem{
		"env projet":   ValidateProjectEnv("", txt),
		"env launcher": ValidateConfig(ConfLauncherEnv, []byte("setup:\n  - echo\ntimeouts:\n  start: 012\n")),
		"env user":     ValidateUserEnv([]byte("setup:\n  - echo\ntimeouts:\n  start: 0x10\n")),
		"backends":     ValidateConfig(ConfBackends, []byte("backends:\n  a: {type: docker, ok: yes}\n")),
	} {
		found := false
		for _, p := range ps {
			if p.Severity == SevError && strings.Contains(p.Message, "non convertible en JSON") && strings.Contains(p.Message, "guillemets") && p.Line > 0 {
				found = true
			}
		}
		if !found {
			t.Errorf("%s : problème « non convertible » avec ligne attendu : %+v", name, ps)
		}
	}
	d := proj408(t, "image: debian:12\n", "")
	approve408(t, d)
	if ps, err := SaveConfigGuarded(ConfProjectEnv, EnvPath(d), txt, time.Time{}, nil, nil); err != ErrConfigInvalid || len(ps) == 0 {
		t.Errorf("enregistrement refusé avec le problème nommé (pas muet) : %v %+v", err, ps)
	}
}

// Audit M1 (a) : les alias sont développés (équivalence vérifiée), la fusion « << » est refusée ; un alias bombe est borné.
func TestConf408AliasDeveloppesFusionRefuseeBombeBornee(t *testing.T) {
	jb, err := ConfToJSON([]byte("a: &x [1, 2]\nb: *x\nc: &s hello\nd: *s\n"))
	if err != nil || !confEquivalent([]byte("a: &x [1, 2]\nb: *x\nc: &s hello\nd: *s\n"), jb) || !strings.Contains(string(jb), `"d": "hello"`) {
		t.Errorf("alias développés : %s %v", jb, err)
	}
	if _, err := ConfToJSON([]byte("base: &b {x: 1}\nuse:\n  <<: *b\n  y: 2\n")); err == nil || !strings.Contains(err.Error(), "ligne") {
		t.Errorf("« << » refusé avec sa ligne : %v", err)
	}
	bomb := "a: &a [x,x,x,x,x,x,x,x,x,x]\nb: &b [*a,*a,*a,*a,*a,*a,*a,*a,*a,*a]\nc: &c [*b,*b,*b,*b,*b,*b,*b,*b,*b,*b]\nd: &d [*c,*c,*c,*c,*c,*c,*c,*c,*c,*c]\ne: &e [*d,*d,*d,*d,*d,*d,*d,*d,*d,*d]\nf: &f [*e,*e,*e,*e,*e,*e,*e,*e,*e,*e]\ng: &g [*f,*f,*f,*f,*f,*f,*f,*f,*f,*f]\nh: [*g,*g,*g,*g,*g,*g,*g,*g,*g,*g]\n"
	if _, err := ConfToJSON([]byte(bomb)); err == nil {
		t.Error("une bombe d'alias est refusée (taille bornée)")
	}
}

// Audit M1 (d) : un env.yaml NON converti (valeur non convertible) reste lu en YAML : sceau valide, empreinte du bootstrap = celle de la 8.1.x, rien d'écrit.
func TestConf408EnvNonConvertibleGardeSceauEtEmpreinte(t *testing.T) {
	yamlEnv := "image: debian:12\nenv:\n  N: 0x1F\nsetup:\n  - echo ok\n"
	d := proj408(t, yamlEnv, "")
	approve408(t, d)
	old, err := parseEnvFile([]byte(yamlEnv), envFile)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ { // deux lectures : toujours YAML, toujours approuvé
		e, err := LoadEnv(d)
		if err != nil || e.hash() != old.hash() || EnvTrust(d) != TrustAccepted {
			t.Fatalf("lecture %d : empreinte/sceau inchangés attendus : %v %s", i, err, EnvTrust(d))
		}
	}
	if exists408(d + "/.claude-launcher/env.json") {
		t.Error("env.json ne doit pas exister")
	}
}

// Audit M1 (b) : migrate --check dit pourquoi un fichier reste en YAML (« non converti : … »), sans rien convertir.
func TestConf408MigrateCheckListeLesFichiersNonConvertis(t *testing.T) {
	c := conf408Start(t)
	c.write(c.userBackendsYAML(), "backends:\n  a: {type: docker, host: "+hostPub408+", volume: v, ok: yes}\n", 0o600)
	r := CheckMigration(MigOptions{Root: t.TempDir(), Config: Ng2ConfigDir(), Owner: owned(2000, 2000)})
	txt := r.Text()
	if !strings.Contains(txt, "non converti : backends.yaml") || !strings.Contains(txt, "ligne") {
		t.Errorf("migrate --check : « non converti : backends.yaml (raison) » attendu : %s", txt)
	}
	if exists408(c.userBackendsJSON()) {
		t.Error("migrate --check ne convertit rien")
	}
}

// « listen: off » est une valeur documentée (chaîne) : convertie telle quelle ; tout autre mot booléen non quoté reste refusé.
func TestConf408ListenOffEstUneChaine(t *testing.T) {
	jb, err := ConfToJSON([]byte("defaults:\n  desktop_web: { listen: off }\n"))
	if err != nil || !strings.Contains(string(jb), `"listen": "off"`) {
		t.Fatalf("listen: off converti en chaîne : %s %v", jb, err)
	}
	if _, err := ConfToJSON([]byte("defaults:\n  desktop_web: { enabled: off }\n")); err == nil {
		t.Error("« enabled: off » (booléen YAML 1.1) reste refusé")
	}
}

// Re-review sécurité : la valeur non convertible (secret numérique ou chaîne) n'apparaît dans AUCUN message : erreur, validation, migrate --check, journal ; chemin de clé + ligne + catégorie seulement.
func TestConf408MessageNeCitePasLaValeur(t *testing.T) {
	const secret = "0123456"
	txt := "image: debian:12\nenv:\n  PIN: " + secret + "\n  OK: yes\n"
	_, err := ConfToJSON([]byte(txt))
	if err == nil || strings.Contains(err.Error(), secret) || !strings.Contains(err.Error(), "env.PIN") || !strings.Contains(err.Error(), "ligne 3") || !strings.Contains(err.Error(), "octal") {
		t.Errorf("ConfToJSON : chemin env.PIN, ligne 3, catégorie, jamais la valeur : %v", err)
	}
	for _, ps := range [][]ConfigProblem{ValidateProjectEnv("", []byte(txt)), ValidateUserEnv([]byte("setup:\n  - echo\ntimeouts:\n  start: " + secret + "\n"))} {
		for _, p := range ps {
			if strings.Contains(p.Message, secret) {
				t.Errorf("la validation cite la valeur : %q", p.Message)
			}
		}
	}
	c := conf408Start(t)
	c.write(c.userBackendsYAML(), "backends:\n  a: {type: docker, host: "+hostPub408+", volume: v, token: "+secret+"}\n", 0o600)
	if txt := CheckMigration(MigOptions{Root: t.TempDir(), Config: Ng2ConfigDir(), Owner: owned(2000, 2000)}).Text(); strings.Contains(txt, secret) {
		t.Errorf("migrate --check cite la valeur : %s", txt)
	}
}

// « listen: off » : exception restreinte au chemin exact de la clé du schéma.
func TestConf408ListenOffRestreintAuSchema(t *testing.T) {
	for _, ok := range []string{
		"defaults:\n  desktop_web: { listen: off }\n", "defaults:\n  browser_server: { listen: off }\n",
		"hubs:\n  h:\n    desktop_web: { listen: off }\n", "hubs:\n  h:\n    windows:\n      browser_server: { listen: off }\n",
	} {
		if _, err := ConfToJSON([]byte(ok)); err != nil {
			t.Errorf("%q : accepté attendu : %v", ok, err)
		}
	}
	for _, ko := range []string{
		"foo:\n  listen: off\n", "listen: off\n", "defaults:\n  autre: { listen: off }\n", "defaults:\n  desktop_web: { enabled: off }\n",
		"defaults:\n  desktop_web:\n    x:\n      listen: off\n", "env:\n  listen: off\n",
	} {
		if _, err := ConfToJSON([]byte(ko)); err == nil {
			t.Errorf("%q : refusé attendu", ko)
		}
	}
}

// Re-review b : les erreurs d'analyse YAML (qui peuvent citer un fragment de valeur) sont réduites à « syntaxe YAML invalide (ligne N) » dans le journal et migrate --check ; confOnce est borné.
func TestConf408ErreursYAMLSansValeurEtOnceBorne(t *testing.T) {
	const secret = "s3cr3tPIN9"
	got := confErrNoValue(errors.New("yaml: line 4: cannot unmarshal !!str `" + secret + "` into int"))
	if strings.Contains(got, secret) || !strings.Contains(got, "ligne 4") {
		t.Errorf("sans valeur, avec la ligne : %q", got)
	}
	c := conf408Start(t)
	c.write(filepath.Join(Ng2ConfigDir(), "backends.json"), "{\"backends\": {\"a\": [ "+secret+" : : ]}}\n", 0o600)
	if txt := CheckMigration(MigOptions{Root: t.TempDir(), Config: Ng2ConfigDir(), Owner: owned(2000, 2000)}).Text(); strings.Contains(txt, secret) {
		t.Errorf("migrate --check cite un fragment de valeur : %s", txt)
	}
	// ce test SATURE confOnce (état global du processus) : sans remise à zéro, tout test « une seule fois » exécuté ensuite (TestConf408AuditYAMLIgnoreUneSeuleFois…) verrait la table pleine, donc l'évènement répété (#467)
	t.Cleanup(func() {
		confOnce.Range(func(k, _ any) bool { confOnce.Delete(k); return true })
		confOnceN.Store(0)
	})
	for i := 0; i < confOnceMax+50; i++ {
		confSeen("cap|" + strconv.Itoa(i))
	}
	if n := confOnceN.Load(); n > confOnceMax {
		t.Errorf("confOnce borné à %d : %d", confOnceMax, n)
	}
}

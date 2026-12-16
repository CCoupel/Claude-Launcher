package core

import (
	"os"
	"path/filepath"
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

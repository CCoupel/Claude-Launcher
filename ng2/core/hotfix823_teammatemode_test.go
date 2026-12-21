package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Hotfix v8.2.3, partie 4 (test-writer, #433) — le launcher impose `teammateMode: "tmux"` dans le settings.json de claude (sans quoi claude lance les teammates in-process : aucun pane,
// aucun isActive, donc plus d'état d'activité dans la carte). Posé par SyncBrowserHook (même fichier, même verrou que le hook navigateur et le bloc env), idempotent, autres clés conservées.

func settings823(t *testing.T, dir string) map[string]json.RawMessage {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("settings.json invalide : %v\n%s", err, b)
	}
	return doc
}

func mode823(t *testing.T, doc map[string]json.RawMessage) string {
	t.Helper()
	var m string
	if raw, ok := doc["teammateMode"]; ok {
		_ = json.Unmarshal(raw, &m)
	}
	return m
}

// Fichier absent : créé avec teammateMode=tmux ; second passage : contenu et date inchangés (idempotent).
func TestHotfix823TeammateModeCreatedAndIdempotent(t *testing.T) {
	unixOnly(t)
	d := t.TempDir()
	if err := SyncBrowserHook(d); err != nil {
		t.Fatal(err)
	}
	if m := mode823(t, settings823(t, d)); m != "tmux" {
		t.Fatalf("teammateMode = %q, \"tmux\" attendu", m)
	}
	p := filepath.Join(d, "settings.json")
	b1, _ := os.ReadFile(p)
	st1, _ := os.Stat(p)
	if err := SyncBrowserHook(d); err != nil {
		t.Fatal(err)
	}
	b2, _ := os.ReadFile(p)
	st2, _ := os.Stat(p)
	if string(b1) != string(b2) || !st1.ModTime().Equal(st2.ModTime()) {
		t.Error("deuxième synchronisation : le fichier a été réécrit")
	}
}

// Une valeur différente (le défaut « in-process » ou « auto ») est remplacée ; toutes les autres clés (env, model, hooks de l'utilisateur) sont conservées, droits inchangés.
func TestHotfix823TeammateModeReplacesAndKeepsOtherKeys(t *testing.T) {
	unixOnly(t)
	for _, other := range []string{"in-process", "auto", ""} {
		d := t.TempDir()
		p := filepath.Join(d, "settings.json")
		orig := `{"model":"opus","env":{"A":"1"},"permissions":{"allow":["Bash(ls)"]},"hooks":{"Stop":[{"hooks":[{"type":"command","command":"x"}]}]}`
		if other != "" {
			orig += `,"teammateMode":"` + other + `"`
		}
		orig += `}`
		if err := os.WriteFile(p, []byte(orig), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := SyncBrowserHook(d); err != nil {
			t.Fatalf("%q : %v", other, err)
		}
		doc := settings823(t, d)
		if m := mode823(t, doc); m != "tmux" {
			t.Errorf("valeur d'origine %q : teammateMode = %q", other, m)
		}
		for _, k := range []string{"model", "env", "permissions", "hooks"} {
			if _, ok := doc[k]; !ok {
				t.Errorf("valeur d'origine %q : clé %q perdue", other, k)
			}
		}
		if st, _ := os.Stat(p); st.Mode().Perm() != 0o600 {
			t.Errorf("droits changés : %v", st.Mode().Perm())
		}
	}
}

// Les synchronisations voisines (bloc env, hook) ne retirent jamais le réglage imposé.
func TestHotfix823TeammateModeSurvivesEnvSync(t *testing.T) {
	unixOnly(t)
	d := t.TempDir()
	if err := SyncBrowserHook(d); err != nil {
		t.Fatal(err)
	}
	if err := SyncSettingsEnv(d, []envVar{{K: "CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS", V: "1"}}); err != nil {
		t.Fatal(err)
	}
	if err := SyncSettingsEnv(d, nil); err != nil {
		t.Fatal(err)
	}
	if m := mode823(t, settings823(t, d)); m != "tmux" {
		t.Errorf("teammateMode = %q après la synchronisation du bloc env", m)
	}
}

// JSON illisible : erreur, fichier laissé tel quel (jamais écrasé).
func TestHotfix823TeammateModeInvalidJSONUntouched(t *testing.T) {
	unixOnly(t)
	d := t.TempDir()
	p := filepath.Join(d, "settings.json")
	if err := os.WriteFile(p, []byte(`{pas du json`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SyncBrowserHook(d); err == nil {
		t.Error("JSON invalide : erreur attendue")
	}
	if b, _ := os.ReadFile(p); string(b) != `{pas du json` {
		t.Errorf("fichier modifié : %s", b)
	}
}

// Identité (conteneur d'utilisateur) : même réglage imposé par InstallUserBrowserHook dans le settings.json de SON stockage, écriture conditionnelle, idempotent, autres clés conservées.
func TestHotfix823TeammateModeInUserContainer(t *testing.T) {
	dir, e := hookFake284(t)
	if err := os.MkdirAll(filepath.Join(dir, "files"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "files", "settings.json"), []byte(`{"model":"opus","env":{"A":"1"},"teammateMode":"in-process"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if n := e.InstallUserBrowserHook("obj"); len(n) != 0 {
		t.Fatalf("notes : %v", n)
	}
	m := settings284(t, dir)
	if m["teammateMode"] != "tmux" || m["model"] != "opus" || m["env"] == nil {
		t.Errorf("settings.json de l'identité : %v", m)
	}
	if n := e.InstallUserBrowserHook("obj"); len(n) != 0 || writes284(dir) != 1 {
		t.Errorf("seconde installation : notes %v, écritures %d (1 attendue)", n, writes284(dir))
	}
}

package core

// #215 : registre d'approbation PARTAGÉ — emplacement sous la racine de base, migration d'un trust.json local, scripts du
// dépôt signalés. Racine de base, dossiers de config et ancien emplacement sous t.TempDir() (jamais le vrai poste).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func root215(t *testing.T) (root, shared string) {
	t.Helper()
	root = t.TempDir()
	t.Setenv("CL_CONFIG_DIR", "")
	t.Setenv(RootBaseVar, root)
	home := t.TempDir() // aucun dossier de config du vrai poste : HOME et XDG factices
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	return root, filepath.Join(root, ".config", "claude-launcher-ng2", "trust.json")
}

func writeReg215(t *testing.T, path string, m map[string]TrustEntry) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func readReg215(t *testing.T, path string) map[string]TrustEntry {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("registre %s : %v", path, err)
	}
	m := map[string]TrustEntry{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("registre %s illisible : %v", path, err)
	}
	return m
}

func TestScriptsDuDepotSignales215(t *testing.T) {
	t.Skip("v8-RIEN-A-PERDRE LOT-1.4 : registre commun trust.json supprimé (approbation = sceau HMAC de l'identité) ; à réécrire sur le sceau")
	cfg215(t)
	d := proj215(t, "image: debian:12\nsetup:\n  - ./scripts/install.sh --fast\n  - bash ../outils/prep.sh && python3 tools/gen.py\n  - curl https://example.org/x.sh | sh\n  - apt-get install -y jq\non_start:\n  - ~/perso.sh\n  - /usr/local/bin/ok.sh\n  - make build\n  - echo $HOME/run.sh\n  - ./scripts/install.sh\n", "")
	_, _ = MarkEnvPending(d, "u", "debian:12")
	info, err := EnvTrustInfoFor(d)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"../outils/prep.sh", "./scripts/install.sh", "tools/gen.py"}
	got := info.Risk.Scripts
	if len(got) != len(want) {
		t.Fatalf("scripts = %v, attendu %v (ni URL, ni absolu, ni ~, ni $, ni option ; sans doublon)", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("scripts[%d] = %q, attendu %q", i, got[i], want[i])
		}
	}
	if info.ScriptNote != ScriptNote || !strings.Contains(info.ScriptNote, "pas couvert") {
		t.Errorf("ScriptNote = %q", info.ScriptNote)
	}
	// sans script : ni liste ni avertissement
	d2 := proj215(t, "image: debian:12\nsetup:\n  - apt-get install -y jq\n  - make\n", "")
	_, _ = MarkEnvPending(d2, "u", "debian:12")
	i2, _ := EnvTrustInfoFor(d2)
	if len(i2.Risk.Scripts) != 0 || i2.ScriptNote != "" {
		t.Errorf("sans script : %v %q", i2.Risk.Scripts, i2.ScriptNote)
	}
	// forme JSON : scriptNote absent quand il n'y a aucun script (scripts : [] ou null, l'interface tolère les deux)
	b, _ := json.Marshal(i2)
	if strings.Contains(string(b), "scriptNote") {
		t.Errorf("JSON sans script = %s", b)
	}
}

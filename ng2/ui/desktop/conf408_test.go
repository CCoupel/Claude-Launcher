package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

// LOT-2 (#408, v8.2.0) — configuration en JSON : éditeur et identités, côté ui/desktop. Écrits depuis contracts/config-json.md §1, §2, §4 (P8).
// Boîte noire : appels d'API (kind inchangés), fichiers réels (chemins du contrat §1).

const (
	ymlAlice408 = "# commentaire\nbackends:\n  mien:\n    type: docker\n    host: tcp://93.184.216.35:2376\n    volume: v\n"
	aliceDir408 = "github-1111"
)

func aliceFiles408(t *testing.T) (yamlP, jsonP string) {
	t.Helper()
	d := filepath.Join(core.UsersDir(), aliceDir408)
	_ = os.MkdirAll(d, 0o700)
	return filepath.Join(d, "backends.yaml"), filepath.Join(d, "backends.json")
}

// Ouvrir l'éditeur sur un YAML non converti déclenche la conversion ; le chemin rendu est le fichier réel ; `kind` reste « backends.yaml ».
func TestConf408EditeurOuvertureConvertitEtKindInchange(t *testing.T) {
	s := sp255Server(t)
	yp, jp := aliceFiles408(t)
	if err := os.WriteFile(yp, []byte(ymlAlice408), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, errMsg, res := ed255Do(t, s, "alice", "configModel", map[string]any{"kind": "backends.yaml"})
	if errMsg != "" || !strings.Contains(raw, "mien") {
		t.Fatalf("configModel (kind inchangé) : %.300s %q", raw, errMsg)
	}
	if _, err := os.Stat(jp); err != nil {
		t.Fatalf("ouvrir l'éditeur est une lecture : conversion attendue : %v", err)
	}
	if _, err := os.Stat(yp); err == nil {
		t.Error("YAML déplacé en .back_<date>")
	}
	if p, _ := res["path"].(string); !strings.HasSuffix(p, "backends.json") {
		t.Errorf("path désigne le fichier réel (.json) : %q", p)
	}
	// texte de l'éditeur (configOpen) = le JSON stocké
	raw, _, ores := ed255Do(t, s, "alice", "configOpen", map[string]any{"kind": "backends.yaml"})
	content, _ := ores["content"].(string)
	b, _ := os.ReadFile(jp)
	if content != string(b) || !strings.HasPrefix(strings.TrimSpace(content), "{") {
		t.Errorf("l'éditeur affiche le JSON stocké : %.200s", raw)
	}
}

// Édition par nœuds (éditeur structuré) : écrit le JSON, jamais de YAML ; le texte édité en JSON invalide donne sa ligne.
func TestConf408EditeurEcritLeJSONEtDonneLaLigneDeLErreur(t *testing.T) {
	s := sp255Server(t)
	yp, jp := aliceFiles408(t)
	if err := os.WriteFile(yp, []byte(ymlAlice408), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, m := ed255Do(t, s, "alice", "configModel", map[string]any{"kind": "backends.yaml"})
	mt, _ := m["mtime"].(string)
	ch := []any{map[string]any{"op": "set", "at": []string{"backends", "mien", "volume"}, "value": "v2"}}
	raw, _, res := ed255Do(t, s, "alice", "configApply", map[string]any{"kind": "backends.yaml", "path": "", "mtime": mt, "changes": ch})
	if res["saved"] != true {
		t.Fatalf("configApply : %.300s", raw)
	}
	if b, _ := os.ReadFile(jp); !strings.Contains(string(b), "v2") {
		t.Errorf("le JSON porte la modification : %s", b)
	}
	if _, err := os.Stat(yp); err == nil {
		t.Error("aucune écriture YAML")
	}
	// texte : JSON invalide (virgule en trop ligne 4) → refus avec la ligne, rien d'écrit
	before, _ := os.ReadFile(jp)
	_, _, ores := ed255Do(t, s, "alice", "configOpen", map[string]any{"kind": "backends.yaml"})
	mt2, _ := ores["mtime"].(string)
	bad := "{\n  \"backends\": {\n    \"mien\": {\"type\": \"docker\", \"host\": \"tcp://93.184.216.35:2376\", \"volume\": \"v\",\n    }\n  }\n}\n" // champs d'utilisateur valides : R1 passe, la syntaxe JSON est refusée avec sa ligne
	raw, _, sres := ed255Do(t, s, "alice", "configSave", map[string]any{"kind": "backends.yaml", "content": bad, "mtime": mt2})
	if sres["invalid"] != true || !strings.Contains(raw, "\"line\"") {
		t.Errorf("JSON invalide : refus avec le numéro de ligne : %.300s", raw)
	}
	if after, _ := os.ReadFile(jp); string(after) != string(before) {
		t.Error("un refus ne modifie rien")
	}
	// texte valide : accepté
	good := "{\n  \"backends\": {\n    \"mien\": {\"type\": \"docker\", \"host\": \"tcp://93.184.216.35:2376\", \"volume\": \"v3\"}\n  }\n}\n"
	raw, _, sres = ed255Do(t, s, "alice", "configSave", map[string]any{"kind": "backends.yaml", "content": good, "mtime": mt2})
	if sres["saved"] != true {
		t.Fatalf("JSON valide : %.300s", raw)
	}
	if b, _ := os.ReadFile(jp); !strings.Contains(string(b), "v3") {
		t.Errorf("le texte JSON est enregistré : %s", b)
	}
}

// §1 : les identités dont la configuration est en JSON seulement sont reconnues (companionIdentities).
func TestConf408CompanionIdentitiesReconnaitLeJSONSeul(t *testing.T) {
	sp255Server(t)
	_, jp := aliceFiles408(t)
	if err := os.WriteFile(jp, []byte(`{"backends":{"mien":{"type":"docker","host":"tcp://93.184.216.35:2376","volume":"v"}}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, k := range companionIdentities(core.AuthConf{}, nil) {
		if k.sp.ID == aliceDir408 {
			found = true
		}
	}
	if !found {
		t.Error("une identité dont backends.json existe seule (aucun YAML) reçoit la réconciliation du compagnon")
	}
}

// Éditeur (frontal) : libellé « Éditer en JSON », plus de « YAML » dans les actions ; identifiants `kind` inchangés ; le script reste valide.
func TestConf408EditeurFrontal(t *testing.T) {
	js := asset(t, "settings.js")
	if !strings.Contains(js, "Éditer en JSON") {
		t.Error("bouton « Éditer en JSON » absent de settings.js")
	}
	for _, old := range []string{"Éditer en YAML", "Éditer le YAML", "Éditer YAML"} {
		if strings.Contains(js, old) {
			t.Errorf("libellé obsolète %q (P8 : l'éditeur texte est en JSON)", old)
		}
	}
	for _, kind := range []string{"'backends.yaml'", "'env.yaml'", "'project-env'", "'config.conf'"} {
		if !strings.Contains(js, kind) {
			t.Errorf("identifiant de kind %s supprimé : l'API reste inchangée", kind)
		}
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent")
	}
	wd, _ := os.Getwd()
	tmp := filepath.Join(t.TempDir(), "settings.mjs")
	if err := os.WriteFile(tmp, []byte(js), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = wd
	if out, err := exec.Command(node, "--check", tmp).CombinedOutput(); err != nil {
		t.Errorf("settings.js n'est plus un script valide : %v\n%s", err, out)
	}
}

// QUALIF D2 : le hub RÉEL (mode proxy, RunWeb) écrit les évènements de conversion dans audit.jsonl — le hook est posé au démarrage, pas à la main.
func TestConf408HubReelAuditeLaConversion(t *testing.T) {
	px172Env(t)
	s := px172Start(t, false)
	yp := filepath.Join(core.Ng2ConfigDir(), "env.yaml")
	if err := os.WriteFile(yp, []byte("setup:\n  - echo ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := core.ReadConfFile(core.LauncherEnvPath(), nil); err != nil { // première lecture : conversion
		t.Fatal(err)
	}
	if err := os.WriteFile(yp, []byte("setup:\n  - echo autre\n"), 0o644); err != nil { // YAML qui réapparaît
		t.Fatal(err)
	}
	if _, err := core.ReadConfFile(core.LauncherEnvPath(), nil); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, l := range s.auditLines(t) {
		if m, _ := l["method"].(string); strings.HasPrefix(m, "config.") {
			seen[m] = true
			if tg, _ := l["target"].(string); tg != "env.yaml" {
				t.Errorf("fichier logique attendu env.yaml : %v", l)
			}
			if strings.Contains(fmt.Sprint(l), "echo") {
				t.Errorf("jamais de contenu dans l'audit : %v", l)
			}
		}
	}
	if !seen["config.converted"] || !seen["config.yaml.ignored"] {
		t.Errorf("audit.jsonl du hub réel : config.converted et config.yaml.ignored attendus, vu %v", seen)
	}
}

package desktop

import (
	"encoding/json"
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
			if u, _ := l["user"].(string); u == "" {
				t.Errorf("identité manquante dans l'audit de conversion : %v", l)
			}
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

// QUALIF R3 : « Outillage du launcher » (configModel env.yaml d'un utilisateur) lit packages/setup/on_start de l'env.json de l'espace.
func TestConf408ModeleEnvUtilisateurLitLeJSON(t *testing.T) {
	s := sp255Server(t)
	d := filepath.Join(core.UsersDir(), aliceDir408)
	_ = os.MkdirAll(d, 0o700)
	if err := os.WriteFile(filepath.Join(d, "env.json"), []byte("{\"packages\":[\"jq\"],\"setup\":[\"echo qa408\"],\"on_start\":[\"echo go\"]}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, errMsg, _ := ed255Do(t, s, "alice", "configModel", map[string]any{"kind": "env.yaml"})
	for _, w := range []string{"jq", "echo qa408", "echo go"} {
		if errMsg != "" || !strings.Contains(raw, w) {
			t.Fatalf("modèle de l'env commun : %q absent : %.400s %q", w, raw, errMsg)
		}
	}
}

// QUALIF R3 (poste) : le modèle de l'env du launcher lit packages/setup/on_start de env.json.
func TestConf408ModeleEnvLauncherLitLeJSON(t *testing.T) {
	sandbox(t, "", "alpha")
	var r recorder
	a := newApp(t, r.emit)
	if err := os.WriteFile(core.LauncherEnvPath(), []byte("{\"packages\":[\"jq\"],\"setup\":[\"echo qa408\"]}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]any{"kind": "env.yaml"})
	res, err := a.Dispatch("configModel", b)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(res)
	for _, w := range []string{"jq", "echo qa408"} {
		if !strings.Contains(string(out), w) {
			t.Fatalf("modèle de l'env du launcher : %q absent : %.400s", w, out)
		}
	}
}

// QUALIF R2 : l'ouverture des Réglages d'un projet d'utilisateur (même fermé) est une lecture : un env.yaml est converti en env.json (contrat §3.3).
func TestConf408ReglagesProjetUtilisateurConvertissent(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	if err := os.WriteFile(filepath.Join(u.files, "env.yaml"), []byte("image: debian:12\npackages: [jq]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(u.files, "env.json"))
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	if !strings.Contains(fmt.Sprint(ps), "jq") {
		t.Fatalf("les réglages affichent l'env : %v", ps)
	}
	if _, err := os.Stat(filepath.Join(u.files, "env.json")); err != nil {
		t.Errorf("env.yaml converti à la lecture des Réglages : %v", err)
	}
}

// Audit m3 : si le JSON à sceller ne se produit pas, rien n'est scellé et la réponse le dit.
func TestConf408ReglagesEchecDuJSONAScellerNeScellePas(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	openReady328(t, u)
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	core.SetSealJSONFault(func() error { return fmt.Errorf("échec provoqué") })
	t.Cleanup(func() { core.SetSealJSONFault(nil) })
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": pkgChange328(ps["envMtime"], "vim")})
	if r["ok"] != true {
		t.Fatalf("enregistrement : %v", r)
	}
	if r["sealed"] == true || !strings.Contains(fmt.Sprint(r["note"]), "à redonner") {
		t.Errorf("rien n'est scellé, approbation à redonner : %v", r)
	}
}

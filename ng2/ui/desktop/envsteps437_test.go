package desktop

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// #437 — API : projectApply `set ["setup"]` / `["on_start"]` avec des étapes objets (contracts/env-steps.md §2, §7, règle ES8) : le fichier est réécrit sous la forme envoyée,
// les refus sont nommés (setup[<i>], setup[<i>].run), projectSettings rend les étapes sous leur forme d'origine. Projet d'utilisateur (ut4), mêmes appels que usergate328_test.go.

func stepsChange437(mt any, key string, steps any) map[string]any {
	return map[string]any{"mtime": mt, "changes": []any{map[string]any{"op": "set", "at": []string{key}, "value": steps}}}
}

func TestApiEtapesObjetsReecritesTellesQuelles437(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	setup := []any{"npm ci", map[string]any{"name": "Go", "run": []any{"V=1", "echo $V"}}, "a\nb", map[string]any{"name": "Web", "run": []any{"cd web", "", "npm ci"}}}
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": stepsChange437(ps["envMtime"], "setup", setup)})
	if r["ok"] != true {
		t.Fatalf("enregistrement d'étapes objets : %v", r)
	}
	want, _ := json.Marshal(setup)
	var got struct {
		Setup json.RawMessage `json:"setup"`
	}
	if err := json.Unmarshal([]byte(envFile328(u)), &got); err != nil {
		t.Fatalf("env.json illisible : %v\n%s", err, envFile328(u))
	}
	if g := strings.Join(strings.Fields(string(got.Setup)), ""); g != strings.Join(strings.Fields(string(want)), "") {
		t.Errorf("env.json : setup = %s, attendu %s (ordre, forme et ordre des clés conservés)", got.Setup, want)
	}
	// projectSettings : même tableau, même forme
	ps2 := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
	b, _ := json.Marshal(ps2["env"])
	if !strings.Contains(string(b), `"name":"Go"`) || !strings.Contains(string(b), `"run":["V=1","echo $V"]`) {
		t.Errorf("projectSettings.env ne rend pas les étapes objets :\n%s", b)
	}
	// on_start : même forme
	r = u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": stepsChange437(ps2["envMtime"], "on_start", []any{map[string]any{"name": "Hook", "run": []any{"echo hi"}}, "echo bye"})})
	if r["ok"] != true || !strings.Contains(strings.Join(strings.Fields(envFile328(u)), ""), `"on_start":[{"name":"Hook","run":["echohi"]},"echobye"]`) {
		t.Errorf("on_start objet : %v\n%s", r, envFile328(u))
	}
}

func TestApiEtapesRefusNommes437(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	for _, c := range []struct {
		name  string
		steps any
		want  string
	}{
		{"run vide", []any{map[string]any{"name": "a", "run": []any{}}}, "setup[0].run"},
		{"name vide", []any{map[string]any{"name": "", "run": []any{"x"}}}, "name"},
		{"clé inconnue", []any{"ok", map[string]any{"name": "a", "run": []any{"x"}, "cwd": "/"}}, "setup[1]"},
		{"run chaîne", []any{map[string]any{"name": "a", "run": "npm ci"}}, "liste de commandes attendue"},
		{"nombre", []any{3}, "chaîne ou { name, run } attendu"},
	} {
		ps := u.do(t, "alice", "projectSettings", map[string]any{"path": p4})
		before := envFile328(u)
		r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "env": stepsChange437(ps["envMtime"], "setup", c.steps)})
		blob, _ := json.Marshal(r)
		if r["ok"] == true && r["saved"] != false {
			t.Errorf("%s : accepté : %s", c.name, blob)
			continue
		}
		if !strings.Contains(string(blob), c.want) {
			t.Errorf("%s : refus sans %q : %s", c.name, c.want, blob)
		}
		if envFile328(u) != before {
			t.Errorf("%s : le fichier a été modifié malgré le refus", c.name)
		}
	}
}

// Éditeur des étapes (M2 B, §7.1, ES10) : stepsToText / textToSteps / stepsChange du settings.js RÉEL sous node (testdata/envsteps437_ui.js).
func TestClientEditeurEtapes437(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : simulation ignorée")
	}
	wd, _ := os.Getwd()
	out, err := exec.Command(node, filepath.Join(wd, "testdata", "envsteps437_ui.js"), filepath.Join(wd, "frontend", "settings.js")).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "OK") {
		t.Errorf("éditeur des étapes : %v\n%s", err, out)
	}
}

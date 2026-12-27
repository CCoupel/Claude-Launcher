package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Instantanés du profil base (CS4). CL_UPDATE_GOLDEN=1 les régénère : à ne faire QUE sur du code v8.2.3 (sans #436) — jamais pour faire passer un test rouge.
// Exception #440 : le script de démarrage embarqué (et l'annotation cl.boot, son empreinte) se régénère à chaque changement VOULU du script ; le diff doit se limiter à ces lignes.

func csGolden(t *testing.T, name string, got string) {
	t.Helper()
	p := filepath.Join("testdata", name)
	if os.Getenv("CL_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(p, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("instantané %s absent : %v", p, err)
	}
	if string(want) != got {
		t.Errorf("le profil base diffère de la v8.2.3 (%s) :\n--- attendu\n%s\n--- obtenu\n%s", name, want, got)
	}
}

// csGoldenK8s : manifeste sans l'annotation cl.sec (StatefulSet et gabarit de pod), JSON indenté à clés triées.
func csGoldenK8s(t *testing.T, m map[string]any) {
	t.Helper()
	b, _ := json.Marshal(m)
	var c map[string]any
	_ = json.Unmarshal(b, &c)
	if ann, ok := c["metadata"].(map[string]any)["annotations"].(map[string]any); ok {
		delete(ann, "cl.sec")
	}
	// #438 : cl.uid et cl.res sont les seuls écarts d'étiquettes à la création (RS1) ; retirés comme cl.sec pour garder l'instantané v8.2.3
	for _, lm := range []map[string]any{c["metadata"].(map[string]any)["labels"].(map[string]any),
		c["spec"].(map[string]any)["template"].(map[string]any)["metadata"].(map[string]any)["labels"].(map[string]any)} {
		delete(lm, "cl.uid")
		delete(lm, "cl.res")
	}
	if ann, ok := c["spec"].(map[string]any)["template"].(map[string]any)["metadata"].(map[string]any)["annotations"].(map[string]any); ok {
		delete(ann, "cl.sec")
	}
	out, _ := json.MarshalIndent(c, "", "  ")
	csGolden(t, "cs436_base_k8s.golden.json", string(out)+"\n")
}

// csGoldenDocker : argv sans le label cl.sec ni l'horodatage cl.created, un argument par ligne.
func csGoldenDocker(t *testing.T, typ string, args []string) {
	t.Helper()
	var l []string
	for _, a := range args {
		if strings.HasPrefix(a, "--label=cl.sec=") || strings.HasPrefix(a, "--label=cl.created=") ||
			strings.HasPrefix(a, "--label="+userUIDLabel+"=") || strings.HasPrefix(a, "--label="+userResLabel+"=") {
			continue
		}
		l = append(l, a)
	}
	csGolden(t, "cs436_base_"+typ+".golden.txt", strings.Join(l, "\n")+"\n")
}

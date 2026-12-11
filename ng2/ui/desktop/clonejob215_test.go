//go:build !windows

package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Deux create git forgés simultanés : une seule place (un seul job, annulable), l'autre refusée « création en cours » ;
// l'annulation nettoie le dossier créé.
func TestDeuxCreateGitConcurrentsUnSeulJob215(t *testing.T) {
	f := newFix215(t, "sleep 30") // le clone ne finit pas : le job reste « running »
	out := make(chan map[string]any, 6)
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			args := gitArgs215(f.base)
			args["name"] = "clone" + string(rune('a'+i))
			b, _ := json.Marshal(args)
			v, err := f.a.Dispatch("create", b)
			m, _ := v.(map[string]any)
			if err != nil {
				m = map[string]any{"error": err.Error()}
			}
			out <- m
		}(i)
	}
	wg.Wait()
	close(out)
	jobs, busy := 0, 0
	var id string
	for m := range out {
		switch {
		case m["error"] != nil:
			t.Errorf("erreur inattendue : %v", m)
		case m["job"] != nil:
			jobs++
			id, _ = m["job"].(string)
		case m["code"] == "busy" && strings.Contains(fmt.Sprint(m["msg"]), "création en cours"):
			busy++
		default:
			t.Errorf("réponse inattendue : %v", m)
		}
	}
	if jobs != 1 || busy != 5 {
		t.Fatalf("jobs=%d refus=%d, attendu 1 et 5", jobs, busy)
	}
	if j := f.job(); j == nil || j.ID != id || j.State != "running" {
		t.Fatalf("instantané du job : %+v", j)
	}
	if v := dispatchJSON(t, f.a, "createCancel", map[string]any{"job": id}); v["ok"] != true {
		t.Fatalf("annulation refusée : %v", v)
	}
	until353(t, "job terminé après annulation", func() bool { j := f.job(); return j != nil && j.State == "failed" })
	ents, _ := os.ReadDir(filepath.Join(f.base, "CLONES"))
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), "clone") {
			t.Errorf("dossier %s non nettoyé", e.Name())
		}
	}
}

// initProposalAnswer : seul un projet CONNU portant le marqueur est accepté.
func TestInitProposalAnswerRefuseUnChemin215(t *testing.T) {
	base214(t)
	var r recorder
	a := newApp(t, r.emit)
	ext := t.TempDir() // hors arbre, avec marqueur
	if err := os.MkdirAll(filepath.Join(ext, ".claude-launcher"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(ext, ".claude-launcher", "init-proposed"), nil, 0o644)
	for _, p := range []string{ext, "/etc", "", "../x"} {
		b, _ := json.Marshal(map[string]any{"path": p, "run": true})
		v, err := a.Dispatch("initProposalAnswer", b)
		m, _ := v.(map[string]any)
		if err == nil && m["ok"] != false {
			t.Errorf("chemin %q accepté : %v", p, v)
		}
	}
	if !core215Pending(ext) {
		t.Error("marqueur d'un chemin hors arbre retiré")
	}
}

func core215Pending(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".claude-launcher", "init-proposed"))
	return err == nil
}

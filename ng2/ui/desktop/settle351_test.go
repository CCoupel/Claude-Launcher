package desktop

import (
	"encoding/json"
	"testing"
	"time"
)

// settle351 : une réponse de create. Forme asynchrone {ok, job} (#351) → attend la fin du job et rend {tab} (ou {ok:false, msg} s'il a échoué) ;
// forme synchrone {tab} ou refus → rendue telle quelle. Les tests antérieurs à #351 (create214/215) restent valables dans les deux formes.
func settle351(t *testing.T, a *App, v map[string]any) map[string]any {
	t.Helper()
	if v == nil || v["job"] == nil {
		return v
	}
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(30 * time.Millisecond) {
		b, _ := json.Marshal(a.Snapshot())
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		j, _ := m["newJob"].(map[string]any)
		if j == nil || j["id"] != v["job"] {
			continue
		}
		switch j["state"] {
		case "done":
			return map[string]any{"ok": true, "tab": j["tab"], "path": j["path"], "job": v["job"]}
		case "failed":
			return map[string]any{"ok": false, "msg": j["msg"], "job": v["job"]}
		}
	}
	t.Fatalf("le job %v n'atteint ni done ni failed", v["job"])
	return nil
}

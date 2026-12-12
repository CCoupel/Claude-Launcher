//go:build !windows

package desktop

import (
	"encoding/json"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

// audit « project.delete » : sans nom de fichier ni de branche ; un refus est audité.
func TestDeleteAuditEntry344(t *testing.T) {
	id := &core.Principal{Login: "alice", Role: core.RoleUser}
	args := json.RawMessage(`{"path":"d/cat/proj","deleteStorage":true,"confirmName":"secret-name"}`)
	ok := deleteAuditEntry(id, "1.2.3.4", args, core.DeleteResult{OK: true, Git: "clean", Steps: []core.DeleteStep{{Name: "dossier", OK: true}, {Name: "objet", OK: true}, {Name: "entrees", OK: false}}})
	if ok.Method != "project.delete" || !ok.OK || ok.Err != "" || ok.Target != "project=proj backend=d storage=true git=clean steps=2" {
		t.Errorf("succès : %+v", ok)
	}
	ko := deleteAuditEntry(id, "", args, map[string]any{"ok": false, "msg": "projet introuvable"})
	if ko.OK || ko.Err != "refused" || strings.Contains(ko.Target, "secret") {
		t.Errorf("refus : %+v", ko)
	}
}

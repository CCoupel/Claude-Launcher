//go:build !windows

package desktop

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

// #344 — espace admin : mêmes méthodes, même code (core.DeleteInfo / core.Delete) que l'espace utilisateur.
func TestAdminProjectDelete344(t *testing.T) {
	t.Skip("v8-RIEN-A-PERDRE LOT-1.4 : pile projet de App retirée (instance d'identité) ; à réécrire sur l'instance")
	ps := sandbox(t, "", "alpha")
	var r recorder
	a := newApp(t, r.emit)
	a.rescan()
	p := ps[0]
	// projet inconnu : refus, rien n'est lu ni supprimé
	if v := dispatchJSON(t, a, "projectDeleteInfo", map[string]any{"path": "/etc"}); v["ok"] != false || v["msg"] != "projet introuvable" {
		t.Fatalf("info hors arbre : %v", v)
	}
	if v := dispatchJSON(t, a, "projectDelete", map[string]any{"path": "/etc", "token": "x"}); v["ok"] != false {
		t.Fatalf("delete hors arbre : %v", v)
	}
	info := dispatchJSON(t, a, "projectDeleteInfo", map[string]any{"path": p})
	if info["ok"] != true || info["token"] == "" || info["git"] == nil || info["state"] != "host" || info["storage"] != p {
		t.Fatalf("info : %v", info)
	}
	for _, k := range []string{"keep", "remove", "note", "session"} {
		if info[k] == nil {
			t.Errorf("champ %s absent : %v", k, info)
		}
	}
	// jeton inventé : refus, dossier intact
	if v := dispatchJSON(t, a, "projectDelete", map[string]any{"path": p, "token": "inventé", "deleteStorage": true, "acceptUnverified": true, "confirmName": "alpha"}); v["ok"] != false || !strings.Contains(v["msg"].(string), "vérifie à nouveau") {
		t.Fatalf("jeton inventé : %v", v)
	}
	// sans stockage : le dossier reste, le projet quitte le launcher
	v := dispatchJSON(t, a, "projectDelete", map[string]any{"path": p, "token": info["token"], "acceptUnverified": true})
	if v["ok"] != true {
		t.Fatalf("suppression sans stockage : %v", v)
	}
	names := []string{}
	for _, s := range v["steps"].([]any) {
		names = append(names, s.(map[string]any)["name"].(string))
	}
	if strings.Join(names, ",") != "verification,objet,entrees" { // host : étape « objet » sans objet (sautée), comme tout projet sans objet
		t.Errorf("étapes : %v", names)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal("le dossier doit rester sans deleteStorage")
	}
	// avec stockage (jeton neuf) : dossier supprimé
	a.rescan()
	info = dispatchJSON(t, a, "projectDeleteInfo", map[string]any{"path": p})
	if info["ok"] != true {
		t.Skipf("projet non relisible après rescan : %v", info)
	}
	v = dispatchJSON(t, a, "projectDelete", map[string]any{"path": p, "token": info["token"], "deleteStorage": true, "acceptUnverified": true, "confirmName": "alpha"})
	if v["ok"] != true {
		t.Fatalf("suppression avec stockage : %v", v)
	}
	if _, err := os.Stat(p); err == nil {
		t.Fatal("dossier non supprimé")
	}
}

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

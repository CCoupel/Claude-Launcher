package core

import (
	"testing"
	"time"
)

// #388 (audit security delta 2, faible 1) : les évènements du journal de l'espace d'un utilisateur gardent leur NOM dans le journal réel (pas « unknown ») ;
// une méthode inconnue d'un client reste « unknown » (aucune clé arbitraire).
func TestAuditNomsDesEvenementsBackendEtTraces388(t *testing.T) {
	a, p, _ := audit251(t)
	names := []string{"trace.error", "backends.error", "backend.unreachable", "backend.ok", "backend.paused", "backend.resumed", "backend.companion.recreate"}
	for _, m := range names {
		if err := a.Record(AuditEntry{User: "alice", Role: "user", Method: m, Target: "k8s-local", OK: true}); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range []string{"backend.arbitraire.x", "trace.autre", "xyz"} { // hors liste : « unknown », y compris sous le préfixe backend.
		if err := a.Record(AuditEntry{User: "alice", Role: "user", Method: m, OK: true}); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.flushLocked(a.now().Add(time.Hour), true); err != nil {
		t.Fatal(err)
	}
	got := lines251(t, p)
	if len(got) != len(names)+3 {
		t.Fatalf("lignes : %d (attendu %d) : %v", len(got), len(names)+3, got)
	}
	for i, m := range names {
		if got[i]["method"] != m {
			t.Errorf("évènement %q journalisé %q", m, got[i]["method"])
		}
	}
	for i := len(names); i < len(got); i++ {
		if got[i]["method"] != "unknown" {
			t.Errorf("méthode hors liste journalisée %q (attendu unknown)", got[i]["method"])
		}
	}
}

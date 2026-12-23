package core

import (
	"os"
	"strings"
	"sync"
	"testing"
)

// #405 — un échec de création en passe est audité une seule fois par cause (message nettoyé), puis de nouveau après une modification du backend.
func TestEchecDeCreationAuditeUneFois405(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	var mu sync.Mutex // le rappel est appelé par des passes de fond
	var got []map[string]string
	SetCompanionAuditHook(func(uid, event, backend string, f map[string]string) {
		if event == "backend.companion.error" {
			mu.Lock()
			got = append(got, f)
			mu.Unlock()
		}
	})
	defer SetCompanionAuditHook(nil)
	snap := func() []map[string]string {
		mu.Lock()
		defer mu.Unlock()
		return append([]map[string]string(nil), got...)
	}
	ccTouch(t, d, "nosubpath") // le faux moteur refuse le sous-chemin de volume : la création échoue
	for i := 0; i < 3; i++ {
		if err := e.ReconcileCompanion(ccCtx(t), false, false, false); err == nil {
			t.Fatal("création refusée par le moteur : erreur attendue")
		}
	}
	if len(snap()) != 1 {
		t.Fatalf("%d évènement(s) pour 3 passes identiques, 1 attendu", len(snap()))
	}
	if snap()[0]["kind"] == "" || snap()[0]["msg"] == "" || strings.Contains(strings.ToLower(snap()[0]["msg"]), "password") {
		t.Errorf("kind et msg attendus : %v", snap()[0])
	}
	if st := e.CompanionStatus(); st.Kind != "error" {
		t.Errorf("état error attendu : %v", st)
	}
	e.ResetCompanionRetry() // modification du backend : la consignation est ré-armée
	_ = e.ReconcileCompanion(ccCtx(t), false, false, false)
	if len(snap()) != 2 {
		t.Errorf("après modification du backend le même échec est consigné de nouveau : %d", len(snap()))
	}
}

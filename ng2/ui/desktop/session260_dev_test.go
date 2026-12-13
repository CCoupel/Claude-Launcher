package desktop

import (
	"fmt"
	"testing"
	"time"
)

// #260 (revue LOT-5, dev-backend) : sélection sans cookie refusée sans trace, entrées sans flux retirées, table des propriétaires en LRU.

// Sans cookie lisible : select refusé (code client), aucune entrée créée dans la table de l'instance, quel que soit le nombre d'appels.
func TestClient260SelectWithoutCookieRefusedNoEntry(t *testing.T) {
	b := start260(t)
	inst, _ := spacesByUID.Load("github-1111")
	u, _ := inst.(*userSpace)
	if u == nil {
		t.Fatal("instance de alice introuvable")
	}
	u.tabs.mu.Lock()
	before := len(u.tabs.sels)
	u.tabs.mu.Unlock()
	for i := 0; i < 5; i++ {
		r := b.call(t, "alice", "", "select", map[string]any{"path": pA260})
		if r["ok"] != false || r["code"] != "client" {
			t.Fatalf("select sans cookie : %v (refus code client attendu)", r)
		}
	}
	u.tabs.mu.Lock()
	after := len(u.tabs.sels)
	u.tabs.mu.Unlock()
	if after != before {
		t.Errorf("entrées de sélection : %d → %d (aucune attendue pour des appels sans cookie)", before, after)
	}
}

// Une entrée créée sans flux (select avant l'ouverture du flux, flux jamais ouvert) est retirée à l'échéance.
func TestClient260EntryWithoutFlowIsReaped(t *testing.T) {
	defer clientGrace.set(80 * time.Millisecond)()
	b := start260(t)
	inst, _ := spacesByUID.Load("github-1111")
	u := inst.(*userSpace)
	const cl = "0123456789abcdef0123456789abcdef"
	u.selectCard(cl, pA260)
	has := func() bool {
		u.tabs.mu.Lock()
		defer u.tabs.mu.Unlock()
		_, ok := u.tabs.sels[cl]
		return ok
	}
	_ = b
	deadline := time.Now().Add(10 * time.Second)
	for has() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if has() {
		t.Error("entrée de sélection sans flux jamais retirée")
	}
}

// Table des propriétaires pleine : éviction des plus anciens (jamais une remise à zéro) — un client récent reste revendiqué par son identité.
func TestClient260OwnerTableEvictsOldestOnly(t *testing.T) {
	w := &webBridge{}
	for i := 0; i < maxClientOwners; i++ {
		if !w.claimClient(fmt.Sprintf("%032x", i), "A") {
			t.Fatalf("revendication %d refusée", i)
		}
	}
	recent := fmt.Sprintf("%032x", maxClientOwners-1)
	w.claimClient(recent, "A") // rafraîchi
	if !w.claimClient(fmt.Sprintf("%032x", maxClientOwners), "A") {
		t.Fatal("revendication au-delà du plafond refusée")
	}
	w.clMu.Lock()
	n := len(w.clOwner)
	w.clMu.Unlock()
	if n > maxClientOwners {
		t.Errorf("table de %d entrées, plafond %d", n, maxClientOwners)
	}
	if w.claimClient(recent, "B") {
		t.Error("un client récent a été libéré par l'éviction : une autre identité le revendique")
	}
}

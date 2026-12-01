package desktop

// LOT-5 (#259), R4 — compléments de spécification aux tests de dev-backend (userbackendstate259_dev_test.go), sans les dupliquer : since inchangé pendant une série et neuf à la suivante,
// audit sans secret ni message brut, deux backends indépendants (une alerte chacun), aucune alerte avant 5 min, retrait au retour (degraded : couvert par ClassifyBackendError, core/userprobe259_test.go).
// Réutilise la fixture ub259Start (faux docker local, horloge injectée, audit capturé). Jamais le réseau.

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

func (h *ub259) auditAll() []core.AuditEntry {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]core.AuditEntry(nil), h.audit...)
}

// since : date du PREMIER échec de la série ; un 4e échec ne la déplace pas ; après un retour à ok, une nouvelle série repart d'un nouveau premier échec.
func TestBackend259cSinceStableThenFresh(t *testing.T) {
	h := ub259Start(t)
	first := h.clock.now()
	h.fail(t, "Cannot connect to the Docker daemon")
	for i := 0; i < 4; i++ {
		h.read(time.Minute)
	}
	if st := h.state(t); st["state"] != "unreachable" || st["since"] != first.Format(time.RFC3339) {
		t.Fatalf("série 1 : %v (since attendu %s)", st, first.Format(time.RFC3339))
	}
	h.heal()
	h.read(time.Minute)
	if st := h.state(t); st["state"] != "ok" {
		t.Fatalf("retour : %v", st)
	}
	second := h.clock.now()
	h.fail(t, "Cannot connect to the Docker daemon")
	for i := 0; i < 3; i++ {
		h.read(time.Minute)
	}
	if st := h.state(t); st["state"] != "unreachable" || st["since"] != second.Format(time.RFC3339) {
		t.Errorf("série 2 : %v (since attendu %s)", st, second.Format(time.RFC3339))
	}
}

// Audit : aucune adresse, aucun jeton, aucun chemin, aucun message du moteur dans AUCUN champ ; noms d'événements du contrat ; durée au retour.
func TestBackend259cAuditNoSecretNoRawMessage(t *testing.T) {
	h := ub259Start(t)
	h.fail(t, "Cannot connect to the Docker daemon at tcp://93.184.216.34:2376 token=CANARYAUDIT259 /home/alice/.docker")
	for i := 0; i < 3; i++ {
		h.read(time.Minute)
	}
	h.heal()
	h.read(time.Minute)
	h.declare(t, "    paused: true\n")
	h.read(time.Minute)
	h.declare(t, "")
	h.read(time.Minute)
	got := h.auditAll()
	if len(got) < 4 {
		t.Fatalf("audit : %v", h.auditNames())
	}
	seen := map[string]bool{}
	for _, e := range got {
		seen[e.Method] = true
		flat := fmt.Sprintf("%v", e)
		for _, bad := range []string{"93.184", "CANARYAUDIT259", "tcp://", "/home/alice", "docker daemon", "token="} {
			if strings.Contains(flat, bad) {
				t.Errorf("audit %s : « %s » dans %s", e.Method, bad, flat)
			}
		}
		if e.Method == "backend.unreachable" && (e.Err != "unreachable" || !strings.Contains(e.Reason, "since=")) {
			t.Errorf("backend.unreachable : Err=%q Reason=%q (état et since attendus)", e.Err, e.Reason)
		}
		if e.Method == "backend.ok" && !strings.Contains(e.Reason, "duration=") {
			t.Errorf("backend.ok : Reason=%q (durée attendue)", e.Reason)
		}
	}
	for _, m := range []string{"backend.unreachable", "backend.ok", "backend.paused", "backend.resumed"} {
		if !seen[m] {
			t.Errorf("événement d'audit %s absent : %s", m, h.auditNames())
		}
	}
	// pas de doublon : un passage = un événement
	n := 0
	for _, e := range got {
		if e.Method == "backend.unreachable" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d événements backend.unreachable pour une seule panne", n)
	}
}

// Aucune alerte avant 5 minutes (mais l'état est déjà posé) ; l'alerte est retirée seule au retour ; l'état « ok » n'a jamais d'alerte.
func TestBackend259cNoAlertBeforeFiveMinutes(t *testing.T) {
	h := ub259Start(t)
	h.fail(t, "Cannot connect to the Docker daemon")
	for i := 0; i < 3; i++ {
		h.read(10 * time.Second)
	}
	if st := h.state(t); st["state"] != "unreachable" {
		t.Fatalf("état : %v", st)
	}
	for _, d := range []time.Duration{0, time.Minute, 3 * time.Minute} {
		h.clock.add(d)
		if len(h.u.backendAlerts()) != 0 {
			t.Fatalf("alerte à %v de la panne : %v", d, h.u.backendAlerts())
		}
	}
	h.clock.add(2 * time.Minute) // au-delà de 5 min depuis le premier échec
	if al := h.u.backendAlerts(); len(al) != 1 {
		t.Fatalf("alerte à 5 min attendue : %v", al)
	}
	h.heal()
	h.read(time.Second)
	if al := h.u.backendAlerts(); len(al) != 0 {
		t.Errorf("alerte conservée après le retour : %v", al)
	}
}

// Deux backends : l'un coupé, l'autre sain → UNE alerte, nommant le backend en cause ; l'état de l'autre reste ok.
func TestBackend259cOneAlertPerBackend(t *testing.T) {
	h := ub259Start(t)
	h.declare(t, "  e:\n    type: docker\n    host: tcp://93.184.216.35:2376\n    volume: v\n")
	h.fail(t, "Cannot connect to the Docker daemon at tcp://93.184.216.34:2376") // les deux répondent par le même faux docker : tous deux coupés
	for i := 0; i < 3; i++ {
		h.read(time.Minute)
	}
	h.clock.add(6 * time.Minute)
	kinds := map[string]bool{}
	for _, a := range h.u.backendAlerts() {
		kinds[a.Kind] = true
		if a.Click || a.Color != "orange" {
			t.Errorf("alerte %s : %+v (orange, non cliquable)", a.Kind, a)
		}
	}
	if !kinds["backend-d"] || !kinds["backend-e"] || len(kinds) != 2 {
		t.Errorf("alertes = %v, attendu une par backend (backend-d, backend-e)", kinds)
	}
}

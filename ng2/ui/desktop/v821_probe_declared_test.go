package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// v8.2.1 — la sonde, les états, les alertes et l'audit ne portent QUE sur les backends effectifs de l'identité : un type non déclaré n'est jamais sondé (3 états : joignable /
// injoignable / non déclaré = rien) ; les backends de la plateforme n'y entrent qu'avec CapPlatformBackends.

// podman421 : un faux « podman » dans le PATH qui journalise tout appel (et échoue : socket absent) ; la plateforme le déclare.
func podman421(t *testing.T, h *ub259) string {
	t.Helper()
	log := filepath.Join(h.dir, "podman.log")
	script := "#!/bin/sh\necho \"$*\" >> \"" + log + "\"\necho 'Cannot connect to Podman socket' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(h.dir, "podman"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(core.BackendsPath(), []byte("backends:\n  podman:\n    type: podman\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return log
}

func probe3(h *ub259, n int) {
	for i := 0; i < n; i++ {
		h.read(time.Minute)
	}
	h.clock.add(6 * time.Minute)
}

func TestV821SondeTypeNonDeclarePasDeSonde(t *testing.T) {
	h := ub259Start(t) // identité SANS CapPlatformBackends, un seul backend déclaré : d (docker)
	log := podman421(t, h)
	probe3(h, 3)
	if b, _ := os.ReadFile(log); len(b) != 0 {
		t.Errorf("podman (non déclaré pour l'identité) a été appelé : %q", b)
	}
	if _, has := h.u.backendStatesUser()["podman"]; has {
		t.Errorf("ligne de statut pour un backend non déclaré : %v", h.u.backendStatesUser())
	}
	if a := h.auditNames(); strings.Contains(a, "podman") {
		t.Errorf("audit pour un backend non déclaré : %s", a)
	}
	for _, al := range h.u.backendAlerts() {
		if strings.Contains(al.Kind+al.Text, "podman") {
			t.Errorf("bandeau pour un backend non déclaré : %+v", al)
		}
	}
}

func TestV821SondeDeclareJoignableEtInjoignable(t *testing.T) {
	h := ub259Start(t)
	probe3(h, 3)
	if st := h.state(t); st["state"] != "ok" {
		t.Fatalf("déclaré joignable : %v", st)
	}
	if strings.Contains(h.auditNames(), "backend.unreachable") || len(h.u.backendAlerts()) != 0 {
		t.Errorf("audit ou bandeau pour un backend joignable : %s %v", h.auditNames(), h.u.backendAlerts())
	}
	h.fail(t, "Cannot connect to the Docker daemon")
	probe3(h, 3) // déclaré et injoignable : reste « injoignable »
	if st := h.state(t); st["state"] != "unreachable" {
		t.Fatalf("déclaré injoignable : %v", st)
	}
	if !strings.Contains(h.auditNames(), "backend.unreachable:d") || len(h.u.backendAlerts()) != 1 {
		t.Errorf("injoignable déclaré : audit %s, alertes %v", h.auditNames(), h.u.backendAlerts())
	}
}

// Avec CapPlatformBackends (rôle admin avéré), le backend de plateforme est bien sondé : comportement conservé.
func TestV821SondePlateformeAvecCapacite(t *testing.T) {
	h := ub259Start(t)
	log := podman421(t, h)
	h.u.sp = h.u.sp.WithCaps(core.AdminCaps)
	probe3(h, 3)
	if b, _ := os.ReadFile(log); len(b) == 0 {
		t.Error("identité avec CapPlatformBackends : le backend podman de la plateforme n'est pas sondé")
	}
	if _, has := h.u.backendStatesUser()["podman"]; !has {
		t.Errorf("état du backend de plateforme absent pour l'admin : %v", h.u.backendStatesUser())
	}
	found := false
	for _, al := range h.u.backendAlerts() {
		if al.Kind == "backend-podman" {
			found = strings.Contains(al.Text, "backend de la plateforme")
		}
	}
	if !found {
		t.Errorf("le bandeau d'un backend de plateforme doit le dire : %v", h.u.backendAlerts())
	}
	for _, e := range h.auditAll() {
		if e.Target == "podman" && e.Role != core.RoleAdmin {
			t.Errorf("audit du backend de plateforme avec le rôle %q (admin attendu)", e.Role)
		}
	}
}

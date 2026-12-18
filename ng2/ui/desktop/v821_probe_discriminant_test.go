package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

// #421 — tests de sonde DISCRIMINANTS : chacun échoue sous une mutation précise (tableau dans le rapport du test-writer) et possède un contrôle positif (le montage voit bien le backend quand il le doit).

// engines421 : faux podman / kubectl / ssh journalisant tout appel ; rend le journal. docker est celui de ub259Start (calls.log).
func engines421(t *testing.T, h *ub259) string {
	t.Helper()
	log := filepath.Join(h.dir, "engines.log")
	for _, bin := range []string{"podman", "kubectl", "ssh"} {
		sc := "#!/bin/sh\necho \"" + bin + " $*\" >> \"" + log + "\"\nexit 1\n"
		if err := os.WriteFile(filepath.Join(h.dir, bin), []byte(sc), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return log
}

// engineCalls421 : appels de moteur vers un backend de plateforme (journal des faux + appels docker visant les adresses de test 93.184.216.35/36).
func engineCalls421(h *ub259, log string) string {
	b, _ := os.ReadFile(log)
	d, _ := os.ReadFile(filepath.Join(h.dir, "calls.log"))
	var out []string
	if len(b) > 0 {
		out = append(out, string(b))
	}
	for _, l := range strings.Split(string(d), "\n") {
		if strings.Contains(l, "93.184.216.35") || strings.Contains(l, "93.184.216.36") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

var platDecl421 = map[string]struct{ name, yaml string }{
	"host":   {"host", "  host:\n    type: host\n"},
	"podman": {"t-podman", "  t-podman:\n    type: podman\n"},
	"docker": {"t-docker", "  t-docker:\n    type: docker\n    host: tcp://93.184.216.35:2376\n"},
	"ssh":    {"t-ssh", "  t-ssh:\n    type: ssh\n    host: 93.184.216.36\n"},
	"k8s":    {"t-k8s", "  t-k8s:\n    type: k8s\n    namespace: ns\n"},
}

// Mutation A (la sonde n'est plus limitée aux backends effectifs : la plateforme est chargée même sans CapPlatformBackends) : pour CHAQUE type du registre, l'identité SANS capacité
// n'a ni état, ni appel de moteur, ni audit, ni bandeau — et, contrôle positif, la MÊME plateforme avec CapPlatformBackends est bien vue (le montage atteint le backend).
func TestV821Sonde421PlateformeSansCapaciteJamaisSondee(t *testing.T) {
	for _, typ := range core.BackendTypes {
		d, ok := platDecl421[typ]
		if !ok {
			t.Fatalf("type « %s » du registre sans cas de test : à ajouter", typ)
		}
		t.Run(typ, func(t *testing.T) {
			h := ub259Start(t) // l'identité ne déclare que « d » (docker)
			log := engines421(t, h)
			if err := os.WriteFile(core.BackendsPath(), []byte("backends:\n"+d.yaml), 0o600); err != nil {
				t.Fatal(err)
			}
			h.fail(t, "Cannot connect to the Docker daemon") // tout backend sondé échoue : un backend sondé à tort produirait état, audit et bandeau
			probe3(h, 3)
			if d.name != "host" { // le backend « host » implicite n'a pas de nom propre à la plateforme : pas de contrôle négatif sur son nom
				if _, has := h.u.backendStatesUser()[d.name]; has {
					t.Errorf("état pour un backend « %s » non déclaré par l'identité : %v", typ, h.u.backendStatesUser())
				}
				if strings.Contains(h.auditNames(), d.name) {
					t.Errorf("audit pour un backend non déclaré : %s", h.auditNames())
				}
				for _, al := range h.u.backendAlerts() {
					if strings.Contains(al.Kind, d.name) {
						t.Errorf("bandeau pour un backend non déclaré : %+v", al)
					}
				}
				if c := engineCalls421(h, log); c != "" {
					t.Errorf("moteur appelé pour un backend de plateforme sans capacité : %q", c)
				}
			}
			// contrôle positif : avec la capacité, le même montage voit le backend
			h.u.sp = h.u.sp.WithCaps(core.AdminCaps)
			probe3(h, 3)
			if _, has := h.u.backendStatesUser()[d.name]; !has {
				t.Errorf("contrôle positif : le backend « %s » de la plateforme est invisible même avec la capacité (montage inopérant) : %v", typ, h.u.backendStatesUser())
			}
		})
	}
}

// Mutation B (un moteur du PATH redevient un backend deviné) : sans aucun backends.json, des faux podman et docker dans le PATH ne créent AUCUN backend, même pour une identité à capacité
// (qui charge la plateforme) : ni état, ni appel, pour aucun type du registre.
func TestV821Sonde421AucunMoteurDevineDansLePATH(t *testing.T) {
	h := ub259Start(t)
	log := engines421(t, h)
	_ = os.Remove(core.BackendsPath()) // aucun backends.json de plateforme
	h.u.sp = h.u.sp.WithCaps(core.AdminCaps)
	h.fail(t, "Cannot connect to the Docker daemon")
	probe3(h, 3)
	st := h.u.backendStatesUser()
	if _, has := st["d"]; !has {
		t.Fatalf("contrôle positif : le backend propre « d » est absent : %v", st)
	}
	for n := range st {
		if n != "d" && n != "host" { // host : backend implicite du poste, sans moteur
			t.Errorf("backend « %s » deviné sans être déclaré : %v", n, st)
		}
	}
	for _, typ := range core.BackendTypes {
		if _, has := st[typ]; has && typ != "host" {
			t.Errorf("backend du type « %s » deviné dans le PATH", typ)
		}
	}
	if b, _ := os.ReadFile(log); len(b) != 0 {
		t.Errorf("moteur appelé sans backend déclaré : %q", b)
	}
	if a := h.auditNames(); strings.Contains(a, "podman") || strings.Contains(a, "docker:") {
		t.Errorf("audit pour un moteur deviné : %s", a)
	}
}

func unreachableRoles421(h *ub259, target string) (roles []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, e := range h.audit {
		if e.Target == target && e.Method == "backend.unreachable" {
			roles = append(roles, e.Role)
		}
	}
	return roles
}

func alertText421(h *ub259, name string) (string, bool) {
	for _, al := range h.u.backendAlerts() {
		if al.Kind == "backend-"+name {
			return al.Text, true
		}
	}
	return "", false
}

// Audit au RÔLE RÉEL de l'identité (jamais « user » en dur) : un utilisateur → user ; un admin → admin ; et le bandeau « (backend de la plateforme) » n'apparaît que pour une origine plateforme.
func TestV821Sonde421AuditRoleReelEtOrigine(t *testing.T) {
	t.Run("utilisateur : rôle user, bandeau sans mention plateforme", func(t *testing.T) {
		h := ub259Start(t)
		h.fail(t, "Cannot connect to the Docker daemon")
		probe3(h, 3)
		roles := unreachableRoles421(h, "d")
		if len(roles) == 0 {
			t.Fatalf("aucun audit backend.unreachable pour d : %s", h.auditNames())
		}
		for _, r := range roles {
			if r != core.RoleUser {
				t.Errorf("rôle d'audit %q (user attendu)", r)
			}
		}
		if txt, ok := alertText421(h, "d"); !ok || strings.Contains(txt, "plateforme") {
			t.Errorf("bandeau de d : %q (présent, sans « plateforme » attendu)", txt)
		}
	})
	t.Run("admin : rôle admin ; propre backend sans mention, backend de plateforme avec", func(t *testing.T) {
		h := ub259Start(t)
		engines421(t, h)
		if err := os.WriteFile(core.BackendsPath(), []byte("backends:\n  t-podman:\n    type: podman\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		h.u.sp = h.u.sp.WithCaps(core.AdminCaps)
		h.fail(t, "Cannot connect to the Docker daemon")
		probe3(h, 3)
		for _, target := range []string{"d", "t-podman"} {
			roles := unreachableRoles421(h, target)
			if len(roles) == 0 {
				t.Fatalf("aucun audit backend.unreachable pour %s : %s", target, h.auditNames())
			}
			for _, r := range roles {
				if r != core.RoleAdmin {
					t.Errorf("%s : rôle d'audit %q (admin attendu)", target, r)
				}
			}
		}
		if txt, ok := alertText421(h, "d"); !ok || strings.Contains(txt, "plateforme") {
			t.Errorf("bandeau du backend PROPRE d : %q (sans « plateforme » attendu)", txt)
		}
		if txt, ok := alertText421(h, "t-podman"); !ok || !strings.Contains(txt, "(backend de la plateforme)") {
			t.Errorf("bandeau du backend de plateforme : %q (« (backend de la plateforme) » attendu)", txt)
		}
	})
}

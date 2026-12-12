package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

type ub259 struct {
	u     *userSpace
	dir   string
	clock *clock259
	mu    sync.Mutex
	audit []core.AuditEntry
}

type clock259 struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock259) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock259) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// ub259Start : un utilisateur à UN backend docker (faux docker local), horloge injectée, audit capturé. Jamais le réseau.
func ub259Start(t *testing.T) *ub259 {
	t.Helper()
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	t.Setenv("CL_CACHE_DIR", t.TempDir())
	sp, err := core.NewIdentity("github-259")
	if err != nil {
		t.Fatal(err)
	}
	if err := sp.Ensure(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
echo "ARGV: $*" >> "` + dir + `/calls.log"
case "$1" in
  ps) if [ -f "` + dir + `/psfail" ]; then cat "` + dir + `/psfail" >&2; exit 1; fi ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	h := &ub259{dir: dir, clock: &clock259{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}}
	h.declare(t, "")
	h.u = &userSpace{sp: sp, login: "alice", audit: func(e core.AuditEntry) { h.mu.Lock(); h.audit = append(h.audit, e); h.mu.Unlock() }}
	old := userBackendNow.Set(h.clock.now)
	t.Cleanup(func() { userBackendNow.Set(old) })
	return h
}

func (h *ub259) declare(t *testing.T, extra string) {
	t.Helper()
	sp, _ := core.NewIdentity("github-259")
	y := "backends:\n  d:\n    type: docker\n    host: tcp://93.184.216.34:2376\n    volume: v\n" + extra
	if err := os.WriteFile(sp.BackendsPath(), []byte(y), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (h *ub259) fail(t *testing.T, stderr string) {
	t.Helper()
	_ = os.WriteFile(filepath.Join(h.dir, "psfail"), []byte(stderr+"\n"), 0o644)
}

func (h *ub259) heal() { _ = os.Remove(filepath.Join(h.dir, "psfail")) }

// read : une lecture synchrone du backend (la première lecture, comme au démarrage ou après une invalidation) ; l'horloge avance ensuite.
func (h *ub259) read(adv time.Duration) {
	h.u.invalidate()
	h.u.discover(true)
	h.clock.add(adv)
}

func (h *ub259) dockerCalls() int {
	b, _ := os.ReadFile(filepath.Join(h.dir, "calls.log"))
	return strings.Count(string(b), "ARGV: ps")
}

func (h *ub259) auditNames() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var s []string
	for _, e := range h.audit {
		s = append(s, e.Method+":"+e.Target+":"+e.Err)
	}
	return strings.Join(s, ",")
}

func (h *ub259) state(t *testing.T) map[string]any {
	t.Helper()
	m, _ := h.u.backendStatesUser()["d"].(map[string]any)
	if m == nil {
		t.Fatal("backendStates sans « d »")
	}
	return m
}

// 3 échecs réseau → unreachable (since = premier échec, raison nommée sans message brut) ; l'alerte n'apparaît qu'à 5 min, non masquable, retirée seule au retour ; l'audit dit
// unreachable puis ok avec la durée ; les écritures sont refusées hors ligne.
func TestBackendInjoignableEtAlerte259(t *testing.T) {
	h := ub259Start(t)
	first := h.clock.now()
	h.fail(t, "Cannot connect to the Docker daemon at tcp://93.184.216.34:2376. Is the docker daemon running?")
	h.read(time.Minute)
	h.read(time.Minute)
	if st := h.state(t); st["state"] != "ok" {
		t.Fatalf("après 2 échecs : %v", st)
	}
	h.read(time.Minute)
	st := h.state(t)
	if st["state"] != "unreachable" || st["since"] != first.Format(time.RFC3339) {
		t.Fatalf("après 3 échecs : %v (since attendu %s)", st, first.Format(time.RFC3339))
	}
	if r, _ := st["reason"].(string); strings.Contains(r, "93.184") || strings.Contains(r, "docker daemon") {
		t.Errorf("raison avec un message brut : %q", r)
	}
	if len(h.u.backendAlerts()) != 0 {
		t.Errorf("alerte avant 5 min : %v", h.u.backendAlerts())
	}
	h.clock.add(3 * time.Minute) // 6 min depuis le premier échec
	al := h.u.backendAlerts()
	if len(al) != 1 || al[0].Kind != "backend-d" || al[0].Color != "orange" || al[0].Click || !strings.Contains(al[0].Text, "injoignable depuis") {
		t.Fatalf("alerte à 5 min : %v", al)
	}
	if g := h.u.stateGate("d"); g == nil || g["code"] != "offline" {
		t.Errorf("écriture hors ligne non refusée : %v", g)
	}
	if !strings.Contains(h.auditNames(), "backend.unreachable:d:unreachable") {
		t.Errorf("audit : %s", h.auditNames())
	}
	h.heal()
	h.read(time.Minute)
	if st := h.state(t); st["state"] != "ok" || len(h.u.backendAlerts()) != 0 || h.u.stateGate("d") != nil {
		t.Errorf("retour : %v / %v", st, h.u.backendAlerts())
	}
	if !strings.Contains(h.auditNames(), "backend.ok:d:") {
		t.Errorf("audit du retour : %s", h.auditNames())
	}
}

// forbidden (certificat refusé) : posé dès le premier sondage, alerte immédiate « identifiants à renouveler ».
func TestBackendIdentifiantsRefuses259(t *testing.T) {
	h := ub259Start(t)
	h.fail(t, "tls: bad certificate")
	h.read(time.Second)
	if st := h.state(t); st["state"] != "forbidden" || st["reason"] != "identifiants à renouveler" {
		t.Fatalf("état : %v", st)
	}
	if al := h.u.backendAlerts(); len(al) != 1 || !strings.Contains(al[0].Text, "identifiants à renouveler") {
		t.Errorf("alerte immédiate : %v", al)
	}
}

// Pause : aucune commande vers le backend, état « paused », aucune alerte, écritures refusées avec la raison ; reprise : lecture immédiate. Audit paused / resumed.
func TestBackendEnPause259(t *testing.T) {
	h := ub259Start(t)
	h.fail(t, "Cannot connect to the Docker daemon")
	for i := 0; i < 3; i++ {
		h.read(time.Minute)
	}
	h.clock.add(10 * time.Minute)
	if len(h.u.backendAlerts()) == 0 {
		t.Fatal("alerte attendue avant la pause")
	}
	h.declare(t, "    paused: true\n")
	before := h.dockerCalls()
	h.read(time.Minute)
	h.read(time.Minute)
	if h.dockerCalls() != before {
		t.Errorf("%d commande(s) vers un backend en pause", h.dockerCalls()-before)
	}
	st := h.state(t)
	if st["state"] != "paused" || len(h.u.backendAlerts()) != 0 {
		t.Errorf("pause : %v / alertes %v", st, h.u.backendAlerts())
	}
	if g := h.u.stateGate("d"); g == nil || !strings.Contains(g["msg"].(string), "reprends-le dans sa fiche") {
		t.Errorf("écriture en pause : %v", g)
	}
	h.heal()
	h.declare(t, "")
	h.read(time.Minute)
	if h.dockerCalls() == before {
		t.Error("reprise : aucune lecture immédiate")
	}
	if st := h.state(t); st["state"] != "ok" {
		t.Errorf("après reprise : %v", st)
	}
	a := h.auditNames()
	if !strings.Contains(a, "backend.paused:d:") || !strings.Contains(a, "backend.resumed:d:") {
		t.Errorf("audit : %s", a)
	}
}

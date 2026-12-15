package core

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// LOT-2 (#408) — audit discret, accroche #405, interruption : couplé à SetConfAuditHook(func(event, file, identity string)) et à confConvertHook (dev-backend).
// Contrat : contracts/config-json.md §2.1, §3.1, §3.4, §4, §5.

type auditRec408 struct {
	mu  sync.Mutex
	evs []string // « évènement|fichier|identité »
}

func (r *auditRec408) count(event string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, e := range r.evs {
		if strings.HasPrefix(e, event+"|") {
			n++
		}
	}
	return n
}

func audit408(t *testing.T) *auditRec408 {
	t.Helper()
	r := &auditRec408{}
	SetConfAuditHook(func(event, file, identity string) {
		r.mu.Lock()
		r.evs = append(r.evs, event+"|"+file+"|"+identity)
		r.mu.Unlock()
	})
	t.Cleanup(func() { SetConfAuditHook(nil) })
	return r
}

func TestConf408AuditConversionSansContenu(t *testing.T) {
	r := audit408(t)
	c := conf408Start(t)
	c.write(c.userBackendsYAML(), ubYAML408, 0o600)
	if _, err := c.sp.LoadBackends(); err != nil {
		t.Fatal(err)
	}
	if r.count("config.converted") != 1 {
		t.Fatalf("un évènement config.converted par conversion : %v", r.evs)
	}
	for _, e := range r.evs {
		if strings.Contains(e, hostPub408) || strings.Contains(e, "docker") || strings.Contains(e, c.dir) {
			t.Errorf("l'audit ne porte ni contenu ni chemin complet : %q", e)
		}
	}
	if !strings.Contains(strings.Join(r.evs, ","), "backends.yaml|"+uid408) {
		t.Errorf("fichier logique et identité attendus : %v", r.evs)
	}
	_, _ = c.sp.LoadBackends()
	if r.count("config.converted") != 1 {
		t.Error("une relecture ne reconvertit ni ne ré-audite rien")
	}
}

// §2.1 / §5 : YAML ignoré — audit discret au plus UNE fois par démarrage et par fichier ; aucune erreur.
func TestConf408AuditYAMLIgnoreUneSeuleFois(t *testing.T) {
	r := audit408(t)
	c := conf408Start(t)
	c.write(c.userBackendsJSON(), `{"backends":{"j":{"type":"docker","host":"`+hostPub408+`","volume":"v"}}}`+"\n", 0o600)
	c.write(c.userBackendsYAML(), ubYAML408, 0o600)
	for i := 0; i < 5; i++ {
		if _, err := c.sp.LoadBackends(); err != nil {
			t.Fatal(err)
		}
	}
	if n := r.count("config.yaml.ignored"); n != 1 {
		t.Errorf("config.yaml.ignored : une seule fois pour 5 lectures, vu %d (%v)", n, r.evs)
	}
	if r.count("config.converted") != 0 {
		t.Error("aucune conversion quand le JSON fait foi")
	}
}

// §3.1 : interruption entre l'écriture du JSON et le déplacement du YAML — JSON complet ET YAML intact à ce moment ; rien n'est perdu, le JSON fait foi ensuite.
func TestConf408InterruptionApresLeJSONRienNEstPerdu(t *testing.T) {
	c := conf408Start(t)
	c.write(c.userBackendsYAML(), ubYAML408, 0o600)
	var sawJSON, sawYAML bool
	confConvertHook = func(yamlPath string) {
		sawYAML = c.read(yamlPath) == ubYAML408
		sawJSON = strings.Contains(c.read(c.userBackendsJSON()), "\"backends\"")
	}
	t.Cleanup(func() { confConvertHook = nil })
	if _, err := c.sp.LoadBackends(); err != nil {
		t.Fatal(err)
	}
	if !sawJSON || !sawYAML {
		t.Errorf("à mi-conversion : JSON complet (%v) et YAML intact (%v) coexistent (aucune perte possible)", sawJSON, sawYAML)
	}
	// reprise : état « JSON et YAML coexistent » (crash avant le déplacement) = le JSON fait foi, YAML laissé tel quel
	confConvertHook = nil
	_ = os.Remove(c.userBackendsYAML() + ".back_" + today408())
	c.write(c.userBackendsYAML(), ubYAML408, 0o600)
	bs, err := c.sp.LoadBackends()
	if err != nil || strings.Join(names408(bs), ",") != "d" || c.read(c.userBackendsYAML()) != ubYAML408 {
		t.Errorf("JSON + YAML après interruption : le JSON fait foi, YAML intact (%v %v)", names408(bs), err)
	}
}

// §4 : l'écriture JSON des backends déclenche l'accroche #405 ; la conversion ne la déclenche pas.
func TestConf408AccrocheLorsDeLEcritureEtPasDeLaConversion(t *testing.T) {
	var mu sync.Mutex
	var ids []string
	SetBackendsChangedHook(func(id string) { mu.Lock(); ids = append(ids, id); mu.Unlock() })
	t.Cleanup(func() { SetBackendsChangedHook(nil) })
	count := func() int { mu.Lock(); defer mu.Unlock(); return len(ids) }
	c := conf408Start(t)
	c.write(c.userBackendsYAML(), ubYAML408, 0o600)
	if _, err := c.sp.LoadBackends(); err != nil { // conversion
		t.Fatal(err)
	}
	if n := count(); n != 0 {
		t.Fatalf("la conversion ne déclenche PAS l'accroche (configuration effective inchangée) : %d appel(s) %v", n, ids)
	}
	st, err := os.Stat(c.userBackendsJSON())
	if err != nil {
		t.Fatal(err)
	}
	next := "{\n  \"backends\": {\n    \"d\": {\"type\": \"docker\", \"host\": \"" + hostPub408 + "\", \"volume\": \"v2\"}\n  }\n}\n"
	if _, err := c.sp.SaveBackends([]byte(next), st.ModTime()); err != nil {
		t.Fatalf("écriture du JSON : %v", err)
	}
	if n := count(); n < 1 || ids[0] != uid408 {
		t.Errorf("l'écriture JSON des backends déclenche l'accroche pour l'identité : %v", ids)
	}
	if exists408(c.userBackendsYAML()) {
		t.Error("aucun YAML recréé par l'écriture")
	}
	_ = time.Second
}

// Approbation : audit env.trust.converted à la conversion d'un environnement approuvé.
func TestConf408AuditApprobationConvertie(t *testing.T) {
	r := audit408(t)
	d := proj408(t, "image: debian:12\nsetup:\n  - echo ok\n", "")
	approve408(t, d)
	if _, err := LoadEnv(d); err != nil {
		t.Fatal(err)
	}
	if r.count("env.trust.converted") != 1 {
		t.Errorf("env.trust.converted attendu une fois pour un environnement approuvé converti : %v", r.evs)
	}
	if r.count("config.converted") < 1 {
		t.Errorf("config.converted attendu : %v", r.evs)
	}
}

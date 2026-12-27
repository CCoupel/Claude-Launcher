//go:build !windows

package desktop

// #451 T15 (LOT-5, v8.4.0, P6) — teamAgentSet à distance : plus aucun refus. Écrit depuis
// contracts/desktop-dispatch.md « v8.4.0 — réglage modèle/effort des teammates en accès web ». Helpers : team250_*,
// reveal227_test.go.

import (
	"time"

	"claude-launcher-ng2/core"
	"os"
	"strings"
	"testing"
)

// Navigateur hors boucle locale (adresse publique, hôte du réseau local) : l'écriture du compagnon réussit, la
// réponse ne porte jamais remote:true, clientInfo.remote reste vrai, access.deny sans teamAgentSet.
func TestTeamAgentSetWebDistantEcrit451(t *testing.T) {
	for name, c := range map[string]struct {
		public string
		strict bool
		host   string
	}{
		"adresse publique (ingress)": {"https://claude.example.org", true, "claude.example.org"},
		"hôte du réseau local":       {"", false, "192.168.1.50:8765"},
	} {
		a, _, proj := fix250(t)
		srv, _ := web227(t, a, c.public, c.strict)
		sess := sess227(t, srv, c.host)
		if sess == nil {
			t.Fatalf("%s : session non obtenue", name)
		}
		resp, out := post227(t, srv, c.host, sess, "teamAgentSet", set250(proj, "dev-backend", "model", "haiku"))
		r := result227(out)
		if resp.StatusCode != 200 || r["ok"] != true || r["model"] != "haiku" {
			t.Errorf("%s : teamAgentSet = %d %s, attendu une écriture", name, resp.StatusCode, out)
		}
		if _, has := r["remote"]; has {
			t.Errorf("%s : champ remote présent (plus jamais produit) : %s", name, out)
		}
		if got := read250(t, companion250(proj, "dev-backend")); got != "---\nmodel: haiku\n---\n" {
			t.Errorf("%s : compagnon %q", name, got)
		}
		_, ci := post227(t, srv, c.host, sess, "clientInfo", map[string]any{})
		if r := result227(ci); r["remote"] != true {
			t.Errorf("%s : clientInfo.remote = %v, attendu true (toujours servi)", name, r["remote"])
		}
		if strings.Contains(string(ci), `"teamAgentSet"`) {
			t.Errorf("%s : access.deny contient teamAgentSet : %s", name, ci)
		}
	}
}

// Le confinement est inchangé à distance : nom hors motif, « .. », entrée non éditable ou effort incompatible refusés
// sans rien écrire hors de .claude/agents/.
func TestTeamAgentSetWebDistantConfinement451(t *testing.T) {
	a, _, proj := fix250(t)
	srv, _ := web227(t, a, "", false)
	host := "192.168.1.50:8765"
	sess := sess227(t, srv, host)
	if sess == nil {
		t.Fatal("session web non obtenue")
	}
	for _, agent := range []string{"../x", "..", "Dev Backend", "a/b", "inconnu-du-registre"} {
		_, out := post227(t, srv, host, sess, "teamAgentSet", set250(proj, agent, "model", "haiku"))
		if r := result227(out); r["ok"] == true {
			t.Errorf("agent %q accepté à distance : %s", agent, out)
		}
	}
	if _, err := os.Stat(companion250(proj, "dev-backend")); err == nil {
		t.Error("un refus a écrit un compagnon")
	}
	_, out := post227(t, srv, host, sess, "teamAgentSet", set250(proj, "dev-backend", "model", "haiku", "effort", "max"))
	if r := result227(out); r["ok"] == true && !strings.Contains(string(out), "haiku") {
		t.Errorf("effort incompatible : %s", out)
	}
}

// Fenêtre d'invalidation (revue LOT-5 c3) : la découverte EN CACHE est fraîche mais ne contient pas (encore) le projet du poste — teamAgentSet doit se fier au dossier
// (hostProjectDir), pas au cache : aucun « projet introuvable » intermittent.
func TestTeamAgentSetHostCacheVideEcrit451(t *testing.T) {
	a, _, proj := fix250(t)
	srv, w := web227(t, a, "", false)
	host := "192.168.1.50:8765"
	sess := sess227(t, srv, host)
	if sess == nil {
		t.Fatal("session non obtenue")
	}
	u := w.space(core.StationIdentity(), "")
	u.discover(true) // charge le backend « host »
	u.proj.mu.Lock()
	u.proj.disc[core.HostBackendName] = &userDisc{at: time.Now(), loaded: true} // fraîche, sans projet
	u.proj.mu.Unlock()
	_, out := post227(t, srv, host, sess, "teamAgentSet", set250(proj, "dev-backend", "model", "haiku"))
	if r := result227(out); r["ok"] != true {
		t.Fatalf("teamAgentSet avec cache de découverte vide : %s", out)
	}
	if got := read250(t, companion250(proj, "dev-backend")); got != "---\nmodel: haiku\n---\n" {
		t.Errorf("compagnon %q", got)
	}
}

// Côté serveur : un type de teammate hors registre (« claude ») est refusé par teamAgentSet, rien n'est écrit.
func TestTeamAgentSetTypeHorsRegistreRefuse451(t *testing.T) {
	a, _, proj := fix250(t)
	srv, _ := web227(t, a, "", false)
	host := "192.168.1.50:8765"
	sess := sess227(t, srv, host)
	if sess == nil {
		t.Fatal("session non obtenue")
	}
	_, out := post227(t, srv, host, sess, "teamAgentSet", set250(proj, "claude", "model", "haiku"))
	if r := result227(out); r["ok"] == true {
		t.Fatalf("agent hors registre accepté : %s", out)
	}
	if _, err := os.Stat(companion250(proj, "claude")); err == nil {
		t.Error("compagnon créé pour un agent hors registre")
	}
}

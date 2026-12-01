package desktop

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// Le plafond GLOBAL de vérifications est une protection de la plateforme : la suite de tests, qui en fait bien plus d'une minute durant, ne doit pas s'y heurter.
func init() { verifyGlobalPerMinute.v.Store(1 << 30) }

// Audit sécurité LOT-4, m1 : la vérification d'un jeton (PAT GitHub, jeton claude) appelle un service externe depuis l'IP commune — plafond dédié par utilisateur (6/min) puis
// 429 nommé SANS appel ; un autre utilisateur n'en est pas gêné ; plafond global pour la plateforme.
func TestVerificationDeJetonPlafondDedie284(t *testing.T) {
	var code, hits atomic.Int32
	var seen atomic.Value
	code.Store(200)
	usageServer286(t, &code, &hits, &seen)
	a, b := &userSpace{}, &userSpace{}
	now := time.Now()
	for i := 0; i < 6; i++ {
		if m := a.admitVerify(now); m != "" {
			t.Fatalf("vérification %d refusée : %s", i, m)
		}
	}
	if m := a.admitVerify(now); !strings.Contains(m, "429") || !strings.Contains(m, "6 vérifications") {
		t.Errorf("7e vérification : %q", m)
	}
	if m := b.admitVerify(now); m != "" {
		t.Errorf("l'autre utilisateur est gêné : %s", m)
	}
	if m := a.admitVerify(now.Add(61 * time.Second)); m != "" {
		t.Errorf("la fenêtre d'une minute ne se vide pas : %s", m)
	}
	verifyGlobalMu.Lock()
	verifyGlobalStamps = nil
	verifyGlobalMu.Unlock()
	verifyGlobalPerMinute.v.Store(3)
	defer func() {
		verifyGlobalPerMinute.v.Store(1 << 30)
		verifyGlobalMu.Lock()
		verifyGlobalStamps = nil
		verifyGlobalMu.Unlock()
	}()
	var ok, refused int
	for i := 0; i < 8; i++ {
		u := &userSpace{}
		if m := u.admitVerify(time.Now()); m == "" {
			ok++
		} else if strings.Contains(m, "plateforme") {
			refused++
		}
	}
	if ok != 3 || refused != 5 {
		t.Errorf("plafond global : %d admises, %d refusées (3 et 5 attendues)", ok, refused)
	}
	// par la méthode : au-delà du plafond, claudeTokenSet répond 429 sans appeler le point de consommation
	u := ub257Start(t)
	for i := 0; i < 6; i++ {
		u.s.call("alice", px172Ext, `{"method":"claudeTokenSet","args":{"token":"tok`+strings.Repeat("a", i+1)+`"}}`)
	}
	before := hits.Load()
	_, st := u.s.call("alice", px172Ext, `{"method":"claudeTokenSet","args":{"token":"tokzzzz"}}`)
	if st != 429 || hits.Load() != before {
		t.Errorf("7e dépôt : HTTP %d, appels %d → %d (429 sans appel attendu)", st, before, hits.Load())
	}
	_ = core.ValidClaudeToken
}

// m2 : ScrubMessage masque les jetons claude (sk-ant-…, sk-ant-oat01-…).
func TestScrubMasqueLesJetonsClaude284(t *testing.T) {
	for _, tok := range []string{"sk-ant-oat01-CANARYCLAUDE284-abcdefghij", "sk-ant-api03-xxxxxxxxxxxxxxxxxxxx"} {
		got := core.ScrubMessage("erreur avec " + tok + " dans le texte")
		if strings.Contains(got, "sk-ant") || strings.Contains(got, "CANARY") {
			t.Errorf("jeton non masqué : %q", got)
		}
	}
}

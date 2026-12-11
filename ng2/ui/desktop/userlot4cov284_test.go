package desktop

// LOT-4 (#284, #286) — couverture NOMMÉE des exigences de QA (complète les tests de dev-backend, sans les dupliquer) : 301 avec query sans redirection ouverte
// (bout en bout), jeton claude propagé / retiré dans les sessions OUVERTES par les méthodes web, plafonds de vérification par défaut (6/min par utilisateur,
// 30/min global). Table « exigence → test » : tests/INDEX.md, section LOT-4.

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// claudeTokenSet / claudeTokenDelete atteignent les sessions DÉJÀ OUVERTES : jeton posé (stdin, jamais argv) puis retiré (set-environment -r).
func TestClaudeToken286cReachesOpenSessions(t *testing.T) {
	var code, hits atomic.Int32
	var seen atomic.Value
	code.Store(200)
	usageServer286(t, &code, &hits, &seen)
	u := ut4Start(t)
	claudeOpen286(t, u) // projet ouvert : session en marche
	if _, res, e := u.call(t, "alice", "claudeTokenSet", map[string]any{"token": claudeCanary286}); e != "" || res == nil || res["ok"] == false {
		t.Fatalf("claudeTokenSet : %v %q", res, e)
	}
	waitFor284(t, 10*time.Second, "jeton posé dans la session ouverte", func() bool {
		return strings.Contains(stdinLog286(u), claudeCanary286) && strings.Contains(u.calls(), "source-file")
	})
	if strings.Contains(u.calls(), "CANARYCLAUDE286") {
		t.Errorf("jeton claude dans l'argv :\n%s", u.calls())
	}
	if _, _, e := u.call(t, "alice", "claudeTokenDelete", map[string]any{}); e != "" {
		t.Fatalf("claudeTokenDelete : %q", e)
	}
	waitFor284(t, 10*time.Second, "variable retirée de la session ouverte", func() bool {
		return strings.Contains(u.calls(), "set-environment -r") && strings.Contains(u.calls(), "CLAUDE_CODE_OAUTH_TOKEN")
	})
}

func waitFor284(t *testing.T, d time.Duration, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("condition non atteinte : %s", what)
}

// Plafonds de vérification PAR DÉFAUT : 6 par minute et par utilisateur, 30 par minute pour la plateforme ; 429 nommé ; la fenêtre est d'une minute.
func TestVerify284cDefaultCaps(t *testing.T) {
	verifyGlobalMu.Lock()
	verifyGlobalStamps = nil
	verifyGlobalMu.Unlock()
	verifyGlobalPerMinute.v.Store(30) // valeur de production (la suite la relève pour ne pas se heurter au plafond global)
	defer func() {
		verifyGlobalPerMinute.v.Store(1 << 30)
		verifyGlobalMu.Lock()
		verifyGlobalStamps = nil
		verifyGlobalMu.Unlock()
	}()
	now := time.Now()
	a := &userSpace{}
	for i := 0; i < 6; i++ {
		if m := a.admitVerify(now); m != "" {
			t.Fatalf("vérification %d refusée : %s", i+1, m)
		}
	}
	if m := a.admitVerify(now); !strings.HasPrefix(m, "429") || !strings.Contains(m, "6") {
		t.Errorf("7e vérification du même utilisateur : %q, 429 nommé attendu", m)
	}
	// 4 autres utilisateurs × 6 = 30 vérifications au total (6 d'alice comprises) : la 31e, de n'importe qui, est refusée
	admitted := 6
	for i := 0; i < 4; i++ {
		x := &userSpace{}
		for j := 0; j < 6; j++ {
			if m := x.admitVerify(now); m == "" {
				admitted++
			}
		}
	}
	if admitted != 30 {
		t.Errorf("%d vérifications admises pour 5 utilisateurs, attendu 30", admitted)
	}
	if m := (&userSpace{}).admitVerify(now); !strings.HasPrefix(m, "429") || !strings.Contains(m, "plateforme") {
		t.Errorf("31e vérification : %q, 429 « plateforme » attendu", m)
	}
	// la fenêtre se vide après une minute
	if m := (&userSpace{}).admitVerify(now.Add(61 * time.Second)); m != "" {
		t.Errorf("après une minute : %s", m)
	}
}

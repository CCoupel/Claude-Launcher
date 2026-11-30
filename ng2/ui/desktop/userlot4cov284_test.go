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

// 301 d'une ancienne forme avec query : la query est conservée telle que reçue, la cible est construite par le launcher (chemin /files/<identité>/…, aucun hôte),
// aucune valeur de la query ne change la destination (a=%2F%2Fevil, u=http://evil…), pour l'admin comme pour l'utilisateur.
func TestFiles284cRedirectKeepsQueryNoOpenRedirect(t *testing.T) {
	u := ub257Start(t)
	adminProject284c(t)
	for _, q := range []string{"a=%2F%2Fevil.example", "u=http://evil.example/x", "next=//evil.example", "v=1&a=%2F%2Fevil", "x=%0d%0aLocation:%20http://evil.example"} {
		code, _, loc := files284cGet(u, "ccoupel", "/files/TEST-alpha/doc/m.html?"+q)
		if code != 301 {
			t.Errorf("?%s : %d, 301 attendu", q, code)
			continue
		}
		path, query, _ := strings.Cut(loc, "?")
		if path != "/files/_admin/TEST/alpha/doc/m.html" || !strings.HasPrefix(loc, "/files/") || strings.HasPrefix(loc, "//") {
			t.Errorf("?%s : Location %q — chemin construit par le launcher attendu", q, loc)
		}
		if query != q && !strings.Contains(q, "%0d") {
			t.Errorf("?%s : query devenue %q (conservée telle que reçue attendue)", q, query)
		}
		if strings.Contains(strings.ToLower(path), "evil") || strings.ContainsAny(loc, "\r\n") {
			t.Errorf("?%s : la query a influencé le chemin ou injecté un en-tête : %q", q, loc)
		}
	}
	// dossier sans barre finale : 301 vers …/ avec la query
	if code, _, loc := files284cGet(u, "ccoupel", "/files/_admin/TEST/alpha/doc?a=%2F%2Fevil"); code != 301 || loc != "/files/_admin/TEST/alpha/doc/?a=%2F%2Fevil" {
		t.Errorf("dossier : %d %q", code, loc)
	}
	// l'utilisateur n'est jamais redirigé vers l'espace de l'admin, query ou non
	if code, _, loc := files284cGet(u, "alice", "/files/TEST-alpha/doc/m.html?a=%2F%2Fevil"); code == 301 && strings.Contains(loc, "_admin") {
		t.Errorf("alice redirigée vers _admin : %q", loc)
	}
}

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
		return strings.Contains(stdinLog286(u), claudeCanary286) && strings.Contains(u.calls(), "set-environment")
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

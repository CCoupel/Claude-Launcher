package desktop

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// LOT-1.4b — la lecture du backend de l'IDENTITÉ échoue (daemon injoignable) : état inconnu, jamais de décision destructive.
// Réécrit sur l'instance (faux docker à état ut4) depuis TestForceCloseWarnsWhenBackendReadFailed et TestRefreshProjectKeepsTabWhenBackendReadFails (pile native, a.ctr).
// La règle de raison est celle de core (ForceWhyUnreachable, TestForceCloseableWarnsWhenBackendDown) ; ces tests figent son CÂBLAGE dans l'instance.

func (u *ut4) openReady14(t *testing.T) {
	t.Helper()
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
}

func (u *ut4) psDown14(t *testing.T, down bool) {
	t.Helper()
	if down {
		if err := os.WriteFile(u.state+".psfail", nil, 0o644); err != nil {
			t.Fatal(err)
		}
	} else {
		_ = os.Remove(u.state + ".psfail")
	}
	u.do(t, "alice", "rescan", map[string]any{})
}

// Fermeture forcée proposée AVEC avertissement quand le backend ne répond pas : why « backend injoignable : le projet tourne peut-être encore », aucun arrêt côté
// backend dans les items ; la confirmation ne nettoie que l'état local (onglet) — aucun stop/kill/rm/exec demandé au backend.
// ROUGE tant que forceState de l'instance ne porte pas la lecture en échec (aujourd'hui « projet introuvable »).
func TestForceCloseUserAvertitSiLeBackendNeRepondPas14(t *testing.T) {
	u := ut4Start(t)
	u.openReady14(t)
	u.psDown14(t, true)
	before := len(u.calls())
	q := u.do(t, "alice", "forceClose", map[string]any{"path": p4})
	if q["question"] == nil {
		t.Fatalf("forceClose : %v, attendu une question avec avertissement", q)
	}
	why, _ := q["why"].(string)
	if !strings.Contains(why, "backend injoignable") || !strings.Contains(why, "tourne peut-être encore") {
		t.Errorf("why = %q, attendu « backend injoignable : le projet tourne peut-être encore »", why)
	}
	items, _ := q["items"].([]any)
	var all []string
	for _, it := range items {
		l := strings.ToLower(it.(string))
		all = append(all, l)
		if strings.Contains(l, "conteneur") || strings.Contains(l, "pod") || strings.Contains(l, "arrêt") {
			t.Errorf("items contient un arrêt côté backend : %q (état inconnu : nettoyage local seulement)", l)
		}
	}
	if !strings.Contains(strings.Join(all, " "), "onglet") {
		t.Errorf("items = %v, attendu au moins le nettoyage local (onglet)", items)
	}
	if r := u.do(t, "alice", "forceCloseConfirm", map[string]any{"path": p4}); r["ok"] != true {
		t.Fatalf("forceCloseConfirm : %v, attendu {ok:true}", r)
	}
	if s := u.tabState(t, "alice", p4); s != "" {
		t.Errorf("onglet conservé (%q) : l'état local doit être nettoyé", s)
	}
	if after := u.calls()[before:]; regexp.MustCompile(`(?m)ARGV: (stop|kill|rm|rmi|restart)\b`).MatchString(after) {
		t.Errorf("appel destructif au backend pendant la fermeture forcée : %q", after)
	}
}

// F5 pendant la panne : l'onglet d'un projet qui vit peut-être n'est PAS détaché ; le rafraîchissement se termine (évènement done:true).
func TestRefreshUserGardeLOngletSiLeBackendNeRepondPas14(t *testing.T) {
	u := ut4Start(t)
	u.openReady14(t)
	u.psDown14(t, true)
	u.do(t, "alice", "refreshProject", map[string]any{"path": p4}) // refus ou avertissement : peu importe, jamais d'effet destructif
	if s := u.tabState(t, "alice", p4); s == "" {
		t.Error("onglet détaché par refreshProject alors que la lecture du backend n'a pas abouti")
	}
	if c := u.calls(); regexp.MustCompile(`(?m)ARGV: (stop|kill|rm)\b`).MatchString(c) {
		t.Errorf("appel destructif pendant F5 en panne : %q", c)
	}
}

package desktop

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// #392 — un compte admin (identité ≠ poste) reçoit sur UN flux les `state` de son espace ET ceux de la coque. Celui de la coque portait le snapshot du POSTE (aucune ligne en pod,
// alertes du poste) : l'arbre alternait entre ses lignes et zéro, et le bandeau « backend host injoignable » du poste s'affichait chez lui.

type st392 struct {
	Name string `json:"name"`
	Data struct {
		Rows   []map[string]any `json:"rows"`
		Alerts []Alert          `json:"alerts"`
	} `json:"data"`
}

// sub392 : un abonné SSE sans HTTP (même registre que le flux réel : web.go, ouverture du flux).
func sub392(w *webBridge, uid string, shell bool) chan []byte {
	ch := make(chan []byte, 4096)
	w.subMu.Lock()
	defer w.subMu.Unlock()
	if w.subUID == nil {
		w.subUID, w.subShell, w.subSess, w.subClient = map[chan []byte]string{}, map[chan []byte]bool{}, map[chan []byte]string{}, map[chan []byte]string{}
	}
	w.subs[ch], w.subUID[ch], w.subShell[ch] = true, uid, shell
	return ch
}

// drain392 : les `state` déjà reçus (le canal est rempli de façon synchrone par sendTo : aucune attente).
func drain392(t *testing.T, ch chan []byte) (out []st392) {
	t.Helper()
	for {
		select {
		case b := <-ch:
			var e st392
			if json.Unmarshal(b, &e) == nil && e.Name == "state" {
				out = append(out, e)
			}
		default:
			return
		}
	}
}

// admin392 : un compte admin ≠ poste dont l'espace a 3 lignes (traces d'un backend en pause : aucune sonde, aucun réseau).
func admin392(t *testing.T, w *webBridge, uid string) *userSpace {
	t.Helper()
	sp, err := core.NewIdentity(uid)
	if err != nil {
		t.Fatal(err)
	}
	sp = sp.WithCaps(core.AdminCaps)
	if err := sp.Ensure(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sp.BackendsPath(), []byte("backends:\n  k1:\n    type: k8s\n    namespace: ns\n    pvc: pvc\n    paused: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"a", "b", "c"} {
		if err := sp.RecordTrace(core.Trace{Backend: "k1", Kind: "k8s", Object: "o-" + p, Project: p, Category: "cat", FirstSeen: time.Now(), LastSeen: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	return w.space(sp, uid)
}

func TestEtatCoqueNeMelangePasLesIdentites392(t *testing.T) {
	w := &webBridge{subs: map[chan []byte]bool{}}
	a := newApp(t, w.emit)
	w.app = a
	u := admin392(t, w, "github-3920")
	want := len(u.snapshotWith(u.rows()).Rows) // 3 projets + leur catégorie et leur backend
	if want < 3 {
		t.Fatalf("banc : %d lignes dans l'espace de l'admin (attendu au moins 3)", want)
	}
	if st := len(a.uiState().Rows); st == want {
		t.Fatalf("banc : le poste a autant de lignes (%d) que l'admin : le test ne distinguerait rien", st)
	}
	station := core.StationIdentity().ID
	chAdmin := sub392(w, "github-3920", true)   // admin ≠ poste : flux de son espace + coque
	chStation := sub392(w, station, true)       // admin == poste : l'état de la coque tel quel
	chNoSpace := sub392(w, "github-3922", true) // admin dont l'espace n'existe pas encore : jamais l'état du poste
	chAcct := sub392(w, "github-3920", true)    // second flux du même admin, rattaché à un compte (subAcct) : personnalisation sans mélange
	w.subMu.Lock()
	w.subAcct = map[chan []byte]string{chAcct: "acct-392"}
	w.subMu.Unlock()
	chUser := sub392(w, "github-3921", false) // utilisateur ordinaire : jamais d'état de la coque
	ownState, _ := json.Marshal(map[string]any{"name": "state", "data": u.snapshotWith(u.rows())})

	const n = 20
	for i := 0; i < n; i++ {
		raw, _ := json.Marshal(map[string]any{"name": "state", "data": a.uiState()}) // l'émetteur de la coque
		w.sendTo("", raw)
		w.sendTo("github-3920", ownState) // l'émetteur de l'espace de l'admin (pushState)
	}

	got := drain392(t, chAdmin)
	if len(got) != 2*n {
		t.Fatalf("l'admin a reçu %d états (attendu %d)", len(got), 2*n)
	}
	for i, e := range got {
		if len(e.Data.Rows) != want {
			t.Fatalf("état %d de l'admin : %d lignes (attendu %d, jamais celles du poste)", i, len(e.Data.Rows), want)
		}
		for _, al := range e.Data.Alerts {
			if al.Kind == "backend" || al.Kind == "backend-unreachable" {
				t.Errorf("état %d : alerte de backend du poste chez l'admin : %+v", i, al)
			}
		}
	}
	if s := drain392(t, chNoSpace); len(s) != 0 {
		t.Errorf("un abonné sans espace a reçu %d états (l'état du poste ?) : rien ne doit lui être livré", len(s))
	}
	acct := drain392(t, chAcct)
	if len(acct) != 2*n {
		t.Fatalf("le flux rattaché à un compte a reçu %d états (attendu %d)", len(acct), 2*n)
	}
	for i, e := range acct {
		if len(e.Data.Rows) != want {
			t.Fatalf("état %d du flux à compte : %d lignes (attendu %d)", i, len(e.Data.Rows), want)
		}
	}
	// admin == poste : inchangé (un état de la coque par émission, celui du poste)
	if s := drain392(t, chStation); len(s) != n {
		t.Errorf("l'identité du poste a reçu %d états de la coque (attendu %d)", len(s), n)
	}
	// utilisateur ordinaire : aucun état de la coque, ni du compte admin
	if s := drain392(t, chUser); len(s) != 0 {
		t.Errorf("un utilisateur ordinaire a reçu %d états qui ne sont pas les siens", len(s))
	}
}

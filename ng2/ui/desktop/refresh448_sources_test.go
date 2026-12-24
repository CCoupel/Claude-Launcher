package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// #448 — sources 4 (github), 5 (resume), 6 (claude) du ⟳ : une modification faite côté source est visible à la fin du ⟳, malgré le cache ; en échec, la valeur
// est gardée avec son heure et l'étape finit `err` ; quota GitHub : `err` daté, aucun appel avant l'heure. Contrat : desktop-dispatch.md §refreshProject.

const origin448 = "https://github.com/o/r.git"

// msSrc448 : la « source » GitHub factice (titre et échec réglables par le test).
type msSrc448 struct {
	mu    sync.Mutex
	title string
	err   error
}

func (m *msSrc448) set(title string, err error) {
	m.mu.Lock()
	m.title, m.err = title, err
	m.mu.Unlock()
}

func msTitleSetup448(t *testing.T) (u *userSpace, src *msSrc448, calls *atomic.Int32) {
	t.Helper()
	src, calls = &msSrc448{title: "v8.3.0"}, &atomic.Int32{}
	u, _, _ = ms281Setup(t, "", true, false, func() (core.MsState, error) {
		calls.Add(1)
		src.mu.Lock()
		title, err := src.title, src.err
		src.mu.Unlock()
		if err != nil {
			return core.MsState{}, err
		}
		return core.MsState{Kind: core.MsWorking, MsRow: core.MsRow{Title: title, Open: 1, Closed: 2}, At: time.Now()}, nil
	})
	return
}

func cardText448(t *testing.T, u *userSpace) string {
	t.Helper()
	card, msg := ms281Wait(t, u, p4, origin448)
	return fmt.Sprint(card) + "|" + msg
}

// Source 4 modifiée (titre du milestone) : ⟳ relit MAINTENANT, sans attendre les 5 min du cache.
func TestMsForce448TitreModifieVisibleSansAttendreLeCache(t *testing.T) {
	u, src, calls := msTitleSetup448(t)
	if at, err := u.msForce(context.Background(), p4, origin448); err != nil || at.IsZero() {
		t.Fatalf("1re lecture : %v %v", at, err)
	}
	if got := cardText448(t, u); !strings.Contains(got, "v8.3.0") {
		t.Fatalf("carte initiale : %s", got)
	}
	src.set("v9.9.9", nil) // modifié sur GitHub, dans la fenêtre du cache
	n := calls.Load()
	at, err := u.msForce(context.Background(), p4, origin448)
	if err != nil || at.IsZero() {
		t.Fatalf("2e lecture : %v %v", at, err)
	}
	if calls.Load() != n+1 {
		t.Errorf("appels GitHub : %d, attendu %d (le ⟳ doit relire, jamais servir le cache)", calls.Load(), n+1)
	}
	if got := cardText448(t, u); !strings.Contains(got, "v9.9.9") {
		t.Errorf("carte après ⟳ : %s, attendu le nouveau titre", got)
	}
}

// Échec de lecture : erreur rendue avec l'heure de la dernière lecture RÉUSSIE ; la dernière valeur reste affichée (jamais ok sur le cache).
func TestMsForce448EchecGardeLaValeurEtSonHeure(t *testing.T) {
	u, src, _ := msTitleSetup448(t)
	first, err := u.msForce(context.Background(), p4, origin448)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	src.set("v8.3.0", errors.New("réseau coupé"))
	at, err := u.msForce(context.Background(), p4, origin448)
	if err == nil {
		t.Fatal("lecture en échec rendue sans erreur : l'étape finirait ok sur une valeur en cache")
	}
	if !at.Equal(first) {
		t.Errorf("heure rendue = %v, attendu celle de la dernière lecture réussie %v", at, first)
	}
	kept := false
	sharedMsStore.Range(func(_, v any) bool {
		sm := v.(*sharedMs)
		sm.mu.Lock()
		kept = kept || (sm.st.MsRow.Title == "v8.3.0" && sm.okAt.Equal(first))
		sm.mu.Unlock()
		return true
	})
	if !kept {
		t.Error("la dernière valeur n'est pas gardée avec l'heure de sa lecture réussie")
	}
}

// Quota GitHub : erreur datée « quota GitHub : nouvel essai possible vers HH:MM » ; AUCUN appel avant cette heure (le délai imposé n'est jamais contourné).
func TestMsForce448QuotaGithubErrDateeSansNouvelAppel(t *testing.T) {
	u, src, calls := msTitleSetup448(t)
	first, err := u.msForce(context.Background(), p4, origin448)
	if err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(time.Hour)
	src.set("v8.3.0", &core.GhRateLimitError{Until: until})
	_, err = u.msForce(context.Background(), p4, origin448)
	var rl *core.GhRateLimitError
	if !errors.As(err, &rl) {
		t.Fatalf("erreur = %v, attendu un délai GitHub", err)
	}
	if want := "quota GitHub : nouvel essai possible vers " + until.Format("15:04"); err.Error() != want {
		t.Errorf("message = %q, attendu %q", err.Error(), want)
	}
	n := calls.Load()
	at, err2 := u.msForce(context.Background(), p4, origin448)
	if calls.Load() != n {
		t.Errorf("appel GitHub pendant le délai imposé (%d → %d)", n, calls.Load())
	}
	if !errors.As(err2, &rl) || !at.Equal(first) {
		t.Errorf("pendant le délai : (%v, %v), attendu l'erreur datée et l'heure de la dernière lecture réussie %v", at, err2, first)
	}
}

// ── sources 5 et 6 : dispatch complet (faux docker ut4 ; le faux compagnon lit $F/space/…) ──────────────────────────────────────────────────────────────

const sessExtra448 = `      *"leadSessionId"*) if [ -f "$F/sess" ]; then printf 'S %s %s\n' "$(cat "$F/sess")" "$(( $(date +%s) - 3600 ))"; fi ;;`

// Source 5 (resume) : une conversation apparue côté source est visible à la fin du ⟳ (↺ sur la ligne), malgré le cache de 30 s.
func TestRefresh448ConversationApparueVisibleApresRefresh(t *testing.T) {
	u := ut4StartWith(t, sessExtra448)
	_, cancel := u.stream(t, "alice")
	defer cancel()
	u.create(t)
	openReady328(t, u)
	u.do(t, "alice", "detach", map[string]any{"path": p4}) // onglet fermé, conteneur en marche
	u.do(t, "alice", "select", map[string]any{"path": p4})
	time.Sleep(300 * time.Millisecond)
	if r := u.rowOf(t, "alice", p4); strings.Contains(fmt.Sprint(r["dot"]), "↺") {
		t.Fatalf("↺ présente sans conversation : %v", r)
	}
	if err := os.WriteFile(filepath.Join(u.files, "sess"), []byte("0123abcd-4567-89ab-cdef-0123456789ab"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := refresh448(t, u, p4); r["ok"] != true {
		t.Fatalf("refreshProject : %v", r)
	}
	if r := u.rowOf(t, "alice", p4); !strings.Contains(fmt.Sprint(r["dot"]), "↺") {
		t.Errorf("↺ absente après ⟳ : la conversation apparue côté source n'a pas été relue (cache de 30 s servi) : %v", r)
	}
}

// Source 6 (claude) : connexion /login relue par le compagnon ; panne du compagnon → étape claude `err` avec cause et la dernière lecture réussie.
func TestRefresh448ConnexionClaudeOkPuisErrDatee(t *testing.T) {
	u := ut4StartWith(t, sessExtra448)
	u.create(t)
	openReady328(t, u)
	cred := filepath.Join(u.files, "space", ".claude", ".credentials.json") // le faux compagnon (cexec) lit /space/… dans $F/space/…
	_ = os.MkdirAll(filepath.Dir(cred), 0o755)
	if err := os.WriteFile(cred, []byte(`{"claudeAiOauth":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, cancel := u.stream(t, "alice")
	defer cancel()
	if r := refresh448(t, u, p4); r["ok"] != true {
		t.Fatalf("1er ⟳ : %v", r)
	}
	_, steps, _ := lastRefresh448(t, s, p4)
	c := steps["claude"]
	if c == nil || c["state"] != "ok" || !unixSec448(c["readAt"]) {
		t.Fatalf("étape claude après lecture réussie = %v, attendu ok + readAt", c)
	}
	first := c["readAt"]
	time.Sleep(1100 * time.Millisecond)
	if err := os.WriteFile(filepath.Join(u.dir, "cexec"), []byte("#!/bin/sh\nexit 3\n"), 0o755); err != nil { // le compagnon ne répond plus
		t.Fatal(err)
	}
	waitGapElapsed448(t)
	refresh448(t, u, p4)
	_, steps, last := lastRefresh448(t, s, p4)
	c = steps["claude"]
	if c == nil || c["state"] != "err" {
		t.Fatalf("étape claude en panne = %v (%v), attendu err (jamais ok sur le cache de 60 s)", c, last)
	}
	if m, _ := c["msg"].(string); m == "" {
		t.Errorf("étape claude en err sans cause : %v", c)
	}
	if c["readAt"] != first {
		t.Errorf("readAt = %v, attendu la dernière lecture réussie %v", c["readAt"], first)
	}
}

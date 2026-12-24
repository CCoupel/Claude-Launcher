package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// #446 (LOT-4 v8.3.0) — partage serveur des milestones (`sharedMs`) et reprise du fichier du panneau (P5). Contrat : contracts/milestones-cache.md §6 à §8.
// Mode serveur : mémoire seule (aucune écriture dans le .claude de l'utilisateur), valeur partagée par les instances d'UN compte, jamais d'un compte à l'autre.

const (
	repoO446 = "o"
	repoR446 = "r"
	orig446  = "https://github.com/o/r.git"
)

// panel446 : un fichier brut `by:"panel"` du dépôt o/r dont le milestone en cours s'appelle title, relevé à at.
func panel446(title string, at time.Time) []byte {
	due := "2026-12-20T00:00:00Z"
	b, _ := json.Marshal(core.RawMsData{
		Schema: core.MsRawSchema, Repo: "o/r", FetchedAt: core.NowMs(at), By: "panel",
		Milestones: []core.RawMsMilestone{{Title: title, State: "open", OpenIssues: 2, ClosedIssues: 3, DueOn: &due}},
		IssuesOpen: []core.RawMsIssue{{Number: 1, Title: "i", Labels: []string{"LOT-1"}, Milestone: &title}},
		Current:    &title,
	})
	return b
}

// setup446 : espace de l'utilisateur A (github-7, jeton PAT) et lecteur REST factice qui compte ses appels et rend le titre « LAUNCHER ».
func setup446(t *testing.T) (a *userSpace, calls *atomic.Int32, getter func(func() (core.MsState, error))) {
	t.Helper()
	calls = &atomic.Int32{}
	var mu sync.Mutex
	res := func() (core.MsState, error) {
		return core.MsState{Kind: core.MsWorking, MsRow: core.MsRow{Title: "LAUNCHER", Open: 1, Closed: 2}, At: time.Now(), By: "launcher"}, nil
	}
	a, _, _ = ms281Setup(t, "", true, false, res)
	old := swapMsGetter(func(ctx context.Context, token, owner, repo string) (core.MsState, error) {
		calls.Add(1)
		mu.Lock()
		f := res
		mu.Unlock()
		return f()
	})
	t.Cleanup(func() { swapMsGetter(old) })
	getter = func(f func() (core.MsState, error)) { mu.Lock(); res = f; mu.Unlock() }
	return
}

// second446 : une instance de plus du MÊME compte (même espace, même jeton).
func second446(a *userSpace) *userSpace { return &userSpace{sp: a.sp, login: "alice"} }

// autre446 : le compte B (autre identité, MÊME jeton GitHub, MÊME dépôt).
func autre446(t *testing.T) *userSpace {
	t.Helper()
	sp, err := core.NewIdentity("github-8")
	if err != nil {
		t.Fatal(err)
	}
	if err := sp.Ensure(); err != nil {
		t.Fatal(err)
	}
	d := filepath.Join(sp.VaultDir(), "_github")
	_ = os.MkdirAll(d, 0o700)
	if err := core.VaultWriteForTest(sp.VaultDir(), filepath.Join(d, "token"), []byte(ms281PAT+"\n")); err != nil {
		t.Fatal(err)
	}
	return &userSpace{sp: sp, login: "bob"}
}

func wait446(t *testing.T, u *userSpace, panel []byte) (*MsCard, string) {
	t.Helper()
	for i := 0; i < 300; i++ {
		card, _, msg := u.milestonesForSnap("d/cat/p", orig446, "v7.0.0", panel)
		if card != nil || (msg != "" && !strings.Contains(msg, "en cours")) {
			return card, msg
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("la lecture des milestones n'a pas abouti")
	return nil, ""
}

// quiet446 : laisse aux lectures de fond le temps de se déclencher, puis rend le nombre d'appels.
func quiet446(calls *atomic.Int32) int32 { time.Sleep(250 * time.Millisecond); return calls.Load() }

// ── partage entre instances d'un compte ───────────────────────────────────────────────────────────────────────────────────────────────────────────────

// Deux instances du même compte (même jeton, même dépôt) = UNE lecture ; la seconde reprend la valeur de la première.
func TestShared446DeuxInstancesUneSeuleLecture(t *testing.T) {
	a, calls, _ := setup446(t)
	b := second446(a)
	var wg sync.WaitGroup
	for _, u := range []*userSpace{a, b} { // en même temps : une seule lecture en vol
		wg.Add(1)
		go func(u *userSpace) { defer wg.Done(); wait446(t, u, nil) }(u)
	}
	wg.Wait()
	ca, _ := wait446(t, a, nil)
	cb, _ := wait446(t, b, nil)
	if ca == nil || cb == nil || ca.Title != "LAUNCHER" || cb.Title != "LAUNCHER" {
		t.Fatalf("cartes : %+v / %+v", ca, cb)
	}
	if n := quiet446(calls); n != 1 {
		t.Errorf("%d lecture(s) GitHub pour deux instances d'un même compte, attendu 1", n)
	}
}

// Un autre PROJET du même dépôt, du même compte : la même lecture.
func TestShared446DeuxProjetsDuMemeDepotUneLecture(t *testing.T) {
	a, calls, _ := setup446(t)
	wait446(t, a, nil)
	for i := 0; i < 50; i++ {
		if card, _, _ := a.milestonesForSnap("d/cat/autre-projet", orig446, "v7.0.0", nil); card != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n := quiet446(calls); n != 1 {
		t.Errorf("%d lecture(s) pour deux projets du même dépôt, attendu 1", n)
	}
}

// CRITIQUE — deux comptes : jamais de partage, même avec le même jeton et le même dépôt (la clé porte l'espace du compte).
func TestShared446ComptesIsoles(t *testing.T) {
	a, calls, _ := setup446(t)
	b := autre446(t)
	wait446(t, a, nil)
	wait446(t, b, nil)
	if n := quiet446(calls); n != 2 {
		t.Errorf("%d lecture(s) pour deux comptes, attendu 2 (une par compte, rien ne passe de l'un à l'autre)", n)
	}
}

// CRITIQUE — le fichier du panneau lu pour le compte A n'apparaît JAMAIS sur la carte du compte B.
func TestShared446FichierDuPanneauDeAInvisiblePourB(t *testing.T) {
	a, _, _ := setup446(t)
	b := autre446(t)
	ca, _ := wait446(t, a, panel446("PANNEAU-DE-A", time.Now()))
	if ca == nil || ca.Title != "PANNEAU-DE-A" {
		t.Fatalf("carte de A = %+v, attendu le titre du panneau", ca)
	}
	cb, _ := wait446(t, b, nil) // B n'a reçu aucun fichier : sa carte vient de sa propre lecture
	if cb == nil || cb.Title == "PANNEAU-DE-A" || cb.Title != "LAUNCHER" {
		t.Errorf("carte de B = %+v : fuite du fichier du panneau d'un autre compte", cb)
	}
	// même dépôt, même jeton, B reçoit LE SIEN
	cb2, _ := wait446(t, b, panel446("PANNEAU-DE-B", time.Now().Add(time.Second)))
	if cb2 == nil || cb2.Title != "PANNEAU-DE-B" {
		t.Errorf("carte de B avec son panneau = %+v", cb2)
	}
	if ca2, _ := wait446(t, a, nil); ca2 == nil || ca2.Title == "PANNEAU-DE-B" {
		t.Errorf("carte de A = %+v : fuite du panneau de B", ca2)
	}
}

// ── P5 : fichier du panneau valide, frais, plus récent → retenu SANS appel GitHub ───────────────────────────────────────────────────────────────────────

func TestP5446PanneauValideRetenuSansAppel(t *testing.T) {
	a, calls, _ := setup446(t)
	c, msg := wait446(t, a, panel446("PANNEAU-9.9.9", time.Now().Add(-time.Minute)))
	if c == nil || msg != "" {
		t.Fatalf("carte = %+v, msg = %q", c, msg)
	}
	if c.Title != "PANNEAU-9.9.9" || c.Source != "panel" || c.ReadAgo == "" {
		t.Errorf("carte = %+v, attendu le titre du panneau, source « panel » et un âge (readAgo = âge de la donnée retenue)", c)
	}
	if n := quiet446(calls); n != 0 {
		t.Errorf("%d appel(s) GitHub alors qu'un fichier du panneau valide et frais est retenu", n)
	}
	if len(c.List) == 0 {
		t.Error("carte sans liste (milestone.list) alors que le fichier brut porte milestones et issues")
	}
}

// Absent / corrompu / schéma inconnu / périmé / autre dépôt / trop gros (> 1 Mio) : IGNORÉ, SANS erreur affichée ; le launcher relève lui-même.
func TestP5446FichiersInvalidesIgnoresSansErreur(t *testing.T) {
	now := time.Now()
	mut := func(f func(*core.RawMsData)) []byte {
		var d core.RawMsData
		_ = json.Unmarshal(panel446("PANNEAU-INVALIDE", now), &d)
		f(&d)
		b, _ := json.Marshal(d)
		return b
	}
	cases := map[string][]byte{
		"absent":              nil,
		"corrompu":            []byte(`{"schema":1,"repo":"o/r",`),
		"schéma inconnu":      mut(func(d *core.RawMsData) { d.Schema = 7 }),
		"périmé (10 min)":     panel446("PANNEAU-INVALIDE", now.Add(-10*time.Minute)),
		"autre dépôt":         mut(func(d *core.RawMsData) { d.Repo = "o/autre" }),
		"trop gros (> 1 Mio)": append(panel446("PANNEAU-INVALIDE", now), []byte(strings.Repeat(" ", 1<<20))...),
		"du futur (> 1 min)":  panel446("PANNEAU-INVALIDE", now.Add(10*time.Minute)),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			a, calls, _ := setup446(t)
			c, msg := wait446(t, a, raw)
			if msg != "" || c == nil {
				t.Fatalf("carte = %+v, msg = %q : un fichier invalide ne doit produire aucune erreur", c, msg)
			}
			if c.Title != "LAUNCHER" || c.Source == "panel" {
				t.Errorf("carte = %+v : le fichier invalide a été retenu", c)
			}
			if n := quiet446(calls); n != 1 {
				t.Errorf("%d lecture(s) du launcher, attendu 1 (il relève lui-même)", n)
			}
		})
	}
}

// Retenu seulement s'il est PLUS RÉCENT que la valeur du launcher : plus ancien → ignoré ; plus récent → repris.
func TestP5446PanneauRetenuSeulementSiPlusRecent(t *testing.T) {
	a, _, _ := setup446(t)
	c, _ := wait446(t, a, nil) // valeur du launcher, relevée maintenant
	if c == nil || c.Title != "LAUNCHER" {
		t.Fatalf("carte initiale = %+v", c)
	}
	if c, _ = wait446(t, a, panel446("PANNEAU-ANCIEN", time.Now().Add(-2*time.Minute))); c.Title != "LAUNCHER" {
		t.Errorf("carte = %q : un panneau plus ancien que la valeur du launcher a été retenu", c.Title)
	}
	if c, _ = wait446(t, a, panel446("PANNEAU-RECENT", time.Now().Add(30*time.Second))); c.Title != "PANNEAU-RECENT" {
		t.Errorf("carte = %q : un panneau plus récent doit être repris", c.Title)
	}
}

// Le fichier du panneau retenu est partagé par les instances du compte (la seconde n'a pas à relire l'instantané) et n'ouvre aucun appel GitHub.
func TestP5446PanneauRepartiEntreInstancesDuCompte(t *testing.T) {
	a, calls, _ := setup446(t)
	b := second446(a)
	wait446(t, a, panel446("PANNEAU-PARTAGE", time.Now()))
	c, _ := wait446(t, b, nil)
	if c == nil || c.Title != "PANNEAU-PARTAGE" {
		t.Errorf("seconde instance : %+v, attendu la valeur retenue par la première", c)
	}
	if n := quiet446(calls); n != 0 {
		t.Errorf("%d appel(s) GitHub", n)
	}
}

// ── ⟳ (#448) via la source partagée ────────────────────────────────────────────────────────────────────────────────────────────────────────────────

// msForce relit MAINTENANT (la fraîcheur est ignorée) et la valeur va dans la source partagée : l'autre instance du compte la voit sans lire.
func TestMsForce446ValeurPartagee(t *testing.T) {
	a, calls, set := setup446(t)
	b := second446(a)
	wait446(t, a, nil)
	set(func() (core.MsState, error) {
		return core.MsState{Kind: core.MsWorking, MsRow: core.MsRow{Title: "APRES-FORCE", Open: 1}, At: time.Now(), By: "launcher"}, nil
	})
	before := calls.Load()
	if at, err := a.msForce(context.Background(), "d/cat/p", orig446); err != nil || at.IsZero() {
		t.Fatalf("msForce = %v, %v", at, err)
	}
	if calls.Load() != before+1 {
		t.Errorf("msForce : %d appel(s), attendu 1 (le cache de 5 min est ignoré)", calls.Load()-before)
	}
	c, _ := wait446(t, b, nil)
	if c == nil || c.Title != "APRES-FORCE" {
		t.Errorf("autre instance du compte = %+v, attendu la valeur du ⟳", c)
	}
	if n := quiet446(calls); n != before+1 {
		t.Errorf("%d appel(s) au total, l'autre instance ne doit pas relire", n)
	}
}

// Délai imposé par GitHub : un relevé forcé par une instance bloque les autres instances du compte, qui n'appellent pas GitHub avant l'heure.
func TestMsForce446DelaiGithubCommunAuxInstances(t *testing.T) {
	a, calls, set := setup446(t)
	b := second446(a)
	wait446(t, a, nil)
	until := time.Now().Add(time.Hour)
	set(func() (core.MsState, error) { return core.MsState{}, &core.GhRateLimitError{Until: until} })
	_, err := a.msForce(context.Background(), "d/cat/p", orig446)
	var rl *core.GhRateLimitError
	if !errors.As(err, &rl) || !rl.Until.Equal(until) {
		t.Fatalf("erreur = %v, attendu le délai GitHub", err)
	}
	n := calls.Load()
	if _, err := b.msForce(context.Background(), "d/cat/p", orig446); !errors.As(err, &rl) {
		t.Errorf("seconde instance : %v, attendu le même délai", err)
	}
	if calls.Load() != n {
		t.Errorf("appel GitHub pendant le délai imposé (%d → %d)", n, calls.Load())
	}
}

// Échec d'un ⟳ : la dernière valeur reste affichée (avec son âge), jamais remplacée par une erreur sur la carte déjà connue.
func TestMsForce446EchecGardeLaDerniereValeur(t *testing.T) {
	a, _, set := setup446(t)
	wait446(t, a, nil)
	set(func() (core.MsState, error) { return core.MsState{}, errors.New("réseau coupé") })
	if _, err := a.msForce(context.Background(), "d/cat/p", orig446); err == nil {
		t.Fatal("échec rendu sans erreur")
	}
	a.msShared(repoO446, repoR446, ms281PAT).mu.Lock()
	have, title := a.msShared(repoO446, repoR446, ms281PAT).have, a.msShared(repoO446, repoR446, ms281PAT).st.Title
	a.msShared(repoO446, repoR446, ms281PAT).mu.Unlock()
	if !have || title != "LAUNCHER" {
		t.Errorf("valeur gardée : have=%v title=%q", have, title)
	}
}

// Mode serveur : le launcher n'écrit RIEN dans le fichier partagé du .claude de l'utilisateur.
func TestShared446ModeServeurNEcritPasDeFichier(t *testing.T) {
	a, _, _ := setup446(t)
	cfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	wait446(t, a, nil)
	if _, err := os.Stat(core.MsRawPath(repoO446, repoR446)); err == nil {
		t.Errorf("fichier %s écrit en mode serveur : la valeur doit rester en mémoire", core.MsRawPath(repoO446, repoR446))
	}
}

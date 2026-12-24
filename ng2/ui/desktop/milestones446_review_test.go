package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// #446 (correctifs mineurs de la review LOT-4) — non-régression. Ordre : _work/tasks/fix-lot4-mineurs.md.

// poste446 : le compte de l'espace de test (github-7) est AUSSI l'identité du poste : le fichier partagé du dépôt est lisible et inscriptible (mode poste).
func poste446(t *testing.T) {
	t.Helper()
	core.ResetStationForTest()
	t.Cleanup(core.ResetStationForTest)
	t.Setenv("CL_ROOT_BASE", t.TempDir())
	t.Setenv(core.IdentityVar, "github-7")
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
}

// 1. ⟳ (msForce) respecte le `.err` DATÉ d'un autre processus : un délai GitHub futur interdit tout appel ; un `.err` ordinaire (recul de 5 min) ne bloque pas un ⟳.
func TestReview446MsForceRespecteLeErrDUnAutreProcessus(t *testing.T) {
	poste446(t)
	a, calls, _ := setup446(t)
	until := time.Now().Add(time.Hour)
	core.WriteMsRawErr(repoO446, repoR446, "quota", until)
	_, err := a.msForce(context.Background(), "d/cat/p", orig446)
	var rl *core.GhRateLimitError
	if !errors.As(err, &rl) && (err == nil || !strings.Contains(err.Error(), "quota")) {
		t.Fatalf("⟳ pendant un délai GitHub écrit par un autre processus : err = %v, attendu le délai", err)
	}
	if n := calls.Load(); n != 0 {
		t.Errorf("%d appel(s) GitHub avant l'échéance du .err d'un autre processus", n)
	}
	// `.err` sans date future (recul commun de 5 min) : le ⟳ le passe
	core.WriteMsRawErr(repoO446, repoR446, "réseau", time.Time{})
	if _, err := a.msForce(context.Background(), "d/cat/p", orig446); err != nil {
		t.Errorf("⟳ après un .err ordinaire : %v, attendu une relecture", err)
	}
	if n := calls.Load(); n != 1 {
		t.Errorf("%d appel(s), attendu 1 (le ⟳ ignore le recul)", n)
	}
}

// 2. Une lecture REST LENTE ne remplace pas un fichier du panneau plus récent arrivé pendant son vol (le plus récent gagne).
func TestReview446RestLentNeRemplacePasUnPanneauPlusRecent(t *testing.T) {
	a, _, _ := setup446(t)
	started, release := make(chan struct{}, 1), make(chan struct{})
	t0 := time.Now()
	old := swapMsGetter(func(ctx context.Context, token, owner, repo string) (core.MsState, error) {
		started <- struct{}{}
		<-release
		return core.MsState{Kind: core.MsWorking, MsRow: core.MsRow{Title: "REST-LENT", Open: 1}, At: t0, By: "launcher"}, nil
	})
	defer swapMsGetter(old)
	a.milestonesForSnap("d/cat/p", orig446, "v7.0.0", nil) // lance la lecture, qui reste en vol
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("la lecture REST n'a pas démarré")
	}
	c, _, _ := a.milestonesForSnap("d/cat/p", orig446, "v7.0.0", panel446("PANNEAU-RECENT", t0.Add(2*time.Second)))
	if c == nil || c.Title != "PANNEAU-RECENT" {
		t.Fatalf("carte pendant le vol = %+v, attendu le panneau", c)
	}
	close(release)
	sm := a.msShared(repoO446, repoR446, ms281PAT)
	for i := 0; i < 300; i++ {
		sm.mu.Lock()
		l := sm.loading
		sm.mu.Unlock()
		if !l {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	c, _, _ = a.milestonesForSnap("d/cat/p", orig446, "v7.0.0", nil)
	if c == nil || c.Title != "PANNEAU-RECENT" {
		t.Errorf("carte après la lecture lente = %+v : elle a écrasé le fichier du panneau plus récent", c)
	}
}

// 3. Rotation / révocation du jeton : l'entrée de l'ancien jeton (même compte, même dépôt) est PURGÉE ; seule la nouvelle est servie ; l'entrée d'un autre compte reste.
func TestReview446RotationDeJetonPurgeLAncienneEntree(t *testing.T) {
	a, _, _ := setup446(t)
	b := autre446(t) // autre compte, jeton ms281PAT, même dépôt
	old := swapMsGetter(func(ctx context.Context, token, owner, repo string) (core.MsState, error) {
		return core.MsState{Kind: core.MsWorking, MsRow: core.MsRow{Title: "TOKEN:" + token, Open: 1}, At: time.Now(), By: "launcher"}, nil
	})
	defer swapMsGetter(old)
	if c, _ := wait446(t, a, nil); c == nil || c.Title != "TOKEN:"+ms281PAT {
		t.Fatalf("carte initiale = %+v", c)
	}
	wait446(t, b, nil)
	keyOld, keyB := a.msShareKey(repoO446, repoR446, ms281PAT), b.msShareKey(repoO446, repoR446, ms281PAT)
	if _, ok := sharedMsStore.Load(keyOld); !ok {
		t.Fatal("entrée du compte A absente avant la rotation")
	}
	const rotated = "ghp_ROTATED0123456789ABCDEFGHIJKLMNOPQR"
	if err := core.VaultWriteForTest(a.sp.VaultDir(), filepath.Join(a.sp.VaultDir(), "_github", "token"), []byte(rotated+"\n")); err != nil {
		t.Fatal(err)
	}
	c, _ := wait446(t, a, nil)
	if c == nil || c.Title != "TOKEN:"+rotated {
		t.Errorf("carte après rotation = %+v, attendu celle du nouveau jeton seul", c)
	}
	if _, ok := sharedMsStore.Load(keyOld); ok {
		t.Error("l'entrée de l'ancien jeton (révoqué) est restée en mémoire")
	}
	if _, ok := sharedMsStore.Load(a.msShareKey(repoO446, repoR446, rotated)); !ok {
		t.Error("entrée du nouveau jeton absente")
	}
	if _, ok := sharedMsStore.Load(keyB); !ok {
		t.Error("la purge a emporté l'entrée d'un AUTRE compte (même jeton, même dépôt)")
	}
}

// 6. Mode poste : le fichier partagé n'est lu que s'il est ORDINAIRE et ≤ 1 Mio (lien symbolique et fichier trop gros non lus) ; un fichier valide, lui, est repris.
func TestReview446PosteLecturePrudenteDuFichierPartage(t *testing.T) {
	poste446(t)
	write := func(b []byte) string {
		p := core.MsRawPath(repoO446, repoR446)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.Remove(p)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	a, calls, _ := setup446(t)
	write(panel446("FICHIER-VALIDE", time.Now()))
	if c, _ := wait446(t, a, nil); c == nil || c.Title != "FICHIER-VALIDE" {
		t.Fatalf("fichier partagé valide non repris : %+v", c)
	}
	if n := quiet446(calls); n != 0 {
		t.Errorf("%d appel(s) alors que le fichier partagé est frais", n)
	}
	for name, mk := range map[string]func(){
		"lien symbolique": func() {
			real := filepath.Join(t.TempDir(), "cible.json")
			_ = os.WriteFile(real, panel446("VIA-LIEN", time.Now()), 0o644)
			p := core.MsRawPath(repoO446, repoR446)
			_ = os.Remove(p)
			if err := os.Symlink(real, p); err != nil {
				t.Skip("liens symboliques indisponibles")
			}
		},
		"trop gros (> 1 Mio)": func() { write(append(panel446("TROP-GROS", time.Now()), []byte(strings.Repeat(" ", 1<<20))...)) },
	} {
		t.Run(name, func(t *testing.T) {
			sharedMsStore.Range(func(k, _ any) bool { sharedMsStore.Delete(k); return true }) // état neuf
			var n atomic.Int32
			old := swapMsGetter(func(ctx context.Context, token, owner, repo string) (core.MsState, error) {
				n.Add(1)
				return core.MsState{Kind: core.MsWorking, MsRow: core.MsRow{Title: "LAUNCHER", Open: 1}, At: time.Now(), By: "launcher"}, nil
			})
			defer swapMsGetter(old)
			mk()
			c, msg := wait446(t, a, nil)
			if msg != "" || c == nil || c.Title != "LAUNCHER" {
				t.Errorf("carte = %+v (%q) : le fichier irrégulier a été lu", c, msg)
			}
			if n.Load() != 1 {
				t.Errorf("%d lecture(s) du launcher, attendu 1", n.Load())
			}
		})
	}
}

// 5. Démarrage poste : la carte Milestone est préchargée de la source partagée, sinon du repli milestones-v2.json (jamais « lecture en cours » d'entrée de jeu).
func gh446(t *testing.T, p string) {
	t.Helper()
	cfg := "[remote \"origin\"]\n\turl = https://github.com/o/r.git\n"
	if err := os.MkdirAll(filepath.Join(p, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, ".git", "config"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReview446PrechargementAuDemarrageDepuisLeFichierPartage(t *testing.T) {
	ps := sandbox(t, "", "alpha")
	gh446(t, ps[0])
	if err := os.MkdirAll(core.MsRawDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(core.MsRawPath(repoO446, repoR446), panel446("PARTAGE-AU-DEMARRAGE", time.Now()), 0o644); err != nil {
		t.Fatal(err)
	}
	var r recorder
	a := newApp(t, r.emit)
	a.mu.Lock()
	st, ok := a.milestones[ps[0]]
	a.mu.Unlock()
	if !ok || st.Title != "PARTAGE-AU-DEMARRAGE" {
		t.Errorf("milestones du projet au démarrage = %v %+v, attendu la valeur du fichier partagé", ok, st.MsRow)
	}
}

func TestReview446PrechargementAuDemarrageDepuisLeRepliV2(t *testing.T) {
	ps := sandbox(t, "", "alpha")
	gh446(t, ps[0])
	old := map[string]core.MsState{ps[0]: {Kind: core.MsWorking, MsRow: core.MsRow{Title: "REPLI-V2", Open: 1, Closed: 2}, At: time.Now().Add(-time.Hour)}}
	b, _ := json.Marshal(old)
	if err := os.MkdirAll(filepath.Dir(core.MsCachePath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(core.MsCachePath(), b, 0o644); err != nil {
		t.Fatal(err)
	}
	var r recorder
	a := newApp(t, r.emit)
	a.mu.Lock()
	st, ok := a.milestones[ps[0]]
	a.mu.Unlock()
	if !ok || st.Title != "REPLI-V2" {
		t.Errorf("milestones du projet au démarrage = %v %+v, attendu la valeur du repli milestones-v2.json", ok, st.MsRow)
	}
}

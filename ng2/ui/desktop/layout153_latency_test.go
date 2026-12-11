package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// fakeTeamProject : projet factice ouvert avec leader + 3 teammates et sa team ; leaderW rend la largeur du leader (%).
func fakeTeamProject(t *testing.T) (f fakeProj, leaderW func() float64) {
	t.Helper()
	f = openFakeProject(t)
	win := "=" + hostSession(f.path) + ":"
	for i := 0; i < 3; i++ {
		f.tmux("split-window", "-d", "-t", win, "sh -c 'echo teammate; exec cat'")
	}
	ids := strings.Fields(f.tmux("list-panes", "-t", win, "-F", "#{pane_id}"))
	leader := ids[0]
	members := []core.TeamMember{{Name: "team-lead", Cwd: core.ClaudePath(f.path)}}
	for _, id := range ids[1:] {
		members = append(members, core.TeamMember{Name: "agent-" + id[1:], PaneID: id})
	}
	d := core.ClaudeDir() + "/teams/t1"
	_ = os.MkdirAll(d, 0o755)
	b, _ := json.Marshal(core.TeamConfig{Members: members})
	_ = os.WriteFile(d+"/config.json", b, 0o644)
	leaderW = func() float64 {
		l := f.a.term(f.path).lastLayout()
		if l == nil || l.Cols == 0 {
			return 0
		}
		for _, p := range l.Panes {
			if p.ID == leader {
				return float64(p.W) * 100 / float64(l.Cols)
			}
		}
		return 0
	}
	return f, leaderW
}

// waitFloor : durée minimale de toute attente par condition (#270). Un événement asynchrone (écriture abandonnée, détachement, rendu)
// peut tarder bien au-delà de quelques secondes sur un runner Windows chargé ; l'attente se termine dès que la condition est vraie,
// donc la durée n'allonge que l'échec. Les tests qui vérifient qu'un événement N'ARRIVE PAS n'utilisent pas ces attentes.
const waitFloor = 30 * time.Second

func waitUntil(t *testing.T, what string, d time.Duration, ok func() bool) {
	t.Helper()
	d = max(d, waitFloor)
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if ok() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%s : non atteint en %v", what, d)
}

func isLeftOf(leaderW func() float64) func() bool {
	return func() bool { w := leaderW(); return w > 30 && w < 60 }
}

// Une seule photo de la configuration par mise en page : la signature fixée est celle de l'organisation réellement
// appliquée, même si la demande change entre le calcul de la signature et celui du plan.
func TestRelayoutUsesOneConfigSnapshot(t *testing.T) {
	f, leaderW := fakeTeamProject(t)
	waitUntil(t, "top initial", 20*time.Second, func() bool { return leaderW() > 90 })
	settle(t)
	base := filepath.Base(f.path)
	relayoutMid.Set(func() { f.a.setLayoutOverride(base, "top") }) // la demande change entre la signature et le plan
	defer func() { relayoutMid.Set(nil) }()
	f.a.setLayoutOverride(base, "left")
	f.a.term(f.path).relayoutNow()
	relayoutMid.Set(nil)
	sig := f.a.term(f.path).watch.layoutSig
	left := isLeftOf(leaderW)()
	if left != strings.HasPrefix(sig, "left") {
		t.Errorf("signature %q incohérente avec la mise en page appliquée (leader à %.0f %%)", sig, leaderW())
	}
}

// fastTicks : tour lent du surveillant à 150 ms au lieu d'1 s pour la durée du test (aucune attente de secondes).
func fastTicks(t *testing.T) {
	t.Helper()
	old := tickEvery.Swap(int64(150 * time.Millisecond))
	t.Cleanup(func() { tickEvery.Store(old) })
}

// settleTicks : attend que n tours lents de plus soient terminés (attente sur évènement, échéance 20 s).
// Les compteurs tickDone/tickBegun sont GLOBAUX (tous les surveillants du processus) : « n tours quelque part », pas
// « n tours de ce projet » — valable tant qu'un test n'ouvre qu'un projet. Un tour déjà en cours à l'appel compte
// pour 1 : settle(t) garantit au moins un tour complet démarré après l'appel.
func settleTicks(t *testing.T, n int64) {
	t.Helper()
	target := tickDone.Load() + n
	end := time.Now().Add(20 * time.Second)
	for tickDone.Load() < target {
		if time.Now().After(end) {
			t.Fatalf("surveillant : %d tour(s) lent(s) non terminé(s) en 20 s", n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// settle : le surveillant est au repos — deux tours lents complets sans changement.
func settle(t *testing.T) { t.Helper(); settleTicks(t, 2) }

// waitTicksStarted : un tour lent est démarré (le tour lent suivant le démarrage d'une bascule lit déjà la config).
func waitTicksStarted(t *testing.T) {
	t.Helper()
	target := tickBegun.Load() + 1
	end := time.Now().Add(20 * time.Second)
	for tickBegun.Load() < target {
		if time.Now().After(end) {
			t.Fatal("surveillant : aucun nouveau tour lent démarré en 20 s")
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond) // le tour a lu sa configuration
}

// settleSlow : repos du surveillant alors qu'un tour lent simulé (d) est en cours : le tour en cours finit, puis deux
// tours rapides complets ; le ralentissement est rétabli ensuite.
func settleSlow(t *testing.T, d time.Duration) {
	t.Helper()
	tickSlow.Store(0)
	settle(t)
	tickSlow.Store(int64(d))
}

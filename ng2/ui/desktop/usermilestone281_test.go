package desktop

// LOT-3.3 (#281) J3 — carte Milestone d'un projet d'utilisateur (contracts/user-backends.md §8 « Milestones ») : dépôt github.com lu de l'origine,
// jeton du mode choisi (pat | oauth, pas de repli), lecture en arrière-plan, erreurs nommées sans fuite du jeton, erreur non rejouée aussitôt.

import (
	"context"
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

const (
	ms281PAT   = "ghp_MSPATCANARY0123456789abc"
	ms281OAuth = "gho_MSOAUTHCANARY0123456789a"
)

type ms281Call struct{ token, owner, repo string }

// ms281Setup : espace d'utilisateur isolé, lecteur REST factice (appels enregistrés).
func ms281Setup(t *testing.T, mode string, withPAT, withOAuth bool, res func() (core.MsState, error)) (*userSpace, *[]ms281Call, *sync.Mutex) {
	t.Helper()
	unixOnly(t) // coffre 0600 : mode serveur utilisateur, pas sous Windows
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	t.Setenv("CL_CACHE_DIR", t.TempDir())
	sp, err := core.NewIdentity("github-7")
	if err != nil {
		t.Fatal(err)
	}
	if err := sp.Ensure(); err != nil {
		t.Fatal(err)
	}
	if mode != "" {
		if err := sp.SaveSettings(core.UserSettings{GithubToken: mode}); err != nil {
			t.Fatal(err)
		}
	}
	if withPAT {
		d := filepath.Join(sp.VaultDir(), "_github")
		_ = os.MkdirAll(d, 0o700)
		if err := core.VaultWriteForTest(sp.VaultDir(), filepath.Join(d, "token"), []byte(ms281PAT+"\n")); err != nil {
			t.Fatal(err)
		}
	}
	u := &userSpace{sp: sp, login: "alice"}
	if withOAuth {
		u.ghOAuth.Offer(ms281OAuth, time.Now())
	}
	var mu sync.Mutex
	var calls []ms281Call
	old := swapMsGetter(func(ctx context.Context, token, owner, repo string) (core.MsState, error) {
		mu.Lock()
		calls = append(calls, ms281Call{token, owner, repo})
		mu.Unlock()
		return res()
	})
	t.Cleanup(func() { swapMsGetter(old) })
	return u, &calls, &mu
}

func ms281OK() (core.MsState, error) {
	return core.MsState{Kind: core.MsWorking, MsRow: core.MsRow{Title: "v7.1.0", Open: 2, Closed: 6}, At: time.Now()}, nil
}

// ms281Wait : relance milestonesFor jusqu'à ce que la lecture de fond ait abouti (carte ou message définitif).
func ms281Wait(t *testing.T, u *userSpace, id, origin string) (*MsCard, string) {
	t.Helper()
	for i := 0; i < 200; i++ {
		card, _, msg := u.milestonesFor(id, origin, "v7.0.0")
		if card != nil || (msg != "" && !strings.Contains(msg, "en cours")) {
			return card, msg
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("la lecture des milestones n'a pas abouti")
	return nil, ""
}

// Dépôt hors github.com ou origine absente : aucune carte ni message, aucun appel.
func TestUserMilestones281NotGithubNoCall(t *testing.T) {
	u, calls, mu := ms281Setup(t, "", true, false, ms281OK)
	for _, o := range []string{"", "https://gitlab.com/o/r", "git@example.org:o/r.git", "/srv/git/r"} {
		card, spans, msg := u.milestonesFor("cat/p", o, "v1")
		if card != nil || spans != nil || msg != "" {
			t.Errorf("origine %q : %v %v %q, attendu rien", o, card, spans, msg)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(*calls) != 0 {
		t.Errorf("appels REST pour un dépôt hors github.com : %v", *calls)
	}
}

// Mode pat : le PAT sert ; l'origine avec userinfo n'en divulgue rien ; la carte vient après la lecture de fond (« lecture en cours » d'abord).
func TestUserMilestones281PatMode(t *testing.T) {
	u, calls, mu := ms281Setup(t, core.GithubTokenPAT, true, true, ms281OK)
	origin := "https://x-access-token:SECRETINURL@github.com/CCoupel/Claude-Launcher.git"
	card, msg := ms281Wait(t, u, "cat/p", origin)
	if card == nil || msg != "" {
		t.Fatalf("carte absente : %q", msg)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(*calls) != 1 || (*calls)[0] != (ms281Call{ms281PAT, "CCoupel", "Claude-Launcher"}) {
		t.Errorf("appel = %+v, attendu PAT + CCoupel/Claude-Launcher (jamais le jeton de la connexion, userinfo ignoré)", *calls)
	}
}

// Mode oauth : le jeton de la connexion sert, jamais le PAT.
func TestUserMilestones281OAuthMode(t *testing.T) {
	u, calls, mu := ms281Setup(t, core.GithubTokenOAuth, true, true, ms281OK)
	if card, msg := ms281Wait(t, u, "cat/p", "https://github.com/o/r"); card == nil {
		t.Fatalf("carte absente : %q", msg)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(*calls) != 1 || (*calls)[0].token != ms281OAuth {
		t.Errorf("appel = %+v, attendu le jeton de la connexion", *calls)
	}
}

// Sans jeton (aucun, ou mode oauth sans jeton de la connexion — pas de repli sur le PAT) : message nommé, aucun appel.
func TestUserMilestones281NoToken(t *testing.T) {
	for name, c := range map[string]struct {
		mode             string
		withPAT, withOAu bool
	}{
		"aucun jeton":        {core.GithubTokenPAT, false, false},
		"oauth sans jeton":   {core.GithubTokenOAuth, true, false},
		"pat, oauth présent": {core.GithubTokenPAT, false, true},
	} {
		u, calls, mu := ms281Setup(t, c.mode, c.withPAT, c.withOAu, ms281OK)
		card, _, msg := u.milestonesFor("cat/p", "https://github.com/o/r", "v1")
		if card != nil || msg != "milestones : jeton GitHub absent" {
			t.Errorf("%s : carte %v message %q, attendu « milestones : jeton GitHub absent »", name, card, msg)
		}
		mu.Lock()
		if len(*calls) != 0 {
			t.Errorf("%s : appel REST sans jeton : %v", name, *calls)
		}
		mu.Unlock()
	}
}

// Erreur : message nommé, jamais la valeur du jeton ; l'erreur n'est pas rejouée aussitôt (30 s).
func TestUserMilestones281ErrorNamedScrubbedNotRetried(t *testing.T) {
	u, calls, mu := ms281Setup(t, core.GithubTokenPAT, true, false, func() (core.MsState, error) {
		return core.MsState{}, errors.New("échec avec " + ms281PAT + " dans le message")
	})
	_, msg := ms281Wait(t, u, "cat/p", "https://github.com/o/r")
	if msg == "" || strings.Contains(msg, "MSPATCANARY") {
		t.Errorf("message = %q : vide ou divulgue le jeton", msg)
	}
	for i := 0; i < 5; i++ {
		u.milestonesFor("cat/p", "https://github.com/o/r", "v1")
	}
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(*calls) != 1 {
		t.Errorf("%d appels après une erreur, attendu 1 (pas de rejeu immédiat)", len(*calls))
	}
}

// Le libellé de l'erreur « jeton refusé » du contrat arrive tel quel à l'interface.
func TestUserMilestones281RefusedMessage(t *testing.T) {
	u, _, _ := ms281Setup(t, core.GithubTokenPAT, true, false, func() (core.MsState, error) { return core.MsState{}, core.ErrMsRefused })
	if _, msg := ms281Wait(t, u, "cat/p", "https://github.com/o/r"); msg != "milestones : jeton refusé par GitHub" {
		t.Errorf("message = %q", msg)
	}
}

// Une seule lecture à la fois par projet, et le cache sert les appels suivants (rafraîchissement toutes les 5 min).
func TestUserMilestones281CachedPerProject(t *testing.T) {
	var n atomic.Int32
	u, _, _ := ms281Setup(t, core.GithubTokenPAT, true, false, func() (core.MsState, error) {
		n.Add(1)
		time.Sleep(30 * time.Millisecond)
		return ms281OK()
	})
	for i := 0; i < 20; i++ {
		u.milestonesFor("cat/p", "https://github.com/o/r", "v1")
	}
	ms281Wait(t, u, "cat/p", "https://github.com/o/r")
	for i := 0; i < 20; i++ {
		u.milestonesFor("cat/p", "https://github.com/o/r", "v1")
	}
	if n.Load() != 1 {
		t.Errorf("%d lectures REST, attendu 1 (cache par projet)", n.Load())
	}
	// un autre projet du MÊME dépôt : même source partagée (#446), aucune lecture de plus
	ms281Wait(t, u, "cat/q", "https://github.com/o/r")
	if n.Load() != 1 {
		t.Errorf("%d lectures après un second projet du même dépôt, attendu 1 (source partagée)", n.Load())
	}
	// un autre dépôt : sa propre lecture
	ms281Wait(t, u, "cat/q", "https://github.com/o/autre")
	if n.Load() != 2 {
		t.Errorf("%d lectures après un autre dépôt, attendu 2", n.Load())
	}
}

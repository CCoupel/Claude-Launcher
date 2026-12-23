package desktop

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"claude-launcher-ng2/core"
)

// Milestones d'un projet d'utilisateur (#281, jalon J3) : lues par l'API REST de GitHub avec le jeton de l'utilisateur, en arrière-plan, gardées par projet.

type userMsEntry struct {
	st      core.MsState
	err     error
	at      time.Time
	okAt    time.Time // dernière lecture RÉUSSIE (la valeur st date de là), #448
	until   time.Time // délai imposé par GitHub (quota) : aucun appel avant, #448
	loading bool
}

var userMsErrTTL = 30 * time.Second // une erreur n'est pas rejouée avant

// msGetterFn : lecteur REST des milestones ; remplaçable par les tests (accès atomique : lu par des goroutines de fond).
type msGetterFn func(ctx context.Context, token, owner, repo string) (core.MsState, error)

var userMsGetterV atomic.Pointer[msGetterFn]

func init() { swapMsGetter(core.ReadUserMilestones) }

// swapMsGetter : installe f et rend l'ancien.
func swapMsGetter(f msGetterFn) msGetterFn {
	if old := userMsGetterV.Swap(&f); old != nil {
		return *old
	}
	return nil
}

type userMsCache struct {
	mu sync.Mutex
	m  map[string]*userMsEntry
}

// milestonesFor : carte Milestone du projet id d'après l'origine lue dans le conteneur ; (nil, nil, "") si le dépôt n'est pas sur github.com. Jamais
// d'attente : une lecture périodique part en tâche de fond et la carte est renvoyée à sa fin (kickCard).
func (u *userSpace) milestonesFor(id, origin, verLocal string) (*MsCard, []Span, string) {
	owner, repo, ok := core.ParseGithubRepo(origin)
	if !ok {
		return nil, nil, ""
	}
	token, _, err := u.sp.ResolveGithubToken(&u.ghOAuth)
	if err != nil {
		return nil, nil, core.ScrubMessage(err.Error())
	}
	if token == "" {
		return nil, nil, core.ErrMsNoToken.Error()
	}
	key := msKeyOf(id, owner, repo, token)
	c := &u.msCache
	c.mu.Lock()
	if c.m == nil {
		c.m = map[string]*userMsEntry{}
	}
	for k := range c.m { // anciens jetons de ce projet : oubliés
		if strings.HasPrefix(k, id+"|") && k != key {
			delete(c.m, k)
		}
	}
	e := c.m[key]
	if e == nil {
		e = &userMsEntry{}
		c.m[key] = e
	}
	ttl := core.MsRefresh
	if e.err != nil {
		ttl = userMsErrTTL
	}
	if !e.loading && (e.at.IsZero() || time.Since(e.at) > ttl) && !time.Now().Before(e.until) {
		e.loading = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			st, rerr := (*userMsGetterV.Load())(ctx, token, owner, repo)
			c.mu.Lock()
			e.err, e.at, e.loading = rerr, time.Now(), false
			var rl *core.GhRateLimitError
			if errors.As(rerr, &rl) {
				e.until = rl.Until
			}
			if rerr == nil { // un échec garde la dernière valeur lue (#448)
				e.st, e.okAt, e.until = st, e.at, time.Time{}
			}
			c.mu.Unlock()
			u.kickCard()
		}()
	}
	st, rerr, at := e.st, e.err, e.at
	c.mu.Unlock()
	switch {
	case at.IsZero():
		return nil, nil, "milestones : lecture en cours…"
	case rerr != nil:
		return nil, nil, core.ScrubMessage(rerr.Error())
	}
	return msCard(st), releaseSpans(st, verLocal), ""
}

// msKeyOf : clé du cache — projet, dépôt et empreinte du jeton (un autre jeton ou un autre mode ne reprend jamais un état lu avec l'ancien).
func msKeyOf(id, owner, repo, token string) string {
	sum := sha256.Sum256([]byte(token))
	return id + "|" + owner + "/" + repo + "|" + hex.EncodeToString(sum[:4])
}

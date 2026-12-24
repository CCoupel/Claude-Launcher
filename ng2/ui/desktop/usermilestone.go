package desktop

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"claude-launcher-ng2/core"
)

// Milestones d'un projet d'utilisateur (#281, jalon J3) : lues par l'API REST de GitHub avec le jeton de l'utilisateur, en arrière-plan, gardées par projet.

// sharedMs : l'état des milestones d'un dépôt pour UN compte (clé : espace du compte + dépôt + empreinte du jeton GitHub), PARTAGÉ par les instances de ce compte et par ses projets du même
// dépôt (#446) : une seule lecture en vol, valeur et recul communs. Mode poste : fichier partagé du dépôt (core.MsRawPath) ; mode serveur : mémoire seule, plus le fichier du
// panneau repris par l'instantané du compagnon (P5). Rien ne passe d'un compte à un autre : la clé porte l'espace et l'empreinte du jeton.
type sharedMs struct {
	mu      sync.Mutex
	st      core.MsState
	have    bool      // st vaut quelque chose (une lecture ou une reprise a abouti)
	okAt    time.Time // date de la donnée retenue (relevé du launcher, ou fichier du panneau repris)
	err     error     // dernier échec de relevé
	at      time.Time // dernière tentative ou reprise
	until   time.Time // délai imposé par GitHub (quota) : aucun appel avant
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

var sharedMsStore sync.Map // clé → *sharedMs

// msShareKey : clé du partage — espace du compte (ou clé du compte admin), dépôt, empreinte du jeton : un autre jeton ou un autre compte ne reprend jamais un état lu avec l'ancien.
func (u *userSpace) msShareKey(owner, repo, token string) string {
	return owner + "/" + repo + "|" + u.usageKey(token)
}

func (u *userSpace) msShared(owner, repo, token string) *sharedMs {
	key := u.msShareKey(owner, repo, token)
	if v, ok := sharedMsStore.Load(key); ok {
		return v.(*sharedMs)
	}
	// nouvelle empreinte (jeton roté ou révoqué) : les entrées du même compte et dépôt avec une autre empreinte sont purgées
	prefix := owner + "/" + repo + "|"
	suffix := "@" + u.usageScope()
	sharedMsStore.Range(func(k, _ any) bool {
		if ks := k.(string); ks != key && strings.HasPrefix(ks, prefix) && strings.HasSuffix(ks, suffix) {
			sharedMsStore.Delete(k)
		}
		return true
	})
	v, _ := sharedMsStore.LoadOrStore(key, &sharedMs{})
	return v.(*sharedMs)
}

// msPoste : le fichier partagé du dépôt est lisible et inscriptible par ce launcher (identité du poste, hors cluster) ; sinon mémoire seule.
func (u *userSpace) msPoste() bool {
	_, ok := u.hostFiles()
	return ok
}

// adopt : la donnée st lue à at est retenue si elle est plus récente que celle déjà là ; rend vrai si retenue. sm.mu tenu.
func (sm *sharedMs) adopt(st core.MsState, at time.Time) bool {
	if sm.have && !at.After(sm.okAt) {
		return false
	}
	sm.st, sm.have, sm.okAt, sm.err = st, true, at, nil
	if at.After(sm.at) {
		sm.at = at
	}
	return true
}

// intake : reprend une donnée brute PRODUITE PAR UN AUTRE (fichier du panneau par l'instantané du compagnon en mode serveur, fichier partagé en mode poste) : valide (schéma, dépôt, bornes), fraîche
// (moins de core.MsRawFresh) et plus récente que la valeur retenue ; sinon ignorée, sans erreur. sm.mu tenu.
func (sm *sharedMs) intake(raw []byte, owner, repo string, now time.Time) {
	d, err := core.ParseMsRaw(raw, owner, repo)
	if err != nil {
		return
	}
	sm.intakeRaw(d, now)
}

// intakeRaw : intake d'une donnée déjà validée. sm.mu tenu.
func (sm *sharedMs) intakeRaw(d core.RawMsData, now time.Time) {
	at := d.FetchedTime()
	if at.After(now.Add(time.Minute)) || now.Sub(at) >= core.MsRawFresh {
		return
	}
	sm.adopt(core.MsStateFromRaw(d), at)
}

// msStore : la lecture réussie (st) est retenue ; en mode poste, son brut est écrit dans le fichier partagé. sm.mu NON tenu.
func (u *userSpace) msStore(sm *sharedMs, owner, repo string, st core.MsState, rerr error) {
	now := time.Now()
	sm.mu.Lock()
	sm.at, sm.loading = now, false
	var rl *core.GhRateLimitError
	if errors.As(rerr, &rl) {
		sm.until = rl.Until
	}
	if rerr != nil {
		sm.err = rerr // la dernière valeur (st) reste affichable avec son heure (okAt)
		until := sm.until
		sm.mu.Unlock()
		if u.msPoste() {
			core.WriteMsRawErr(owner, repo, rerr.Error(), until)
		}
		return
	}
	at := now
	if !st.At.IsZero() {
		at = st.At
	}
	sm.until, sm.err = time.Time{}, nil
	sm.adopt(st, at) // le plus récent gagne : une lecture lente ne remplace pas un fichier du panneau plus récent
	sm.mu.Unlock()
	if st.Raw != nil && u.msPoste() {
		_, _ = core.WriteMsRaw(*st.Raw)
	}
}

// milestonesFor : carte Milestone du projet id d'après l'origine lue dans le conteneur ; (nil, nil, "") si le dépôt n'est pas sur github.com. Jamais d'attente : une lecture périodique part
// en tâche de fond et la carte est renvoyée à sa fin (kickCard).
func (u *userSpace) milestonesFor(id, origin, verLocal string) (*MsCard, []Span, string) {
	return u.milestonesForSnap(id, origin, verLocal, nil)
}

// milestonesForSnap : milestonesFor, avec le contenu brut du fichier du panneau lu par l'instantané du compagnon (P5 ; nil : aucun).
func (u *userSpace) milestonesForSnap(id, origin, verLocal string, panel []byte) (*MsCard, []Span, string) {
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
	sm := u.msShared(owner, repo, token)
	now := time.Now()
	poste := u.msPoste()
	var fileRaw *core.RawMsData
	if poste { // fichier partagé du dépôt, relevé par un autre launcher, la coque ou le panneau (Lstat, borne et validation de ReadMsRaw)
		if d, _, ok := core.ReadMsRaw(owner, repo); ok {
			fileRaw = &d
		}
	}
	errMsg, errAt := "", time.Time{}
	if poste {
		errMsg, errAt = core.MsRawErr(owner, repo)
	}
	sm.mu.Lock()
	if len(panel) > 0 {
		sm.intake(panel, owner, repo, now)
	}
	if fileRaw != nil {
		sm.intakeRaw(*fileRaw, now)
	}
	ttl := core.MsRefresh
	if sm.err != nil {
		ttl = userMsErrTTL
	}
	backoff := poste && errMsg != "" && (errAt.After(now) || now.Sub(errAt) < core.MsRawErrBackoff) // `.err` récent d'un autre écrivain : recul commun
	if !sm.loading && (sm.at.IsZero() || time.Since(sm.at) > ttl) && !now.Before(sm.until) && !backoff {
		sm.loading = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			st, rerr := (*userMsGetterV.Load())(ctx, token, owner, repo)
			u.msStore(sm, owner, repo, st, rerr)
			u.kickCard()
		}()
	}
	st, rerr, have := sm.st, sm.err, sm.have
	sm.mu.Unlock()
	switch {
	case !have && rerr == nil:
		return nil, nil, "milestones : lecture en cours…"
	case rerr != nil:
		return nil, nil, core.ScrubMessage(rerr.Error())
	}
	return msCard(st), releaseSpans(st, verLocal), ""
}

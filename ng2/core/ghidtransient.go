package core

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"claude-launcher-ng2/internal/tun"
)

// Résolution d'un login NON LISTÉ (inscription ouverte, accounts.md §4) : jamais écrite dans users/index.json — un compte inconnu ou
// non actif ne laisse aucune trace sur le volume, et l'index ne grossit pas sous une inscription ouverte. Le compte devient
// persistant (ResolveUID) quand il est actif et sert une requête.

// ghidGlobalMax : appels non authentifiés à l'API GitHub par minute, tous logins confondus (la limite de GitHub est de 60 par heure
// et par adresse : au-delà, les nouveaux comptes seraient refusés en 503).
var ghidGlobalMax = tun.Of(20)

var ghidWin struct {
	sync.Mutex
	start time.Time
	n     int
}

// ghidAPIAllow : un appel non authentifié de plus est-il admis dans la minute courante ?
func ghidAPIAllow(now time.Time) bool {
	ghidWin.Lock()
	defer ghidWin.Unlock()
	if now.Sub(ghidWin.start) >= time.Minute || now.Before(ghidWin.start) {
		ghidWin.start, ghidWin.n = now, 0
	}
	if ghidWin.n >= ghidGlobalMax.Get() {
		return false
	}
	ghidWin.n++
	return true
}

const (
	ghidTransientMax = 512 // logins gardés en mémoire seulement
	ghidRetryMax     = 1024
)

var ghidTransientTTL = tun.Of(10 * time.Minute)

type ghidTrEntry struct {
	id int64
	at time.Time
}

var ghidTr = struct {
	sync.Mutex
	m   map[string]ghidTrEntry
	fly map[string]*ghidCall
}{m: map[string]ghidTrEntry{}, fly: map[string]*ghidCall{}}

// purgeRetryLocked : ghidRetryAt est borné — entrées échues retirées, puis (taille toujours dépassée) la table est vidée. ghidMu tenu.
func purgeRetryLocked(now time.Time) {
	if len(ghidRetryAt) <= ghidRetryMax {
		return
	}
	for k, until := range ghidRetryAt {
		if !now.Before(until) {
			delete(ghidRetryAt, k)
		}
	}
	for k := range ghidRetryAt { // toujours trop grande : on retire la moitié, jamais tout (les délais des autres comptes restent)
		if len(ghidRetryAt) <= ghidRetryMax/2 {
			break
		}
		delete(ghidRetryAt, k)
	}
}

// ResolveUIDTransient : espace (« github-<id> ») d'un login non listé, sans rien écrire sur le volume. Ordre : index connu (frais),
// mémoire (10 min, 512 logins), puis API GitHub avec le jeton de connexion du compte s'il est fourni. Un seul appel par login à la fois.
func ResolveUIDTransient(login, token string) (string, error) {
	login = strings.ToLower(strings.TrimSpace(login))
	if !loginRE.MatchString(login) {
		return "", fmt.Errorf("login invalide : %q", login)
	}
	now := ghidNow.Get()()
	ghidMu.Lock()
	if ghidBlock[gk(login)] {
		ghidMu.Unlock()
		return "", fmt.Errorf("%w (%s)", ErrLoginReused, login)
	}
	if err := ghidLoad(); err != nil {
		ghidMu.Unlock()
		return "", err
	}
	cur, known := ghidIdx[login]
	if known && now.Sub(cur.At) < ghidTTL.Get() {
		ghidMu.Unlock()
		return UserUID(cur.ID), nil
	}
	if until, ok := ghidRetryAt[gk(login)]; ok && now.Before(until) {
		ghidMu.Unlock()
		return "", fmt.Errorf("%w : API GitHub indisponible, nouvel essai plus tard", ErrLoginUnresolved)
	}
	ghidMu.Unlock()

	ghidTr.Lock()
	if e, ok := ghidTr.m[login]; ok && now.Sub(e.at) < ghidTransientTTL.Get() {
		ghidTr.Unlock()
		return UserUID(e.id), nil
	}
	if c, fly := ghidTr.fly[login]; fly {
		ghidTr.Unlock()
		<-c.done
		return c.uid, c.err
	}
	c := &ghidCall{done: make(chan struct{})}
	ghidTr.fly[login] = c
	ghidTr.Unlock()

	var id int64
	var err error
	local := false // refus du limiteur local : se résorbe en moins d'une minute, jamais mémorisé comme un échec de l'API
	switch {
	case token == "" && !ghidAPIAllow(now):
		err, local = errors.New("limite globale des résolutions GitHub atteinte"), true
	default:
		id, err = githubUserIDTok(login, token)
		if err != nil && token != "" && errors.Is(err, errGitHubUnauthorized) { // jeton expiré : repli sur l'appel non authentifié
			if ghidAPIAllow(now) {
				id, err = githubUserIDTok(login, "")
			} else {
				err, local = errors.New("limite globale des résolutions GitHub atteinte"), true
			}
		}
	}
	now = ghidNow.Get()()
	if err == nil && known && id != cur.ID { // login repris par un autre compte : refusé comme sur le chemin persistant (#255)
		ghidMu.Lock()
		ghidBlock[gk(login)] = true
		ghidMu.Unlock()
		c.err = fmt.Errorf("%w (%s : %d connu, %d reçu)", ErrLoginReused, login, cur.ID, id)
		err = c.err
	} else if err != nil {
		if !local {
			ghidMu.Lock()
			ghidRetryAt[gk(login)] = now.Add(ghidRetry.Get())
			purgeRetryLocked(now)
			ghidMu.Unlock()
		}
		c.err = fmt.Errorf("%w : %v", ErrLoginUnresolved, err)
	} else {
		c.uid = UserUID(id)
	}
	ghidTr.Lock()
	if err == nil {
		if len(ghidTr.m) >= ghidTransientMax {
			for k, e := range ghidTr.m {
				if now.Sub(e.at) >= ghidTransientTTL.Get() {
					delete(ghidTr.m, k)
				}
			}
			if len(ghidTr.m) >= ghidTransientMax {
				ghidTr.m = map[string]ghidTrEntry{}
			}
		}
		ghidTr.m[login] = ghidTrEntry{id: id, at: now}
	}
	delete(ghidTr.fly, login)
	ghidTr.Unlock()
	close(c.done)
	return c.uid, c.err
}

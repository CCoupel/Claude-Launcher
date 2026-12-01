package desktop

import (
	"sync"
	"time"

	"claude-launcher-ng2/core"
)

// Icône « ↺ » de l'arbre (#281 cycle 2, C2b) : d'après la dernière lecture de la conversation du projet dans SON conteneur en marche (jamais de démarrage pour
// lire), relue au plus toutes les userResumeEvery pour le projet sélectionné, sous le plafond d'exec de l'utilisateur.

var userResumeEvery = atomicDuration(30 * time.Second)

type userResumeEntry struct {
	r       core.Resumable
	ok      bool
	at      time.Time
	loading bool
}

type userResumeCache struct {
	mu sync.Mutex
	m  map[string]*userResumeEntry
}

// pendingSession : la conversation à reprendre du projet id d'après la dernière lecture, selon les règles de l'utilisateur (âge, /end-session, leader vivant).
func (u *userSpace) pendingSession(id string) (core.Resumable, bool) {
	c := &u.resumeCache
	c.mu.Lock()
	e := c.m[id]
	var r core.Resumable
	var ok bool
	if e != nil {
		r, ok = e.r, e.ok
	}
	c.mu.Unlock()
	return u.config().UserPending(r, ok)
}

// refreshResume : relit la dernière conversation du projet id si la lecture est périmée et que son conteneur tourne.
func (u *userSpace) refreshResume(id string) {
	c := &u.resumeCache
	c.mu.Lock()
	if c.m == nil {
		c.m = map[string]*userResumeEntry{}
	}
	e := c.m[id]
	if e == nil {
		e = &userResumeEntry{}
		c.m[id] = e
	}
	if e.loading || time.Since(e.at) < userResumeEvery.get() {
		c.mu.Unlock()
		return
	}
	e.loading = true
	c.mu.Unlock()
	go func() {
		r, ok, got := core.Resumable{}, false, false
		defer func() {
			c.mu.Lock()
			if got {
				e.r, e.ok = r, ok
			}
			e.at, e.loading = time.Now(), false
			c.mu.Unlock()
			u.pushState()
		}()
		eng, p, _, found, err := u.findProject(id)
		if err != nil || !found || !p.Running {
			return
		}
		rel, gerr := u.gateOf().AcquireExec(u.sp.UID)
		if gerr != nil {
			return
		}
		defer rel()
		if rr, rok, rerr := eng.UserLastSession(p.Object, core.UserProjectDir(p.Category, p.Project)); rerr == nil {
			r, ok, got = rr, rok, true
		}
	}()
}

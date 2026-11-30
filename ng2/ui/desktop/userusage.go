package desktop

import (
	"sync"
	"time"

	"claude-launcher-ng2/core"
)

// Connexion claude.ai et consommation du BACKEND du projet sélectionné (#281, jalon J4) : mêmes champs et même présentation que l'admin
// (usage, usageMsg, stale, login, loginBad) ; seules les données changent — celles du backend, relues dans un de ses conteneurs EN MARCHE.

// userUsageEvery : relecture par backend (le relevé de l'endpoint est limité à 1 / 5 min par le script lui-même) ; var : réduite par les tests.
var userUsageEvery = atomicDuration(0) // 0 : USAGE_REFRESH_SEC de la conf de l'utilisateur (≥ 300 s) ; non nul : valeur des tests

type userUsageEntry struct {
	bu      core.BackendUsage
	at      time.Time
	loading bool
	idle    bool // dernière tentative : aucun conteneur en marche
}

type userUsageCache struct {
	mu sync.Mutex
	m  map[string]*userUsageEntry
}

// fillUserUsage : champs de consommation et de connexion de l'état, d'après le backend du projet sélectionné. Jamais d'attente : la lecture part en
// tâche de fond et l'état est renvoyé à sa fin. Aucun projet sélectionné : rien (comme l'admin sans cache).
func (u *userSpace) fillUserUsage(s *Snapshot) {
	u.tabs.mu.Lock()
	sel := u.tabs.sel
	u.tabs.mu.Unlock()
	bn, _, _, err := core.ParseUserProjectID(sel)
	if sel == "" || err != nil {
		return
	}
	bu, have := u.usageFor(bn)
	if !have {
		fillUsageRows(s, core.Usage{Loading: true}, u.config().UsageRefreshSec)
		if u.usageIdle(bn) { // lecture tentée, mais aucun conteneur en marche : dit tel quel (jamais de démarrage pour lire)
			s.UsageMsg = "aucun projet en marche sur ce backend"
		}
		return
	}
	fillUsageRows(s, bu.Usage, u.config().UsageRefreshSec)
	if !bu.Connected { // pas de connexion à ce backend (présence seulement) : la ligne de connexion de l'admin
		s.Login, s.LoginBad = "✗ connexion claude.ai à faire pour ce backend · cliquer pour /login", true
	}
}

// usageFor : dernière lecture connue du backend (have faux si aucune) ; lance une relecture quand elle est périmée.
func (u *userSpace) usageFor(backend string) (core.BackendUsage, bool) {
	c := &u.usageCache
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]*userUsageEntry{}
	}
	e := c.m[backend]
	if e == nil {
		e = &userUsageEntry{}
		c.m[backend] = e
	}
	if !e.loading && time.Since(e.at) > u.usageEvery() {
		e.loading = true
		go u.readUsage(backend, e)
	}
	return e.bu, e.bu.Known
}

// readUsage : un conteneur en marche du backend (jamais démarré pour lire), relevé de l'endpoint puis relecture des fichiers.
func (u *userSpace) readUsage(backend string, e *userUsageEntry) {
	done := func(bu *core.BackendUsage) {
		u.usageCache.mu.Lock()
		if bu != nil {
			e.bu = *bu
		}
		e.at, e.loading = time.Now(), false
		u.usageCache.mu.Unlock()
		u.pushState()
	}
	es, _, err := u.engines()
	eng, ok := es[backend]
	obj, srv := u.runningObject(backend)
	if ok {
		eng = eng.ForProject(core.UserProject{Server: srv}) // pool : une machine où un conteneur tourne
	}
	if err != nil || !ok || obj == "" {
		u.usageCache.mu.Lock()
		e.idle = err == nil && ok && obj == ""
		u.usageCache.mu.Unlock()
		done(nil)
		return
	}
	u.usageCache.mu.Lock()
	e.idle = false
	u.usageCache.mu.Unlock()
	rel, gerr := u.gateOf().AcquireExec(u.sp.UID) // même plafond d'exec que le reste de l'utilisateur (40) : refusé → derniers taux connus
	if gerr != nil {
		done(nil)
		return
	}
	defer rel()
	_ = eng.FetchBackendUsage(obj)
	bu, rerr := eng.ReadBackendUsage(obj)
	if rerr != nil {
		done(nil)
		return
	}
	done(&bu)
}

// runningObject : un conteneur en marche du backend d'après la dernière découverte ("" si aucun) et, sur un pool, la machine qui le porte.
func (u *userSpace) runningObject(backend string) (string, string) {
	u.proj.mu.Lock()
	defer u.proj.mu.Unlock()
	if d := u.proj.disc[backend]; d != nil {
		for _, p := range d.projects {
			if p.Running {
				return p.Object, p.Server
			}
		}
	}
	return "", ""
}

// usageIdle : la dernière lecture du backend n'a trouvé aucun conteneur en marche.
func (u *userSpace) usageIdle(backend string) bool {
	u.usageCache.mu.Lock()
	defer u.usageCache.mu.Unlock()
	e := u.usageCache.m[backend]
	return e != nil && e.idle
}

// usageEvery : cadence de relecture d'un backend — USAGE_REFRESH_SEC de SA conf (≥ 300 s), sauf valeur réglée par un test.
func (u *userSpace) usageEvery() time.Duration {
	if d := userUsageEvery.get(); d > 0 {
		return d
	}
	return time.Duration(u.config().UsageRefreshSec) * time.Second
}

package desktop

import (
	"fmt"
	"sort"

	"claude-launcher-ng2/core"
)

// Limites par compte (#246, accounts.md §9, P4) : projets créés (tous backends) et projets en marche (conteneur ou pod démarré).
// Mode serveur seulement pour les projets en marche (limitsFn posé par le serveur web en mode proxy) ; la limite de projets créés vaut
// partout (défaut global, surcharge par compte en mode serveur).

// LimitsView : compteurs de l'instantané (desktop-dispatch.md « Compteurs limits »).
type LimitsView struct {
	Projects    int `json:"projects"`
	MaxProjects int `json:"maxProjects"`
	Running     int `json:"running"`
	MaxRunning  int `json:"maxRunning"`
}

// limitsOf : (projets, en marche) maximaux du compte ; server faux : pas de limite de projets en marche (mode poste).
func (u *userSpace) limitsOf() (maxP, maxR int, server bool) {
	if u.limitsFn == nil {
		return core.UserMaxProjects(), 0, false
	}
	maxP, maxR = u.limitsFn(u.sp.ID)
	core.SetUserProjectMax(u.sp.ID, maxP) // les contrôles du paquet core (sous le verrou de création) lisent la même limite
	return maxP, maxR, true
}

type runningProject struct {
	Project string `json:"project"`
	Backend string `json:"backend"`
	Since   string `json:"since,omitempty"`
}

// usage : projets créés (tous backends joignables, traces exclues) et projets en marche — découverts en marche, onglets ouverts ou en
// ouverture (le conteneur est en cours de démarrage), démarrages réservés (création, F5). force : découverte relue avant de compter.
func (u *userSpace) usage(force, held bool) (projects int, running []runningProject) {
	return u.usageOf(force, held, false)
}

// usageOf : cached vrai = découverte DÉJÀ en cache seulement (jamais d'appel au backend : l'instantané n'attend pas un backend lent).
func (u *userSpace) usageOf(force, held, cached bool) (projects int, running []runningProject) {
	var disc map[string]*userDisc
	if cached {
		u.proj.mu.Lock()
		disc = make(map[string]*userDisc, len(u.proj.disc))
		for k, v := range u.proj.disc {
			disc[k] = v
		}
		u.proj.mu.Unlock()
	} else {
		disc, _ = u.discover(force)
	}
	seen := map[string]bool{}
	names := make([]string, 0, len(disc))
	for n := range disc {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, bn := range names {
		d := disc[bn]
		if d == nil || d.err != nil {
			continue
		}
		projects += len(d.projects)
		for _, p := range d.projects {
			if id := core.UserProjectID(p.Backend, p.Category, p.Project); p.Running && !seen[id] {
				seen[id] = true
				running = append(running, runningProject{Project: id, Backend: p.Backend})
			}
		}
	}
	add := func(id string) {
		if !seen[id] {
			seen[id] = true
			bn, _, _, _ := core.ParseUserProjectID(id)
			running = append(running, runningProject{Project: id, Backend: bn})
		}
	}
	u.tabs.mu.Lock()
	var ids []string
	for id, t := range u.tabs.terms {
		if t != nil && !t.isReadOnly() && t.info().State != "error" {
			ids = append(ids, id)
		}
	}
	u.tabs.mu.Unlock()
	sort.Strings(ids)
	for _, id := range ids {
		add(id)
	}
	if !held { // limMu déjà tenu par reserveStart
		u.limMu.Lock()
	}
	ids = ids[:0]
	for id := range u.startRes {
		ids = append(ids, id)
	}
	if !held {
		u.limMu.Unlock()
	}
	sort.Strings(ids)
	for _, id := range ids {
		add(id)
	}
	return projects, running
}

// limitsView : compteurs de l'instantané ; nil hors mode serveur.
func (u *userSpace) limitsView() *LimitsView {
	if u.limitsFn == nil {
		return nil
	}
	maxP, maxR, _ := u.limitsOf()
	u.proj.mu.Lock()
	warm := u.proj.disc != nil
	u.proj.mu.Unlock()
	u.limMu.Lock()
	last := u.limLast
	u.limMu.Unlock()
	if !warm && last != nil { // découverte invalidée, relecture en cours : derniers compteurs connus (jamais d'attente d'un backend lent)
		v := *last
		v.MaxProjects, v.MaxRunning = maxP, maxR
		return &v
	}
	n, run := u.usageOf(false, false, true)
	v := &LimitsView{Projects: n, MaxProjects: maxP, Running: len(run), MaxRunning: maxR}
	if warm {
		u.limMu.Lock()
		u.limLast = v
		u.limMu.Unlock()
	}
	return v
}

// reserveStart : contrôle des limites puis réservation du démarrage de id, sous un verrou par identité (deux ouvertures simultanées pour une seule
// place : une seule passe). newProject : création (projets créés comptés aussi). La réservation vaut jusqu'à release (l'onglet ou le conteneur prend
// ensuite le relais dans le compte). Refus : limit-projects / limit-running avec limit{used,max} (et la liste des projets en marche).
func (u *userSpace) reserveStart(id string, newProject bool) (release func(), refused map[string]any) {
	u.limMu.Lock() // jamais tenu pendant un appel au backend sauf la relecture de découverte avant refus, bornée ; propre à CETTE identité
	defer u.limMu.Unlock()
	maxP, maxR, server := u.limitsOf()
	check := func(force bool) map[string]any {
		n, run := u.usage(force, true)
		if newProject && n >= maxP {
			return limitRefusal("limit-projects", fmt.Sprintf("limite de projets atteinte (%d/%d) : supprime un projet ou demande à l'administrateur", n, maxP), n, maxP, nil)
		}
		if server {
			for _, r := range run {
				if r.Project == id { // déjà en marche (ou en cours de démarrage) : ne compte pas deux fois
					return nil
				}
			}
			if len(run) >= maxR {
				return limitRefusal("limit-running", fmt.Sprintf("limite de projets en marche atteinte (%d/%d) : arrête un projet", len(run), maxR), len(run), maxR, run)
			}
		}
		return nil
	}
	if m := check(false); m != nil {
		if m = check(true); m != nil { // la découverte en cache peut être périmée : relue avant de refuser
			return nil, m
		}
	}
	if u.startRes == nil {
		u.startRes = map[string]int{}
	}
	u.startRes[id]++
	var once bool
	return func() {
		u.limMu.Lock()
		defer u.limMu.Unlock()
		if once {
			return
		}
		once = true
		if u.startRes[id]--; u.startRes[id] <= 0 {
			delete(u.startRes, id)
		}
	}, nil
}

func limitRefusal(code, msg string, used, max int, running []runningProject) map[string]any {
	m := map[string]any{"ok": false, "code": code, "msg": msg, "limit": map[string]any{"used": used, "max": max}}
	if running != nil {
		m["running"] = running
	}
	return m
}

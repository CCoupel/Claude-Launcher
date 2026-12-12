package core

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

// Arrêt des projets en marche d'une identité (accounts.md §7, P2) : suspension, révocation et nouvel essai. Rien n'est supprimé.

// StopResult : résultat d'arrêt d'un projet (méthodes accountSetState, accountRevoke, accountStopProjects).
type StopResult struct {
	Project string `json:"project"` // « <catégorie>/<projet> »
	Backend string `json:"backend"`
	OK      bool   `json:"ok"`
	Err     string `json:"err,omitempty"` // court, jamais le texte du moteur
}

// stopParallel et stopTimeout : 4 arrêts en parallèle au plus, 60 s par projet.
var (
	stopParallel = 4
	stopTimeout  = 60 * time.Second
)

// stopDiscover / stopOne : points d'injection des tests (découverte d'un backend, arrêt d'un projet).
var (
	stopDiscover = func(e Engine) ([]UserProject, error) { return e.DiscoverUserProjects() }
	stopOne      = func(e Engine, p UserProject) error { return e.ForProject(p).StopUserProject(p.Category, p.Project) }
)

// StopIdentityProjects : arrête les projets en marche de l'identité sp sur tous ses backends (plateforme si elle a la capacité,
// backends propres, pools). Résultat par projet ; une découverte en échec donne une ligne `{project:"", backend, ok:false}`.
// Le backend « host » (session tmux du poste) n'existe pas en mode serveur : il est traité par stopHost (nil hors poste).
func StopIdentityProjects(sp Identity, stopHost func() []StopResult) []StopResult {
	bs, err := sp.LoadBackends()
	if err != nil {
		return []StopResult{{Backend: "", OK: false, Err: "backends illisibles"}}
	}
	gate := NewUserGate()
	type job struct {
		e Engine
		p UserProject
	}
	var (
		mu   sync.Mutex
		out  []StopResult
		jobs []job
		wg   sync.WaitGroup
	)
	for _, b := range bs {
		if b.Type == "host" {
			continue
		}
		if b.Paused {
			out = append(out, StopResult{Backend: b.Name, Err: "backend en pause"})
			continue
		}
		e, ok := EngineOf(b.WithGate(gate))
		if !ok {
			continue
		}
		wg.Add(1)
		go func(b BackendConf, e Engine) {
			defer wg.Done()
			ps, derr := stopDiscover(e)
			mu.Lock()
			defer mu.Unlock()
			if derr != nil {
				out = append(out, StopResult{Backend: b.Name, Err: "découverte impossible"})
				return
			}
			for _, p := range ps {
				if p.Running || p.FilesMode {
					jobs = append(jobs, job{e, p})
				}
			}
		}(b, e)
	}
	wg.Wait()
	sem := make(chan struct{}, stopParallel)
	for _, j := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func(j job) {
			defer wg.Done()
			defer func() { <-sem }()
			r := StopResult{Project: UserProjectName(j.p.Category, j.p.Project), Backend: j.p.Backend, OK: true}
			done := make(chan error, 1)
			go func() { done <- stopOne(j.e, j.p) }()
			select {
			case err := <-done:
				if err != nil {
					r.OK, r.Err = false, "arrêt refusé par le backend"
				}
			case <-time.After(stopTimeout):
				r.OK, r.Err = false, "délai dépassé"
			}
			mu.Lock()
			out = append(out, r)
			mu.Unlock()
		}(j)
	}
	wg.Wait()
	if stopHost != nil {
		out = append(out, stopHost()...)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Backend != out[j].Backend {
			return out[i].Backend < out[j].Backend
		}
		return out[i].Project < out[j].Project
	})
	return out
}

// UserProjectName : nom de projet « <catégorie>/<projet> » (forme attendue par CtrName).
func UserProjectName(cat, name string) string { return fmt.Sprintf("%s/%s", cat, name) }

// SetStopHooksForTest : remplace la découverte et l'arrêt d'un projet (tests d'ordre « état écrit avant l'arrêt », échec partiel) ;
// rend la restauration. nil : crochet inchangé.
func SetStopHooksForTest(discover func(Engine) ([]UserProject, error), one func(Engine, UserProject) error) (restore func()) {
	od, oo := stopDiscover, stopOne
	if discover != nil {
		stopDiscover = discover
	}
	if one != nil {
		stopOne = one
	}
	return func() { stopDiscover, stopOne = od, oo }
}

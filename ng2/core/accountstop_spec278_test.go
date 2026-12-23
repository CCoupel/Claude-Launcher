package core

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// #278 (v8.1.0, test-writer) — arrêt des projets en marche d'une identité (accounts.md §7, P2), écrit depuis le contrat. Faux
// backends : points d'injection stopDiscover / stopOne (core/accountstop.go). Aucune attente fixe.

const st278Backends = "backends:\n  d1:\n    type: docker\n    host: tcp://93.184.216.34:2376\n    volume: v\n  d2:\n    type: podman\n    host: tcp://93.184.216.35:2376\n    volume: v\n  k1:\n    type: k8s\n    namespace: ns\n    pvc: pvc\n    kubeconfig: true\n"

func st278(t *testing.T, yaml string) Identity {
	t.Helper()
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	sp, err := NewIdentity("github-278")
	if err != nil {
		t.Fatal(err)
	}
	if yaml != "" {
		if ps, err := sp.SaveBackends([]byte(yaml), time.Time{}); err != nil {
			t.Fatalf("backends : %v %+v", err, ps)
		}
	}
	return sp
}

// fake : projets par backend ; stopOne enregistre les arrêts et échoue pour les projets de fail.
type fake278 struct {
	mu       sync.Mutex
	projects map[string][]UserProject
	fail     map[string]error // projet « cat/proj » → erreur d'arrêt
	discFail map[string]bool  // backend → découverte en échec
	stopped  []string
}

func (f *fake278) install(t *testing.T) {
	oldD, oldO := stopDiscover, stopOne
	stopDiscover = func(e Engine) ([]UserProject, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.discFail[e.B.Name] {
			return nil, errors.New("backend injoignable : secret-moteur-xyz")
		}
		return append([]UserProject(nil), f.projects[e.B.Name]...), nil
	}
	stopOne = func(e Engine, p UserProject) error {
		name := p.Category + "/" + p.Project
		f.mu.Lock()
		f.stopped = append(f.stopped, e.B.Name+":"+name)
		err := f.fail[name]
		f.mu.Unlock()
		return err
	}
	t.Cleanup(func() { stopDiscover, stopOne = oldD, oldO })
}

func run(cat, proj, backend string, running bool) UserProject {
	return UserProject{Backend: backend, Category: cat, Project: proj, Running: running}
}

// Seuls les projets en marche sont arrêtés (jamais les projets arrêtés), sur tous les backends ; un résultat par projet, trié.
func TestAccountStop278OnlyRunningOnAllBackends(t *testing.T) {
	sp := st278(t, st278Backends)
	f := &fake278{projects: map[string][]UserProject{
		"d1": {run("c", "a", "d1", true), run("c", "b", "d1", false)},
		"d2": {run("c", "c", "d2", true)},
		"k1": {run("x", "d", "k1", true), run("x", "e", "k1", false)},
	}}
	f.install(t)
	res := StopIdentityProjects(sp, nil)
	if len(res) != 3 {
		t.Fatalf("%d résultats, 3 attendus : %+v", len(res), res)
	}
	got := map[string]bool{}
	for _, r := range res {
		if !r.OK || r.Err != "" {
			t.Errorf("échec inattendu : %+v", r)
		}
		got[r.Backend+":"+r.Project] = true
	}
	for _, want := range []string{"d1:c/a", "d2:c/c", "k1:x/d"} {
		if !got[want] {
			t.Errorf("résultat %s absent (%v)", want, got)
		}
	}
	for _, s := range f.stopped {
		if strings.HasSuffix(s, "c/b") || strings.HasSuffix(s, "x/e") {
			t.Errorf("projet arrêté déjà à l'arrêt : %s", s)
		}
	}
}

// Échec partiel : tous les projets sont essayés, l'échec est rapporté par projet, le texte du moteur n'est jamais exposé.
func TestAccountStop278PartialFailure(t *testing.T) {
	sp := st278(t, st278Backends)
	f := &fake278{
		projects: map[string][]UserProject{"d1": {run("c", "ok1", "d1", true), run("c", "ko", "d1", true), run("c", "ok2", "d1", true)}},
		fail:     map[string]error{"c/ko": errors.New("permission denied: secret-moteur-xyz")},
	}
	f.install(t)
	res := StopIdentityProjects(sp, nil)
	var ko, ok int
	for _, r := range res {
		if r.Project == "c/ko" {
			ko++
			if r.OK || r.Err == "" {
				t.Errorf("échec non rapporté : %+v", r)
			}
		} else if r.OK {
			ok++
		}
		if strings.Contains(r.Err, "secret-moteur-xyz") || len(r.Err) > 80 {
			t.Errorf("erreur trop bavarde : %q", r.Err)
		}
	}
	if ko != 1 || ok != 2 {
		t.Errorf("résultats : %+v", res)
	}
	if len(f.stopped) != 3 {
		t.Errorf("%d arrêts tentés, 3 attendus (un échec ne bloque pas les autres)", len(f.stopped))
	}
}

// Backend injoignable à la découverte : une ligne d'échec pour ce backend, les autres backends sont traités.
func TestAccountStop278DiscoveryFailure(t *testing.T) {
	sp := st278(t, st278Backends)
	f := &fake278{
		projects: map[string][]UserProject{"d1": {run("c", "a", "d1", true)}, "d2": {run("c", "b", "d2", true)}},
		discFail: map[string]bool{"d1": true},
	}
	f.install(t)
	res := StopIdentityProjects(sp, nil)
	var bad, good int
	for _, r := range res {
		switch {
		case r.Backend == "d1" && !r.OK:
			bad++
			if strings.Contains(r.Err, "secret-moteur-xyz") {
				t.Errorf("texte du moteur exposé : %q", r.Err)
			}
		case r.Backend == "d2" && r.OK && r.Project == "c/b":
			good++
		}
	}
	if bad != 1 || good != 1 {
		t.Errorf("résultats : %+v", res)
	}
}

// Backend en pause : signalé, jamais sollicité.
func TestAccountStop278PausedBackendSkipped(t *testing.T) {
	sp := st278(t, "backends:\n  d1:\n    type: docker\n    host: tcp://93.184.216.34:2376\n    volume: v\n    paused: true\n")
	f := &fake278{projects: map[string][]UserProject{"d1": {run("c", "a", "d1", true)}}}
	f.install(t)
	res := StopIdentityProjects(sp, nil)
	if len(f.stopped) != 0 {
		t.Errorf("backend en pause sollicité : %v", f.stopped)
	}
	if len(res) != 1 || res[0].OK {
		t.Errorf("résultat d'un backend en pause : %+v", res)
	}
}

// Mode « fichiers » (conteneur à demi ouvert) : arrêté aussi.
func TestAccountStop278FilesModeStopped(t *testing.T) {
	sp := st278(t, st278Backends)
	p := run("c", "fm", "d1", false)
	p.FilesMode = true
	f := &fake278{projects: map[string][]UserProject{"d1": {p}}}
	f.install(t)
	if res := StopIdentityProjects(sp, nil); len(res) != 1 || !res[0].OK {
		t.Errorf("%+v", res)
	}
}

// Poste (backend host) : les résultats de stopHost s'ajoutent à ceux des moteurs.
func TestAccountStop278HostResultsAppended(t *testing.T) {
	sp := st278(t, st278Backends)
	f := &fake278{projects: map[string][]UserProject{"d1": {run("c", "a", "d1", true)}}}
	f.install(t)
	called := 0
	res := StopIdentityProjects(sp, func() []StopResult {
		called++
		return []StopResult{{Project: "c/h", Backend: "host", OK: true}, {Project: "c/h2", Backend: "host", Err: "session non terminée"}}
	})
	if called != 1 || len(res) != 3 {
		t.Errorf("stopHost appelé %d fois, résultats : %+v", called, res)
	}
}

// 4 arrêts en parallèle au plus.
func TestAccountStop278ParallelismCapped(t *testing.T) {
	sp := st278(t, "backends:\n  d1:\n    type: docker\n    host: tcp://93.184.216.34:2376\n    volume: v\n")
	var ps []UserProject
	for i := 0; i < 12; i++ {
		ps = append(ps, run("c", fmt.Sprintf("p%02d", i), "d1", true))
	}
	var cur, peak atomic.Int32
	release := make(chan struct{})
	oldD, oldO := stopDiscover, stopOne
	t.Cleanup(func() { stopDiscover, stopOne = oldD, oldO })
	stopDiscover = func(e Engine) ([]UserProject, error) { return ps, nil }
	stopOne = func(e Engine, p UserProject) error {
		n := cur.Add(1)
		for {
			old := peak.Load()
			if n <= old || peak.CompareAndSwap(old, n) {
				break
			}
		}
		<-release
		cur.Add(-1)
		return nil
	}
	done := make(chan []StopResult, 1)
	go func() { done <- StopIdentityProjects(sp, nil) }()
	deadline := time.Now().Add(5 * time.Second)
	for cur.Load() < 4 { // sondage borné : 4 arrêts en cours
		if time.Now().After(deadline) {
			t.Fatalf("seulement %d arrêts en parallèle", cur.Load())
		}
		time.Sleep(time.Millisecond)
	}
	// laisser une chance à un 5e de partir (cède le processeur, sans attente de durée fixe)
	for i := 0; i < 200; i++ {
		time.Sleep(0)
	}
	close(release)
	res := <-done
	if peak.Load() != 4 {
		t.Errorf("parallélisme maximal = %d, 4 attendu", peak.Load())
	}
	if len(res) != 12 {
		t.Errorf("%d résultats", len(res))
	}
}

// Délai par projet : un arrêt qui ne répond pas est rapporté « délai dépassé » sans bloquer l'ensemble.
func TestAccountStop278TimeoutPerProject(t *testing.T) {
	sp := st278(t, "backends:\n  d1:\n    type: docker\n    host: tcp://93.184.216.34:2376\n    volume: v\n")
	oldT := stopTimeout
	stopTimeout = 50 * time.Millisecond
	t.Cleanup(func() { stopTimeout = oldT })
	block, exited := make(chan struct{}), make(chan struct{})
	oldD, oldO := stopDiscover, stopOne
	t.Cleanup(func() { stopDiscover, stopOne = oldD, oldO }) // exécuté en dernier : après la fin de l'arrêt bloqué
	t.Cleanup(func() { close(block); <-exited })
	stopDiscover = func(e Engine) ([]UserProject, error) {
		return []UserProject{run("c", "lent", "d1", true), run("c", "vite", "d1", true)}, nil
	}
	stopOne = func(e Engine, p UserProject) error {
		if p.Project == "lent" {
			defer close(exited)
			<-block
		}
		return nil
	}
	res := StopIdentityProjects(sp, nil)
	for _, r := range res {
		switch r.Project {
		case "c/lent":
			if r.OK || !strings.Contains(r.Err, "délai") {
				t.Errorf("projet lent : %+v", r)
			}
		case "c/vite":
			if !r.OK {
				t.Errorf("projet rapide : %+v", r)
			}
		}
	}
	if len(res) != 2 {
		t.Errorf("%d résultats", len(res))
	}
}

// Aucun projet en marche : liste vide, aucune erreur.
func TestAccountStop278NothingRunning(t *testing.T) {
	sp := st278(t, "backends:\n  d1:\n    type: docker\n    host: tcp://93.184.216.34:2376\n    volume: v\n")
	f := &fake278{projects: map[string][]UserProject{"d1": {run("c", "a", "d1", false)}}}
	f.install(t)
	if res := StopIdentityProjects(sp, nil); len(res) != 0 {
		t.Errorf("%+v", res)
	}
}

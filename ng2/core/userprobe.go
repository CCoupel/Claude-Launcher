package core

import (
	"sync"
	"time"
)

// Sondage des backends d'UTILISATEURS (LOT-3.2 E3, contrat §3 « Limites », §10, S31) : UN appel en vol par backend, attente croissante de 10 s à
// 5 min quand il est injoignable, au plus 16 sondages simultanés, aucune goroutine qui fuit.

const (
	probeMin       = 10 * time.Second
	probeMax       = 5 * time.Minute
	probeMaxFlight = 16
)

// NextProbeDelay : attente avant le prochain sondage après `failures` échecs consécutifs — 10 s, puis ×2 jusqu'à 5 min.
func NextProbeDelay(failures int) time.Duration {
	if failures <= 0 {
		return probeMin
	}
	d := probeMin
	for i := 0; i < failures && d < probeMax; i++ {
		d *= 2
	}
	if d > probeMax {
		d = probeMax
	}
	return d
}

type probeState struct {
	inflight bool
	failures int
	next     time.Time
	// état classé (contrat §10, #259)
	health   BackendHealth
	netFails int       // échecs réseau consécutifs (3 → unreachable)
	firstAt  time.Time // premier échec de la série en cours
	paused   bool
	pausedAt time.Time
}

// OnChange : appelé (hors verrou) quand l'état classé d'un backend change à l'issue d'un sondage — l'audit (backend.unreachable / backend.ok) s'y accroche.
func (p *Prober) SetOnChange(fn func(backend string, before, after BackendHealth)) {
	p.mu.Lock()
	p.onChange = fn
	p.mu.Unlock()
}

// Prober : état des sondages (une entrée par backend). L'horloge est injectée.
type Prober struct {
	now func() time.Time
	mu  sync.Mutex
	st  map[string]*probeState
	wg  sync.WaitGroup
	sem chan struct{}
	// onChange : voir SetOnChange
	onChange func(backend string, before, after BackendHealth)
}

// NewProber : sondeur à horloge injectée.
func NewProber(now func() time.Time) *Prober {
	return &Prober{now: now, st: map[string]*probeState{}, sem: make(chan struct{}, probeMaxFlight)}
}

// Due : l'attente du backend est écoulée (jamais sondé : dû).
func (p *Prober) Due(backend string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.st[backend]
	if s != nil && s.paused {
		return false // en pause : jamais dû
	}
	return s == nil || !p.now().Before(s.next)
}

// Run : lance probe pour le backend si aucun appel n'est en vol et si l'attente est écoulée ; faux sinon. Un échec allonge l'attente
// (10 s, 20 s, … 5 min), un succès la remet à 10 s. Au plus 16 sondages simultanés (les autres attendent leur tour sans bloquer l'appelant).
func (p *Prober) Run(backend string, probe func() error) bool {
	p.mu.Lock()
	s := p.st[backend]
	if s == nil {
		s = &probeState{}
		p.st[backend] = s
	}
	if s.inflight || s.paused || p.now().Before(s.next) { // en pause : aucun appel au backend
		p.mu.Unlock()
		return false
	}
	s.inflight = true
	p.mu.Unlock()
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		p.sem <- struct{}{}
		err := probe()
		<-p.sem
		p.mu.Lock()
		if err != nil {
			s.failures++
		} else {
			s.failures = 0
		}
		before := s.health
		p.classify(s, err)
		after := s.health
		s.next = p.now().Add(NextProbeDelay(max(s.failures-1, 0))) // 1er échec : 10 s, 2e : 20 s…
		s.inflight = false
		fn := p.onChange
		p.mu.Unlock()
		if fn != nil && before.State != after.State {
			fn(backend, normHealth(before), normHealth(after))
		}
	}()
	return true
}

// Wait : attend la fin des sondages lancés (tests, arrêt).
func (p *Prober) Wait() { p.wg.Wait() }

// classify : met à jour l'état classé du backend d'après le résultat d'un sondage (p.mu tenu). forbidden et degraded : dès le 1er sondage ; unreachable : après 3 échecs réseau
// consécutifs, `since` = premier échec de la série ; un succès : ok.
func (p *Prober) classify(s *probeState, err error) {
	if s.paused {
		return // un sondage en vol à la mise en pause ne change plus l'état
	}
	now := p.now()
	st, reason := ClassifyBackendError(err)
	switch st {
	case StateOK:
		s.netFails, s.firstAt, s.health = 0, time.Time{}, BackendHealth{State: StateOK}
	case StateUnreachable:
		if s.netFails == 0 {
			s.firstAt = now
		}
		s.netFails++
		if s.netFails >= 3 {
			s.health = BackendHealth{State: StateUnreachable, Since: s.firstAt, Reason: reason}
		}
	default: // forbidden, degraded, refused : constatés dès le premier sondage
		s.netFails, s.firstAt = 0, time.Time{}
		if s.health.State != st {
			s.health = BackendHealth{State: st, Since: now, Reason: reason}
		} else {
			s.health.Reason = reason
		}
	}
}

// Health : l'état classé d'un backend (jamais sondé : ok). En pause : paused.
func (p *Prober) Health(backend string) BackendHealth {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.st[backend]
	switch {
	case s == nil:
		return BackendHealth{State: StateOK}
	case s.paused:
		return BackendHealth{State: StatePaused, Since: s.pausedAt, Reason: "backend en pause"}
	case s.health.State == "":
		return BackendHealth{State: StateOK}
	}
	return s.health
}

// SetPaused : met le backend en pause (plus aucun sondage, état « paused ») ou le reprend (sondage immédiatement dû, état remis à ok jusqu'au résultat).
func (p *Prober) SetPaused(backend string, paused bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.st[backend]
	if s == nil {
		s = &probeState{}
		p.st[backend] = s
	}
	if paused == s.paused {
		return
	}
	s.paused = paused
	if paused {
		s.pausedAt = p.now()
		return
	}
	s.next, s.failures, s.netFails, s.firstAt, s.health = time.Time{}, 0, 0, time.Time{}, BackendHealth{State: StateOK}
}

// SetRefused : pose l'état « refused » (ssh en mode serveur) — constaté, jamais sondé.
func (p *Prober) SetRefused(backend, reason string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.st[backend]
	if s == nil {
		s = &probeState{}
		p.st[backend] = s
	}
	if s.health.State != StateRefused {
		s.health = BackendHealth{State: StateRefused, Since: p.now(), Reason: reason}
	}
}

// Observe : enregistre le résultat d'une lecture faite HORS du sondeur (première lecture synchrone de la découverte) : même classement et même compteur qu'un sondage ; rend l'état
// avant et après (pour l'audit).
func (p *Prober) Observe(backend string, err error) (before, after BackendHealth) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.st[backend]
	if s == nil {
		s = &probeState{}
		p.st[backend] = s
	}
	before = s.health
	if before.State == "" {
		before.State = StateOK
	}
	if err != nil {
		s.failures++
	} else {
		s.failures = 0
	}
	p.classify(s, err)
	after = s.health
	if after.State == "" {
		after.State = StateOK
	}
	return before, after
}

func normHealth(h BackendHealth) BackendHealth {
	if h.State == "" {
		h.State = StateOK
	}
	return h
}

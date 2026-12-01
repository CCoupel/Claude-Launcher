//go:build lot5

package core

// LOT-5 (#259), R4 — états d'un backend d'utilisateur : classement des erreurs, compteur de 3 échecs, `since`, mise en pause, audit (contracts/user-backends.md §10).
// Tests de SPÉCIFICATION écrits avant le code (R1). ROUGES ATTENDUS tant que R1 n'est pas livré. BALISE `lot5` à retirer par dev-backend à la livraison de R1
// (`go test -tags lot5 -run Probe259 ./core`). Horloge injectée (NewProber), faux locaux, aucun réseau.
//
// API SUPPOSÉE (à confirmer / ajuster par dev-backend, voir _work/handoff/test-writer-lot5-r4.md) :
//   type BackendState string  // StateOK, StateUnreachable, StateForbidden, StateDegraded, StateRefused, StatePaused
//   type BackendHealth struct{ State BackendState; Since time.Time; Reason string }
//   func ClassifyBackendError(err error) (BackendState, string)          // d'après le TYPE ou le CODE de l'erreur, jamais son texte
//   func (p *Prober) Health(backend string) BackendHealth
//   func (p *Prober) SetPaused(backend string, paused bool)             // pause : plus aucun sondage ; reprise : sondage immédiatement dû
//   type BackendHTTPError struct{ Code int; Verb, Resource string }     // 401/403/404… d'une API (k8s ou moteur)

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

type clock259 struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock259) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock259) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newClock259() *clock259 { return &clock259{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)} }

// run259 : un sondage, attendu terminé ; l'horloge avance au-delà de l'attente avant le suivant.
func run259(t *testing.T, p *Prober, c *clock259, backend string, probe func() error) {
	t.Helper()
	if !p.Run(backend, probe) {
		t.Fatalf("sondage de %s non lancé", backend)
	}
	p.Wait()
	c.add(6 * time.Minute) // plus grand que l'attente maximale (5 min)
}

// Classement par TYPE ou CODE, jamais par texte : un message trompeur ne change pas la classe.
func TestProbe259Classification(t *testing.T) {
	timeout := &net.OpError{Op: "dial", Err: context.DeadlineExceeded}
	refused := &net.OpError{Op: "dial", Err: &os.SyscallError{Syscall: "connect", Err: syscall.ECONNREFUSED}}
	dns := &net.DNSError{Err: "no such host", Name: "m1.example.org", IsNotFound: true}
	expired := x509.CertificateInvalidError{Reason: x509.Expired}
	for name, c := range map[string]struct {
		err  error
		want BackendState
	}{
		"refus de connexion": {refused, StateUnreachable},
		"délai":              {timeout, StateUnreachable},
		"DNS":                {dns, StateUnreachable},
		"contexte expiré":    {context.DeadlineExceeded, StateUnreachable},
		"certificat expiré":  {expired, StateForbidden},
		"401":                {&BackendHTTPError{Code: 401}, StateForbidden},
		"403 sur un verbe":   {&BackendHTTPError{Code: 403, Verb: "create", Resource: "statefulsets"}, StateDegraded},
		"PVC absent (404)":   {&BackendHTTPError{Code: 404, Resource: "pvc/projets"}, StateDegraded},
		"erreur enveloppée":  {fmt.Errorf("sondage : %w", refused), StateUnreachable},
	} {
		got, reason := ClassifyBackendError(c.err)
		if got != c.want {
			t.Errorf("%s : %q, attendu %q", name, got, c.want)
		}
		if got != StateUnreachable && got != StateOK && reason == "" {
			t.Errorf("%s : raison vide (verbe et ressource, ou « identifiants à renouveler »)", name)
		}
	}
	// 403 : le verbe et la ressource sont NOMMÉS
	if _, r := ClassifyBackendError(&BackendHTTPError{Code: 403, Verb: "create", Resource: "statefulsets"}); !strings.Contains(r, "create") || !strings.Contains(r, "statefulsets") {
		t.Errorf("403 : raison %q sans le verbe et la ressource", r)
	}
	// jamais par le texte : un message qui dit « unauthorized » sur une erreur de délai reste injoignable ; « connection refused » sur un 401 reste forbidden
	if got, _ := ClassifyBackendError(&net.OpError{Op: "dial", Err: errors.New("unauthorized: x509: certificate has expired")}); got == StateForbidden {
		t.Error("classement d'après le TEXTE d'un message réseau")
	}
	liar := &BackendHTTPError{Code: 401}
	if got, _ := ClassifyBackendError(fmt.Errorf("connection refused: %w", liar)); got != StateForbidden {
		t.Errorf("401 enveloppé d'un texte « connection refused » : %q, attendu forbidden (code)", got)
	}
}

// 3 échecs réseau consécutifs → unreachable ; `since` = date du PREMIER échec de la série ; un seul succès → ok.
func TestProbe259ThreeFailuresThenOK(t *testing.T) {
	c := newClock259()
	p := NewProber(c.now)
	fail := func() error {
		return &net.OpError{Op: "dial", Err: &os.SyscallError{Syscall: "connect", Err: syscall.ECONNREFUSED}}
	}
	first := c.now()
	run259(t, p, c, "d", fail)
	if h := p.Health("d"); h.State == StateUnreachable {
		t.Fatalf("après 1 échec : %q, attendu encore ok", h.State)
	}
	run259(t, p, c, "d", fail)
	if h := p.Health("d"); h.State == StateUnreachable {
		t.Fatalf("après 2 échecs : %q, attendu encore ok", h.State)
	}
	run259(t, p, c, "d", fail)
	h := p.Health("d")
	if h.State != StateUnreachable {
		t.Fatalf("après 3 échecs : %q, attendu unreachable", h.State)
	}
	if !h.Since.Equal(first) {
		t.Errorf("since = %v, attendu la date du PREMIER échec %v", h.Since, first)
	}
	run259(t, p, c, "d", fail) // un 4e échec ne change pas since
	if h2 := p.Health("d"); !h2.Since.Equal(first) {
		t.Errorf("since déplacé par un 4e échec : %v", h2.Since)
	}
	run259(t, p, c, "d", func() error { return nil })
	if h := p.Health("d"); h.State != StateOK {
		t.Errorf("après un succès : %q, attendu ok", h.State)
	}
	// une série qui reprend repart d'un nouveau « premier échec »
	second := c.now()
	run259(t, p, c, "d", fail)
	run259(t, p, c, "d", fail)
	run259(t, p, c, "d", fail)
	if h := p.Health("d"); h.State != StateUnreachable || !h.Since.Equal(second) {
		t.Errorf("nouvelle série : %+v, since %v attendu", h, second)
	}
}

// Un succès au milieu remet le compteur à zéro : 2 échecs, 1 succès, 2 échecs → toujours ok.
func TestProbe259SuccessResetsCounter(t *testing.T) {
	c := newClock259()
	p := NewProber(c.now)
	fail := func() error { return context.DeadlineExceeded }
	for _, probe := range []func() error{fail, fail, func() error { return nil }, fail, fail} {
		run259(t, p, c, "d", probe)
	}
	if h := p.Health("d"); h.State != StateOK {
		t.Errorf("2+1+2 : %q, attendu ok", h.State)
	}
}

// forbidden et degraded : posés dès le PREMIER sondage qui les constate (pas de série de 3).
func TestProbe259ForbiddenDegradedImmediate(t *testing.T) {
	c := newClock259()
	p := NewProber(c.now)
	run259(t, p, c, "a", func() error { return &BackendHTTPError{Code: 401} })
	if h := p.Health("a"); h.State != StateForbidden || h.Since.IsZero() {
		t.Errorf("401 : %+v", h)
	}
	run259(t, p, c, "b", func() error { return &BackendHTTPError{Code: 403, Verb: "get", Resource: "pods"} })
	if h := p.Health("b"); h.State != StateDegraded || !strings.Contains(h.Reason, "pods") {
		t.Errorf("403 : %+v", h)
	}
	run259(t, p, c, "a", func() error { return nil })
	if h := p.Health("a"); h.State != StateOK {
		t.Errorf("retour après forbidden : %+v", h)
	}
}

// Mise en pause : AUCUN appel au backend ; reprise : sondage immédiatement dû ; l'état est « paused », jamais unreachable.
func TestProbe259PausedNoCallAndImmediateResume(t *testing.T) {
	c := newClock259()
	p := NewProber(c.now)
	var calls atomic.Int32
	probe := func() error { calls.Add(1); return context.DeadlineExceeded }
	run259(t, p, c, "d", probe)
	run259(t, p, c, "d", probe)
	run259(t, p, c, "d", probe)
	p.SetPaused("d", true)
	before := calls.Load()
	for i := 0; i < 10; i++ {
		if p.Run("d", probe) {
			p.Wait()
		}
		c.add(10 * time.Minute)
	}
	if calls.Load() != before {
		t.Errorf("%d appel(s) au backend pendant la pause", calls.Load()-before)
	}
	if h := p.Health("d"); h.State != StatePaused {
		t.Errorf("état en pause : %q, attendu paused (ni unreachable ni ok)", h.State)
	}
	p.SetPaused("d", false)
	if !p.Due("d") {
		t.Error("reprise : sondage immédiat non dû")
	}
	if !p.Run("d", func() error { calls.Add(1); return nil }) {
		t.Fatal("reprise : sondage immédiat non lancé")
	}
	p.Wait()
	if h := p.Health("d"); h.State != StateOK {
		t.Errorf("après reprise réussie : %q", h.State)
	}
}

// Les backends sont indépendants : l'état de l'un n'affecte pas l'autre ; un backend jamais sondé est « ok » (aucune alerte avant le premier échec).
func TestProbe259BackendsIndependent(t *testing.T) {
	c := newClock259()
	p := NewProber(c.now)
	for i := 0; i < 3; i++ {
		run259(t, p, c, "a", func() error { return context.DeadlineExceeded })
	}
	if h := p.Health("a"); h.State != StateUnreachable {
		t.Fatalf("a : %q", h.State)
	}
	if h := p.Health("b"); h.State != StateOK && h.State != "" {
		t.Errorf("b jamais sondé : %q", h.State)
	}
}

// Rien du texte brut d'une erreur n'est exposé : la raison est celle du classement (nommée), jamais le message du moteur (qui peut citer une adresse ou un chemin).
func TestProbe259ReasonNeverRawMessage(t *testing.T) {
	raw := &BackendHTTPError{Code: 403, Verb: "create", Resource: "statefulsets"}
	wrapped := fmt.Errorf("Get https://10.1.2.3:6443/api/v1/namespaces/ns-secret?token=CANARYPROBE259: %w", raw)
	_, reason := ClassifyBackendError(wrapped)
	for _, bad := range []string{"CANARYPROBE259", "10.1.2.3", "https://", "token="} {
		if strings.Contains(reason, bad) {
			t.Errorf("la raison expose le message brut (« %s ») : %q", bad, reason)
		}
	}
}

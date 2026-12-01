package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Consommation de claude lue par les EN-TÊTES de limites d'une requête minimale (contracts/user-backends.md §4, essai S0 réussi) : POST /v1/messages, modèle le moins coûteux, max_tokens 1, jeton
// « claude setup-token » en Authorization. Le corps de la réponse est IGNORÉ ; seuls les en-têtes anthropic-ratelimit-unified-* sont lus. count_tokens n'en renvoie aucun. Jamais le jeton dans une
// URL, un journal ou un message ; aucune redirection suivie ; 10 s.

// claudeModels : modèles essayés dans l'ordre (le moins coûteux d'abord) ; un modèle inconnu (404) passe au suivant.
var claudeModels = []string{"claude-haiku-4-5", "claude-3-5-haiku-latest"}

// claudeReadTimeout : délai d'une lecture.
var claudeReadTimeout = 10 * time.Second

// RateWindow : une fenêtre de limite (5 h ou 7 j).
type RateWindow struct {
	Util      float64 // 0–1
	Reset     time.Time
	Status    string // allowed | allowed_warning | rejected
	Surpassed string // seuil franchi (« 0.75 »)
	Have      bool
}

// RateReading : ce que disent les en-têtes.
type RateReading struct {
	Five, Seven RateWindow
	Claim       string // fenêtre qui limite : five_hour | seven_day
	Status      string
}

// ClaudeRead : résultat d'une lecture.
type ClaudeRead struct {
	Code    int
	Net     bool // réseau : injoignable, délai (jamais un code HTTP)
	Retry   time.Duration
	Have    bool // au moins une fenêtre lisible
	Reading RateReading
}

// ReadClaudeLimits : une lecture avec le jeton (en mémoire le temps de l'appel).
func ReadClaudeLimits(ctx context.Context, token string) ClaudeRead {
	ctx, cancel := context.WithTimeout(ctx, claudeReadTimeout)
	defer cancel()
	cl := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var last ClaudeRead
	for _, m := range claudeModels {
		body, _ := json.Marshal(map[string]any{"model": m, "max_tokens": 1, "system": "You are Claude Code, Anthropic's official CLI for Claude.",
			"messages": []map[string]string{{"role": "user", "content": "."}}})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, claudeAPIBase()+"/v1/messages", bytes.NewReader(body))
		if err != nil {
			return ClaudeRead{Net: true}
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("anthropic-version", "2023-06-01")
		req.Header.Set("anthropic-beta", "oauth-2025-04-20")
		req.Header.Set("content-type", "application/json")
		req.Header.Set("User-Agent", "claude-launcher-ng2")
		resp, err := cl.Do(req)
		if err != nil {
			return ClaudeRead{Net: true}
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10)) // le corps n'est jamais lu pour sa valeur
		resp.Body.Close()
		last = ClaudeRead{Code: resp.StatusCode, Retry: retryAfter(resp.Header.Get("Retry-After"))}
		if resp.StatusCode == http.StatusNotFound { // modèle inconnu : le suivant
			continue
		}
		if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusTooManyRequests { // un 429 de limite atteinte porte les mêmes en-têtes
			last.Reading, last.Have = parseRateHeaders(resp.Header)
		}
		return last
	}
	return last
}

func retryAfter(v string) time.Duration {
	if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	return 0
}

func parseRateHeaders(h http.Header) (RateReading, bool) {
	const p = "anthropic-ratelimit-unified-"
	win := func(k string) RateWindow {
		var w RateWindow
		if f, err := strconv.ParseFloat(strings.TrimSpace(h.Get(p+k+"-utilization")), 64); err == nil && !math.IsNaN(f) && f >= 0 && f <= 10 {
			w.Util, w.Have = f, true
		}
		if n, err := strconv.ParseInt(strings.TrimSpace(h.Get(p+k+"-reset")), 10, 64); err == nil && n > 0 {
			w.Reset = time.Unix(n, 0)
		}
		w.Status = strings.TrimSpace(h.Get(p + k + "-status"))
		w.Surpassed = strings.TrimSpace(h.Get(p + k + "-surpassed-threshold"))
		return w
	}
	r := RateReading{Five: win("5h"), Seven: win("7d"), Claim: strings.TrimSpace(h.Get(p + "representative-claim")), Status: strings.TrimSpace(h.Get(p + "status"))}
	return r, r.Five.Have || r.Seven.Have
}

func windowLimit(kind, title string, w RateWindow, limiting bool) Limit {
	l := Limit{Kind: kind, Title: title, Percent: w.Util * 100, Limiting: limiting}
	if !w.Reset.IsZero() {
		l.ResetsAt = w.Reset.UTC().Format(time.RFC3339)
	}
	switch w.Status {
	case "rejected":
		l.Severity = "critical"
	case "allowed_warning":
		l.Severity = "warning"
	}
	l.Status = w.Status
	if w.Surpassed != "" {
		if f, err := strconv.ParseFloat(w.Surpassed, 64); err == nil && f > 0 && f <= 1 {
			l.Tip = fmt.Sprintf("seuil de %d %% dépassé", int(f*100+0.5))
		}
	}
	return l
}

// Limits : les lignes à afficher (Session 5 h, Semaine 7 j) ; la fenêtre qui limite (representative-claim) est mise en avant.
func (r RateReading) Limits() []Limit {
	var out []Limit
	if r.Five.Have {
		out = append(out, windowLimit("session", "Session (5 h)", r.Five, r.Claim == "five_hour"))
	}
	if r.Seven.Have {
		out = append(out, windowLimit("weekly_all", "Semaine (7 j)", r.Seven, r.Claim == "seven_day"))
	}
	return out
}

// ClaudeReadErr : l'erreur nommée d'une lecture sans valeur (jamais le corps ni le jeton).
func ClaudeReadErr(r ClaudeRead) error {
	switch {
	case r.Net:
		return errors.New("endpoint indisponible" + NetBlockedHint())
	case r.Code == http.StatusOK && !r.Have:
		return errors.New("consommation non lue (réponse sans limites)")
	case r.Code >= 500:
		return fmt.Errorf("endpoint indisponible (HTTP %d)", r.Code)
	}
	return nil
}

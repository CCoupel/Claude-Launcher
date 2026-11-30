package core

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// Consommation claude.ai de l'UTILISATEUR (contracts/user-backends.md §4, #286) : lue par le launcher avec le jeton du coffre de l'utilisateur, par le même
// point de consommation que celui de l'admin (usage.go). Le relevé par backend du LOT-3.3 (script dans un conteneur, usage.json du backend, présence
// des identifiants) est retiré : « la notion de consommation par backend n'a pas de sens ». Aucun fichier : la lecture vit en mémoire dans le launcher.

// UserClaudeDir : config claude partagée par les conteneurs d'un backend (même stockage /space).
const UserClaudeDir = "/space/.claude"

const userUsageURL = "https://api.anthropic.com/api/oauth/usage"

// UserUsageResult : une lecture de la consommation de l'utilisateur.
type UserUsageResult struct {
	Limits  []Limit
	Refused bool          // 401/403 : jeton refusé ou expiré
	Wait    time.Duration // 429 : attente demandée par le point de consommation (0 : à calculer)
	TooMany bool
	Err     string // message nommé, sans valeur
}

// FetchUserUsage : lit la consommation avec le jeton (en mémoire le temps de l'appel). Jamais d'écriture de fichier.
func FetchUserUsage(ctx context.Context, token string) UserUsageResult {
	code, body, retryAfter, err := claudeUsageCall(ctx, token)
	switch {
	case err != nil:
		return UserUsageResult{Err: "endpoint indisponible" + NetBlockedHint()}
	case code == 200 && json.Valid(body) && strings.Contains(string(body), `"limits"`):
		return UserUsageResult{Limits: ParseUsageLimits(body)}
	case code == 401 || code == 403:
		return UserUsageResult{Refused: true, Err: AuthErr}
	case code == 429:
		r := UserUsageResult{TooMany: true}
		if n, aerr := strconv.Atoi(strings.TrimSpace(retryAfter)); aerr == nil && n > 0 {
			r.Wait = time.Duration(n) * time.Second
		}
		return r
	}
	return UserUsageResult{Err: "endpoint indisponible (HTTP " + strconv.Itoa(code) + ")"}
}

// NextUsageWait : attente après un 429 — Retry-After s'il est donné, sinon le double de la précédente (5 min, 10, 20, 30 au plus), comme l'admin.
func NextUsageWait(prev, retryAfter time.Duration) time.Duration {
	w := retryAfter
	if w <= 0 {
		w = 2 * prev
	}
	if w < usageMinBackoff {
		w = usageMinBackoff
	}
	if w > usageMaxWait {
		w = usageMaxWait
	}
	return w
}

package core

import "time"

// Consommation claude.ai de l'UTILISATEUR (contracts/user-backends.md §4, #286, #291) : lue par le launcher avec le jeton du coffre de l'utilisateur, par les en-têtes de limites d'une requête
// minimale (claudeusage.go). Le relevé par backend du LOT-3.3 (script dans un conteneur, usage.json du backend, présence
// des identifiants) est retiré : « la notion de consommation par backend n'a pas de sens ». Aucun fichier : la lecture vit en mémoire dans le launcher.

// UserClaudeDir : config claude partagée par les conteneurs d'un backend (même stockage /space).
const UserClaudeDir = "/space/.claude"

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

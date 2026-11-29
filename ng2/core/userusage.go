package core

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// Connexion claude.ai et consommation, par backend d'utilisateur (contracts/user-backends.md §4, #281). Les données sont celles du conteneur de
// l'utilisateur : le launcher n'appelle jamais l'endpoint avec ses propres identifiants et ne lit JAMAIS .credentials.json (présence seulement).

// UserClaudeDir : config claude partagée par les conteneurs d'un backend (même stockage /space).
const UserClaudeDir = "/space/.claude"

const userUsageURL = "https://api.anthropic.com/api/oauth/usage"

// userUsageReadScript : $1 = dossier .claude. Sortie : C1|C0 (identifiants présents et non vides), M <mtime usage.json>, E <échec>, ===J puis usage.json.
const userUsageReadScript = `d="$1"; c="$d/claude-launcher-cache"
if [ -s "$d/.credentials.json" ]; then echo C1; else echo C0; fi
if [ -f "$c/usage.json" ]; then echo "M $(stat -c %Y "$c/usage.json" 2>/dev/null)"; fi
if [ -f "$c/usage.json.err" ]; then printf 'E %s\n' "$(head -n 1 "$c/usage.json.err" | head -c 300)"; echo "N $(stat -c %Y "$c/usage.json.err" 2>/dev/null)"; fi
echo ===J
head -c 40000 "$c/usage.json" 2>/dev/null
exit 0`

// userUsageFetchScript : relevé de la consommation DANS le conteneur, avec les identifiants du conteneur ($1 = dossier .claude, $2 = URL). Au plus un
// relevé toutes les 5 min (verrou mkdir dans le cache du backend), même recul après un 429 que l'admin ; le jeton ne va ni dans argv ni dans un fichier
// durable (en-tête lu depuis un fichier privé supprimé aussitôt).
const userUsageFetchScript = `d="$1"; url="$2"; c="$d/claude-launcher-cache"; now=$(date +%s)
mkdir -p "$c" 2>/dev/null || exit 0
fresh() { [ -f "$1" ] && [ $(( now - $(stat -c %Y "$1" 2>/dev/null || echo 0) )) -lt 300 ]; }
fresh "$c/usage.json" && exit 0
fresh "$c/usage.json.err" && exit 0
l="$c/.usage.lock"
if ! mkdir "$l" 2>/dev/null; then
  [ $(( now - $(stat -c %Y "$l" 2>/dev/null || echo 0) )) -gt 120 ] && rmdir "$l" 2>/dev/null
  exit 0
fi
trap 'rmdir "$l" 2>/dev/null; rm -f "$c/.usage.h" "$c/.usage.body"' EXIT
fail() { printf '%s' "$1" > "$c/usage.json.err"; }
tok=$(sed -n 's/.*"accessToken" *: *"\([^"]*\)".*/\1/p' "$d/.credentials.json" 2>/dev/null | head -n 1)
if [ -z "$tok" ]; then fail "pas de connexion claude.ai (clé API ?) — lancer claude puis /login"; exit 0; fi
umask 077
printf 'Authorization: Bearer %s\n' "$tok" > "$c/.usage.h"
code=$(curl -s -m 5 -o "$c/.usage.body" -w '%{http_code}' -H "@$c/.usage.h" -H 'anthropic-beta: oauth-2025-04-20' -H 'Accept: application/json' "$url" 2>/dev/null)
rm -f "$c/.usage.h"; tok=""
case "$code" in
  200) if grep -q '"limits"' "$c/.usage.body" 2>/dev/null; then mv "$c/.usage.body" "$c/usage.json"; rm -f "$c/usage.json.err" "$c/usage.json.wait"; else fail "endpoint indisponible (HTTP 200)"; fi ;;
  401|403) fail "non authentifié — lancer claude puis /login" ;;
  429) w=$(cat "$c/usage.json.wait" 2>/dev/null); case "$w" in ''|*[!0-9]*) w=300 ;; *) w=$((w*2)) ;; esac
       [ "$w" -lt 300 ] && w=300; [ "$w" -gt 3600 ] && w=3600; printf '%s' "$w" > "$c/usage.json.wait"
       fail "trop d’appels à l’endpoint, nouvel essai vers $(date -d "@$((now + w))" +%H:%M 2>/dev/null)"
       touch -d "@$((now + w - 300))" "$c/usage.json.err" 2>/dev/null ;;
  *) fail "endpoint indisponible (HTTP ${code:-?})" ;;
esac
exit 0`

// BackendUsage : ce qui est lu d'un backend : connexion (présence seulement) et consommation (même forme que l'admin).
type BackendUsage struct {
	Connected bool
	Usage     Usage
	Known     bool // une lecture a abouti
}

// FetchBackendUsage : relevé de la consommation dans le conteneur obj en marche (jamais démarré ici). Sans effet si un relevé récent existe.
func (e Engine) FetchBackendUsage(obj string) error {
	return e.fetchBackendUsage(obj, userUsageURL)
}

func (e Engine) fetchBackendUsage(obj, url string) error {
	_, err := e.execOut(obj, userCmdTimeout, 4<<10, nil, "sh", "-c", userUsageFetchScript, "sh", UserClaudeDir, url)
	if err != nil && !errors.Is(err, ErrOutputTooLarge) {
		return errors.New("relevé de la consommation impossible")
	}
	return nil
}

// ReadBackendUsage : relit connexion et consommation dans le conteneur obj (une exécution, sortie bornée à 64 Kio).
func (e Engine) ReadBackendUsage(obj string) (BackendUsage, error) {
	out, err := e.execOut(obj, userReadTimeout, 64<<10, nil, "sh", "-c", userUsageReadScript, "sh", UserClaudeDir)
	if err != nil && !errors.Is(err, ErrOutputTooLarge) {
		return BackendUsage{}, errors.New("lecture de la consommation impossible")
	}
	return ParseBackendUsage(string(out)), nil
}

// ParseBackendUsage : sortie de userUsageReadScript.
func ParseBackendUsage(out string) BackendUsage {
	head, body, _ := strings.Cut(out, "===J\n")
	bu := BackendUsage{Known: true}
	var errAt time.Time
	for _, l := range strings.Split(head, "\n") {
		switch {
		case l == "C1":
			bu.Connected = true
		case strings.HasPrefix(l, "M "):
			if n, err := strconv.ParseInt(strings.TrimSpace(l[2:]), 10, 64); err == nil && n > 0 {
				bu.Usage.ReadAt = time.Unix(n, 0)
			}
		case strings.HasPrefix(l, "E "):
			bu.Usage.Err = strings.TrimSpace(cleanLine(l[2:], 300))
		case strings.HasPrefix(l, "N "):
			if n, err := strconv.ParseInt(strings.TrimSpace(l[2:]), 10, 64); err == nil && n > 0 {
				errAt = time.Unix(n, 0)
			}
		}
	}
	_ = errAt
	bu.Usage.Expired = bu.Usage.Err == AuthErr
	if !bu.Usage.ReadAt.IsZero() {
		bu.Usage.Limits = ParseUsageLimits([]byte(body))
	} else {
		bu.Usage.Loading = bu.Usage.Err == ""
	}
	return bu
}

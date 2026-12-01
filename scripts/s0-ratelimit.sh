#!/bin/sh
# S0 (#291) — la consommation de claude (limites de session et de semaine) est-elle lisible avec un jeton « claude setup-token » ?
#
# USAGE (chez l'utilisateur, avec SON jeton) :
#     CLAUDE_CODE_OAUTH_TOKEN='<ton jeton setup-token>' sh scripts/s0-ratelimit.sh [count|message]
#   count   (défaut) : POST /v1/messages/count_tokens — compte les jetons d'un message d'un caractère, ne génère rien.
#   message          : POST /v1/messages, plus petit modèle, max_tokens = 1 — UNE génération d'un jeton (consomme un quota infime).
#   Lance « count » d'abord ; « message » ensuite seulement si « count » ne rend aucun en-tête de limite.
#
# CE QUE LE SCRIPT AFFICHE — et rien d'autre :
#   - le code HTTP de la réponse ;
#   - les en-têtes de réponse dont le nom commence par « anthropic-ratelimit- » (noms et valeurs : taux, fenêtres, dates de réinitialisation ; aucun secret).
#   Jamais le corps de la réponse, jamais un en-tête d'authentification, jamais le jeton.
#
# SÛRETÉ DU JETON :
#   - lu UNIQUEMENT dans la variable d'environnement CLAUDE_CODE_OAUTH_TOKEN (jamais en argument de ce script) ;
#   - transmis à curl par son entrée standard (« --config - », ligne « header = … » écrite par printf, une commande intégrée au shell) : il n'est ni dans l'argv de curl
#     (donc ni dans « ps » ni dans /proc/<pid>/cmdline), ni dans un fichier, ni dans l'historique ;
#   - jamais affiché ; « set +x » est forcé ; les fichiers temporaires (0700, sans le jeton) sont supprimés à la sortie ;
#   - forme vérifiée avant tout appel : lettres, chiffres, « - » et « _ » seulement.
#
# VARIABLES FACULTATIVES (essais) : CL_S0_URL (racine de l'API, défaut https://api.anthropic.com — le faux serveur des tests),
#   CL_S0_MODEL (défaut claude-haiku-4-5).
set +x
umask 077
mode="${1:-count}"
case "$mode" in count|message) ;; *) echo "usage : CLAUDE_CODE_OAUTH_TOKEN=… sh $0 [count|message]" >&2; exit 2 ;; esac
tok="${CLAUDE_CODE_OAUTH_TOKEN:-}"
if [ -z "$tok" ]; then echo "CLAUDE_CODE_OAUTH_TOKEN est vide : exporte ton jeton setup-token dans cette variable" >&2; exit 2; fi
case "$tok" in *[!A-Za-z0-9_-]*) echo "forme du jeton invalide (lettres, chiffres, - et _ seulement)" >&2; exit 2 ;; esac
command -v curl >/dev/null 2>&1 || { echo "curl est requis" >&2; exit 2; }

base="${CL_S0_URL:-https://api.anthropic.com}"
model="${CL_S0_MODEL:-claude-haiku-4-5}"
tmp=$(mktemp -d "${TMPDIR:-/tmp}/s0-ratelimit.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

if [ "$mode" = count ]; then
  url="$base/v1/messages/count_tokens"
  beta="oauth-2025-04-20,token-counting-2024-11-01"
  body='{"model":"'"$model"'","system":"You are Claude Code, Anthropic'"'"'s official CLI for Claude.","messages":[{"role":"user","content":"."}]}'
else
  url="$base/v1/messages"
  beta="oauth-2025-04-20"
  body='{"model":"'"$model"'","max_tokens":1,"system":"You are Claude Code, Anthropic'"'"'s official CLI for Claude.","messages":[{"role":"user","content":"."}]}'
fi

# le jeton ne passe que par l'entrée standard de curl ; les autres en-têtes (non secrets) sont en argument
code=$(printf 'header = "Authorization: Bearer %s"\n' "$tok" | curl -sS -m 30 --config - \
  -X POST "$url" \
  -H "anthropic-version: 2023-06-01" -H "anthropic-beta: $beta" -H "content-type: application/json" \
  -H "user-agent: claude-cli/s0-ratelimit" \
  --data "$body" -D "$tmp/headers" -o /dev/null -w '%{http_code}' 2>"$tmp/err")
rc=$?
tok=""
if [ "$rc" -ne 0 ]; then
  echo "requête impossible (curl code $rc) : $(head -n 1 "$tmp/err" | head -c 200)" >&2
  exit 1
fi
echo "mode : $mode"
echo "HTTP $code"
n=0
# seulement les en-têtes anthropic-ratelimit-* (sans casse, fins de ligne CRLF retirées)
while IFS= read -r l; do
  l=$(printf '%s' "$l" | tr -d '\r')
  case "$(printf '%s' "$l" | tr 'A-Z' 'a-z')" in
    anthropic-ratelimit-*) printf '%s\n' "$l"; n=$((n+1)) ;;
  esac
done < "$tmp/headers"
[ "$n" -gt 0 ] || echo "(aucun en-tête anthropic-ratelimit-* dans la réponse)"
exit 0

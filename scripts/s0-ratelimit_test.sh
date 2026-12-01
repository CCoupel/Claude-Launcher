#!/bin/sh
# Test de scripts/s0-ratelimit.sh avec un FAUX serveur local (python3) : mécanique seulement, aucun vrai jeton, aucun appel réseau externe.
#   - le code HTTP et les en-têtes anthropic-ratelimit-* sont affichés, rien d'autre (ni le corps, ni un autre en-tête) ;
#   - le jeton canari n'est ni dans la sortie, ni dans « ps » PENDANT la requête, ni dans un fichier temporaire ; le serveur le reçoit bien (Authorization) ;
#   - formes refusées avant tout appel ; mode inconnu refusé.
# Usage : sh scripts/s0-ratelimit_test.sh   (code de sortie 0 : tout est bon)
set -u
here=$(cd "$(dirname "$0")" && pwd)
command -v python3 >/dev/null 2>&1 || { echo "SKIP : python3 absent"; exit 0; }
work=$(mktemp -d "${TMPDIR:-/tmp}/s0test.XXXXXX"); trap 'kill "$srv" 2>/dev/null; rm -rf "$work"' EXIT
PAT=$(printf 'CANARY%s' S0TEST) # motif reconstruit : ce fichier ne contient pas le canari d'une seule pièce (ps verrait sa propre ligne de commande)
CAN="sk-ant-oat01-$PAT-abcdef0123456789"
cat > "$work/srv.py" <<PY
import http.server, sys, time
class H(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        n = int(self.headers.get('content-length', 0)); self.rfile.read(n)
        open('$work/req.txt', 'a').write(self.command + ' ' + self.path + '\n' + str(self.headers))
        time.sleep(1.2)
        self.send_response(200)
        self.send_header('anthropic-ratelimit-unified-5h-utilization', '0.42')
        self.send_header('Anthropic-RateLimit-Unified-7d-Reset', '1767225600')
        self.send_header('x-secret-other', 'NE-DOIT-PAS-APPARAITRE')
        self.send_header('content-type', 'application/json'); self.end_headers()
        self.wfile.write(b'{"corps":"NE-DOIT-PAS-APPARAITRE"}')
    def log_message(self, *a): pass
s = http.server.HTTPServer(('127.0.0.1', 0), H)
open('$work/port', 'w').write(str(s.server_address[1]))
s.serve_forever()
PY
python3 "$work/srv.py" & srv=$!
i=0; while [ ! -s "$work/port" ] && [ $i -lt 50 ]; do sleep 0.1; i=$((i+1)); done
port=$(cat "$work/port"); fail=0
ko() { echo "ÉCHEC : $*"; fail=1; }

for mode in count message; do
  : > "$work/ps.txt"
  ( CLAUDE_CODE_OAUTH_TOKEN="$CAN" CL_S0_URL="http://127.0.0.1:$port" sh "$here/s0-ratelimit.sh" $mode > "$work/out.txt" 2> "$work/err.txt" ) &
  p=$!
  # « ps » pendant la requête (le serveur attend 1,2 s)
  for _ in 1 2 3 4 5 6; do sleep 0.15; ps -eo args >> "$work/ps.txt" 2>/dev/null; done
  wait $p || ko "$mode : code de sortie non nul : $(cat "$work/err.txt")"
  grep -q '^HTTP 200$' "$work/out.txt" || ko "$mode : code HTTP absent"
  grep -qi '^anthropic-ratelimit-unified-5h-utilization: 0.42' "$work/out.txt" || ko "$mode : en-tête 5h absent"
  grep -qi '^Anthropic-RateLimit-Unified-7d-Reset: 1767225600' "$work/out.txt" || ko "$mode : en-tête 7d absent"
  grep -q 'NE-DOIT-PAS-APPARAITRE' "$work/out.txt" && ko "$mode : corps ou autre en-tête affiché"
  grep -q "$PAT" "$work/out.txt" "$work/err.txt" && ko "$mode : jeton dans la sortie"
  if grep -q "$PAT" "$work/ps.txt"; then ko "$mode : jeton visible dans ps : $(grep "$PAT" "$work/ps.txt" | head -2 | cut -c1-160)"; fi
  grep -q "Authorization: Bearer $CAN" "$work/req.txt" || ko "$mode : le serveur n'a pas reçu le jeton"
done
grep -q '^POST /v1/messages/count_tokens' "$work/req.txt" || ko "URL count_tokens"
grep -q '^POST /v1/messages$' "$work/req.txt" || ko "URL messages"
grep -qi 'anthropic-beta: oauth-2025-04-20' "$work/req.txt" || ko "en-tête anthropic-beta"

# formes refusées avant tout appel ; sans jeton ; mode inconnu
n0=$(grep -c '^POST' "$work/req.txt")
CLAUDE_CODE_OAUTH_TOKEN='a b"c' CL_S0_URL="http://127.0.0.1:$port" sh "$here/s0-ratelimit.sh" >/dev/null 2>&1 && ko "jeton à forme invalide accepté"
CLAUDE_CODE_OAUTH_TOKEN='' CL_S0_URL="http://127.0.0.1:$port" sh "$here/s0-ratelimit.sh" >/dev/null 2>&1 && ko "jeton vide accepté"
CLAUDE_CODE_OAUTH_TOKEN="$CAN" CL_S0_URL="http://127.0.0.1:$port" sh "$here/s0-ratelimit.sh" bidon >/dev/null 2>&1 && ko "mode inconnu accepté"
[ "$(grep -c '^POST' "$work/req.txt")" = "$n0" ] || ko "une requête est partie malgré un refus"
ls "$work" | grep -q '^s0-ratelimit' && ko "fichier temporaire resté"
ls "${TMPDIR:-/tmp}" 2>/dev/null | grep -q '^s0-ratelimit\.' && ko "dossier temporaire resté"
[ $fail = 0 ] && echo "OK : s0-ratelimit.sh" || exit 1

#!/bin/sh
# Test de la garde réseau : une requête HTTPS vers un hôte externe passant par le proxy factice est ENREGISTRÉE et refusée ; une requête vers la boucle locale n'y passe pas.
set -u
here=$(cd "$(dirname "$0")" && pwd)
command -v python3 >/dev/null 2>&1 && command -v curl >/dev/null 2>&1 || { echo "SKIP : python3 ou curl absent"; exit 0; }
w=$(mktemp -d "${TMPDIR:-/tmp}/ngtest.XXXXXX"); trap 'kill $p 2>/dev/null; rm -rf "$w"' EXIT
python3 "$here/netguard-proxy.py" "$w/log" "$w/port" & p=$!
i=0; while [ ! -s "$w/port" ] && [ $i -lt 50 ]; do sleep 0.1; i=$((i+1)); done
px="http://127.0.0.1:$(cat "$w/port")"
HTTPS_PROXY=$px curl -s -m 5 -o /dev/null https://api.anthropic.com/x 2>/dev/null
http_proxy=$px curl -s -m 5 -o /dev/null http://externe.example.test/x 2>/dev/null
no_proxy=127.0.0.1,localhost http_proxy=$px curl -s -m 2 -o /dev/null http://127.0.0.1:9/x 2>/dev/null
fail=0
grep -q 'CONNECT api.anthropic.com:443' "$w/log" || { echo "ÉCHEC : CONNECT externe non enregistré"; fail=1; }
grep -q 'GET externe.example.test' "$w/log" || { echo "ÉCHEC : GET externe non enregistré"; fail=1; }
grep -q '127.0.0.1' "$w/log" && { echo "ÉCHEC : la boucle locale est passée par le proxy"; fail=1; }
[ $fail = 0 ] && echo "OK : netguard-proxy" || exit 1

#!/usr/bin/env bash
# Compare les skips « v8-RIEN-A-PERDRE » du code (ng2/**/*_test.go) à la liste tests/v8-skips.md : égalité exacte (test, fichier, lot).
# Usage : tests/check-v8-skips.sh [--list]   (--list : affiche les lignes du code au format du tableau)
set -euo pipefail
cd "$(dirname "$0")/.."
code() {
  grep -rn --include='*_test.go' 'v8-RIEN-A-PERDRE' ng2 | grep -v 'check-v8-skips' | while IFS= read -r l; do
    f=${l%%:*}; rest=${l#*:}; n=${rest%%:*}
    lot=$(sed -E 's/.*v8-RIEN-A-PERDRE ([^ ]+) :.*/\1/' <<<"$l")
    fn=$(head -n "$n" "$f" | grep -E '^func Test[A-Za-z0-9_]+' | tail -1 | sed -E 's/^func (Test[A-Za-z0-9_]+).*/\1/')
    echo "| $fn | ${f#ng2/} | $lot |"
  done | sort -u || true
}
if [ "${1:-}" = "--list" ]; then code; exit 0; fi
doc=$(grep -E '^\| Test[A-Za-z0-9_]+ ' tests/v8-skips.md | sort -u || true)
cur=$(code || true)
if [ "$doc" != "$cur" ]; then
  echo "tests/v8-skips.md ≠ skips du code :" >&2
  diff <(echo "$doc") <(echo "$cur") >&2 || true
  exit 1
fi
echo "v8-skips : $(echo -n "$cur" | grep -c . || true) tests, liste = code"

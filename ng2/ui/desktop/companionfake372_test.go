package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

// LOT-2.2 (#372) — compagnon de fichiers pour les faux docker qui n'en ont pas : un enveloppe devant le faux d'origine (renommé docker.base) prend en charge
// seulement ce qui concerne le compagnon (run -d --name …--files-…, ps du libellé cl.companion, inspect/start/stop/rm/exec d'un objet …--files-…, version) ;
// tout le reste passe tel quel au faux d'origine. Les scripts du compagnon sont exécutés pour de vrai sur $dir/files (cexec372, comme ut4).
const companionWrap372 = `#!/bin/bash
D="$(dirname "$0")"; S="$D/co.state"; F="$D/files"; touch "$S"; mkdir -p "$F"
args=("$@"); [ "$1" = "-H" ] && args=("${@:3}")
mine=0; case "$*" in *--files-*|*cl.companion=files*) mine=1;; esac
case "${args[0]}" in version) echo 27.0.0; exit 0;; esac
[ $mine = 1 ] || exec "$D/docker.base" "$@"
echo "COMPANION: $*" >> "$D/co.log"
lock() { while ! mkdir "$S.lock" 2>/dev/null; do sleep 0.01; done; }
unlock() { rmdir "$S.lock" 2>/dev/null; true; }
last="${args[$((${#args[@]}-1))]}"
case "${args[0]}" in
  run) name=""; labels=""; a=""; for x in "${args[@]}"; do case "$a" in --name) name="$x";; --label|-l) labels="$labels,$x";; esac; a="$x"; done
    [ -f "$F/nocompanion" ] && { echo "docker: refusé (test : compagnon impossible à créer)" >&2; exit 1; }
    lock; echo "$name|running|fake-image|${labels#,}" >> "$S"; unlock; M="$D/marks"; mkdir -p "$M"; : > "$M/ready"; echo abc123 ;;
  ps) fl=(); a=""; for x in "${args[@]}"; do [ "$a" = --filter ] && fl+=("${x#label=}"); a="$x"; done
    while IFS= read -r l; do [ -n "$l" ] || continue; ok=1; lab="${l#*|*|*|}"; for q in "${fl[@]}"; do case ",$lab," in *",$q,"*) ;; *) ok=0;; esac; done; [ $ok = 1 ] && echo "$l"; done < "$S"; exit 0 ;;
  inspect) n="$last"; l=$(grep "^$n|" "$S" | head -1); [ -n "$l" ] || { echo "Error: No such object: $n" >&2; exit 1; }
    st=$(echo "$l" | cut -d'|' -f2); lab=$(echo "$l" | cut -d'|' -f4-)
    g() { printf %s "$lab" | tr ',' '\n' | grep "^$1=" | head -1 | cut -d= -f2; }
    r=false; [ "$st" = running ] && r=true; echo "$r|$(g cl.companion.def)|$(g cl.user)|$(g cl.image)" ;;
  start) lock; sed -i "s/^$last|[a-z]*|/$last|running|/" "$S"; unlock; echo "$last" ;;
  stop) lock; sed -i "s/^$last|[a-z]*|/$last|exited|/" "$S"; unlock; echo "$last" ;;
  rm) lock; sed -i "\#^$last|#d" "$S"; unlock; echo "$last" ;;
  exec) exec bash "$D/cexec" "$F" "${args[@]}" ;;
  *) : ;;
esac
`

// ub257Companion : installe l'enveloppe du compagnon devant le faux docker du dossier dir (à appeler APRÈS tout remplacement du faux docker du test), puis crée et prépare
// le compagnon du backend de l'utilisateur uid (fixture commune : les tests de refus « compagnon absent » ne l'appellent pas).
func ub257Companion(t *testing.T, dir, uid string) {
	t.Helper()
	base := filepath.Join(dir, "docker")
	if _, err := os.Stat(filepath.Join(dir, "docker.base")); err != nil {
		if err := os.Rename(base, filepath.Join(dir, "docker.base")); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(base, []byte(companionWrap372), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cexec"), []byte(cexec372), 0o755); err != nil {
		t.Fatal(err)
	}
	ut4Companion(t, uid)
}

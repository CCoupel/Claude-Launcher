package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// LOT-2.2 (#372) — compagnon de fichiers pour les faux docker d'ouverture de projet (lotFake281, uctrFake, upgDocker, newFsDock338…) : tout fichier d'un projet passe par
// le compagnon ; une enveloppe devant le faux d'origine (dans $dir/co, devant dans le PATH) en prend le rôle (run -d …--files-…, ps du libellé cl.companion, inspect/start/stop/rm/exec d'un objet
// …--files-…, version) et exécute les VRAIS scripts du compagnon localement. Le reste passe tel quel au faux d'origine. Layout : « plat » ($dir/files = dossier du projet, ce que
// lisent ces faux), ou « arbre » ($dir/root/space/… : newFsDock338, vrai arbre sous /space) si $dir/root existe.
const coWrap372 = `#!/bin/bash
D="$(dirname "$(dirname "$0")")"; S="$D/co.state"; F="$D/files"; touch "$S"; mkdir -p "$F"
args=("$@"); [ "$1" = "-H" ] && args=("${@:3}")
mine=0; case "$*" in *--files-*|*cl.companion=files*) mine=1;; esac
case "${args[0]}" in version) echo 27.0.0; exit 0;; esac
if [ $mine = 0 ]; then
  # lecture d'un fichier du projet par le conteneur en marche (repli exec) : le vrai script
  case "${args[0]}" in exec) case "$*" in *'[ -f "$1" ] && [ ! -L "$1" ]'*) exec bash "$D/cexec" "$F" "${args[@]}" ;; esac ;; esac
  exec "$D/docker" "$@"
fi
echo "COMPANION: $*" >> "$D/co.log"
lock() { while ! mkdir "$S.lock" 2>/dev/null; do sleep 0.01; done; }
unlock() { rmdir "$S.lock" 2>/dev/null; true; }
last="${args[$((${#args[@]}-1))]}"
case "${args[0]}" in
  run) name=""; labels=""; a=""; for x in "${args[@]}"; do case "$a" in --name) name="$x";; --label|-l) labels="$labels,$x";; esac; a="$x"; done
    [ -f "$F/nocompanion" ] && { echo "docker: refusé (test : compagnon impossible à créer)" >&2; exit 1; }
    lock; echo "$name|running|fake-image|${labels#,}" >> "$S"; unlock; M="$D/marks"; [ -d "$D/root" ] && M="$D/root/marks"; mkdir -p "$M"; : > "$M/ready"; echo abc123 ;;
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

// coExec372 : exécution locale d'un script du compagnon. Layout plat : /space/PROJETS/<cat>/<proj>[/.claude-launcher] → $F ; arbre : /space → $D/root/space.
const coExec372 = `#!/bin/bash
F="$1"; shift; shift # « exec »
D="$(dirname "$F")"
while [ "${1#-}" != "$1" ]; do case "$1" in -u|-e|-w) shift 2;; *) shift;; esac; done
shift # nom du conteneur
if [ -d "$D/root" ]; then
  rw() { printf %s "$1" | sed -e "s#/var/lib/claude-launcher#$D/root/marks#g" -e "s#/space#$D/root/space#g" -e 's#\[ "\$(stat -c %u -- "\$p")" = "[0-9]*" \]#true#'; }
else
  rw() { printf %s "$1" | sed -e 's#^\.claude-launcher/##' -e 's#\$1/\.claude-launcher#$1#g' -e "s#/space/PROJETS/[^/ \"']*/[^/ \"']*/\.claude-launcher#$F#g" -e "s#/space/PROJETS/[^/ \"']*/[^/ \"']*#$F#g" -e "s#/var/lib/claude-launcher#$D/marks#g" -e "s#/space#$F/space#g" -e 's#\[ "\$(stat -c %u -- "\$p")" = "[0-9]*" \]#true#'; }
fi
A=(); for x in "$@"; do A+=("$(rw "$x")"); done
"${A[@]}"
`

// coCompanion372 : installe l'enveloppe devant le faux docker de dir (APRÈS son écriture), puis crée et prépare le compagnon du backend de e. Les tests de refus (compagnon absent)
// n'appellent pas cette fixture.
func coCompanion372(t *testing.T, dir string, e Engine) {
	t.Helper()
	// l'enveloppe est dans $dir/co, devant dans le PATH ; le faux d'origine reste $dir/docker (les tests le modifient encore après : l'enveloppe le relit à chaque appel)
	if err := os.MkdirAll(filepath.Join(dir, "co"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "co", "docker"), []byte(coWrap372), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(dir, "co")+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(dir, "cexec"), []byte(coExec372), 0o755); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(filepath.Join(dir, "root")); err == nil && st.IsDir() { // layout arbre : le dossier du projet existe (jamais créé par le compagnon)
		_ = os.MkdirAll(filepath.Join(dir, "root", "space", "PROJETS", "cat", "p"), 0o755)
	}
	e.forgetCompanion()
	t.Cleanup(e.forgetCompanion)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := e.EnsureCompanion(ctx); err != nil {
		t.Fatalf("compagnon : %v", err)
	}
}

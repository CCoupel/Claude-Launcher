package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// LOT-2.1 (#371, #363-a) — faux docker du compagnon de fichiers, placé en tête du PATH. API attendue : _work/handoff/test-writer-lot2-1-api.md.
//
// État dans $FAKE_CC (un dossier par test) :
//
//	h/<serveur>/<nom>          conteneur : « état|image|étiquettes (k=v,k=v) » (créé par `run -d`, `rm -f` l'enlève)
//	calls.log                  une ligne par appel : « <serveur> <arguments> »
//	nosubpath                  (fichier) le moteur refuse `volume-subpath` (code 125) → repli « moteur ancien »
//	engine-version             version rendue par `docker version` (défaut 27.0.0)
//	exec-block / exec-release  tant que exec-block existe et pas exec-release : `exec` signale « exec-started.<pid> » et attend
//	run-block / run-release    idem pour `run -d` (recréation en cours)
//	down                       (fichier) liste de serveurs injoignables, un par ligne
//	exec-exit                  (fichier « code[:sortie] ») : tout `exec` (sauf la sonde des marqueurs du compagnon) sort avec ce code, en écrivant « sortie » (QA Chrome 7.2.0.4)
//	subpaths                   (fichier) le montage du compagnon est le SOUS-CHEMIN <cl.user>/PROJETS du volume (v8, §5.1) : /space/PROJETS → $espace/<identité>/PROJETS ; sans ce fichier : ancien comportement (/space → $espace)
//	shared                     (fichier) le volume est PARTAGÉ : tous les serveurs voient le même $FAKE_CC/space ; sinon $FAKE_CC/space-<serveur>
//
// Les commandes `exec` et `run --rm` qui lancent `sh -c <script>` sont EXÉCUTÉES pour de vrai en réécrivant /space → dossier du serveur :
// les gardes (dossier absent, propriétaire, lien) et l'écriture atomique sont donc testées sur le vrai script, pas sur sa description.
const fakeCompanionDockerScript = `#!/bin/bash
D="$FAKE_CC"
H=local
if [ "$1" = -H ]; then H="$2"; shift 2; fi
HS=$(printf %s "$H" | tr -c 'A-Za-z0-9\n' _)
echo "$H $*" >> "$D/calls.log"
if grep -qx -- "$H" "$D/down" 2>/dev/null; then echo "Cannot connect to the Docker daemon at $H" >&2; exit 1; fi
S="$D/h/$HS"; mkdir -p "$S"
SP="$D/space-$HS"; [ -e "$D/shared" ] && SP="$D/space"
mkdir -p "$SP"
wait_for() { # $1 = bloc, $2 = lâcher
  if [ -e "$D/$1" ] && [ ! -e "$D/$2" ]; then
    : > "$D/${1%-block}-started.$$"
    while [ ! -e "$D/$2" ]; do sleep 0.01; done
  fi
}
rewrite() { local i; for i in "${!REST[@]}"; do
    if [ -n "$SUBPFX" ]; then REST[$i]="${REST[$i]//\/space\/PROJETS/$SUBPFX/PROJETS}"; else REST[$i]="${REST[$i]//\/space/$SP}"; fi
    REST[$i]="${REST[$i]//\/var\/lib\/claude-launcher/$D/marks}"; done; }
SUBPFX=""
case "$1" in
  version) cat "$D/engine-version" 2>/dev/null || echo 27.0.0 ;;
  ps)
    flt=(); a=("$@"); for ((i=0;i<${#a[@]};i++)); do [ "${a[$i]}" = --filter ] && flt+=("${a[$((i+1))]#label=}"); done
    for f in "$S"/*; do [ -e "$f" ] || continue
      n=$(basename "$f"); IFS='|' read -r st img lab < "$f"; ok=1
      for q in "${flt[@]}"; do case ",$lab," in *",$q,"*) ;; *) ok=0;; esac; done
      if [ $ok = 1 ]; then case "$*" in *"{{.Names}} {{.Labels}}"*) echo "$n $lab";; *) echo "$n|$st|$img|$lab";; esac; fi
    done; exit 0 ;;
  inspect) n="${@: -1}"; [ -e "$S/$n" ] || { echo "Error: No such object: $n" >&2; exit 1; }; IFS='|' read -r st img lab < "$S/$n"
    case "$*" in
      *"index .Config.Labels"*) k=$(printf %s "$*" | sed -n 's/.*index .Config.Labels "\([^"]*\)".*/\1/p'); for x in ${lab//,/ }; do case "$x" in "$k="*) echo "${x#*=}";; esac; done ;;
      *State.Running*) lb() { local x; for x in ${lab//,/ }; do case "$x" in "$1="*) printf %s "${x#*=}";; esac; done; }
        r=false; [ "$st" = running ] && r=true; echo "$r|$(lb cl.companion.def)|$(lb cl.user)|$(lb cl.image)" ;;
      *) echo "id-$n" ;;
    esac; exit 0 ;;
  run)
    shift; name=""; lab=""; sub=0; rm=0; img=""
    a=("$@"); for ((i=0;i<${#a[@]};i++)); do case "${a[$i]}" in
      --name) name="${a[$((i+1))]}";; --rm) rm=1;;
      -l|--label) lab="$lab,${a[$((i+1))]}";;
      --mount|-v) case "${a[$((i+1))]}" in *subpath*) sub=1;; esac;;
    esac; done
    if [ $sub = 1 ] && [ -e "$D/nosubpath" ]; then echo "docker: Error response from daemon: invalid mount config: volume-subpath is not supported by this engine" >&2; exit 125; fi
    if [ $rm = 1 ]; then # conteneur éphémère (repère de pool) : le dernier argument est le script, exécuté sur le dossier du serveur
      wait_for run-block run-release
      ci=-1; for ((i=0;i<${#a[@]};i++)); do [ "${a[$i]}" = -c ] && ci=$i && break; done
      [ $ci -ge 0 ] || { echo "fake docker : run --rm sans sh -c" >&2; exit 2; }
      REST=("sh" "-c" "${a[$((ci+1))]}" "${a[@]:$((ci+2))}"); rewrite; "${REST[@]}"; exit $?
    fi
    [ -n "$name" ] || { echo "fake docker : run sans --name" >&2; exit 2; }
    if [ -e "$S/$name" ]; then echo "docker: Error response from daemon: Conflict. The container name \"/$name\" is already in use by container abc." >&2; exit 125; fi
    wait_for run-block run-release
    printf 'running|fake-image|%s\n' "${lab#,}" > "$S/$name"; mkdir -p "$D/marks"; : > "$D/marks/ready"; echo abc123 ;;
  create) # objet d'un PROJET d'identité (LOT-1.3 : déplacement complet) : « created|image|étiquettes »
    shift; name=""; lab=""; a=("$@"); for ((i=0;i<${#a[@]};i++)); do case "${a[$i]}" in --name=*) name="${a[$i]#--name=}";; --name) name="${a[$((i+1))]}";; --label=*) lab="$lab,${a[$i]#--label=}";; esac; done
    [ -n "$name" ] || { echo "fake docker : create sans --name" >&2; exit 2; }
    if [ -e "$S/$name" ]; then echo "docker: Error response from daemon: Conflict. The container name \"/$name\" is already in use" >&2; exit 125; fi
    printf 'created|fake-image|%s\n' "${lab#,}" > "$S/$name"; echo abc123 ;;
  start) n="${@: -1}"; [ -e "$S/$n" ] || exit 1; IFS='|' read -r st img lab < "$S/$n"; printf 'running|%s|%s\n' "$img" "$lab" > "$S/$n"; echo "$n" ;;
  stop)  n="${@: -1}"; [ -e "$S/$n" ] || exit 1; IFS='|' read -r st img lab < "$S/$n"; printf 'exited|%s|%s\n' "$img" "$lab" > "$S/$n"; echo "$n" ;;
  rm)    n="${@: -1}"; rm -f "$S/$n"; echo "$n" ;;
  exec)
    shift; u=""; while [ "${1#-}" != "$1" ]; do case "$1" in -u) u="$2"; shift 2;; *) shift;; esac; done
    n="$1"; shift
    if [ ! -e "$S/$n" ]; then echo "Error response from daemon: No such container: $n" >&2; exit 1; fi
    IFS='|' read -r st img lab < "$S/$n"; [ "$st" = running ] || { echo "Error response from daemon: container is not running" >&2; exit 1; }
    echo "EXEC $H -u=$u $n" >> "$D/exec.log"
    wait_for exec-block exec-release
    if [ -s "$D/exec-exit" ]; then case "$*" in *var/lib/claude-launcher*) ;; *) IFS=: read -r xc xo < "$D/exec-exit"; [ -n "$xo" ] && printf '%s\n' "$xo"; exit "$xc" ;; esac; fi
    if [ -e "$D/subpaths" ]; then SUBPFX="$SP/$(printf %s "$lab" | tr ',' '\n' | grep '^cl.user=' | head -1 | cut -d= -f2)"; fi
    REST=("$@"); rewrite; "${REST[@]}"; exit $? ;;
  *) echo "fake docker : $*" >&2; exit 2 ;;
esac
`

// ccFake : installe le faux docker et rend son dossier d'état.
func ccFake(t *testing.T) string {
	t.Helper()
	unixOnly(t)
	bin, d := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(fakeCompanionDockerScript), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_CC", d)
	return d
}

const ccUID = "github-9"

// ccEngine : moteur d'un backend docker d'utilisateur (une machine) ; ccPool : pool de deux machines.
func ccEngine(t *testing.T) Engine {
	t.Helper()
	d := ccFake(t)
	ccTouch(t, d, "shared") // une seule machine : un seul espace $FAKE_CC/space
	e := Engine{rcBackend(t)}
	e.forgetCompanion() // le superviseur est unique par utilisateur × backend dans le processus : aucun état d'un test précédent (verrou, cache)
	t.Cleanup(e.forgetCompanion)
	return e
}

// ccHost : serveur docker de l'état du faux (la machine du backend, ou la 1re du pool).
func ccHost(e Engine) string {
	if e.B.IsPool() {
		return e.B.Hosts[0]
	}
	return e.B.Host
}

func ccPool(t *testing.T) Engine {
	t.Helper()
	ccFake(t)
	s15Setup(t)
	sp := s15Space(t, ccUID, "backends:\n  maison:\n    type: docker\n    hosts: [\"tcp://93.184.216.34:2376\", \"tcp://93.184.216.35:2376\"]\n    volume: projets-alice\n")
	bs, err := sp.LoadBackends()
	if err != nil || len(bs) == 0 {
		t.Fatalf("pool : %v", err)
	}
	e := Engine{bs[0]}
	e.forgetCompanion()
	t.Cleanup(e.forgetCompanion)
	return e
}

// ccCalls : lignes du journal des appels du faux docker, filtrées par sous-chaîne (vide = toutes).
func ccCalls(t *testing.T, d, sub string) []string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(d, "calls.log"))
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if l != "" && strings.Contains(l, sub) {
			out = append(out, l)
		}
	}
	return out
}

// ccRuns : appels `run` (création) du compagnon, et ccVerb : appels d'un verbe docker (rm, stop, start, exec).
func ccRuns(t *testing.T, d string) []string { return ccVerb(t, d, "run") }
func ccVerb(t *testing.T, d, verb string) []string {
	t.Helper()
	var out []string
	for _, l := range ccCalls(t, d, "") {
		f := strings.Fields(l)
		if len(f) > 1 && f[1] == verb && !strings.Contains(l, "set -e; cd /space; I=") { // « run --rm » de préparation de l'arborescence d'identité (#296) : pas un compagnon
			out = append(out, l)
		}
	}
	return out
}

// ccPut : pose un conteneur du compagnon (ou autre) dans l'état du faux docker.
func ccPut(t *testing.T, d, host, name, state, labels string) {
	t.Helper()
	hs := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, host)
	dir := filepath.Join(d, "h", hs)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(state+"|fake-image|"+labels+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// ccTouch / ccWaitFiles : synchronisation par fichiers, SANS sommeil fixe : attente bornée d'une condition.
func ccTouch(t *testing.T, d, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(d, name), nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func ccWaitStarted(t *testing.T, d, prefix string, n int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		m, _ := filepath.Glob(filepath.Join(d, prefix+"-started.*"))
		if len(m) >= n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d « %s » démarrés attendus, %d vus", n, prefix, len(m))
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func ccCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// ccVersion : version rendue par `docker version` du faux (« abc » = illisible).
func ccVersion(t *testing.T, d, v string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(d, "engine-version"), []byte(v+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

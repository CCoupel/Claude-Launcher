package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// LOT-1 (#405, v8.2.0) — relance automatique du compagnon de fichiers : partie `ui/desktop`. Écrits depuis le contrat contracts/user-backends.md §4 bis
// « Relance automatique après modification d'un backend » (P1 : compagnon dès l'ajout ; P2 : ancien compagnon supprimé) avant le code.
// Couplage avec l'implémentation (à ajuster ICI seulement) : companionKickDelay (délai de regroupement), companionSup.kick(id), companionSup.state[id].{pass,ctl,running,again}.
// Faux docker À ÉTAT PAR MACHINE : chaque serveur (-H) a son état ; run-block / run-release bloquent un `run` du compagnon (aucun sommeil fixe : attente bornée d'une condition).

const fake405Docker = `#!/bin/bash
D="$FAKE405"
H=local
if [ "$1" = -H ]; then H="$2"; shift 2; fi
HS=$(printf %s "$H" | tr -c 'A-Za-z0-9\n' _)
echo "$HS $*" >> "$D/calls.log"
if grep -qx -- "$H" "$D/down" 2>/dev/null; then echo "Cannot connect to the Docker daemon at $H" >&2; exit 1; fi
mkdir -p "$D/h"; S="$D/h/$HS"; touch "$S"
case "$1" in
  version) echo 27.0.0 ;;
  volume) echo v ;;
  ps)
    flt=(); a=("$@"); for ((i=0;i<${#a[@]};i++)); do [ "${a[$i]}" = --filter ] && flt+=("${a[$((i+1))]#label=}"); done
    while IFS= read -r l; do [ -n "$l" ] || continue; lab="${l#*|*|*|}"; ok=1
      for q in "${flt[@]}"; do case ",$lab," in *",$q,"*) ;; *) ok=0;; esac; done
      if [ $ok = 1 ]; then case "$*" in *"{{.Names}} {{.Labels}}"*) echo "${l%%|*} $lab";; *) echo "$l";; esac; fi
    done < "$S"; exit 0 ;;
  run)
    shift; name=""; lab=""; rm=0; a=("$@")
    for ((i=0;i<${#a[@]};i++)); do case "${a[$i]}" in --name) name="${a[$((i+1))]}";; --rm) rm=1;; -l|--label) lab="$lab,${a[$((i+1))]}";; esac; done
    [ $rm = 1 ] && exit 0
    case "$name" in *--files-*) ;; *) exit 0 ;; esac
    : > "$D/run-started.$$"
    if [ -e "$D/run-block" ] && [ ! -e "$D/run-release" ]; then while [ ! -e "$D/run-release" ]; do sleep 0.01; done; fi
    if [ -e "$D/norun" ]; then echo "docker: Error response from daemon: création refusée (test)" >&2; exit 125; fi
    printf '%s|running|fake-image|%s\n' "$name" "${lab#,}" >> "$S"; mkdir -p "$D/marks"; : > "$D/marks/ready"; echo abc123 ;;
  inspect) n="${@: -1}"; l=$(grep "^$n|" "$S" | head -1); [ -n "$l" ] || { echo "Error: No such object: $n" >&2; exit 1; }
    st=$(echo "$l" | cut -d'|' -f2); lab=$(echo "$l" | cut -d'|' -f4-)
    g() { printf %s "$lab" | tr ',' '\n' | grep "^$1=" | head -1 | cut -d= -f2; }
    case "$*" in *"index .Config.Labels"*) k=$(printf %s "$*" | sed -n 's/.*index .Config.Labels "\([^"]*\)".*/\1/p'); g "$k" ;;
      *State.Running*) r=false; [ "$st" = running ] && r=true; echo "$r|$(g cl.companion.def)|$(g cl.user)|$(g cl.image)" ;; *) echo "id-$n" ;; esac ;;
  rm) n="${@: -1}"; sed -i "\#^$n|#d" "$S"; echo "$n" ;;
  start) n="${@: -1}"; sed -i "s/^$n|[a-z]*|/$n|running|/" "$S"; echo "$n" ;;
  stop) n="${@: -1}"; sed -i "s/^$n|[a-z]*|/$n|exited|/" "$S"; echo "$n" ;;
  *) : ;;
esac
`

const (
	host405a = "tcp://93.184.216.34:2376"
	host405b = "tcp://93.184.216.35:2376"
)

type co405 struct {
	*ub257
	d  string // état du faux docker ($FAKE405)
	be string // nom du backend du test : unique par test (les superviseurs de compagnon sont globaux au processus : aucun état d'un test précédent)
}

var seq405 atomic.Int32

func hs405(h string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, h)
}

// co405Start : serveur (alice = github-1111) avec le faux docker par machine devant le PATH ; la passe de la minute et la première passe sont repoussées à 1 h :
// SEUL un déclenchement (écriture de backends.yaml ou du coffre) peut créer un compagnon pendant le test.
func co405Start(t *testing.T) *co405 {
	t.Helper()
	unixOnly(t)
	restoreFirst, restoreEvery := companionFirst.Set(time.Hour), companionEvery.Set(time.Hour)
	t.Cleanup(func() { companionFirst.Set(restoreFirst); companionEvery.Set(restoreEvery) })
	u := ub257Start(t)
	companionKickDelay.Set(2 * time.Second) // ub16Start l'a repoussé à 1 h (restauré par son nettoyage) : ces tests vérifient le délai réel du déclenchement
	if err := os.WriteFile(filepath.Join(u.dir, "docker"), []byte(fake405Docker), 0o755); err != nil {
		t.Fatal(err)
	}
	d := t.TempDir()
	t.Setenv("FAKE405", d)
	c := &co405{ub257: u, d: d, be: fmt.Sprintf("d%d", seq405.Add(1))}
	// RunWeb a déjà démarré (ub257Start) avec la minute d'origine : les tuns sont relus à chaque tour de boucle seulement ; la 1re passe a lieu après 5 s au plus tôt, hors test.
	return c
}

func (c *co405) calls() []string {
	b, _ := os.ReadFile(filepath.Join(c.d, "calls.log"))
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// objs : lignes d'état du faux pour une machine (compagnons présents).
func (c *co405) objs(host string) []string {
	b, _ := os.ReadFile(filepath.Join(c.d, "h", hs405(host)))
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func (c *co405) started() int {
	m, _ := filepath.Glob(filepath.Join(c.d, "run-started.*"))
	return len(m)
}

func (c *co405) touch(t *testing.T, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(c.d, name), nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func (c *co405) wait(t *testing.T, what string, max time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(max)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("délai dépassé (%s) — appels du faux docker :\n%s", what, strings.Join(c.calls(), "\n"))
		}
		time.Sleep(5 * time.Millisecond) // sondage borné d'une condition, pas une attente fixe
	}
}

func (c *co405) add(t *testing.T, name, host string) (string, map[string]any, string) {
	t.Helper()
	mt, _, _ := cr258{c.ub257}.model(t, "alice")
	return c.call(t, "alice", "userBackendAdd", map[string]any{"backend": map[string]any{"name": name, "type": "docker", "host": host, "volume": "v"}, "secrets": map[string]any{}, "mtime": mt})
}

func (c *co405) companionState(t *testing.T, backend string) map[string]any {
	t.Helper()
	_, res, _ := c.call(t, "alice", "backendStates", map[string]any{})
	st, _ := res["states"].(map[string]any)
	b, _ := st[backend].(map[string]any)
	co, _ := b["companion"].(map[string]any)
	return co
}

func compName405(backend string) string { return core.CompanionObjName("github-1111", backend) }

// ── P1 : dès l'ajout, sans projet, en tâche de fond ────────────────────────

func TestAjoutSansProjetCreeLeCompagnonEnTacheDeFond405(t *testing.T) {
	c := co405Start(t)
	c.touch(t, "run-block") // la création du compagnon est bloquée : si l'ajout l'attendait, il ne rendrait jamais la main
	done := make(chan struct{})
	var raw, errMsg string
	var res map[string]any
	go func() {
		raw, res, errMsg = c.add(t, c.be, host405a)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("(P1) userBackendAdd attend le compagnon : il doit répondre sans l'attendre")
	}
	if errMsg != "" || res["ok"] != true {
		t.Fatalf("ajout refusé : %s", raw)
	}
	if n := len(c.objs(host405a)); n != 0 {
		t.Fatalf("la réponse ne doit pas dépendre du compagnon (création encore bloquée), %d objet(s)", n)
	}
	// la passe déclenchée démarre toute seule, au plus 2 s (+ marge) après l'écriture, sans projet ni minute
	c.wait(t, "création du compagnon lancée (déclenchement ≤ 2 s)", 8*time.Second, func() bool { return c.started() >= 1 })
	c.touch(t, "run-release")
	c.wait(t, "compagnon créé", 10*time.Second, func() bool { return len(c.objs(host405a)) == 1 })
	o := c.objs(host405a)[0]
	if !strings.HasPrefix(o, compName405(c.be)+"|") || !strings.Contains(o, "cl.companion=files") || !strings.Contains(o, "cl.user=github-1111") || !strings.Contains(o, "cl.backend="+c.be) {
		t.Errorf("compagnon du backend d1 de l'utilisatrice attendu : %q", o)
	}
	c.wait(t, "la fiche du backend montre le compagnon en démarrage puis en marche", 10*time.Second, func() bool {
		st := c.companionState(t, c.be)
		return st["state"] == "running" || st["state"] == "starting"
	})
}

// P1 : backend mal configuré — ajout ni bloqué ni annulé, compagnon en erreur visible avec sa cause, « Recréer » reprend la main.
func TestAjoutMalConfigureEnregistreEtMontreLErreur405(t *testing.T) {
	c := co405Start(t)
	c.touch(t, "norun") // le moteur refuse de créer le compagnon
	raw, res, e := c.add(t, c.be, host405a)
	if e != "" || res["ok"] != true {
		t.Fatalf("(P1) l'ajout n'est jamais bloqué par le compagnon : %s", raw)
	}
	y, _ := yamlOf(t, "github-1111")
	if !strings.Contains(y, `"`+c.be+`":`) {
		t.Fatalf("le backend reste enregistré malgré l'erreur du compagnon : %q", y)
	}
	c.wait(t, "compagnon en erreur visible", 10*time.Second, func() bool {
		st := c.companionState(t, c.be)
		return st != nil && st["state"] == "error"
	})
	st := c.companionState(t, c.be)
	if msg, _ := st["msg"].(string); msg == "" {
		t.Errorf("l'état error nomme sa cause : %v", st)
	}
	if y2, _ := yamlOf(t, "github-1111"); !strings.Contains(y2, `"`+c.be+`":`) {
		t.Error("aucun retrait du backend après l'erreur")
	}
	if strings.Contains(strings.ToLower(raw), "refusée (test)") {
		t.Errorf("la réponse d'ajout ne porte jamais le texte brut du moteur : %s", raw)
	}
	// la cause est corrigée : « ↻ Recréer » fonctionne toujours
	if err := os.Remove(filepath.Join(c.d, "norun")); err != nil {
		t.Fatal(err)
	}
	_, rr, e2 := c.call(t, "alice", "backendCompanionRecreate", map[string]any{"backend": c.be})
	if e2 != "" || rr["ok"] != true {
		t.Fatalf("« Recréer » : %v %s", rr, e2)
	}
	c.wait(t, "compagnon créé après Recréer", 10*time.Second, func() bool { return len(c.objs(host405a)) == 1 })
}

// ── suppression du backend : sans attendre la minute ───────────────────────

func TestSuppressionDuBackendSupprimeLeCompagnonSansAttendreLaMinute405(t *testing.T) {
	c := co405Start(t)
	if _, res, e := c.add(t, c.be, host405a); e != "" || res["ok"] != true {
		t.Fatalf("ajout : %v %s", res, e)
	}
	c.wait(t, "compagnon créé", 10*time.Second, func() bool { return len(c.objs(host405a)) == 1 })
	if _, res, e := c.call(t, "alice", "userBackendRemove", map[string]any{"name": c.be}); e != "" || res["ok"] == false {
		t.Fatalf("retrait : %v %s", res, e)
	}
	// minute et première passe repoussées à 1 h (co405Start) : seule la passe déclenchée peut supprimer
	c.wait(t, "compagnon supprimé (drain) dans les secondes qui suivent", 15*time.Second, func() bool { return len(c.objs(host405a)) == 0 })
}

// ── P2 : changement d'emplacement ──────────────────────────────────────────

func changeHost405(t *testing.T, c *co405, to string) {
	t.Helper()
	_, _, m := ed255Do(t, c.s, "alice", "configModel", map[string]any{"kind": "backends.yaml"})
	mt, _ := m["mtime"].(string)
	ch := []core.ConfigChange{{Op: "set", At: []string{"backends", c.be, "host"}, Value: to}}
	raw, errMsg, res := ed255Do(t, c.s, "alice", "configApply", map[string]any{"kind": "backends.yaml", "path": "", "mtime": mt, "changes": ch})
	if errMsg != "" || res["saved"] != true {
		t.Fatalf("changement d'adresse refusé : %s", raw)
	}
}

func TestChangementDAdresseSupprimeAncienSitePuisCreeSurLeNouveau405(t *testing.T) {
	c := co405Start(t)
	if _, res, e := c.add(t, c.be, host405a); e != "" || res["ok"] != true {
		t.Fatalf("ajout : %v %s", res, e)
	}
	c.wait(t, "compagnon sur l'ancien site", 10*time.Second, func() bool { return len(c.objs(host405a)) == 1 })
	changeHost405(t, c, host405b)
	c.wait(t, "ancien compagnon supprimé ET nouveau créé", 15*time.Second, func() bool { return len(c.objs(host405a)) == 0 && len(c.objs(host405b)) == 1 })
	if o := c.objs(host405b)[0]; !strings.HasPrefix(o, compName405(c.be)+"|") {
		t.Errorf("le nouveau compagnon est celui du backend d1 : %q", o)
	}
	// suppression ciblée : jamais un objet hors du filtre cl.companion + cl.user + cl.backend (un projet de la même machine reste)
	for _, l := range c.calls() {
		if f := strings.Fields(l); len(f) > 1 && f[1] == "rm" && !strings.Contains(l, "--files-") {
			t.Errorf("seul le compagnon est supprimé : %s", l)
		}
	}
}

// P2 : l'ancien site injoignable ne bloque pas le nouveau ; l'échec est journalisé et audité (cause site, old = site, jamais de secret).
func TestAncienSiteInjoignableNeBloquePasLeNouveau405(t *testing.T) {
	c := co405Start(t)
	if _, res, e := c.add(t, c.be, host405a); e != "" || res["ok"] != true {
		t.Fatalf("ajout : %v %s", res, e)
	}
	c.wait(t, "compagnon sur l'ancien site", 10*time.Second, func() bool { return len(c.objs(host405a)) == 1 })
	if err := os.WriteFile(filepath.Join(c.d, "down"), []byte(host405a+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changeHost405(t, c, host405b)
	c.wait(t, "nouveau site créé malgré l'ancien injoignable", 15*time.Second, func() bool { return len(c.objs(host405b)) == 1 })
	var audit string
	c.wait(t, "échec de suppression audité (cause site)", 10*time.Second, func() bool {
		audit = strings.Join(c.s.stdout.all(), "\n")
		return strings.Contains(audit, "backend.companion.recreate") && strings.Contains(audit, "site")
	})
	for _, bad := range []string{"vault", "kubeconfig", "password"} {
		for _, l := range c.s.stdout.all() {
			if strings.Contains(l, "backend.companion.recreate") && strings.Contains(strings.ToLower(l), bad) {
				t.Errorf("audit sans secret : %q contient %q", l, bad)
			}
		}
	}
}

// Une réponse d'écriture ne s'allonge pas : configApply rend sans attendre une création bloquée.
func TestReponseDeConfigApplyNonAllongee405(t *testing.T) {
	c := co405Start(t)
	if _, res, e := c.add(t, c.be, host405a); e != "" || res["ok"] != true {
		t.Fatalf("ajout : %v %s", res, e)
	}
	c.wait(t, "compagnon sur le site a", 10*time.Second, func() bool { return len(c.objs(host405a)) == 1 })
	c.touch(t, "run-block")
	done := make(chan struct{})
	go func() { changeHost405(t, c, host405b); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("configApply attend le compagnon du nouveau site : sa réponse ne doit pas s'allonger")
	}
	c.touch(t, "run-release")
}

// ── regroupement et une passe à la fois (superviseur direct, -race) ────────

func sup405(t *testing.T, c *co405) (*companionSup, *spaceHub) {
	t.Helper()
	if _, res, e := c.add(t, c.be, host405a); e != "" || res["ok"] != true {
		t.Fatalf("ajout : %v %s", res, e)
	}
	c.wait(t, "compagnon créé par le serveur", 10*time.Second, func() bool { return len(c.objs(host405a)) == 1 })
	// repartir d'une machine vide : le superviseur de test crée « son » compagnon
	_ = os.WriteFile(filepath.Join(c.d, "h", hs405(host405a)), nil, 0o644)
	for _, m := range []string{"run-started.*"} {
		g, _ := filepath.Glob(filepath.Join(c.d, m))
		for _, f := range g {
			_ = os.Remove(f)
		}
	}
	id, err := core.NewIdentity("github-1111")
	if err != nil {
		t.Fatal(err)
	}
	h := &spaceHub{}
	return newCompanionSup(h, func() []knownIdentity { return []knownIdentity{{sp: id, login: "alice"}} }), h
}

func passes405(s *companionSup) (pass int, running, again bool) {
	s.mu.Lock()
	st := s.state["github-1111"]
	s.mu.Unlock()
	if st == nil {
		return 0, false, false
	}
	st.mu.Lock()
	pass = st.pass
	st.mu.Unlock()
	st.ctl.Lock()
	running, again = st.running, st.again
	st.ctl.Unlock()
	return
}

func TestEnregistrementsRapprochesUneSeulePasse405(t *testing.T) {
	c := co405Start(t)
	s, _ := sup405(t, c)
	defer companionKickDelay.Set(companionKickDelay.Set(300 * time.Millisecond))
	for i := 0; i < 10; i++ { // dix écritures rapprochées de la même identité
		s.kick("github-1111")
	}
	c.wait(t, "une passe faite", 10*time.Second, func() bool { p, run, _ := passes405(s); return p >= 1 && !run })
	if p, _, _ := passes405(s); p != 1 {
		t.Errorf("10 écritures rapprochées : une seule passe, %d vue(s)", p)
	}
	if n := len(c.objs(host405a)); n != 1 {
		t.Errorf("un seul compagnon créé : %d", n)
	}
	// un déclenchement d'une autre identité ne lance rien pour celle-ci
	s.kick("github-9999")
	if p, _, _ := passes405(s); p != 1 {
		t.Errorf("une autre identité ne déclenche pas cette passe : %d", p)
	}
}

func TestUnePasseALaFoisParIdentiteRejoueeALaFin405(t *testing.T) {
	c := co405Start(t)
	s, _ := sup405(t, c)
	defer companionKickDelay.Set(companionKickDelay.Set(20 * time.Millisecond))
	c.touch(t, "run-block") // la 1re passe reste bloquée dans la création du compagnon
	s.kick("github-1111")
	c.wait(t, "1re passe bloquée en création", 10*time.Second, func() bool { return c.started() == 1 })
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ { // déclenchements arrivés PENDANT la passe (et la passe de la minute simulée)
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.kick("github-1111")
		}()
	}
	wg.Wait()
	id, _ := core.NewIdentity("github-1111")
	go s.passOne(t.Context(), knownIdentity{sp: id, login: "alice"}) // la minute tombe aussi pendant la passe
	c.wait(t, "demande de rejeu enregistrée (jamais une 2e passe en parallèle)", 10*time.Second, func() bool { _, run, again := passes405(s); return run && again })
	if n := c.started(); n != 1 {
		t.Fatalf("une passe à la fois : 1 création en cours, %d vue(s) en parallèle", n)
	}
	c.touch(t, "run-release")
	c.wait(t, "passe terminée puis rejouée une fois", 15*time.Second, func() bool { p, run, _ := passes405(s); return p >= 2 && !run })
	if n := len(c.objs(host405a)); n != 1 {
		t.Errorf("un seul compagnon à la fin (le rejeu ne crée pas de doublon) : %d", n)
	}
}

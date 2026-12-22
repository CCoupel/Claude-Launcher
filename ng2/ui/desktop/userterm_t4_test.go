package desktop

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// LOT-3.2 jalon 4 (test-writer) — Ouvrir / approbation scellée / terminal / Fermer d'un projet d'UTILISATEUR par l'API web (RunWeb, mode
// proxy). Écrits depuis le contrat (§5, §6, §6 bis, §9) et le handoff de dev-backend (formes : open{path} → {tab}, évènement « envTrust »,
// envTrustAnswer{path,choice,sha}, close/forceClose, refreshProject). Faux docker À ÉTAT (conteneurs, fichiers du projet) qui relaie les
// « exec … tmux » vers un vrai tmux sur une socket privée ; aucun vrai projet, canaris CANARY-….

type ut4 struct {
	*ub257
	files string // fichiers du projet (env.yaml, trust.json…)
	state string // état des conteneurs
	sock  string
}

func ut4Start(t *testing.T) *ut4 { return ut4StartWith(t, "") }

// ut4StartWith : extra = branche supplémentaire du « case » de exec du faux docker (avant le cas par défaut).
func ut4StartWith(t *testing.T, extra string) *ut4 { return ut4StartOpt(t, extra, true) }

// ut4StartOpt : companion faux = le compagnon de fichiers des backends est créé et prêt (cas général, LOT-2.2) ; faux pour les tests de refus « compagnon absent ».
func ut4StartOpt(t *testing.T, extra string, companion bool) *ut4 {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux absent")
	}
	// canaris : rien du launcher / de l'admin ne doit atteindre un conteneur d'utilisateur
	for k, v := range map[string]string{"GH_TOKEN": "CANARY-gh-1", "GITHUB_TOKEN": "CANARY-gh-2", "ANTHROPIC_API_KEY": "CANARY-ant-3", "CLAUDE_CODE_OAUTH_TOKEN": "CANARY-oauth-4",
		"CL_DESKTOP_TOKEN": "CANARY-tok-5", "CLAUDE_OPTIONS": "--dangerously CANARY-opt-6"} {
		t.Setenv(k, v)
	}
	u := &ut4{ub257: ub257Start(t)}
	u.sock = fmt.Sprintf("cl-t4-%d", time.Now().UnixNano())
	t.Cleanup(func() { _ = exec.Command("tmux", "-L", u.sock, "kill-server").Run() })
	u.files = filepath.Join(u.dir, "files")
	_ = os.MkdirAll(u.files, 0o755)
	u.state = filepath.Join(u.dir, "state")
	script := `#!/bin/sh
[ "$1" = "-H" ] && shift 2
echo "ARGV: $*" >> "` + u.dir + `/calls.log"
env | grep CANARY | sed 's/^/ENV: /' >> "` + u.dir + `/calls.log"
S="` + u.state + `"; F="` + u.files + `"; touch "$S"
lock() { while ! mkdir "$S.lock" 2>/dev/null; do sleep 0.01; done; }  # « sed -i » et « >> » concurrents (ouvertures en tâche de fond) ne perdent plus de ligne d'état
unlock() { rmdir "$S.lock" 2>/dev/null; true; } # le statut de la commande ne dépend jamais du verrou (tests concurrents : dossier déjà retiré)
prev=""; prev2=""
for a in "$@"; do prev2="$prev"; prev="$a"; done
[ "$1" = ps ] && [ -f "$S.psfail" ] && { echo "Cannot connect to the Docker daemon" >&2; exit 1; } # LOT-1.4 : lecture du backend en panne (psfail)
case "$1" in
  create)
    [ -f "$F/pullfail" ] && { echo "Error response from daemon: pull access denied (test #419 : tirage de l'image impossible)" >&2; exit 1; } # #419 : image introuvable
    name=""; labels=""
    for a in "$@"; do case "$a" in --name=*) name="${a#--name=}" ;; --label=*) labels="$labels,${a#--label=}" ;; esac; done
    lock; echo "$name|created|img|${labels#,}" >> "$S"; unlock; echo id ;;
  ps) case "$*" in *"--filter name="*"{{.Names}}"*) nm=""; a=""; for x in "$@"; do [ "$a" = --filter ] && nm="${x#name=}"; a="$x"; done; awk -F"|" -v n="$nm" 'index($1,n){print $1}' "$S" 2>/dev/null; true ;; *cl.companion=files*) fl=""; a=""; for x in "$@"; do [ "$a" = --filter ] && fl="$fl ${x#label=}"; a="$x"; done
      touch "$S.co"; while IFS= read -r l; do [ -n "$l" ] || continue; ok=1; lab="${l#*|*|*|}"; for q in $fl; do case ",$lab," in *",$q,"*) ;; *) ok=0;; esac; done; [ $ok = 1 ] && echo "$l"; done < "$S.co"; true ;;
    *State*) cat "$S" ;; *) awk -F"|" '{print $1" "$4}' "$S" ;; esac ;;
  run) # LOT-2.2 : le compagnon de fichiers est créé par « run -d --name <…>--files-<…> » ; il tourne tout de suite, prêt
    name=""; labels=""; a=""; for x in "$@"; do case "$a" in --name) name="$x";; --label|-l) labels="$labels,$x";; esac; a="$x"; done
    [ -f "$F/nocompanion" ] && { echo "docker: refusé (test : compagnon impossible à créer)" >&2; exit 1; }
    case "$name" in *--files-*) lock; echo "$name|running|fake-image|${labels#,}" >> "$S.co"; unlock; M="$(dirname "$F")/marks"; mkdir -p "$M"; : > "$M/ready"; echo abc123 ;; *) : ;; esac ;;
  start) lock; sed -i "s/^$2|created|/$2|running|/; s/^$2|exited|/$2|running|/" "$S"; unlock ;;
  rename) lock; sed -i "s/^$2|/$3|/" "$S"; unlock ;; # #419 : le retour arrière de la recréation rend son nom à l'ancien
  stop) [ -f "$F/stopfail" ] && exit 1; lock; sed -i "s/^$2|running|/$2|exited|/" "$S"; unlock ;;
  rm) n=""; for a in "$@"; do case "$a" in rm|-f|-v) ;; *) n="$a" ;; esac; done; [ -n "$n" ] && { lock; sed -i "\\#^$n|#d" "$S"; [ -f "$S.co" ] && sed -i "\\#^$n|#d" "$S.co"; unlock; } ;;
  inspect) shift; [ "$1" = "-f" ] && { n="$3"; f="$2"; } || n="$1"
    case "$n" in *--files-*) # compagnon : état à part ($S.co), pour ne jamais se mêler aux conteneurs de projets
      l=$(grep "^$n|" "$S.co" | head -1); [ -n "$l" ] || { echo "Error: No such object: $n" >&2; exit 1; }
      lab=$(echo "$l" | cut -d'|' -f4-); g() { printf %s "$lab" | tr ',' '\n' | grep "^$1=" | head -1 | cut -d= -f2; }
      r=false; echo "$l" | grep -q "|running|" && r=true; echo "$r|$(g cl.companion.def)|$(g cl.user)|$(g cl.image)"; exit 0 ;; esac
    grep -q "^$n|" "$S" || { echo "Error: No such object: $n" >&2; exit 1; }
    case "$f" in *cl.boot*) l=$(grep "^$n|" "$S" | head -1 | tr ',' '\n' | grep '^cl.boot=' | cut -d= -f2); if grep -q "^$n|running|" "$S"; then echo "$l|true"; else echo "$l|false"; fi ;; *Labels*) grep "^$n|" "$S" | head -1 | tr ',' '\n' | grep '^cl.user=' | cut -d= -f2 ;; *Created*) [ -f "$F/execfail" ] && exit 3; cat "$F/created" 2>/dev/null || echo T0 ;; "{{.State.Running}}") if grep -q "^$n|running|" "$S"; then echo true; else echo false; fi ;; *) echo true ;; esac ;; # État.Running : l'état réel (F2, relecture avant une recréation)
  cp) [ -f "$F/state.json" ] && tar -C "$F" -cf - state.json || exit 1 ;;
  exec)
    ctr=""; for a in "$@"; do case "$a" in cl-*) ctr="$a"; break ;; esac; done
    case "$ctr" in *--files-*) exec bash "` + filepath.Join(u.dir, "cexec") + `" "$F" "$@" ;; esac # compagnon : le vrai script, exécuté sur les fichiers du faux
    case "$*" in *"IFS= read -r t"*|*".cl-env."*) cat >> "$F/stdin.log" ;; esac   # #281 : le jeton GitHub n'arrive que par le stdin d'un exec fixe
    case "$*" in
      *'[ -f "$1" ] && [ ! -L "$1" ]'*) exec bash "` + filepath.Join(u.dir, "cexec") + `" "$F" "$@" ;; # LOT-2.2 : lecture d'un fichier du projet (repli exec du conteneur en marche) : le vrai script
      *"echo present; head -c"*) [ -f "$S.readfail" ] && exit 3; [ -n "$ctr" ] && ! grep -q "^$ctr|running|" "$S" && exit 1; if [ -f "$F/state.json" ]; then echo present; head -c 4097 "$F/state.json"; else echo absent; fi ;;
      *"echo PRESENT"*) [ -f "$F/execfail" ] && exit 3; if env -u TMUX tmux -L ` + u.sock + ` has-session -t =cl 2>/dev/null; then echo PRESENT; else echo ABSENT; fi ;;
      *"set-environment"*|*".cl-env."*) : ;; # la valeur arrive par le stdin (capturé dans stdin.log) : le faux tmux ne la rejoue pas
      *"tmux -V"*) if [ -f "$F/oldtmux" ]; then echo "tmux 3.1"; else tmux -V; fi ;;
      *" tmux "*)
        args=""; seen=0; skip=0
        for a in "$@"; do
          if [ $seen -eq 0 ]; then [ "$a" = tmux ] && seen=1; continue; fi
          if [ $skip -eq 1 ]; then skip=0; continue; fi
          if [ $skip -eq 2 ]; then skip=0; args="$args ` + u.sock + `"; continue; fi
          case "$a" in -f) skip=1; continue ;; -L) skip=2 ;; esac
          args="$args $a"
        done
        eval "exec env -u TMUX tmux $args" ;;
      *tee*) cat > "$F/$(basename "$prev")" ;;
` + extra + `
      *"head -c"*) f="$F/$(basename "$prev2")"; [ -f "$f" ] && cat "$f" || exit 3 ;;
      *) : ;;
    esac ;;
  *) : ;;
esac
`
	if err := os.WriteFile(filepath.Join(u.dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(u.dir, "cexec"), []byte(cexec372), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CL_CTR_SKIP_CLAUDE", "1")
	ub257DeclareDocker(t, "github-1111", "d", "tcp://93.184.216.34:2376", "")
	ub257DeclareDocker2(t, "github-2222", "e", "tcp://93.184.216.34:2376")
	if !companion {
		_ = os.WriteFile(filepath.Join(u.files, "nocompanion"), nil, 0o644)
	}
	if companion {
		ut4Companion(t, "github-1111")
		ut4Companion(t, "github-2222")
	}
	return u
}

func ub257DeclareDocker2(t *testing.T, uid, name, host string) {
	ub257DeclareDocker(t, uid, name, host, "")
}

func (u *ut4) do(t *testing.T, user, m string, a any) map[string]any {
	t.Helper()
	_, res, e := u.call(t, user, m, a)
	if e != "" {
		return map[string]any{"error": e}
	}
	return res
}

func (u *ut4) callsText() string { return u.calls() }

// stream : flux SSE d'un utilisateur ; get() rend les évènements reçus (name → données brutes).
type sse struct {
	mu  sync.Mutex
	evs []string
}

func (u *ut4) stream(t *testing.T, user string) (*sse, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:"+fmt.Sprint(u.s.port)+"/api/events", nil)
	req.Host = px172Ext
	req.Header.Set("X-Forwarded-User", user)
	req.Header.Set("X-Forwarded-For", "192.168.1.20")
	if c := u.s.clientCookie260(user); c != nil { // le même navigateur que les appels de l'utilisateur (#260)
		req.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	u.s.keepClient260(user, resp)
	s := &sse{}
	go func() {
		defer resp.Body.Close()
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			if l := sc.Text(); strings.HasPrefix(l, "data: ") {
				s.mu.Lock()
				s.evs = append(s.evs, strings.TrimPrefix(l, "data: "))
				s.mu.Unlock()
			}
		}
	}()
	return s, cancel
}

func (s *sse) named(name string) []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []map[string]any
	for _, e := range s.evs {
		var m map[string]any
		if json.Unmarshal([]byte(e), &m) == nil && m["name"] == name {
			out = append(out, m)
		}
	}
	return out
}

func (s *sse) wait(name string, d time.Duration) []map[string]any {
	dl := time.Now().Add(d)
	for time.Now().Before(dl) {
		if r := s.named(name); len(r) > 0 {
			return r
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil
}

func (u *ut4) tabState(t *testing.T, user, path string) string {
	t.Helper()
	for _, tb := range u.do(t, user, "init", map[string]any{})["state"].(map[string]any)["tabs"].([]any) {
		if m := tb.(map[string]any); m["path"] == path {
			return fmt.Sprint(m["state"])
		}
	}
	return ""
}

func (u *ut4) waitTab(t *testing.T, user, path, want string, d time.Duration) string {
	dl := time.Now().Add(d)
	s := u.tabState(t, user, path)
	for s != want && time.Now().Before(dl) {
		time.Sleep(150 * time.Millisecond)
		s = u.tabState(t, user, path)
	}
	if s != want { // diagnostic d'un échec sporadique : message de l'onglet et dernières commandes (pas de cause à deviner après coup)
		if st, ok := u.do(t, user, "init", map[string]any{})["state"].(map[string]any); ok {
			t.Logf("onglet %s : %q (attendu %q) — message %v, onglets %v", path, s, want, st["msg"], st["tabs"])
		}
		u.logOpenFailure(t, user, path)
		var c []string // les lignes ENV (canaris) et les sondages ps noient les commandes utiles : seules les commandes d'ouverture sont gardées, tronquées
		for _, l := range strings.Split(u.calls(), "\n") {
			if l == "" || strings.HasPrefix(l, "ENV:") || strings.Contains(l, "ARGV: ps ") {
				continue
			}
			if len(l) > 230 {
				l = l[:230] + "…"
			}
			c = append(c, l)
		}
		if len(c) > 60 {
			c = c[len(c)-60:]
		}
		t.Logf("dernières commandes (sans ps ni ENV) :\n%s", strings.Join(c, "\n"))
	}
	return s
}

const p4 = "d/cat/proj"

func (u *ut4) create(t *testing.T) {
	t.Helper()
	if r := u.do(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": "proj"}); r["ok"] != true {
		t.Fatalf("create : %v", r)
	}
}

func (u *ut4) noSession() bool {
	c := u.calls()
	return !strings.Contains(c, "new-session") && !strings.Contains(c, "send-keys")
}

// ── ouverture, tous les exec sous l'uid du traitement ────────────────────────────────────────────────────

func TestUT4OuvertureSousLUidEtSansDonneesDuLauncher(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	if r := u.do(t, "alice", "open", map[string]any{"path": p4}); r["tab"] != p4 {
		t.Fatalf("open : %v", r)
	}
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q (ready attendu) :\n%s", s, u.calls())
	}
	execs := 0
	for _, c := range strings.Split(u.calls(), "\n") {
		if !strings.HasPrefix(c, "ARGV: exec ") {
			continue
		}
		if strings.Contains(c, "--files-") { // compagnon : « exec -i -u uid:gid » sous l'uid du projet (jamais root)
			if !strings.Contains(c, "-u 2000:2000") {
				t.Errorf("exec du compagnon hors uid du projet : %s", c)
			}
			continue
		}
		execs++
		if !strings.Contains(c, "--user=2000:2000") {
			t.Errorf("exec hors uid du traitement : %s", c)
		}
		for _, bad := range []string{"-u 0", "--user=0", "--user 0", "--user=root", " -u root"} {
			if strings.Contains(c, bad) {
				t.Errorf("exec en root (%s) : %s", bad, c)
			}
		}
		// variables transmises au conteneur : seulement celles du launcher pour un utilisateur
		f := strings.Fields(c)
		if strings.Contains(c, "send-keys") || strings.Contains(c, "IFS= read -r t") { // commande tapée dans la session, ou script fixe de création de session (« -e » de tmux, valeurs sur le stdin) : pas des options de docker
			f = nil
		}
		for i, a := range f {
			if (a == "-e" || a == "--env") && i+1 < len(f) {
				k := strings.SplitN(f[i+1], "=", 2)[0]
				if !map[string]bool{"HOME": true, "CLAUDE_CONFIG_DIR": true, "XDG_CONFIG_HOME": true, "TERM": true, "LANG": true}[k] {
					t.Errorf("variable d'environnement hors liste dans un exec : %s", f[i+1])
				}
			}
		}
	}
	if execs == 0 {
		t.Fatal("aucun exec journalisé")
	}
	// canari : aucune donnée du launcher / de l'admin (jeton, CLAUDE_OPTIONS, clés) dans une commande ni dans l'environnement du client docker transmis
	for _, l := range strings.Split(u.calls(), "\n") {
		if strings.Contains(l, "CANARY") && strings.HasPrefix(l, "ARGV:") {
			t.Errorf("donnée du launcher dans une commande : %s", l)
		}
	}
	if strings.Contains(u.calls(), "/etc/cl-tmux.conf") {
		t.Error("configuration tmux de l'image/de l'admin utilisée")
	}
}

// ── approbation scellée de l'env.yaml ──────────────────────────────────────────────────────────────────

func TestUT4ApprobationManquanteAcceptationEtChangement(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	env := "image: " + core.UserDefaultImage() + "\nsetup:\n  - echo bonjour\n"
	_ = os.WriteFile(filepath.Join(u.files, "env.yaml"), []byte(env), 0o644)
	alice, ca := u.stream(t, "alice")
	bob, cb := u.stream(t, "bob")
	defer ca()
	defer cb()
	_ = u.do(t, "alice", "open", map[string]any{"path": p4})
	evs := alice.wait("envTrust", 20*time.Second)
	if len(evs) == 0 {
		t.Fatalf("aucune question d'approbation :\n%s", u.calls())
	}
	data, _ := evs[0]["data"].(map[string]any)
	sha, _ := data["sha"].(string)
	if data["path"] != p4 || sha == "" || data["changed"] == true {
		t.Fatalf("question : %v", data)
	}
	if !u.noSession() {
		t.Errorf("session démarrée avant la réponse :\n%s", u.calls())
	}
	if len(bob.named("envTrust")) != 0 {
		t.Error("la question d'approbation d'alice est parvenue à bob")
	}
	if u.waitTab(t, "alice", p4, "ready", 2*time.Second) == "ready" {
		t.Error("onglet prêt sans approbation")
	}
	// bob ne peut pas répondre pour alice
	if r := u.do(t, "bob", "envTrustAnswer", map[string]any{"path": p4, "choice": "accept", "sha": sha}); r["ok"] == true {
		t.Errorf("bob a approuvé l'environnement d'alice : %v", r)
	}
	if _, err := os.Stat(filepath.Join(u.files, "trust.json")); err == nil {
		t.Fatal("trust.json écrit par la réponse de bob")
	}
	// annuler : rien ne démarre, rien n'est écrit
	u.do(t, "alice", "envTrustAnswer", map[string]any{"path": p4, "choice": "cancel", "sha": sha})
	time.Sleep(500 * time.Millisecond)
	if !u.noSession() || u.tabState(t, "alice", p4) == "ready" {
		t.Errorf("annulation : session ou onglet créé :\n%s", u.calls())
	}
	if _, err := os.Stat(filepath.Join(u.files, "trust.json")); err == nil {
		t.Error("trust.json écrit après annulation")
	}
	// accepter avec un condensé qui ne correspond pas aux fichiers : refusé
	_ = u.do(t, "alice", "open", map[string]any{"path": p4})
	alice.wait("envTrust", 5*time.Second)
	if r := u.do(t, "alice", "envTrustAnswer", map[string]any{"path": p4, "choice": "accept", "sha": strings.Repeat("0", 64)}); r["ok"] == true {
		t.Errorf("approbation acceptée avec un mauvais condensé : %v", r)
	}
	if _, err := os.Stat(filepath.Join(u.files, "trust.json")); err == nil {
		t.Error("trust.json écrit pour un mauvais condensé")
	}
	// une réponse erronée ne laisse pas de question à moitié ouverte : on rouvre, puis on accepte
	n0 := len(alice.named("envTrust"))
	_ = u.do(t, "alice", "open", map[string]any{"path": p4})
	for dl := time.Now().Add(15 * time.Second); len(alice.named("envTrust")) == n0 && time.Now().Before(dl); {
		time.Sleep(100 * time.Millisecond)
	}
	// accepter : trust.json scellé (MAC) dans le volume, session ouverte
	if r := u.do(t, "alice", "envTrustAnswer", map[string]any{"path": p4, "choice": "accept", "sha": sha}); r["error"] != nil {
		t.Fatalf("acceptation : %v", r)
	}
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("après acceptation : onglet %q :\n%s", s, u.calls())
	}
	b, err := os.ReadFile(filepath.Join(u.files, "trust.json"))
	if err != nil || !strings.Contains(string(b), `"mac"`) || strings.Contains(string(b), "CANARY") {
		t.Errorf("trust.json : %v %.200s", err, b)
	}
	// forgé par le dépôt (pas de clé) : redemandé ; contenu modifié ensuite : redemandé avec changed
	stopProject(func(m string, a map[string]any) map[string]any { return u.do(t, "alice", m, a) }, p4)
	_ = os.WriteFile(filepath.Join(u.files, "trust.json"), []byte(`{"files":{"env.yaml":"x"},"mac":"deadbeef"}`), 0o644)
	n := len(alice.named("envTrust"))
	u.do(t, "alice", "open", map[string]any{"path": p4})
	dl := time.Now().Add(15 * time.Second)
	for len(alice.named("envTrust")) == n && time.Now().Before(dl) {
		time.Sleep(100 * time.Millisecond)
	}
	if len(alice.named("envTrust")) == n {
		t.Error("trust.json forgé accepté (approbation non redemandée)")
	}
}

// ── isolement entre deux utilisateurs ───────────────────────────────────────────────────────────────

func TestUT4IsolementDesOngletsEtDuTerminal(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	bob, cb := u.stream(t, "bob")
	defer cb()
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	for _, m := range []string{"termInput", "termResize", "termFocus", "termZoom", "resizePane", "launchInput", "termSync", "close", "forceClose", "closeConfirm", "forceCloseConfirm", "open"} {
		r := u.do(t, "bob", m, map[string]any{"path": p4, "data": "echo CANARY-bob\n", "cols": 80, "rows": 24})
		if r["ok"] == true && m != "open" || r["tab"] == p4 {
			t.Errorf("bob : %s sur l'onglet d'alice accepté : %v", m, r)
		}
	}
	if s := u.tabState(t, "alice", p4); s != "ready" {
		t.Errorf("l'onglet d'alice a été touché par bob : %q", s)
	}
	if u.tabState(t, "bob", p4) != "" {
		t.Error("l'onglet d'alice apparaît dans l'état de bob")
	}
	if b, _ := os.ReadFile(u.state); !strings.Contains(string(b), "|running|") {
		t.Errorf("le conteneur d'alice a été arrêté par bob :\n%s", b)
	}
	time.Sleep(500 * time.Millisecond)
	for _, ev := range bob.named("term") {
		t.Errorf("évènement de terminal d'alice reçu par bob : %v", ev)
	}
	for _, e := range bob.evs {
		if strings.Contains(e, p4) && strings.Contains(e, "tab") {
			t.Errorf("évènement lié à l'onglet d'alice reçu par bob : %.200s", e)
		}
	}
}

// ── Fermer arrête ; le sondage ne relance JAMAIS (P20) ; F5 démarre sans session ───────────────────────

func TestUT4FermerSansRelanceEtF5SansSession(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	if r := stopProject(func(m string, a map[string]any) map[string]any { return u.do(t, "alice", m, a) }, p4); r["ok"] != true {
		t.Fatalf("close : %v", r)
	}
	if b, _ := os.ReadFile(u.state); !strings.Contains(string(b), "|exited|") {
		t.Fatalf("conteneur non arrêté :\n%s", b)
	}
	mark := len(strings.Split(u.calls(), "\n"))
	// le sondage (rescan / refresh / init répétés pendant plusieurs cycles) ne démarre rien
	for i := 0; i < 6; i++ {
		for _, m := range []string{"rescan", "select", "cardsFor"} {
			u.do(t, "alice", m, map[string]any{"path": p4})
		}
		u.do(t, "alice", "init", map[string]any{})
		time.Sleep(250 * time.Millisecond)
	}
	for _, c := range strings.Split(u.calls(), "\n")[mark:] {
		if strings.HasPrefix(c, "ARGV: start") || strings.Contains(c, "scale") || strings.Contains(c, "new-session") {
			t.Errorf("relance d'un projet arrêté par un sondage : %s", c)
		}
	}
	if b, _ := os.ReadFile(u.state); strings.Contains(string(b), "|running|") {
		t.Errorf("projet relancé :\n%s", b)
	}
	// /files d'un projet arrêté : 404, aucune commande
	mark = len(strings.Split(u.calls(), "\n"))
	hdr := map[string]string{"X-Forwarded-User": "alice", "X-Forwarded-For": "192.168.1.20"}
	if r, _ := u.s.do("GET", "/files/proj/readme.md", px172Ext, hdr, ""); r == nil || r.StatusCode != 404 {
		t.Errorf("/files d'un projet arrêté : %v", r)
	}
	if len(strings.Split(u.calls(), "\n")) != mark {
		t.Errorf("commandes lancées par un /files de projet arrêté :\n%s", u.calls())
	}
	// F5 : démarre le conteneur, SANS session claude, relit l'état ; il reste en marche
	mark = len(strings.Split(u.calls(), "\n"))
	_ = exec.Command("tmux", "-L", u.sock, "kill-server").Run()
	r := u.do(t, "alice", "refreshProject", map[string]any{"path": p4})
	if r["ok"] != true || r["started"] != true {
		t.Fatalf("F5 : %v", r)
	}
	after := strings.Join(strings.Split(u.calls(), "\n")[mark:], "\n")
	if !strings.Contains(after, "ARGV: start") {
		t.Errorf("F5 n'a pas démarré le conteneur :\n%s", after)
	}
	for _, bad := range []string{"new-session", "send-keys", core.UserStartCommand("cat", "proj")} {
		if strings.Contains(after, bad) {
			t.Errorf("F5 : « %s » (aucune session claude à l'ouverture d'un F5) :\n%s", bad, after)
		}
	}
	if b, _ := os.ReadFile(u.state); !strings.Contains(string(b), "|running|") {
		t.Error("le conteneur ne reste pas en marche après F5")
	}
}

// Ouvrir un projet qui n'existe pas dans l'espace de l'utilisateur est REFUSÉ : « open » ne crée jamais (la création passe par « create » :
// validation des noms, limite de projets, options). Chemin hostile ou d'un backend étranger : refusé, aucune commande de création.
func TestUT4OpenNeCreeJamais(t *testing.T) {
	u := ut4Start(t)
	u.create(t) // alice a un projet : d/cat/proj
	mark := len(strings.Split(u.calls(), "\n"))
	for _, p := range []string{"e/cat/fantome", "d/cat/fantome", "d/cat/proj-old-1", "d/cat/../x", "d/../cat/proj", "d/cat/a b", "d/cat/$(id)", "../d/cat/proj", "inconnu/cat/proj", "d/cat", "d", "", "d/cat/proj/extra", "d/Cat/Proj"} {
		r := u.do(t, "bob", "open", map[string]any{"path": p})
		if r["tab"] != nil && r["tab"] != "" {
			t.Errorf("bob : open %q accepté : %v", p, r)
		}
		r = u.do(t, "alice", "open", map[string]any{"path": p})
		if p != "d/cat/proj" && r["tab"] != nil && r["tab"] != "" {
			t.Errorf("alice : open %q (projet inexistant ou chemin hostile) accepté : %v", p, r)
		}
	}
	for _, c := range strings.Split(u.calls(), "\n")[mark:] {
		if strings.HasPrefix(c, "ARGV: create") && !strings.Contains(c, "cl-"+u.h8("github-1111")+"-cat-proj") {
			t.Errorf("open a créé un objet : %s", c)
		}
	}
}

func (u *ut4) h8(uid string) string {
	return strings.TrimPrefix(strings.SplitN(core.UserObjName(uid, "cat", "proj"), "-cat-", 2)[0], "cl-")
}

// logOpenFailure : texte du terminal d'ouverture et message d'erreur de l'onglet (#280) — jamais exposés par l'état « init » (TabInfo.Reason n'existe que pour « disconnected ») :
// « termSync » fait ré-émettre l'état complet de l'onglet (status + replay = sortie d'ouverture) sur un flux SSE ouvert pour l'occasion. Diagnostic seulement.
func (u *ut4) logOpenFailure(t *testing.T, user, path string) {
	t.Helper()
	s, cancel := u.stream(t, user)
	defer cancel()
	_ = u.do(t, user, "termSync", map[string]any{"path": path})
	dl := time.Now().Add(5 * time.Second)
	for time.Now().Before(dl) {
		for _, ev := range s.named("term") {
			e, _ := ev["data"].(map[string]any)
			if e == nil || e["path"] != path || e["kind"] != "status" {
				continue
			}
			replay := fmt.Sprint(e["replay"])
			if len(replay) > 3000 {
				replay = "…" + replay[len(replay)-3000:]
			}
			t.Logf("échec d'ouverture de %s — message de l'onglet : %v\nsortie du terminal d'ouverture :\n%s", path, e["msg"], replay)
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Logf("échec d'ouverture de %s : aucun état d'onglet ré-émis par termSync (5 s)", path)
}

// cexec372 : exécution locale d'un script du COMPAGNON (LOT-2.2). Le dossier du projet /space/PROJETS/<cat>/<proj> est le dossier des fichiers du faux ($F) ; /space → $F/space ;
// le garde de propriétaire (uid du traitement, 2000) est neutralisé : le dossier appartient à l'utilisateur du test.
const cexec372 = `#!/bin/bash
F="$1"; shift; shift # « exec »
D="$(dirname "$F")" # marqueurs du compagnon ($D/marks) HORS du dossier du projet : la suppression du projet ne les emporte pas
while [ "${1#-}" != "$1" ]; do case "$1" in -u|-e|-w) shift 2;; *) shift;; esac; done
shift # nom du conteneur
rw() { printf %s "$1" | sed -e 's#^\.claude-launcher/##' -e 's#\$1/\.claude-launcher#$1#g' -e "s#/space/PROJETS/[^/ \"']*/[^/ \"']*/\.claude-launcher#$F#g" -e "s#/space/PROJETS/[^/ \"']*/[^/ \"']*#$F#g" -e "s#/var/lib/claude-launcher#$D/marks#g" -e "s#/space#$F/space#g" -e 's#stat -c %u -- "$p"#echo 2000#'; }
A=(); for x in "$@"; do A+=("$(rw "$x")"); done
[ -f "$F/../state.readfail" ] && case "${A[*]}" in *state.json*) exit 3;; esac # crochet « lecture de l'état en échec » (state.readfail), lié au fichier lu
# crochets de test (LOT-2.3) : find -delete interrompu une fois (failfind) ; git absent du compagnon (nogit : PATH réduit, sans git)
case "${A[*]}" in *"-delete"*) if [ -f "$D/failfind" ]; then rm -f "$D/failfind"; f=$(find "$F" -type f 2>/dev/null | head -1); [ -n "$f" ] && rm -f "$f"; exit 137; fi;; esac
if [ "${A[0]}" = realpath ]; then o=$("${A[@]}"); r=$?; printf '%s\n' "$o" | sed -e "s#^$F\$#/space/PROJETS/cat/proj#" -e "s#^$F/#/space/PROJETS/cat/proj/#"; exit $r; fi # chemin vu du compagnon (garde « lien » du launcher)
if [ -f "$D/nogit" ]; then PATH="$D/nogitbin" "${A[@]}"; else "${A[@]}"; fi
`

// ut4Companion : le compagnon de fichiers du backend de l'utilisateur est créé et prêt (LOT-2.2 : tout fichier d'un projet passe par lui). Le superviseur est global au processus :
// remis à zéro avant (état d'un test précédent) et après (suppression du compagnon = oubli du superviseur). Les tests de refus (compagnon absent) n'appellent pas cette fixture.
func ut4Companion(t *testing.T, uid string) {
	t.Helper()
	sp, err := core.NewIdentity(uid)
	if err != nil {
		t.Fatal(err)
	}
	bs, err := sp.LoadBackends()
	if err != nil || len(bs) == 0 {
		return
	}
	e, ok := core.EngineOf(bs[0])
	if !ok {
		return
	}
	forget := func() { _ = e.ReconcileCompanion(context.Background(), false, false, true) }
	forget()
	t.Cleanup(forget)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := e.EnsureCompanion(ctx); err != nil {
		t.Fatalf("compagnon du backend %s : %v", bs[0].Name, err)
	}
}

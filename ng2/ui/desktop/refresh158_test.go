package desktop

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// #158 (LOT-2) — « Rafraîchir » et « Forcer la fermeture » d'un projet.
// Contrat : contracts/desktop-dispatch.md, section « v6.2.0 — LOT-3 : rafraîchissement d'un projet
// et fermeture forcée (#158) » (intitulée ainsi dans le contrat ; c'est le LOT-2 du plan).
// Tests isolés : projets factices, faux claude, tmux isolé (TMUX_TMPDIR dédié), jamais de vrai projet.

var refreshStepIDs = []string{"ctr", "session", "git", "github", "tpl", "usage"}

func rawPath(p string) json.RawMessage {
	b, _ := json.Marshal(map[string]string{"path": p}) // jamais concaténé : un chemin Windows contient des « \ »
	return b
}

// refreshEvents : tous les évènements « refresh » du projet, dans l'ordre.
func (r *recorder) refreshEvents(path string) []map[string]any {
	var out []map[string]any
	for _, e := range r.all() {
		if e["_name"] == "refresh" && e["path"] == path {
			out = append(out, e)
		}
	}
	return out
}

func waitRefreshDone(t *testing.T, r *recorder, path string, d time.Duration) map[string]any {
	t.Helper()
	return r.wait(t, d, "refresh done:true", func(e map[string]any) bool {
		return e["_name"] == "refresh" && e["path"] == path && e["done"] == true
	})
}

func stepStates(t *testing.T, e map[string]any) map[string]string {
	t.Helper()
	m := map[string]string{}
	var order []string
	raw, _ := e["steps"].([]any)
	for _, s := range raw {
		sm := s.(map[string]any)
		id, _ := sm["id"].(string)
		st, _ := sm["state"].(string)
		switch st {
		case "wait", "run", "ok", "err":
		default:
			t.Errorf("étape %s : état %q hors wait|run|ok|err", id, st)
		}
		m[id] = st
		order = append(order, id)
	}
	if len(order) > 0 && strings.Join(order, ",") != strings.Join(refreshStepIDs, ",") {
		t.Errorf("étapes %v, attendu %v (dans cet ordre)", order, refreshStepIDs)
	}
	return m
}

// ── Intégration : projet factice, faux claude, tmux isolé ────────────────

type fakeProj struct {
	a    *App
	r    *recorder
	path string // identifiant du projet du poste (host/<cat>/<nom>), ouvert par l'instance de l'identité
	dir  string // dossier du projet
	sock string
}

// term : l'onglet du projet, tenu par l'instance de l'identité du poste.
func (f fakeProj) term() *projTerm { return h188Term(f.a, f.path) }

// tmux : commande tmux sur le serveur isolé du test.
func (f fakeProj) tmux(args ...string) string {
	out, _ := exec.Command("tmux", append([]string{"-L", f.sock}, args...)...).Output()
	return strings.TrimSpace(string(out))
}

// openFakeProject : projet factice ouvert dans un onglet (session tmux hôte `p-<nom>`).
func openFakeProject(t *testing.T) fakeProj {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("pas de tmux sous Windows")
	}
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux absent")
	}
	dir := filepath.Join(base214(t), "TEST", "alpha") // v8 : le projet est celui du poste, ouvert par l'instance
	id := id214("TEST", "alpha")
	sockName := "cl-desk-r158-" + strconv.Itoa(os.Getpid()) + "-" + strconv.FormatInt(time.Now().UnixNano()%100000, 10)
	// GARANTIE (enregistrée en premier, donc exécutée EN DERNIER, variables d'environnement restaurées) : aucun serveur tmux de ce
	// test ni son fichier de socket ne survit, où qu'il ait été créé — dossier isolé du test, dossier de l'environnement d'origine
	// (TMUX_TMPDIR de ci.sh) ou /tmp/tmux-<uid> par défaut. La garde de ci.sh (#154) échoue sinon (« sockets tmux de test
	// laissés »). `tmux -S <chemin>` ne dépend pas de l'environnement ; plusieurs passes : un terminal encore vivant a pu relancer
	// le serveur après le kill-server.
	origTmpdir := os.Getenv("TMUX_TMPDIR")
	t.Cleanup(func() {
		uid := strconv.Itoa(os.Getuid())
		var socks []string
		for _, base := range []string{origTmpdir, "/tmp", os.Getenv("TMUX_TMPDIR")} {
			if base == "" {
				continue
			}
			socks = append(socks, filepath.Join(base, "tmux-"+uid, sockName))
		}
		for pass := 0; pass < 3; pass++ {
			for _, sk := range socks {
				if _, err := os.Stat(sk); err == nil {
					_ = exec.Command("tmux", "-S", sk, "kill-server").Run()
					_ = os.Remove(sk)
				}
			}
			time.Sleep(150 * time.Millisecond)
		}
	})
	if d, err := os.MkdirTemp("", "cltmux"); err == nil { // court : limite des sockets unix ; jamais /tmp/tmux-<uid>
		t.Setenv("TMUX_TMPDIR", d)
		t.Cleanup(func() { _ = os.RemoveAll(d) })
	}
	t.Setenv("TMUX", "")
	sock := sockName
	t.Setenv("CL_DESK_SOCKET", sock)
	t.Cleanup(func() { _ = exec.Command("tmux", "-L", sock, "kill-server").Run() }) // exécuté avant la suppression du dossier
	fake := filepath.Join(t.TempDir(), "claude")
	_ = os.WriteFile(fake, []byte("#!/bin/sh\necho faux claude prêt\nwhile read -r l; do echo \"reçu:$l\"; done\n"), 0o755)
	t.Setenv("CL_CLAUDE_BIN", fake)
	f := fakeProj{r: &recorder{}, path: id, dir: dir, sock: sock}
	f.a = newApp(t, f.r.emit)
	// Les terminaux (projTerm : surveillant, mise en page) écrivent sous le HOME du test tant que l'App n'est pas arrêtée :
	// App.Stop les détache et les attend AVANT le kill-server et l'effacement des dossiers (Cleanup en ordre inverse) ;
	// sans cela, sous charge, « TempDir RemoveAll cleanup: … home: directory not empty ».
	t.Cleanup(func() { f.a.Stop() })
	if res := dispatchJSON(t, f.a, "open", map[string]any{"path": id}); res["ok"] == false {
		t.Fatalf("open : %v", res)
	}
	if f.term() == nil {
		t.Fatal("onglet absent après open")
	}
	f.term().resize(120, 40)
	f.r.wait(t, 20*time.Second, "ready", isTerm(id, "status", func(e map[string]any) bool { return e["state"] == "ready" }))
	if f.tmux("has-session", "-t", "="+hostSession(dir)) != "" || !f.sessionAlive() {
		t.Fatalf("session %s absente après l'ouverture", hostSession(dir))
	}
	return f
}

func (f fakeProj) sessionAlive() bool {
	return exec.Command("tmux", "-L", f.sock, "has-session", "-t", "="+hostSession(f.dir)).Run() == nil
}

// waitReopened : la session tmux du projet rouvert existe (le serveur tmux est donc démarré sous le
// TMUX_TMPDIR isolé, et le Cleanup de openFakeProject le tuera).
func (f fakeProj) waitReopened(t *testing.T) {
	t.Helper()
	end := time.Now().Add(20 * time.Second)
	for time.Now().Before(end) {
		if f.sessionAlive() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("session tmux non recréée par la réouverture")
}

func (f fakeProj) hasTab() bool {
	return f.term() != nil
}

// deadButShown rend déterministe l'état « affiché mais mort » (projet affiché ouvert dont la
// session n'existe plus) : projTerm.ended() retire l'onglet de lui-même ~6 ms après la mort du
// client tmux (comportement existant, conservé). On marque donc l'onglet « en détachement » avant
// de tuer le serveur tmux — ended() rend la main sans rien retirer — puis on pose l'état
// « closed » que l'onglet aurait affiché : l'onglet reste dans a.terms, session morte.
func (f fakeProj) deadButShown(t *testing.T) {
	t.Helper()
	pt := f.a.term(f.path)
	if pt == nil {
		t.Fatal("onglet absent avant la mort de la session")
	}
	pt.mu.Lock()
	pt.detaching = true
	pt.mu.Unlock()
	f.tmux("kill-server")
	end := time.Now().Add(30 * time.Second)
	for f.sessionAlive() && time.Now().Before(end) {
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond) // laisse ended() constater le détachement et rendre la main
	pt.setState("closed", "session tmux disparue")
	if !f.hasTab() {
		t.Fatal("onglet retiré malgré detaching : état « affiché mais mort » non reproduit")
	}
}

func (f fakeProj) waitTabGone(t *testing.T, d time.Duration) {
	t.Helper()
	d = max(d, waitFloor) // voir waitFloor (#270)
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if !f.hasTab() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("onglet de %s encore présent après %v", f.path, d)
}

// snapDir : hash de chaque fichier du projet (chemin relatif), hors fichiers exclus.
func snapDir(t *testing.T, dir string, skip ...string) map[string]string {
	t.Helper()
	skipSet := map[string]bool{}
	for _, s := range skip {
		skipSet[filepath.ToSlash(s)] = true
	}
	m := map[string]string{}
	_ = filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if skipSet[rel] || strings.HasPrefix(rel, ".git/") {
			return nil
		}
		b, _ := os.ReadFile(p)
		s := sha256.Sum256(b)
		m[rel] = hex.EncodeToString(s[:])
		return nil
	})
	return m
}

func fileHash(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return "absent"
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func assignFile() string { return filepath.Join(core.Ng2ConfigDir(), "projects.json") }

// Rien à forcer : projet fermé et sain → {msg} (sans objet), aucune question ; la confirmation sans
// question en attente est refusée.
func TestForceCloseNothingToDo(t *testing.T) {
	ps := sandbox(t, "", "alpha")
	var r recorder
	a := newApp(t, r.emit)
	res, err := a.Dispatch("forceClose", rawPath(ps[0]))
	if err != nil {
		t.Fatal(err)
	}
	m, _ := res.(map[string]any)
	if m == nil || m["question"] != nil || m["msg"] == nil || m["msg"] == "" {
		t.Errorf("forceClose sur un projet fermé : %v, attendu {msg} sans question", res)
	}
	res, err = a.Dispatch("forceCloseConfirm", rawPath(ps[0]))
	if cm, _ := res.(map[string]any); err == nil && (cm == nil || cm["ok"] != false) {
		t.Errorf("forceCloseConfirm sans question en attente : %v, attendu {ok:false} ou une erreur", res)
	}
}

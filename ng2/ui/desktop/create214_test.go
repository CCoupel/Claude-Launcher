package desktop

// #214 (critical) : projectBases, projectCategories, categoryCreate, newInfo étendu et `create` contraint
// (base + catégorie + nom) — fenêtre native (Dispatch) et --web (/api/call), appels forgés compris.
// Bases factices : sandbox() pose CL_ROOTS = <tmp>/PROJETS (projets dans PROJETS/TEST/<nom>).

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// base214 : racine PROJETS de l'identité du poste (mode B, local-admin) — v8 : la fenêtre native sert le backend LOCAL « host » par l'instance de l'identité ;
// le projet « alpha » de la catégorie TEST existe.
func base214(t *testing.T) string {
	t.Helper()
	sandbox(t, "", "alpha")
	core.ResetStationForTest()
	t.Cleanup(core.ResetStationForTest)
	root := t.TempDir()
	t.Setenv("CL_ROOT_BASE", root)
	t.Setenv(core.IdentityVar, "local-admin")
	// socket tmux isolé : hostSession(dir) ne porte que catégorie/projet, jamais le chemin — sans socket propre deux tests
	// (ou le tmux réel du poste) se voient mutuellement « ouvert »
	if os.Getenv("CL_DESK_SOCKET") == "" || !strings.Contains(os.Getenv("CL_DESK_SOCKET"), "cl-desk-") {
		sock := uniqueDeskSocket("cl-desk-base214-")
		t.Setenv("CL_DESK_SOCKET", sock)
		t.Cleanup(func() { killDeskServer(sock) })
	}
	base := filepath.Join(root, "local-admin", "PROJETS")
	if err := os.MkdirAll(filepath.Join(base, "TEST", "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	return base
}

// host214 : arguments d'un appel projet sur le backend local « host » (plus de base : une seule base virtuelle, contrat §5.3).
func host214(m map[string]any) map[string]any {
	m["backend"] = "host"
	delete(m, "base")
	return m
}

// id214 : identifiant d'un projet du poste.
func id214(cat, name string) string { return core.UserProjectID("host", cat, name) }

func snapDir214(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	_ = filepath.Walk(root, func(p string, _ os.FileInfo, _ error) error { out = append(out, p); return nil })
	return out
}

// stableSnap214 : instantané de la base une fois l'arbre STABLE (#270). L'ouverture d'un projet écrit en arrière-plan, APRÈS l'état
// « ready », des fichiers (.claude/commands/init-project.md…) ; sous charge ils arrivent pendant le sous-test suivant et seraient pris
// pour des créations hors du projet attendu. Stable = quatre lectures identiques espacées de 200 ms, au plus 10 s. Le contrôle de
// confinement (rien créé hors du projet attendu et de ses catégories) est inchangé.
func stableSnap214(t *testing.T, root string) []string {
	t.Helper()
	prev := snapDir214(t, root)
	stable := 0
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		time.Sleep(200 * time.Millisecond)
		cur := snapDir214(t, root)
		if strings.Join(cur, "\n") == strings.Join(prev, "\n") {
			if stable++; stable >= 4 {
				return cur
			}
		} else {
			stable = 0
		}
		prev = cur
	}
	t.Logf("arbre toujours en mouvement après 10 s : instantané pris tel quel")
	return prev
}

// voisins214 : entrées à côté de la base qui ne sont pas des dossiers du bac à sable (écrits en tâche de fond par
// l'application : config, cache d'état… — jamais comptés). Tout le reste serait une écriture hors de la base.
func voisins214(t *testing.T, base string) []string {
	t.Helper()
	app := map[string]bool{"home": true, "xdg_config_home": true, "xdg_cache_home": true, "cl_config_dir": true,
		"claude_config_dir": true, ".claude": true, "appdata": true, "localappdata": true, "userprofile": true, filepath.Base(base): true}
	var out []string
	ents, _ := os.ReadDir(filepath.Dir(base))
	for _, e := range ents {
		if !app[e.Name()] {
			out = append(out, e.Name())
		}
	}
	return out
}

func refus214(t *testing.T, v map[string]any, field string) {
	t.Helper()
	if v["ok"] != false {
		t.Fatalf("attendu un refus {ok:false, field:%q}, reçu %v", field, v)
	}
	if v["field"] != field {
		t.Errorf("champ = %v, attendu %q (%v)", v["field"], field, v["msg"])
	}
	if m, _ := v["msg"].(string); strings.TrimSpace(m) == "" {
		t.Errorf("message vide : %v", v)
	}
}

// v8 : UNE base (virtuelle) ; catégories du backend local = dossiers réels de la racine d'identité du poste (profondeur fixe : un seul segment).
func TestBasesEtCategoriesDuPoste214(t *testing.T) {
	sandbox(t, "", "alpha")
	core.ResetStationForTest()
	t.Cleanup(core.ResetStationForTest)
	root := t.TempDir()
	t.Setenv("CL_ROOT_BASE", root)
	t.Setenv(core.IdentityVar, "local-admin")
	if err := os.MkdirAll(filepath.Join(root, "local-admin", "PROJETS", "TEST", "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	var r recorder
	a := newApp(t, r.emit)
	v := dispatchJSON(t, a, "projectBases", map[string]any{})
	if bs, _ := v["bases"].([]any); len(bs) != 1 || v["default"] != userRootPath {
		t.Fatalf("bases = %v", v)
	}
	v = dispatchJSON(t, a, "projectCategories", map[string]any{"backend": "host"})
	n := -1.0
	for _, c := range v["categories"].([]any) {
		if m := c.(map[string]any); m["path"] == "TEST" {
			n, _ = m["projects"].(float64)
		}
	}
	if n != 1 {
		t.Errorf("TEST : %v projets, attendu 1 (%v)", n, v)
	}
	c := dispatchJSON(t, a, "categoryCreate", map[string]any{"backend": "host", "category": "K8S"})
	if c["ok"] != true || c["path"] != "K8S" || c["existed"] != false {
		t.Errorf("categoryCreate = %v", c)
	}
	if st, err := os.Stat(filepath.Join(root, "local-admin", "PROJETS", "K8S")); err != nil || !st.IsDir() {
		t.Errorf("dossier non créé : %v", err)
	}
	if c = dispatchJSON(t, a, "categoryCreate", map[string]any{"backend": "host", "category": "K8S"}); c["ok"] != true || c["existed"] != true {
		t.Errorf("doublon = %v, attendu ok et existed:true (fusion)", c)
	}
	for _, bad := range []string{"../evil", "/abs", `a\b`, "a/b"} {
		if c = dispatchJSON(t, a, "categoryCreate", map[string]any{"backend": "host", "category": bad}); c["ok"] != false || c["field"] != "category" {
			t.Errorf("catégorie %q acceptée : %v", bad, c)
		}
	}
	v = dispatchJSON(t, a, "projectCategories", map[string]any{"backend": "host"})
	vide := false
	for _, x := range v["categories"].([]any) {
		if m := x.(map[string]any); m["path"] == "K8S" && m["projects"] == float64(0) {
			vide = true
		}
	}
	if !vide {
		t.Errorf("catégorie vide non listée : %v", v)
	}
}

// v8 : appels forgés sur le backend local « host » de l'instance — refus nommés {ok:false, field}, aucune écriture (ni dans l'arbre, ni hors de la racine d'identité, ni à côté).
// Les cas « base » (hors base, ancienne forme, `base` vide) n'existent plus : une seule base virtuelle (TestBasesEtCategoriesDuPoste214, contrat §5.3).
func TestRefusDeChemin214(t *testing.T) {
	base := base214(t)
	var r recorder
	a := newApp(t, r.emit)
	dehors := t.TempDir()
	_ = os.Symlink(dehors, filepath.Join(base, "SORTIE"))
	avant := snapDir214(t, base)
	for _, c := range []struct {
		method string
		args   map[string]any
		field  string
	}{
		{"categoryCreate", map[string]any{"category": "../evil"}, "category"},
		{"categoryCreate", map[string]any{"category": "/abs"}, "category"},
		{"categoryCreate", map[string]any{"category": `a\b`}, "category"},
		{"categoryCreate", map[string]any{"category": "SORTIE/x"}, "category"},
		{"categoryCreate", map[string]any{"category": ""}, "category"},
		// create forgé : traversées, absolu, lien sortant, nom invalide, doublon, catégorie inexistante
		{"create", map[string]any{"category": "../..", "name": "x"}, "category"},
		{"create", map[string]any{"category": "/etc", "name": "x"}, "category"},
		{"create", map[string]any{"category": `..\x`, "name": "x"}, "category"},
		{"create", map[string]any{"category": "SORTIE", "newCategory": true, "name": "x"}, "category"},
		{"create", map[string]any{"category": "TEST", "name": "../x"}, "name"},
		{"create", map[string]any{"category": "TEST", "name": "a/b"}, "name"},
		{"create", map[string]any{"category": "TEST", "name": ""}, "name"},
		{"create", map[string]any{"category": "TEST", "name": "alpha"}, "name"},        // existe déjà
		{"create", map[string]any{"category": "INEXISTANTE", "name": "x"}, "category"}, // sans newCategory
	} {
		refus214(t, dispatchJSON(t, a, c.method, host214(c.args)), c.field)
	}
	if apres := snapDir214(t, base); len(apres) != len(avant) {
		t.Errorf("écriture sur le disque malgré les refus :\navant=%v\napres=%v", avant, apres)
	}
	if es, _ := os.ReadDir(dehors); len(es) != 0 {
		t.Errorf("écriture hors des bases : %v", es)
	}
	if extra := voisins214(t, base); len(extra) != 0 {
		t.Errorf("entrées créées à côté de la base : %v", extra)
	}
}

// Mode --web : un appel forgé hors base est refusé comme dans la fenêtre native, et n'écrit rien.
func TestRefusDeCheminWeb214(t *testing.T) {
	base := base214(t)
	var r recorder
	a := newApp(t, r.emit)
	w := &webBridge{app: a, token: "tok214", subs: map[chan []byte]bool{}, strictHost: true}
	srv := httptest.NewServer(w.handler())
	defer srv.Close()
	avant := snapDir214(t, base)
	forges := []string{
		`{"method":"create","args":{"backend":"host","category":"/tmp","name":"evil"}}`,
		`{"method":"create","args":{"backend":"host","category":"../../..","name":"evil"}}`,
		`{"method":"create","args":{"backend":"host","category":"TEST","name":"../../evil"}}`,
		`{"method":"categoryCreate","args":{"backend":"host","category":"../evil"}}`,
		`{"method":"categoryCreate","args":{"backend":"host","category":"/"}}`,
	}
	for _, call := range forges {
		resp, body := doWith(t, srv.URL, "POST", "/api/call", "", "tok214", call, "application/json", "")
		if resp.StatusCode != 200 {
			t.Fatalf("%s : %d %s", call, resp.StatusCode, body)
		}
		var v map[string]any
		_ = json.Unmarshal([]byte(body), &v)
		if res, ok := v["result"].(map[string]any); ok {
			v = res
		}
		if v["ok"] != false || v["field"] == nil {
			t.Errorf("%s → %s : refus {ok:false, field} attendu", call, body)
		}
	}
	// sans session : refusé comme tout appel
	if resp, _ := doWith(t, srv.URL, "POST", "/api/call", "", "", forges[0], "application/json", ""); resp.StatusCode == 200 {
		t.Error("create accepté sans cookie")
	}
	if apres := snapDir214(t, base); len(apres) != len(avant) {
		t.Errorf("écriture sur le disque malgré les refus : %v", apres)
	}
	// les nouvelles méthodes passent par /api/call avec session
	_, body := doWith(t, srv.URL, "POST", "/api/call", "", "tok214", `{"method":"projectBases","args":{}}`, "application/json", "")
	if !strings.Contains(body, `"bases"`) || !strings.Contains(body, `"default"`) {
		t.Errorf("projectBases en --web : %s", body)
	}
}

func quote214(s string) string { b, _ := json.Marshal(s); return string(b) }

// v8 : newInfo du backend local — UNE base virtuelle (« PROJETS »), jamais de chemin du disque, jamais de valeur secrète. L'alias `roots` (retiré en v7) n'existe plus.
func TestNewInfoBasesEtRoots214(t *testing.T) {
	base := base214(t)
	var r recorder
	a := newApp(t, r.emit)
	v := dispatchJSON(t, a, "newInfo", map[string]any{"path": ""})
	bs, _ := v["bases"].([]any)
	if len(bs) != 1 || bs[0].(map[string]any)["path"] != userRootPath {
		t.Errorf("newInfo.bases = %v, attendu la base virtuelle %q", v["bases"], userRootPath)
	}
	if v["default"] != userRootPath {
		t.Errorf("newInfo.default = %v, attendu %s", v["default"], userRootPath)
	}
	b, _ := json.Marshal(v)
	if strings.Contains(string(b), base) || strings.Contains(string(b), "GITHUB_TOKEN") {
		t.Errorf("newInfo expose un chemin du disque ou un jeton : %s", b)
	}
}

// ── succès de create : chemin final, rien d'autre créé ───────────────────────

// fakeClaudeSession214 : faux claude + tmux dédié isolé (comme les tests de collage), pour que l'ouverture du projet créé
// par create ne lance rien de réel.
func fakeClaudeSession214(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("pas de tmux sous Windows")
	}
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux absent")
	}
	// cwd = dossier du test : un serveur tmux qui plante ne dépose jamais de core dans le dépôt
	t.Chdir(t.TempDir())
	sock := uniqueDeskSocket("cl-desk-create214-")
	t.Setenv("CL_DESK_SOCKET", sock)
	// dernier enregistré, premier exécuté : l'App est arrêtée (clients tmux détachés, ouvertures terminées) AVANT
	// kill-server — un kill-server pendant un new-session / attach -C en cours faisait planter tmux 3.6 (SIGSEGV)
	t.Cleanup(func() { killDeskServer(sock) })
	fake := filepath.Join(t.TempDir(), "claude")
	_ = os.WriteFile(fake, []byte("#!/bin/sh\necho faux claude prêt\nexec sleep 300\n"), 0o755)
	t.Setenv("CL_CLAUDE_BIN", fake)
}

func TestCreateSuccesChemins214(t *testing.T) {
	base := base214(t)
	fakeClaudeSession214(t)
	var r recorder
	a := newApp(t, r.emit)
	cleanupApp(t, a)
	for _, c := range []struct {
		name string
		args map[string]any
		rel  string   // chemin attendu sous la base
		made []string // dossiers créés en plus du projet (catégories)
	}{
		{"catégorie existante", map[string]any{"category": "TEST", "name": "n1", "raw": true}, "TEST/n1", nil},
		{"nouvelle catégorie", map[string]any{"category": "NEW", "newCategory": true, "name": "n2", "raw": true}, "NEW/n2", []string{"NEW"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			avant := map[string]bool{}
			for _, p := range stableSnap214(t, base) { // le projet du sous-test précédent a fini d'écrire en arrière-plan (#270)
				avant[p] = true
			}
			v := settle351(t, a, dispatchJSON(t, a, "create", host214(c.args)))
			if v["ok"] == false || v["tab"] == nil {
				t.Fatalf("create = %v, attendu un succès (tab)", v)
			}
			dir := filepath.Join(base, filepath.FromSlash(c.rel))
			if want := core.UserProjectID("host", filepath.Dir(c.rel), filepath.Base(c.rel)); v["tab"] != want {
				t.Errorf("tab = %v, attendu %s", v["tab"], want)
			}
			if st, err := os.Stat(dir); err != nil || !st.IsDir() {
				t.Fatalf("dossier %s non créé : %v", dir, err)
			}
			// « Projet brut » : dossier + git init ; ni CLAUDE.md minimal, ni marqueur /init-project ; `raw` reçu est ignoré
			if st, err := os.Stat(filepath.Join(dir, ".git")); err != nil || !st.IsDir() {
				t.Errorf("git init absent : %v", err)
			}
			for _, absent := range []string{"CLAUDE.md", filepath.Join(".claude-launcher", "init-proposed")} {
				if _, err := os.Stat(filepath.Join(dir, absent)); err == nil {
					t.Errorf("%s créé pour un projet brut", absent)
				}
			}
			if out, _ := exec.Command("git", "-C", dir, "remote").Output(); strings.TrimSpace(string(out)) != "" {
				t.Errorf("remote %q créé sans URL fournie", out)
			}
			allowed := map[string]bool{dir: true}
			for _, m := range c.made {
				allowed[filepath.Join(base, filepath.FromSlash(m))] = true
			}
			if extra := voisins214(t, base); len(extra) != 0 {
				t.Errorf("entrées créées à côté de la base : %v", extra)
			}
			for _, p := range snapDir214(t, base) {
				if avant[p] || allowed[p] {
					continue
				}
				if !strings.HasPrefix(p, dir+string(filepath.Separator)) {
					t.Errorf("créé en dehors du projet attendu : %s", p)
				}
			}
			// l'ouverture (faux claude) se termine avant la fin du test : plus d'écriture dans le bac à sable
			tab, _ := v["tab"].(string)
			r.wait(t, 20*time.Second, "ready", isTerm(tab, "status", func(e map[string]any) bool { return e["state"] == "ready" }))
			// le projet apparaît dans l'état de l'instance, sous le backend local
			found := false
			for _, row := range a.uiState().Rows {
				if row.Path == tab {
					found = true
				}
			}
			if !found {
				t.Errorf("projet %s absent de l'état", tab)
			}
		})
	}
}

// Blancs de bord du nom : ôtés (comme l'admin v7 et comme le nom affiché du job) — jamais un dossier « ␠␠n4␠␠ ». ROUGE tant que hostCreate transmet a.Name sans le rogner (anomalie → dev-backend).
func TestCreateNomRogneBlancsDeBord214(t *testing.T) {
	base := base214(t)
	fakeClaudeSession214(t)
	var r recorder
	a := newApp(t, r.emit)
	cleanupApp(t, a)
	v := settle351(t, a, dispatchJSON(t, a, "create", host214(map[string]any{"category": "TEST", "name": "  n4  ", "source": "empty"})))
	if want := id214("TEST", "n4"); v["tab"] != want {
		t.Errorf("tab = %v, attendu %s", v["tab"], want)
	}
	if st, err := os.Stat(filepath.Join(base, "TEST", "n4")); err != nil || !st.IsDir() {
		t.Errorf("dossier TEST/n4 absent : %v", err)
	}
	if es, _ := os.ReadDir(filepath.Join(base, "TEST")); len(es) != 2 { // alpha + n4
		t.Errorf("entrées de TEST = %v", es)
	}
}

// « Projet brut » avec remote : git init + origin = l'URL, rien d'autre (jamais de /init-project, de CLAUDE.md, ni de
// clonage) ; un remote invalide est refusé sans rien créer.
func TestCreateProjetBrutAvecEtSansRemote214(t *testing.T) {
	base := base214(t)
	fakeClaudeSession214(t)
	var r recorder
	a := newApp(t, r.emit)
	cleanupApp(t, a)
	dir := filepath.Join(base, "TEST", "brut-remote")
	v := settle351(t, a, dispatchJSON(t, a, "create", host214(map[string]any{"category": "TEST", "name": "brut-remote", "source": "empty",
		"remote": "git@github.com:moi/depot-test.git"})))
	if v["tab"] != id214("TEST", "brut-remote") {
		t.Fatalf("create = %v", v)
	}
	out, err := exec.Command("git", "-C", dir, "remote", "get-url", "origin").Output()
	if err != nil || strings.TrimSpace(string(out)) != "git@github.com:moi/depot-test.git" {
		t.Errorf("origin = %q, %v", out, err)
	}
	for _, absent := range []string{"CLAUDE.md", filepath.Join(".claude-launcher", "init-proposed")} {
		if _, err := os.Stat(filepath.Join(dir, absent)); err == nil {
			t.Errorf("%s créé pour un projet brut", absent)
		}
	}
	r.wait(t, 20*time.Second, "ready", isTerm(id214("TEST", "brut-remote"), "status", func(e map[string]any) bool { return e["state"] == "ready" }))
	for _, e := range r.all() {
		if e["_name"] == "initProposal" {
			t.Errorf("proposition /init-project pour un projet brut : %v", e)
		}
	}
}

// Remote d'un projet brut qui ressemble à une option de git (`-u`, `--upload-pack=x`) : jamais interprété comme option ;
// l'échec est lisible et RIEN n'est laissé (dossier du projet, catégorie créée) ni écrit dans la config.
func TestCreateProjetBrutRemoteEnOption214(t *testing.T) {
	base := base214(t)
	fakeClaudeSession214(t)
	var r recorder
	a := newApp(t, r.emit)
	cleanupApp(t, a)
	for _, remote := range []string{"-u", "--upload-pack=touch /tmp/PREUVE-REMOTE-214"} {
		avant := snapDir214(t, base)
		b, _ := json.Marshal(host214(map[string]any{"category": "NEUVE", "newCategory": true, "name": "p", "source": "empty", "remote": remote}))
		res, err := a.Dispatch("create", b)
		if err == nil {
			if m, _ := res.(map[string]any); m != nil && m["job"] != nil { // forme asynchrone (#351) : on attend la fin du job avant de relire le disque
				res = settle351(t, a, m)
			}
			if m, _ := res.(map[string]any); m["tab"] != nil {
				t.Errorf("remote %q accepté : %v", remote, res)
			}
		} else if strings.TrimSpace(err.Error()) == "" {
			t.Errorf("remote %q : erreur sans message", remote)
		}
		if apres := snapDir214(t, base); len(apres) != len(avant) {
			t.Errorf("remote %q : reste sur le disque : %v", remote, apres)
		}
		if _, err := os.Stat("/tmp/PREUVE-REMOTE-214"); err == nil {
			_ = os.Remove("/tmp/PREUVE-REMOTE-214")
			t.Errorf("remote %q : commande exécutée", remote)
		}
	}
}

var deskSockSeq atomic.Int64

// uniqueDeskSocket : un socket tmux PAR TEST (et non par processus) : un test ne se connecte jamais au serveur du test
// précédent, encore en train de s'arrêter après son kill-server (seul le premier ouvrait une session sur un socket neuf).
func uniqueDeskSocket(prefix string) string {
	return prefix + strconv.Itoa(os.Getpid()) + "-" + strconv.FormatInt(deskSockSeq.Add(1), 10)
}

// killDeskServer : kill-server puis attente que plus aucun serveur ne réponde sur ce socket (au plus 3 s).
func killDeskServer(sock string) {
	_ = exec.Command("tmux", "-L", sock, "kill-server").Run()
	for i := 0; i < 100; i++ {
		if exec.Command("tmux", "-L", sock, "list-sessions").Run() != nil {
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
}

// cleanupApp : arrêt propre d'une App de test qui a pu OUVRIR des projets (tmux). Enregistré après les autres nettoyages,
// donc exécuté avant eux : d'abord on attend la fin de toute ouverture, puis Stop.
//
// Pourquoi attendre ici et pas seulement dans Stop : a.open() lance l'ouverture dans une goroutine qui ne s'inscrit dans
// openGate qu'en début d'exécution (projterm.go run) — juste après open(), le compteur peut encore être à 0 (mesuré : 2 cas sur
// 300). Stop ne voit alors aucune ouverture en cours, le test finit, t.Setenv restaure l'environnement, et l'ouverture
// retardataire lit CL_DESK_SOCKET du test SUIVANT : elle crée « p-<clé> » sur son socket, et l'ouverture de ce test échoue
// « duplicate session » (CI : TestEnvTrustAnswerAcceptIgnoreCancel215, « ouverture après ignorer »).
func cleanupApp(t *testing.T, a *App) {
	t.Helper()
	t.Cleanup(a.Stop)
	t.Cleanup(func() {
		end := time.Now().Add(20 * time.Second)
		for time.Now().Before(end) {
			busy := false
			a.mu.Lock()
			for _, tt := range a.terms {
				if tt.info().State == "opening" {
					busy = true
				}
			}
			a.mu.Unlock()
			a.openGate.mu.Lock()
			if a.openGate.n > 0 {
				busy = true
			}
			a.openGate.mu.Unlock()
			if !busy {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
}

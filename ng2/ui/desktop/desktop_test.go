package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// recorder : événements émis par l'App (à la place de l'interface).
type recorder struct {
	mu  sync.Mutex
	evs []map[string]any
}

func (r *recorder) emit(name string, data any) {
	b, _ := json.Marshal(data)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	if m == nil {
		m = map[string]any{}
	}
	m["_name"] = name
	r.mu.Lock()
	r.evs = append(r.evs, m)
	r.mu.Unlock()
}

// Accesseurs sûrs en concurrence : emit est appelé par les goroutines de l'App (surveillant, flux) pendant que le
// test lit — jamais de lecture directe de r.evs hors de ces méthodes. Les événements sont des cartes décodées une
// fois pour toutes : la copie de la tranche suffit.

// count : nombre d'événements reçus.
func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.evs)
}

// since : copie des événements à partir du rang n.
func (r *recorder) since(n int) []map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	if n >= len(r.evs) {
		return nil
	}
	return append([]map[string]any(nil), r.evs[n:]...)
}

// all : copie de tous les événements.
func (r *recorder) all() []map[string]any { return r.since(0) }

// wait : premier événement qui satisfait ok, au plus d.
func (r *recorder) wait(t *testing.T, d time.Duration, what string, ok func(map[string]any) bool) map[string]any {
	t.Helper()
	d = max(d, waitFloor) // attente par condition : voir waitFloor (#270)
	end := time.Now().Add(d)
	seen := 0
	for time.Now().Before(end) {
		evs := r.since(seen)
		seen += len(evs)
		for _, e := range evs {
			if ok(e) {
				return e
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("pas d'événement %s en %s", what, d)
	return nil
}

func (r *recorder) output(path string) string {
	var b strings.Builder
	for _, e := range r.all() {
		if e["_name"] == "term" && e["kind"] == "out" && e["path"] == path {
			for _, c := range e["chunks"].([]any) {
				b.WriteString(c.(map[string]any)["data"].(string))
			}
		}
	}
	return b.String()
}

func isTerm(path, kind string, more func(map[string]any) bool) func(map[string]any) bool {
	return func(e map[string]any) bool {
		return e["_name"] == "term" && e["path"] == path && e["kind"] == kind && (more == nil || more(e))
	}
}

// newApp : NewApp dont les tâches de fond sont arrêtées en fin de test, avant
// l'effacement des dossiers temporaires (#141). Sans cela, le gestionnaire
// d'état continue de recalculer ses projets et écrit dans le cache du test
// suivant (CacheDir suit l'environnement du bac à sable courant) : sous
// Windows, le nettoyage de t.TempDir échouait (« directory is not empty »).
func newApp(t *testing.T, emit Emitter) *App {
	t.Helper()
	fastTicks(t) // tour lent du surveillant à 150 ms : aucune attente de secondes dans les tests
	a := NewApp(emit)
	// Stop (idempotent) puis attente des tâches suivies : relectures lancées par les réglages (applyWebUI, readCtr…), serveur
	// web, terminaux ; un écrivain encore actif au moment de l'effacement du TempDir fait échouer RemoveAll sous Windows
	// (« directory is not empty »). Le gestionnaire d'état, lui, est arrêté et attendu dans waitBackground.
	t.Cleanup(func() {
		a.Stop()
		if !a.waitBackground(15 * time.Second) {
			t.Errorf("tâches de fond de l'App encore actives 15 s après Stop : un écrivain tardif ferait échouer l'effacement du TempDir")
		}
	})
	return a
}

// stopBg arrête et attend les tâches de fond d'une App créée par un test.
func stopBg(a *App) {
	if a != nil && a.mgr != nil {
		a.mgr.Stop()
	}
}

// drainTree : os.RemoveAll de dir, retenté jusqu'à l'échéance tant que des écritures tardives le font échouer. Sur échec
// définitif, DIT ce qui reste (chemin, taille, âge de chaque fichier ; xdg_cache_home et claude_config_dir d'abord) :
// c'est ce qui permet d'identifier l'écrivain tardif d'un « directory is not empty » vu seulement en CI Windows.
func drainTree(t *testing.T, dir string, within time.Duration) {
	t.Helper()
	var err error
	for end := time.Now().Add(within); ; time.Sleep(25 * time.Millisecond) {
		if err = os.RemoveAll(dir); err == nil {
			return
		}
		if time.Now().After(end) {
			break
		}
	}
	var left []string
	_ = filepath.Walk(dir, func(p string, st os.FileInfo, werr error) error {
		if werr != nil || st == nil {
			left = append(left, p+" (illisible : "+fmt.Sprint(werr)+")")
			return nil
		}
		kind := "fichier"
		if st.IsDir() {
			kind = "dossier"
		}
		rel, _ := filepath.Rel(dir, p)
		left = append(left, fmt.Sprintf("%-8s %s  %d o  modifié il y a %s", kind, rel, st.Size(), time.Since(st.ModTime()).Round(time.Millisecond)))
		return nil
	})
	sort.SliceStable(left, func(i, j int) bool { // caches et config claude d'abord : ce sont les écrivains tardifs habituels
		pri := func(s string) int {
			if strings.Contains(s, "xdg_cache_home") || strings.Contains(s, "claude_config_dir") {
				return 0
			}
			return 1
		}
		return pri(left[i]) < pri(left[j])
	})
	if len(left) > 40 {
		left = append(left[:40], fmt.Sprintf("… et %d autres", len(left)-40))
	}
	msg := fmt.Sprintf("effacement du bac à sable impossible après %s (%v) ; reste :\n  %s", within, err, strings.Join(left, "\n  "))
	if runtime.GOOS == "windows" {
		// un fichier tenu ouvert un instant par un écrivain tardif ne doit pas faire échouer un test vert : dossier laissé dans le
		// temporaire du runner (supprimé avec lui) ; la liste ci-dessus dit qui écrit
		t.Log("(Windows : non bloquant) " + msg)
		return
	}
	t.Error(msg)
}

// sandboxDirPattern : motif de os.MkdirTemp du bac à sable. Le nom du dossier ne doit JAMAIS contenir tel quel le nom du test : un
// sous-test s'appelle « url=https://x:y/chemin (a|b) » et Windows refuse « <>:"/\|?* » dans un nom de dossier (« The directory name is
// invalid ») ; t.TempDir() assainissait lui-même. Ici : préfixe fixe (jamais un nom réservé CON, NUL, COM1…), seuls [A-Za-z0-9_-],
// 24 caractères au plus (chemins courts : les sockets et les chemins Windows sont limités), jamais de point ni d'espace final ; l'unicité
// vient du suffixe aléatoire de MkdirTemp.
func sandboxDirPattern(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
		if b.Len() >= 24 {
			break
		}
	}
	return "cl-sbx-" + b.String() + "-"
}

// sandbox : HOME, config, CLAUDE_CONFIG_DIR et racine de projets isolés ; un
// projet git par nom.
func sandbox(t *testing.T, root string, names ...string) (projects []string) {
	t.Helper()
	if root == "" {
		// Racine créée ICI (pas par t.TempDir) : son effacement est fait par drainTree, avec reprises ; le RemoveAll de t.TempDir,
		// lui, n'est tenté qu'une fois, juste après, et échouait sous Windows (« The directory is not empty ») quand un écrivain tardif
		// (recherche de mise à jour en cours, serveur de fichiers) recréait xdg_cache_home entre les deux (#270).
		var err error
		if root, err = os.MkdirTemp("", sandboxDirPattern(t.Name())); err != nil {
			t.Fatal(err)
		}
	}
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "CL_CONFIG_DIR", "CLAUDE_CONFIG_DIR"} {
		t.Setenv(k, filepath.Join(root, strings.ToLower(k)))
		_ = os.MkdirAll(filepath.Join(root, strings.ToLower(k)), 0o755)
	}
	if runtime.GOOS == "windows" {
		t.Setenv("APPDATA", filepath.Join(root, "appdata"))
		t.Setenv("LOCALAPPDATA", filepath.Join(root, "localappdata"))
		t.Setenv("USERPROFILE", filepath.Join(root, "home"))
	}
	t.Setenv("CL_ROOTS", filepath.Join(root, "PROJETS"))
	// dernier nettoyage (s'exécute APRÈS l'arrêt de l'App et l'attente des cartes) : une écriture de cache d'une tâche de
	// fond qui finit juste après la fin du test ferait échouer le RemoveAll de t.TempDir (« directory not empty », #224) —
	// on vide l'arborescence avec reprises jusqu'à une échéance, avant que t.TempDir ne s'en charge
	t.Cleanup(func() { drainTree(t, root, 15*time.Second) })
	t.Cleanup(cardsBg.Wait) // cartes complétées en tâche de fond : finies avant le nettoyage
	t.Setenv("CL_NO_UPDATE", "1")
	oldOwner := foreignOwner.Get() // jamais d'interrogation des moteurs (ni du réseau) dans les tests
	foreignOwner.Set(func(string) string { return "" })
	t.Cleanup(func() { foreignOwner.Set(oldOwner) })
	oldRun := runningOwner.Get() // idem : aucun listing des moteurs
	runningOwner.Set(func(string) string { return "" })
	t.Cleanup(func() { runningOwner.Set(oldRun) })
	// un podman présent (runner de CI) crée son stockage sous XDG_DATA_HOME,
	// avec des droits que le nettoyage de t.TempDir ne peut pas effacer : hors
	// du dossier temporaire du test
	t.Setenv("XDG_DATA_HOME", filepath.Join(os.TempDir(), "cl-desk-test-data"))
	for _, n := range names {
		p := filepath.Join(root, "PROJETS", "TEST", n)
		_ = os.MkdirAll(p, 0o755)
		if out, err := exec.Command("git", "-C", p, "init", "-q").CombinedOutput(); err != nil {
			t.Fatalf("git init : %v %s", err, out)
		}
		projects = append(projects, p)
	}
	return projects
}

func TestSnapshotRowsAndLegend(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	ps := sandbox(t, "", "alpha", "beta")
	var r recorder
	a := newApp(t, r.emit)
	a.gitAll()
	s := a.Snapshot()
	var kinds, names []string
	for _, row := range s.Rows {
		kinds = append(kinds, row.Kind)
		names = append(names, row.Name)
	}
	if strings.Join(kinds, ",") != "root,cat,project,project" || names[2] != "alpha" || names[3] != "beta" {
		t.Fatalf("arbre : %v %v", kinds, names)
	}
	p := s.Rows[2]
	if p.Dot == nil || p.Dot.Icon != "○" || !p.GitOK || len(p.Badges) == 0 || p.Color == "" {
		t.Errorf("ligne projet : %+v", p)
	}
	// la légende des cartes = pastille puis badges de la ligne, même ordre
	a.sel = ps[0]
	c := a.Cards()
	if len(c.Legend) != 1+len(p.Badges) || c.Legend[0].Icon != p.Dot.Icon || c.Legend[1].Icon != p.Badges[0].Icon {
		t.Errorf("légende %+v / ligne %+v", c.Legend, p.Badges)
	}
	if c.Name != "alpha" || !c.Loaded {
		t.Errorf("cartes : %+v", c)
	}
}

func TestDispatch(t *testing.T) {
	sandbox(t, "", "alpha")
	var r recorder
	a := newApp(t, r.emit)
	res, err := a.Dispatch("init", nil)
	if err != nil {
		t.Fatal(err)
	}
	m := res.(map[string]any)
	if _, ok := m["state"].(Snapshot); !ok || m["help"] == nil || m["tools"] != nil { // outils : appel à part (#130)
		t.Errorf("init : %#v", m)
	}
	if tl, err := a.Dispatch("tools", nil); err != nil || tl == nil {
		t.Errorf("tools : %v %v", tl, err)
	}
	if _, err := a.Dispatch("inconnu", nil); err == nil {
		t.Error("appel inconnu accepté")
	}
	if _, err := a.Dispatch("select", json.RawMessage(`{"path":42}`)); err == nil {
		t.Error("arguments invalides acceptés")
	}
	// fermeture d'un projet où rien ne tourne : message, pas de question
	res, err = a.Dispatch("close", json.RawMessage(`{"path":`+strconv.Quote(a.projectPaths()[0])+`}`))
	if err != nil || !strings.Contains(fmt.Sprint(res), "rien ne tourne") {
		t.Errorf("close : %v %v", res, err)
	}
	// #214 (contrat CHANGED) : create = base (racine configurée) + catégorie + nom ; un refus est { ok:false, field, msg }
	cat := filepath.Dir(a.projectPaths()[0]) // <racine>/TEST
	root, category := filepath.Dir(cat), filepath.Base(cat)
	refuse := func(name, field, motif string) {
		t.Helper()
		res, err := a.Dispatch("create", json.RawMessage(`{"base":`+strconv.Quote(root)+`,"category":`+strconv.Quote(category)+`,"name":`+strconv.Quote(name)+`}`))
		m, _ := res.(map[string]any)
		if err != nil || m == nil || m["ok"] != false || m["field"] != field || !strings.Contains(fmt.Sprint(m["msg"]), motif) {
			t.Errorf("create %q = %v, %v ; attendu {ok:false, field:%q, msg ~ %q}", name, res, err, field, motif)
		}
	}
	refuse("../x", "name", "nom invalide")
	refuse("alpha", "name", "existe déjà")
}

func TestReleaseSpansAndMsCard(t *testing.T) {
	ms := core.MsState{Kind: core.MsIdle, Pending: []core.MsRow{{Title: "v1 — a", Open: 1, Closed: 3}}, Release: "v1.0.0", ReleaseAt: time.Now().Add(-2 * time.Hour)}
	sp := releaseSpans(ms, "v0.9.0")
	if len(sp) != 3 || sp[0].Text != "v1.0.0" || sp[2].Tone != "yellow" {
		t.Errorf("release : %+v", sp)
	}
	if sp := releaseSpans(core.MsState{}, "v2"); sp[1].Text != " (tag git)" {
		t.Errorf("tag seul : %+v", sp)
	}
	c := msCard(ms)
	if c.Kind != "idle" || len(c.Pending) != 1 || c.Pending[0].Total != 4 {
		t.Errorf("milestone : %+v", c)
	}
	if msCard(core.MsState{}) != nil {
		t.Error("carte sans milestone")
	}
}

func TestLaunchInputLineEditing(t *testing.T) {
	var r recorder
	a := &App{emit: r.emit, cfg: core.LoadConfig()}
	pt := newProjTerm(a, core.Node{Path: "/p", Name: "p"}, core.LaunchNormal)
	pt.launchInput("lx\x7fp")
	pt.launchInput("\r")
	select {
	case l := <-pt.lines:
		if l != "lp\n" {
			t.Errorf("ligne = %q", l)
		}
	default:
		t.Fatal("pas de ligne")
	}
}

// tmux local : client de contrôle, mise en page de core appliquée, amorçage
// et saisie, comme pour un projet en conteneur (même code, autre transport).
func TestHostProjectWithTmux(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("pas de tmux sous Windows")
	}
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux absent")
	}
	ps := sandbox(t, "", "alpha")
	sock := uniqueDeskSocket("cl-desk-test-")
	t.Setenv("CL_DESK_SOCKET", sock)
	t.Cleanup(func() { killDeskServer(sock) })
	fake := filepath.Join(t.TempDir(), "claude")
	_ = os.WriteFile(fake, []byte("#!/bin/sh\necho faux claude prêt\nwhile read -r l; do echo \"reçu:$l\"; done\n"), 0o755)
	t.Setenv("CL_CLAUDE_BIN", fake)
	_ = core.WriteAssignment(ps[0], "host") // pas de question d'exécution (moteurs détectés)

	var r recorder
	a := newApp(t, r.emit)
	// ouvertures simultanées (double-clic et Entrée, reattach) : un seul onglet
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := a.open(ps[0], core.LaunchNormal)
			if err != nil || fmt.Sprint(res) != fmt.Sprint(map[string]any{"tab": ps[0]}) {
				t.Errorf("open : %v %v", res, err)
			}
		}()
	}
	wg.Wait()
	a.mu.Lock()
	tabs := len(a.order)
	a.mu.Unlock()
	if tabs != 1 {
		t.Fatalf("ouvertures simultanées : %d onglets", tabs)
	}
	pt := a.term(ps[0])
	pt.resize(120, 40)
	r.wait(t, 20*time.Second, "ready", isTerm(ps[0], "status", func(e map[string]any) bool { return e["state"] == "ready" }))
	r.wait(t, 10*time.Second, "layout", isTerm(ps[0], "layout", nil))
	end := time.Now().Add(30 * time.Second)
	for !strings.Contains(r.output(ps[0]), "faux claude prêt") && time.Now().Before(end) {
		time.Sleep(100 * time.Millisecond)
	}
	if !strings.Contains(r.output(ps[0]), "faux claude prêt") {
		t.Fatalf("sortie du leader : %q", r.output(ps[0]))
	}
	leader := pt.lastLayout().Leader
	pt.input(leader, "bonjour é\r")
	end = time.Now().Add(30 * time.Second)
	for !strings.Contains(r.output(ps[0]), "reçu:bonjour é") && time.Now().Before(end) {
		time.Sleep(100 * time.Millisecond)
	}
	if !strings.Contains(r.output(ps[0]), "reçu:bonjour é") {
		t.Fatalf("saisie non reçue : %q", r.output(ps[0]))
	}

	// une team de 7 teammates (dont un cdp) : leader et cdp en haut, puis 6
	// teammates sur deux lignes (3 / 3) : 3 lignes en tout
	tm := func(args ...string) string {
		out, _ := exec.Command("tmux", append([]string{"-L", sock}, args...)...).Output()
		return strings.TrimSpace(string(out))
	}
	win := "=" + hostSession(ps[0]) + ":"
	for i := 0; i < 7; i++ {
		tm("split-window", "-d", "-t", win, "sh -c 'echo teammate; exec cat'")
		tm("select-layout", "-t", win, "tiled")
	}
	ids := strings.Fields(tm("list-panes", "-t", win, "-F", "#{pane_id}"))
	if len(ids) != 8 {
		t.Fatalf("panes : %v", ids)
	}
	members := []core.TeamMember{{Name: "team-lead", Cwd: core.ClaudePath(ps[0])}}
	for i, id := range ids {
		if id == leader {
			continue
		}
		m := core.TeamMember{Name: fmt.Sprintf("agent-%d", i), PaneID: id, IsActive: i%2 == 0}
		if len(members) == 1 {
			m.AgentType, m.Name = "cdp", "cdp"
		}
		members = append(members, m)
	}
	d := filepath.Join(core.ClaudeDir(), "teams", "t1")
	_ = os.MkdirAll(d, 0o755)
	b, _ := json.Marshal(core.TeamConfig{Members: members})
	_ = os.WriteFile(filepath.Join(d, "config.json"), b, 0o644)
	ev := r.wait(t, 15*time.Second, "mise en page de la team", isTerm(ps[0], "layout", func(e map[string]any) bool {
		l := e["layout"].(map[string]any)
		ps := l["panes"].([]any)
		if len(ps) != 8 {
			return false
		}
		top := 0
		for _, p := range ps {
			if p.(map[string]any)["y"].(float64) == 0 {
				top++
			}
		}
		return top == 2 // leader + cdp seuls sur la première ligne
	}))
	rows := map[float64]int{}
	for _, p := range ev["layout"].(map[string]any)["panes"].([]any) {
		rows[p.(map[string]any)["y"].(float64)]++
	}
	if len(rows) != 3 || rows[0] != 2 {
		t.Errorf("lignes : %v (attendu 2 / 3 / 3)", rows)
	}
	// teintes : actifs éclaircis, inactifs assombris (couleur du projet)
	cfg := core.LoadConfig()
	base := cfg.ProjectColor(filepath.Base(ps[0]))
	want := map[string]string{}
	for _, m := range members[1:] {
		mm := m
		want[m.PaneID] = core.Colour256Hex(core.PaneShade(cfg, base, &mm, false))
	}
	r.wait(t, 10*time.Second, "teintes", isTerm(ps[0], "layout", func(e map[string]any) bool {
		for _, p := range e["layout"].(map[string]any)["panes"].([]any) {
			pm := p.(map[string]any)
			if w, ok := want[pm["id"].(string)]; ok && pm["bg"] != w {
				return false
			}
		}
		return true
	}))

	// fenêtre redimensionnée : la team est remise en page à la nouvelle taille
	// (3 lignes : le haut sur 3/7 de la hauteur). v6.2.0 (#152) : pane-border-status top
	// donne une ligne de titre tmux à chaque pane ; celle d'un pane de la rangée du haut
	// est prise sur son contenu — H = cellule − 1, Y reste la cellule (l'en-tête dessiné
	// par l'interface prend la place du titre tmux)
	pt.resize(150, 60)
	resized := func(e map[string]any) bool {
		if !isTerm(ps[0], "layout", nil)(e) {
			return false
		}
		l := e["layout"].(map[string]any)
		if l["rows"].(float64) != 60 {
			return false
		}
		for _, p := range l["panes"].([]any) {
			pm := p.(map[string]any)
			if pm["id"] == leader {
				cell := float64(60 * cfg.Layout3RowLeaderNum / cfg.Layout3RowDen)
				return pm["h"].(float64) == cell-1 && pm["y"].(float64) == 0
			}
		}
		return false
	}
	// attente sur l'ÉVÉNEMENT (jamais un délai fixe) : si la machine est chargée et que le redimensionnement a été absorbé avant que tmux ait suivi, il est rejoué (comme le ferait
	// l'utilisateur) ; chaque rejeu est journalisé, et l'échec final affiche la dernière mise en page reçue — un vrai blocage n'est pas masqué.
	seen, lastLayout, nudges := 0, "", 0
	for deadline, next := time.Now().Add(2*time.Minute), time.Now().Add(15*time.Second); ; time.Sleep(50 * time.Millisecond) {
		evs := r.since(seen)
		seen += len(evs)
		matched := false
		for _, e := range evs {
			if isTerm(ps[0], "layout", nil)(e) {
				b, _ := json.Marshal(e["layout"])
				lastLayout = string(b)
			}
			if resized(e) {
				matched = true
			}
		}
		if matched {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("pas de mise en page après redimensionnement en 2 min (%d rejeu(x)) ; dernière mise en page reçue : %s", nudges, lastLayout)
		}
		if time.Now().After(next) {
			nudges++
			t.Logf("mise en page non reçue après 15 s : redimensionnement rejoué (%d)", nudges)
			pt.resize(150, 59)
			pt.resize(150, 60)
			next = time.Now().Add(15 * time.Second)
		}
	}

	// redimensionnements en rafale (fenêtre glissée, maximiser / restaurer) :
	// tmux suit la dernière taille, la team est remise en page et chaque pane
	// est recapturé une fois la rafale finie
	resets := func() int {
		n := 0
		for _, e := range r.all() {
			if e["_name"] == "term" && e["kind"] == "out" {
				for _, c := range e["chunks"].([]any) {
					if cm := c.(map[string]any); cm["pane"] == leader && cm["reset"] == true {
						n++
					}
				}
			}
		}
		return n
	}
	before := resets()
	for _, sz := range [][2]int{{100, 30}, {200, 70}, {90, 28}, {200, 70}, {140, 46}} {
		pt.resize(sz[0], sz[1])
		time.Sleep(60 * time.Millisecond)
	}
	r.wait(t, 10*time.Second, "taille finale", isTerm(ps[0], "layout", func(e map[string]any) bool {
		l := e["layout"].(map[string]any)
		return l["cols"].(float64) == 140 && l["rows"].(float64) == 46
	}))
	end = time.Now().Add(30 * time.Second)
	for resets() == before && time.Now().Before(end) {
		time.Sleep(100 * time.Millisecond)
	}
	if resets() == before {
		t.Error("pas de recapture du leader après le redimensionnement")
	}
	if out, _ := exec.Command("tmux", "-L", sock, "display", "-p", "-t", win, "#{window_width}x#{window_height}").Output(); strings.TrimSpace(string(out)) != "140x46" {
		t.Errorf("taille tmux : %s", out)
	}

	// un tour lent sans changement : une recherche de team, un seul list-panes
	settle(t) // mise en page des tours précédents faite
	for i := 0; i < 2; i++ {
		pt.tick(false)
	}
	r0, f0 := atomic.LoadInt32(&pt.reads), atomic.LoadInt32(&pt.finds)
	pt.tick(false)
	if dr, df := atomic.LoadInt32(&pt.reads)-r0, atomic.LoadInt32(&pt.finds)-f0; df > 2 || dr > 2 || df < 1 {
		// le watcher peut glisser un tour pendant la mesure : au plus 2
		t.Errorf("un tour : %d list-panes, %d recherches de team", dr, df)
	}

	// carte Team : panes relevés par le watcher, pas d'appel tmux
	if infos := pt.paneInfos(); len(infos) != 8 || infos[0].PID == "" {
		t.Errorf("panes en cache : %+v", infos)
	}

	// détacher l'onglet : la session continue dans tmux
	a.detachTab(ps[0])
	if tm("has-session", "-t", "="+hostSession(ps[0])) != "" || exec.Command("tmux", "-L", sock, "has-session", "-t", "="+hostSession(ps[0])).Run() != nil {
		t.Error("session perdue au détachement")
	}
}

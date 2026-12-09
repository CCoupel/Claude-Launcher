package desktop

import (
	"claude-launcher-ng2/core"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Gate LOT-3.2 (#275), point 4 : projet lancé ET ouvert → la carte ne dit jamais « arrêté » ; point 3 : « detach » (× de l'onglet) est
// accepté et retire l'onglet côté serveur.
func (u *ut4) rowOf(t *testing.T, user, path string) map[string]any {
	t.Helper()
	st := u.do(t, user, "init", map[string]any{})["state"].(map[string]any)
	for _, k := range []string{"rows", "tree"} {
		if rs, ok := st[k].([]any); ok {
			for _, r := range rs {
				if m := r.(map[string]any); m["path"] == path {
					return m
				}
			}
		}
	}
	t.Fatalf("ligne %s introuvable : %v", path, st)
	return nil
}

func TestCarteLanceeQuandOuvert275(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	if r := stopProject(func(m string, a map[string]any) map[string]any { return u.do(t, "alice", m, a) }, p4); r["ok"] != true { // arrêté
		t.Fatalf("close : %v", r)
	}
	if b, _ := os.ReadFile(u.state); !strings.Contains(string(b), "|exited|") {
		t.Fatalf("conteneur non arrêté :\n%s", b)
	}
	if r := u.rowOf(t, "alice", p4); r["stopped"] != true { // découverte mise en cache AVANT l'ouverture : projet arrêté
		t.Fatalf("avant ouverture : %v", r)
	}
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	for i := 0; i < 20; i++ { // y compris après plusieurs sondages
		r := u.rowOf(t, "alice", p4)
		if r["stopped"] == true {
			t.Fatalf("projet ouvert et lancé mais carte « arrêté » (essai %d) : %v", i, r)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestDetachRetireLOnglet275(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	r := u.do(t, "alice", "detach", map[string]any{"path": p4})
	if r["error"] != nil {
		t.Fatalf("detach refusé : %v", r)
	}
	if s := u.tabState(t, "alice", p4); s != "" {
		t.Errorf("onglet toujours présent après detach : %q", s)
	}
	_ = fmt.Sprint()
}

// Fermer : l'onglet disparaît du serveur ET le conteneur est arrêté ; rouvrir repart d'une session neuve (jamais l'ancienne).
func TestFermerRetireLOngletEtArrete275(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	// comme l'admin : « close » pose la question (rien n'est arrêté), « closeConfirm » ferme proprement (session claude puis conteneur)
	r := u.do(t, "alice", "close", map[string]any{"path": p4})
	q, _ := r["question"].(string)
	if !strings.HasPrefix(q, "Fermer proj ?") || !strings.HasSuffix(q, "o/N") {
		t.Fatalf("close : pas de question de fermeture : %v", r)
	}
	if b, _ := os.ReadFile(u.state); strings.Contains(string(b), "|exited|") {
		t.Fatalf("conteneur arrêté AVANT la confirmation :\n%s", b)
	}
	if r := u.do(t, "alice", "closeConfirm", map[string]any{"path": p4}); r["ok"] != true {
		t.Fatalf("closeConfirm : %v", r)
	}
	for i := 0; i < 100 && u.tabState(t, "alice", p4) != ""; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if s := u.tabState(t, "alice", p4); s != "" {
		t.Errorf("onglet toujours présent après fermeture : %q", s)
	}
	for i := 0; i < 100; i++ {
		if b, _ := os.ReadFile(u.state); strings.Contains(string(b), "|exited|") {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if b, _ := os.ReadFile(u.state); !strings.Contains(string(b), "|exited|") {
		t.Errorf("conteneur non arrêté :\n%s", b)
	}
	// la fermeture se termine dans une goroutine APRÈS l'arrêt du conteneur (étape « fermeture… » levée, découverte relue) : on attend la fin, jamais une lecture unique
	var row map[string]any
	for i := 0; i < 100; i++ {
		if row = u.rowOf(t, "alice", p4); row["closing"] == nil && row["open"] != true && row["stopped"] == true {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Errorf("carte après fermeture : %v", row)
}

// Parité (#275) : « tools » (appelé à chaque chargement) répond ; le déplacement a son dialogue (projectMoveInfo) ; rescan / relayout / reattach existent.
func TestMethodesDeParite275(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	if r := u.do(t, "alice", "tools", map[string]any{}); r["error"] != nil || r["missing"] != float64(0) {
		t.Errorf("tools : %v", r)
	}
	r := u.do(t, "alice", "projectMoveInfo", map[string]any{"path": p4})
	if r["error"] != nil || r["name"] != "proj" || r["category"] != "cat" {
		t.Fatalf("projectMoveInfo : %v", r)
	}
	if b, _ := r["blockers"].([]any); len(b) == 0 {
		t.Errorf("projet ouvert : déplacement non bloqué : %v", r)
	}
	r = u.do(t, "alice", "projectMoveInfo", map[string]any{"path": p4, "category": "cat", "name": "autre"})
	if d, _ := r["dest"].(map[string]any); d == nil || d["ok"] != true || d["key"] != "autre" {
		t.Errorf("destination : %v", r)
	}
	r = u.do(t, "alice", "projectMoveInfo", map[string]any{"path": p4, "category": "cat", "name": "../x"})
	if d, _ := r["dest"].(map[string]any); d == nil || d["ok"] != false || d["field"] != "name" {
		t.Errorf("destination invalide acceptée : %v", r)
	}
	for _, m := range []string{"projectMoveResume", "projectMoveAbort", "rescan", "relayout"} {
		if r := u.do(t, "alice", m, map[string]any{"path": p4, "id": "x"}); r["error"] != nil {
			t.Errorf("%s refusée : %v", m, r)
		}
	}
	if r := u.do(t, "alice", "reattach", map[string]any{"path": p4}); r["ok"] != true || r["tab"] != p4 {
		t.Errorf("reattach d'un onglet attaché : %v", r)
	}
	u.do(t, "alice", "detach", map[string]any{"path": p4})
	if r := u.do(t, "alice", "reattach", map[string]any{"path": p4}); r["error"] != nil {
		t.Errorf("reattach : %v", r)
	}
}

// Garde : toute méthode appelée par app.js est autorisée dans l'espace d'un utilisateur OU figure dans la liste NOMMÉE des refus légitimes.
func TestToutesLesMethodesDuJSSontCouvertes275(t *testing.T) {
	b, err := os.ReadFile("frontend/app.js")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`(?:\bcall|transport\.call)\('([A-Za-z]+)'`)
	seen := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(string(b), -1) {
		seen[m[1]] = true
	}
	if len(seen) < 30 {
		t.Fatalf("extraction des appels : %d méthodes seulement", len(seen))
	}
	for m := range seen {
		if !userMethods[m] && !userNoSpaceMethods[m] {
			t.Errorf("app.js appelle « %s » : ni dans userMethods ni dans userNoSpaceMethods (parité admin/utilisateur)", m)
		}
	}
}

// stopProject : arrêt « comme l'utilisateur » (Fermer + confirmation) ; rend {ok:true} quand rien ne tourne plus.
func stopProject(call func(string, map[string]any) map[string]any, id string) map[string]any {
	a := map[string]any{"path": id}
	r := call("close", a)
	if r["question"] != nil {
		call("closeConfirm", a)
	}
	// attente à ÉCHÉANCE (jamais un nombre fixe de tours) : une ouverture encore en cours sous charge termine avant la fermeture
	deadline := time.Now().Add(60 * time.Second)
	last := ""
	for {
		r := call("close", a)
		m, _ := r["msg"].(string)
		if strings.Contains(m, "rien ne tourne") {
			return map[string]any{"ok": true}
		}
		if q := r["question"]; q != nil { // une confirmation est redemandée (session apparue entre-temps)
			call("closeConfirm", a)
		}
		if m != "" {
			last = m
		}
		if time.Now().After(deadline) {
			return map[string]any{"ok": false, "msg": "arrêt non terminé après 60 s (dernier message : " + last + ")"}
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Jalon 4 (parité) : « refreshing » pendant un F5 (second F5 refusé), « canForce » seulement quand la session a disparu, question puis confirmation.
func TestRefreshingEtCanForce275(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	if r := u.rowOf(t, "alice", p4); r["canForce"] == true || r["refreshing"] == true {
		t.Fatalf("projet sain : %v", r)
	}
	// F5 lent : la ligne est « refreshing », un second F5 est refusé
	in, release := make(chan struct{}), make(chan struct{})
	old := userRefreshHook
	userRefreshHook = func() { close(in); <-release }
	defer func() { userRefreshHook = old }()
	done := make(chan map[string]any)
	go func() { done <- u.do(t, "alice", "refreshProject", map[string]any{"path": p4}) }()
	<-in
	if r := u.rowOf(t, "alice", p4); r["refreshing"] != true {
		t.Errorf("F5 en cours : ligne sans refreshing : %v", r)
	}
	userRefreshHook = old
	if r := u.do(t, "alice", "refreshProject", map[string]any{"path": p4}); r["ok"] == true {
		t.Errorf("second F5 accepté : %v", r)
	}
	close(release)
	if r := <-done; r["ok"] != true {
		t.Errorf("F5 : %v", r)
	}
	if r := u.rowOf(t, "alice", p4); r["refreshing"] == true {
		t.Errorf("refreshing resté après le F5 : %v", r)
	}
	// le conteneur est arrêté sous l'onglet (hors launcher) : « Forcer la fermeture » devient proposable ; question puis confirmation
	b, _ := os.ReadFile(u.state)
	_ = os.WriteFile(u.state, []byte(strings.ReplaceAll(string(b), "|running|", "|exited|")), 0o644)
	u.do(t, "alice", "rescan", map[string]any{})
	var r map[string]any
	for i := 0; i < 30; i++ {
		if r = u.rowOf(t, "alice", p4); r["canForce"] == true {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if r["canForce"] != true {
		t.Fatalf("conteneur arrêté sous un onglet ouvert : canForce absent : %v", r)
	}
	q := u.do(t, "alice", "forceClose", map[string]any{"path": p4})
	if s, _ := q["question"].(string); !strings.HasPrefix(s, "Forcer la fermeture de proj ?") || q["why"] == nil {
		t.Fatalf("forceClose : %v", q)
	}
	if r := u.do(t, "alice", "forceCloseConfirm", map[string]any{"path": p4}); r["ok"] != true {
		t.Fatalf("forceCloseConfirm : %v", r)
	}
	if s := u.tabState(t, "alice", p4); s != "" {
		t.Errorf("onglet présent après fermeture forcée : %q", s)
	}
	if r := u.do(t, "alice", "forceCloseConfirm", map[string]any{"path": p4}); r["ok"] == true {
		t.Errorf("confirmation sans question acceptée : %v", r)
	}
}

// Jalon Team (parité) : la carte d'un projet OUVERT porte la Team (lignes du watcher, comme l'admin), teamToggle est autorisé et répond comme l'admin.
func TestCarteTeamEtToggle275(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	if r := u.do(t, "alice", "teamToggle", map[string]any{"path": p4, "pane": "%1"}); r["ok"] != false || r["msg"] != "projet fermé" {
		t.Errorf("teamToggle sur un projet sans onglet : %v", r)
	}
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	var c map[string]any
	var team []any
	for i := 0; i < 50 && len(team) == 0; i++ { // le watcher publie les panes au bout de quelques tours
		c = u.do(t, "alice", "cardsFor", map[string]any{"path": p4})
		team, _ = c["team"].([]any)
		time.Sleep(100 * time.Millisecond)
	}
	if len(team) == 0 {
		t.Fatalf("carte d'un projet ouvert sans ligne Team : %v", c)
	}
	if r := u.do(t, "alice", "teamToggle", map[string]any{"path": p4, "pane": "%999"}); r["error"] != nil {
		t.Errorf("teamToggle refusé comme méthode : %v", r)
	}
}

// Jalon couleur (parité) : « Couleur… » / organisation / masquage d'un projet utilisateur sont rangés dans l'état du projet (state.json), validés comme chez
// l'admin, vus sur la ligne, et survivent à un F5 (relecture de l'état).
func TestCouleurDeProjet275(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	before := u.rowOf(t, "alice", p4)["color"]
	for _, bad := range []map[string]any{{"color": "300"}, {"color": "rouge"}, {"layout": "diagonale"}, {"hideIdle": "parfois"}} {
		bad["path"] = p4
		if r := u.do(t, "alice", "projectApply", bad); r["ok"] == true {
			t.Errorf("valeur invalide acceptée %v : %v", bad, r)
		}
	}
	if r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "color": "200", "layout": "left", "hideIdle": "none"}); r["ok"] != true {
		t.Fatalf("projectApply : %v", r)
	}
	want := core.Colour256Hex("200")
	if c := u.rowOf(t, "alice", p4)["color"]; c != want || c == before {
		t.Errorf("couleur de la ligne : %v (attendu %s, avant %v)", c, want, before)
	}
	b, _ := os.ReadFile(filepath.Join(u.files, "state.json"))
	if !strings.Contains(string(b), `"color":"200"`) || !strings.Contains(string(b), `"layout":"left"`) || !strings.Contains(string(b), `"hideIdle":"none"`) {
		t.Errorf("state.json : %s", b)
	}
	// F5 : l'état est relu et réécrit, les réglages d'affichage restent
	if r := u.do(t, "alice", "refreshProject", map[string]any{"path": p4}); r["ok"] != true {
		t.Fatalf("F5 : %v", r)
	}
	if b, _ := os.ReadFile(filepath.Join(u.files, "state.json")); !strings.Contains(string(b), `"color":"200"`) {
		t.Errorf("couleur perdue après F5 : %s", b)
	}
	// retour au défaut
	u.do(t, "alice", "projectApply", map[string]any{"path": p4, "color": ""})
	if c := u.rowOf(t, "alice", p4)["color"]; c != before {
		t.Errorf("couleur par défaut non rétablie : %v (attendu %v)", c, before)
	}
}

// Jalon Attention (parité) : un teamleader en attente (charge écrite par le hook dans le conteneur) donne Row.attention et TabInfo.attention, les évènements
// « attention » / « attentionEnd » ; elle disparaît à la fin de l'attente ; charge périmée, trop grosse ou d'un autre pane ignorée ; aucune valeur
// utilisateur dans le script exec.
func TestAttentionUtilisateur275(t *testing.T) {
	old1, old2 := userAttnEvery.Load(), userAttnRunNth.Load()
	userAttnEvery.Store(int64(150 * time.Millisecond))
	userAttnRunNth.Store(2)
	defer func() { userAttnEvery.Store(old1); userAttnRunNth.Store(old2) }()
	u := ut4StartWith(t, `      *"[0-9]*.json"*) for f in "$F"/attention/[0-9]*.json; do [ -f "$f" ] || continue; printf '\n%s %s %s\n' "$prev" "$(basename "$f")" "$(stat -c %Y "$f")"; head -c 65537 "$f"; done ;;`)
	u.create(t)
	st, cancel := u.stream(t, "alice")
	defer cancel()
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	dir := filepath.Join(u.files, "attention")
	_ = os.MkdirAll(dir, 0o755)
	payload := `{"hook_event_name":"PreToolUse","tool_name":"AskUserQuestion","tool_input":{"questions":[{"question":"On déploie <b>maintenant</b> ?"}]}}`
	for _, pane := range []string{"0", "1", "2", "3"} { // seul le pane du leader compte
		_ = os.WriteFile(filepath.Join(dir, pane+".json"), []byte(payload), 0o644)
	}
	_ = os.WriteFile(filepath.Join(dir, "9.json"), []byte(strings.Repeat("x", 70000)), 0o644) // trop gros : ignoré
	has := func() (bool, any) {
		r := u.rowOf(t, "alice", p4)
		a, ok := r["attention"].(map[string]any)
		return ok && a["kind"] == "question", a
	}
	var a any
	var ok bool
	for i := 0; i < 60 && !ok; i++ {
		ok, a = has()
		time.Sleep(100 * time.Millisecond)
	}
	if !ok {
		t.Fatalf("aucune attente sur la ligne : %v", u.rowOf(t, "alice", p4))
	}
	if m := a.(map[string]any); !strings.Contains(fmt.Sprint(m["text"]), "On déploie") || m["id"] == nil {
		t.Errorf("attente : %v", a)
	}
	foundTab := false
	for _, tb := range u.do(t, "alice", "init", map[string]any{})["state"].(map[string]any)["tabs"].([]any) {
		if m := tb.(map[string]any); m["path"] == p4 && m["attention"] != nil {
			foundTab = true
		}
	}
	if !foundTab {
		t.Error("TabInfo.attention absent")
	}
	if evs := st.wait("attention", 5*time.Second); len(evs) == 0 {
		t.Error("évènement « attention » non reçu")
	}
	// fin d'attente : le hook efface le fichier
	for _, pane := range []string{"0", "1", "2", "3"} {
		_ = os.Remove(filepath.Join(dir, pane+".json"))
	}
	for i := 0; i < 60 && ok; i++ {
		ok, _ = has()
		time.Sleep(100 * time.Millisecond)
	}
	if ok {
		t.Error("attente encore affichée après la fin")
	}
	if evs := st.wait("attentionEnd", 5*time.Second); len(evs) == 0 {
		t.Error("évènement « attentionEnd » non reçu")
	}
	// aucun nom de projet / valeur de l'utilisateur dans le TEXTE du script : seulement des arguments séparés (après « done sh »)
	seen := false
	for _, c := range strings.Split(u.calls(), "\n") {
		if text, _, ok := strings.Cut(c, "done sh "); ok && strings.Contains(c, "attention") {
			seen = true
			if strings.Contains(text, "proj") || strings.Contains(text, "/space") {
				t.Errorf("script d'attente construit avec une valeur : %s", c)
			}
		}
	}
	if !seen {
		t.Error("aucun exec de lecture d'attente journalisé")
	}
}

// M1 : lecture de l'état en ERREUR (≠ absent) → rien n'est écrit (ni le F5 ni « Couleur » n'effacent les autres réglages) ; M4 : un projet arrêté n'est pas démarré.
func TestEtatIllisibleEtProjetArrete275(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	if r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "color": "200", "layout": "left"}); r["ok"] != true {
		t.Fatalf("projectApply : %v", r)
	}
	state := filepath.Join(u.files, "state.json")
	before, _ := os.ReadFile(state)
	// lecture en échec : couleur refusée, F5 sans écriture, fichier intact
	_ = os.WriteFile(u.state+".readfail", nil, 0o644)
	if r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "color": "10"}); r["ok"] == true {
		t.Errorf("couleur acceptée sur une lecture en échec : %v", r)
	}
	u.do(t, "alice", "refreshProject", map[string]any{"path": p4})
	if after, _ := os.ReadFile(state); string(after) != string(before) {
		t.Errorf("état réécrit malgré une lecture en échec :\n%s\n→\n%s", before, after)
	}
	_ = os.Remove(u.state + ".readfail")
	// projet arrêté : LOT-2.2 — « Couleur » est écrite par le compagnon (state.json), le projet n'est JAMAIS démarré (avant : refusée, un projet arrêté ne pouvant être écrit)
	if r := stopProject(func(m string, a map[string]any) map[string]any { return u.do(t, "alice", m, a) }, p4); r["ok"] != true {
		t.Fatalf("arrêt : %v", r)
	}
	mark := len(strings.Split(u.calls(), "\n"))
	if r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "color": "33"}); r["ok"] != true {
		t.Errorf("couleur refusée sur un projet arrêté (écrite par le compagnon) : %v", r)
	}
	for _, c := range strings.Split(u.calls(), "\n")[mark:] {
		if strings.HasPrefix(c, "ARGV: start") {
			t.Errorf("projet arrêté démarré par « Couleur » : %s", c)
		}
	}
	if b, _ := os.ReadFile(u.state); strings.Contains(string(b), "|running|") {
		t.Errorf("conteneur redémarré :\n%s", b)
	}
	if after, _ := os.ReadFile(state); !strings.Contains(string(after), `"color":"33"`) || !strings.Contains(string(after), `"layout":"left"`) {
		t.Errorf("couleur non écrite par le compagnon (ou autres réglages perdus) : %s", after)
	}
}

// M5 : fermeture forcée — le projet revient en marche depuis la question (rien n'est fermé), question abandonnée (TTL), pod k8s, conteneur seul sans onglet.
func TestFermetureForceeCas275(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	running, _ := os.ReadFile(u.state)
	stopped := strings.ReplaceAll(string(running), "|running|", "|exited|")
	// conteneur seul en marche, sans onglet : rien à forcer
	u.do(t, "alice", "detach", map[string]any{"path": p4})
	u.do(t, "alice", "rescan", map[string]any{})
	if q := u.do(t, "alice", "forceClose", map[string]any{"path": p4}); q["question"] != nil {
		t.Errorf("conteneur en marche sans onglet : question de fermeture forcée : %v", q)
	}
	u.do(t, "alice", "open", map[string]any{"path": p4})
	u.waitTab(t, "alice", p4, "ready", 40*time.Second)
	wait := func() {
		for i := 0; i < 50; i++ {
			if u.rowOf(t, "alice", p4)["canForce"] == true {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("canForce absent : %v", u.rowOf(t, "alice", p4))
	}
	// 1. revenu en marche depuis la question : la confirmation refuse, l'onglet reste
	_ = os.WriteFile(u.state, []byte(stopped), 0o644)
	u.do(t, "alice", "rescan", map[string]any{})
	wait()
	if q := u.do(t, "alice", "forceClose", map[string]any{"path": p4}); q["question"] == nil {
		t.Fatalf("forceClose : %v", q)
	}
	_ = os.WriteFile(u.state, running, 0o644)
	if r := u.do(t, "alice", "forceCloseConfirm", map[string]any{"path": p4}); r["ok"] == true {
		t.Errorf("fermeture forcée acceptée alors que le projet est revenu en marche : %v", r)
	}
	if s := u.tabState(t, "alice", p4); s == "" {
		t.Error("onglet fermé malgré le refus")
	}
	// 2. question abandonnée : TTL
	old := userForceAskTTL
	userForceAskTTL = 50 * time.Millisecond
	defer func() { userForceAskTTL = old }()
	_ = os.WriteFile(u.state, []byte(stopped), 0o644)
	u.do(t, "alice", "rescan", map[string]any{})
	wait()
	u.do(t, "alice", "forceClose", map[string]any{"path": p4})
	time.Sleep(150 * time.Millisecond)
	if r := u.do(t, "alice", "forceCloseConfirm", map[string]any{"path": p4}); r["ok"] == true {
		t.Errorf("confirmation après le délai acceptée : %v", r)
	}
}

// k8s : la raison parle du « pod », jamais du « conteneur ».
func TestFermetureForceeK8s275(t *testing.T) {
	pi := core.ProjInfo{Open: true, CtrKnown: true, Ctr: core.Found{Running: false}, Backend: "k"}
	pi.Dot, pi.DotWhy = core.SessionOf(pi)
	ok, why, _ := core.ForceCloseable(core.ForceInput{P: pi, Tab: true, K8s: true})
	if !ok || !strings.Contains(why, "pod k8s") || strings.Contains(why, "conteneur") {
		t.Errorf("k8s : %v %q", ok, why)
	}
}

// Onglet OUVERT : « Couleur… » change aussitôt la couleur de l'onglet dans l'état poussé (et rend la couleur par défaut au retour au défaut).
func TestCouleurOngletOuvertAChaud275(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	st, cancel := u.stream(t, "alice")
	defer cancel()
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	tabColor := func() string {
		for _, tb := range u.do(t, "alice", "init", map[string]any{})["state"].(map[string]any)["tabs"].([]any) {
			if m := tb.(map[string]any); m["path"] == p4 {
				return fmt.Sprint(m["color"])
			}
		}
		return ""
	}
	before := tabColor()
	if r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "color": "200", "layout": "left"}); r["ok"] != true {
		t.Fatalf("projectApply : %v", r)
	}
	want := core.Colour256Hex("200")
	if c := tabColor(); c != want || c == before {
		t.Errorf("couleur de l'onglet ouvert : %s (attendu %s, avant %s)", c, want, before)
	}
	pushed := false // l'état POUSSÉ à l'interface porte la nouvelle couleur
	for i := 0; i < 50 && !pushed; i++ {
		for _, ev := range st.named("state") {
			if b, _ := json.Marshal(ev); strings.Contains(string(b), `"color":"`+want+`"`) && strings.Contains(string(b), `"path":"`+p4+`"`) {
				pushed = true
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !pushed {
		t.Error("l'état poussé ne porte pas la nouvelle couleur de l'onglet")
	}
	u.do(t, "alice", "projectApply", map[string]any{"path": p4, "color": ""})
	if c := tabColor(); c != before {
		t.Errorf("couleur par défaut non rétablie : %s (attendu %s)", c, before)
	}
}

// projectSettings relit les réglages ENREGISTRÉS (color, layout, hideIdle) : juste après projectApply, après invalidation de la découverte (F5) et
// quand la relecture de l'état échoue (derniers réglages connus) ; aucun appel côté utilisateur ne repart d'une Config vide.
func TestProjectSettingsRelitLesReglages275(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	u.do(t, "alice", "open", map[string]any{"path": p4})
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	get := func() map[string]any { return u.do(t, "alice", "projectSettings", map[string]any{"path": p4}) }
	if r := get(); r["layoutAuto"] != true || r["colorAuto"] != true {
		t.Fatalf("avant réglage : %v", r)
	}
	if r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "color": "22", "layout": "left", "hideIdle": "none"}); r["ok"] != true {
		t.Fatalf("projectApply : %v", r)
	}
	check := func(when string) {
		r := get()
		if r["color"] != "22" || r["layout"] != "left" || r["hideIdle"] != "none" || r["colorAuto"] == true || r["layoutAuto"] == true {
			t.Errorf("%s : projectSettings = color %v layout %v hideIdle %v (colorAuto %v)", when, r["color"], r["layout"], r["hideIdle"], r["colorAuto"])
		}
	}
	check("juste après")
	u.do(t, "alice", "rescan", map[string]any{}) // découverte invalidée, relue
	check("après rescan")
	u.do(t, "alice", "refreshProject", map[string]any{"path": p4}) // F5
	check("après F5")
	_ = os.WriteFile(u.state+".readfail", nil, 0o644) // relecture de l'état impossible : derniers réglages connus
	u.do(t, "alice", "rescan", map[string]any{})
	check("relecture en échec")
	_ = os.Remove(u.state + ".readfail")
}

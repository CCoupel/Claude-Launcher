package desktop

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// LOT-1.4b E3 — un projet du backend LOCAL « host » s'ouvre par l'instance de l'identité du poste : onglet unique (projTerm), session tmux locale dédiée (même nom que celui de la coque),
// démarrage tapé, puis détachement (la session continue).
func TestInstanceOuvreUnProjetDeLHote(t *testing.T) {
	sandbox(t, "", "alpha")
	fakeClaudeSession214(t)
	core.ResetStationForTest()
	t.Cleanup(core.ResetStationForTest)
	base := t.TempDir()
	t.Setenv("CL_ROOT_BASE", base)
	t.Setenv(core.IdentityVar, "local-admin")
	dir := filepath.Join(base, "local-admin", "PROJETS", "INFRA", "alpha")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var h spaceHub
	u := h.get(core.StationIdentity(), "")
	t.Cleanup(u.closeTerms)
	id := core.UserProjectID("host", "INFRA", "alpha")
	if res, err := u.openUserProject(id); err != nil || res.(map[string]any)["tab"] != id {
		t.Fatalf("open = %v %v", res, err)
	}
	until353(t, "onglet prêt", func() bool { tt := u.term(id); return tt != nil && tt.info().State == "ready" })
	sess := hostSession(dir)
	until353(t, "session tmux locale du projet", func() bool { return hostSessionAlive(deskSocket(), sess) })
	until353(t, "faux claude démarré dans la session", func() bool {
		out, _ := exec.Command("tmux", "-L", deskSocket(), "capture-pane", "-p", "-t", "="+sess+":").Output()
		return strings.Contains(string(out), "faux claude prêt")
	})
	if got := u.tabInfos(); len(got) != 1 || got[0].Path != id {
		t.Errorf("onglets = %+v", got)
	}
	// rouvrir = même onglet
	if res, _ := u.openUserProject(id); res.(map[string]any)["tab"] != id || len(u.tabInfos()) != 1 {
		t.Errorf("réouverture : %v %v", res, u.tabInfos())
	}
	if res, _ := u.detachUserTab(id); res != nil {
		_ = res
	}
	until353(t, "onglet retiré", func() bool { return u.term(id) == nil })
	if !hostSessionAlive(deskSocket(), sess) {
		t.Error("la session tmux doit survivre au détachement")
	}
	// projet inexistant : refus nommé
	if res, _ := u.openUserProject(core.UserProjectID("host", "INFRA", "absent")); res.(map[string]any)["ok"] != false {
		t.Errorf("projet absent accepté : %v", res)
	}
}

// Garde : en mode serveur, `host` n'ouvre rien (même pour l'admin) ; un lien d'un projet vers l'extérieur de PROJETS est refusé en mode poste.
func TestHostRefuseEnModeServeurEtParLien(t *testing.T) {
	sandbox(t, "", "alpha")
	core.ResetStationForTest()
	t.Cleanup(core.ResetStationForTest)
	base := t.TempDir()
	t.Setenv("CL_ROOT_BASE", base)
	t.Setenv(core.IdentityVar, "local-admin")
	root := filepath.Join(base, "local-admin", "PROJETS", "Cat")
	other := filepath.Join(base, "github-5", "PROJETS", "Cat", "secret")
	for _, d := range []string{filepath.Join(root, "Proj"), other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(other, filepath.Join(root, "Lien")); err != nil {
		t.Skip("liens symboliques indisponibles")
	}
	var h spaceHub
	u := h.get(core.StationIdentity(), "")
	t.Cleanup(u.closeTerms)
	if res, _ := u.openUserProject("host/Cat/Lien"); res.(map[string]any)["ok"] != false {
		t.Errorf("lien vers une autre identité accepté : %v", res)
	}
	t.Setenv(core.InClusterVar, "1")
	if res, _ := u.openUserProject("host/Cat/Proj"); res.(map[string]any)["ok"] != false {
		t.Errorf("mode serveur : host/Cat/Proj accepté pour l'admin : %v", res)
	}
	if _, _, _, err := core.ParseUserProjectID("host/Cat/Proj"); err == nil {
		t.Error("mode serveur : la règle laxiste ne doit pas s'appliquer")
	}
}

// Fermer un projet de l'hôte par l'instance : une question, rien n'est arrêté avant le « o » ; puis la session tmux est fermée et l'onglet retiré.
func TestInstanceFermeUnProjetDeLHote(t *testing.T) {
	sandbox(t, "", "alpha")
	fakeClaudeSession214(t)
	core.ResetStationForTest()
	t.Cleanup(core.ResetStationForTest)
	base := t.TempDir()
	t.Setenv("CL_ROOT_BASE", base)
	t.Setenv(core.IdentityVar, "local-admin")
	dir := filepath.Join(base, "local-admin", "PROJETS", "INFRA", "alpha")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	oldWait := closeWait
	closeWait = 3 * time.Second // le faux claude ne sort pas seul : l'arrêt gracieux est borné court
	t.Cleanup(func() { closeWait = oldWait })
	var h spaceHub
	u := h.get(core.StationIdentity(), "")
	t.Cleanup(u.closeTerms)
	id := core.UserProjectID("host", "INFRA", "alpha")
	if res, _ := u.askCloseUser(id); !strings.Contains(res.(map[string]any)["msg"].(string), "rien ne tourne") {
		t.Errorf("rien ne tourne attendu : %v", res)
	}
	_, _ = u.openUserProject(id)
	sess := hostSession(dir)
	until353(t, "session prête", func() bool {
		tt := u.term(id)
		return tt != nil && tt.info().State == "ready" && hostSessionAlive(deskSocket(), sess)
	})
	res, err := u.askCloseUser(id)
	q, _ := res.(map[string]any)["question"].(string)
	if err != nil || !strings.HasPrefix(q, "Fermer alpha ?") || !hostSessionAlive(deskSocket(), sess) {
		t.Fatalf("question attendue sans arrêt : %v %v", res, err)
	}
	if _, err := u.confirmCloseUser(id); err != nil {
		t.Fatal(err)
	}
	until353(t, "session fermée et onglet retiré", func() bool { return !hostSessionAlive(deskSocket(), sess) && u.term(id) == nil })
}

// Les lignes de l'instance disent l'état réel d'un projet de l'hôte : branche git lue, session tmux vivante = en marche (plus « arrêté »).
func TestLignesDesProjetsDeLHote(t *testing.T) {
	sandbox(t, "", "alpha")
	fakeClaudeSession214(t)
	core.ResetStationForTest()
	t.Cleanup(core.ResetStationForTest)
	base := t.TempDir()
	t.Setenv("CL_ROOT_BASE", base)
	t.Setenv(core.IdentityVar, "local-admin")
	dir := filepath.Join(base, "local-admin", "PROJETS", "INFRA", "alpha")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", dir, "init", "-q", "-b", "trunk").CombinedOutput(); err != nil {
		t.Skipf("git indisponible : %v %s", err, out)
	}
	if out, err := exec.Command("git", "-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "init").CombinedOutput(); err != nil {
		t.Skipf("git commit : %v %s", err, out)
	}
	var h spaceHub
	u := h.get(core.StationIdentity(), "")
	t.Cleanup(u.closeTerms)
	id := core.UserProjectID("host", "INFRA", "alpha")
	find := func() *userRow {
		u.invalidate()
		for _, r := range u.rows() {
			if r.Path == id {
				return &r
			}
		}
		return nil
	}
	r := find()
	if r == nil || !r.Stopped || !r.GitOK {
		t.Fatalf("projet fermé : %+v", r)
	}
	_, _ = u.openUserProject(id)
	until353(t, "session tmux de l'hôte", func() bool { return hostSessionAlive(deskSocket(), hostSession(dir)) })
	until353(t, "ligne en marche et ouverte", func() bool { r := find(); return r != nil && !r.Stopped && r.Open })
	u.invalidate()
	if c := u.cardFor(id); !c.Found || !c.Loaded || !c.IsRepo || c.Branch != "trunk" || c.Backend != "host" {
		t.Errorf("carte de l'hôte : %+v", c)
	}
}

// Réglages d'un projet de l'hôte par l'instance : mêmes champs que l'admin, couleur écrite dans le config.conf du poste (par nom) et reprise par la ligne ;
// 🔒 #216 : projet ouvert ⇒ envLocked côté serveur et écriture de l'env.yaml refusée (toute identité).
func TestReglagesDUnProjetDeLHote(t *testing.T) {
	sandbox(t, "", "alpha")
	fakeClaudeSession214(t)
	core.ResetStationForTest()
	t.Cleanup(core.ResetStationForTest)
	base := t.TempDir()
	t.Setenv("CL_ROOT_BASE", base)
	t.Setenv(core.IdentityVar, "local-admin")
	dir := filepath.Join(base, "local-admin", "PROJETS", "INFRA", "alpha")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var h spaceHub
	u := h.get(core.StationIdentity(), "")
	t.Cleanup(u.closeTerms)
	id := core.UserProjectID("host", "INFRA", "alpha")
	call := func(method string, args map[string]any) map[string]any {
		args["path"] = id
		b, _ := json.Marshal(args)
		res, err := u.dispatch(webCall{}, method, b)
		if err != nil {
			t.Fatalf("%s : %v", method, err)
		}
		m, _ := res.(map[string]any)
		if m == nil {
			bb, _ := json.Marshal(res)
			_ = json.Unmarshal(bb, &m)
		}
		return m
	}
	s := call("projectSettings", map[string]any{})
	if s["backend"] != "host" || s["envLocked"] != false || s["open"] != false {
		t.Fatalf("réglages fermés : %v", s)
	}
	if r := call("projectApply", map[string]any{"color": "22"}); r["ok"] != true {
		t.Fatalf("couleur refusée : %v", r)
	}
	u.invalidate()
	var color string
	for _, r := range u.rows() {
		if r.Path == id {
			color = r.Color
		}
	}
	if color != core.Colour256Hex("22") {
		t.Errorf("couleur de la ligne = %q, attendu celle de l'indice 22", color)
	}
	if r := call("projectApply", map[string]any{"backend": "srv1"}); r["ok"] != false || r["field"] != "backend" {
		t.Errorf("changement de backend accepté : %v", r)
	}
	// projet ouvert : verrou côté serveur
	_, _ = u.openUserProject(id)
	until353(t, "session tmux de l'hôte", func() bool { return hostSessionAlive(deskSocket(), hostSession(dir)) })
	s = call("projectSettings", map[string]any{})
	if s["envLocked"] != true || s["open"] != true || s["envLockReason"] == "" {
		t.Errorf("projet ouvert non verrouillé : %v", s)
	}
	r := call("projectApply", map[string]any{"env": map[string]any{"changes": []map[string]any{{"op": "set", "at": []string{"image"}, "value": "ubuntu:24.04"}}}})
	if r["ok"] != false || r["field"] != "env" {
		t.Errorf("env.yaml écrit projet ouvert : %v", r)
	}
	if _, err := os.Stat(filepath.Join(dir, ".claude-launcher", "env.yaml")); err == nil {
		t.Error("env.yaml créé malgré le verrou")
	}
}

// Déplacer puis supprimer un projet de l'hôte par l'instance (core.MoveProject / core.Delete, mêmes gardes que l'admin) : fermé seulement, jeton de suppression lié, dossier retiré.
func TestInstanceDeplaceEtSupprimeUnProjetDeLHote(t *testing.T) {
	sandbox(t, "", "alpha")
	fakeClaudeSession214(t)
	core.ResetStationForTest()
	t.Cleanup(core.ResetStationForTest)
	base := t.TempDir()
	t.Setenv("CL_ROOT_BASE", base)
	t.Setenv(core.IdentityVar, "local-admin")
	root := filepath.Join(base, "local-admin", "PROJETS")
	dir := filepath.Join(root, "INFRA", "alpha")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var h spaceHub
	u := h.get(core.StationIdentity(), "")
	t.Cleanup(u.closeTerms)
	id := core.UserProjectID("host", "INFRA", "alpha")
	call := func(method string, args map[string]any) map[string]any {
		b, _ := json.Marshal(args)
		res, err := u.dispatch(webCall{}, method, b)
		if err != nil {
			t.Fatalf("%s : %v", method, err)
		}
		m, _ := res.(map[string]any)
		if m == nil {
			bb, _ := json.Marshal(res)
			_ = json.Unmarshal(bb, &m)
		}
		return m
	}
	// ouvert : déplacement refusé
	_, _ = u.openUserProject(id)
	until353(t, "session de l'hôte", func() bool { return hostSessionAlive(deskSocket(), hostSession(dir)) })
	if r := call("projectMove", map[string]any{"path": id, "category": "AUTRE", "name": "Beta", "newCategory": true}); r["ok"] != false {
		t.Errorf("déplacement d'un projet ouvert accepté : %v", r)
	}
	oldWait := closeWait
	closeWait = 3 * time.Second
	t.Cleanup(func() { closeWait = oldWait })
	_, _ = u.askCloseUser(id)
	_, _ = u.confirmCloseUser(id)
	until353(t, "projet fermé", func() bool { return !hostSessionAlive(deskSocket(), hostSession(dir)) && u.term(id) == nil })
	r := call("projectMove", map[string]any{"path": id, "category": "AUTRE", "name": "Beta", "newCategory": true})
	nid := core.UserProjectID("host", "AUTRE", "Beta")
	if r["ok"] != true || r["path"] != nid {
		t.Fatalf("déplacement : %v", r)
	}
	moved := filepath.Join(root, "AUTRE", "Beta")
	if _, err := os.Stat(filepath.Join(moved, "README.md")); err != nil {
		t.Fatalf("dossier non déplacé : %v", err)
	}
	// suppression : info → jeton → delete
	info := call("projectDeleteInfo", map[string]any{"path": nid})
	if info["ok"] != true || info["token"] == nil {
		t.Fatalf("info de suppression : %v", info)
	}
	res := call("projectDelete", map[string]any{"path": nid, "token": info["token"], "confirmName": "Beta", "acceptUnverified": true, "deleteStorage": true})
	if res["ok"] != true {
		t.Fatalf("suppression : %v", res)
	}
	if _, err := os.Stat(moved); !os.IsNotExist(err) {
		t.Errorf("dossier encore là : %v", err)
	}
}

// Créer un projet sur l'hôte par l'instance : place réservée, git init, env.yaml d'affectation, projet ouvert ; nom en collision et chemin forgé refusés sans rien écrire.
func TestInstanceCreeUnProjetDeLHote(t *testing.T) {
	sandbox(t, "", "alpha")
	fakeClaudeSession214(t)
	core.ResetStationForTest()
	t.Cleanup(core.ResetStationForTest)
	base := t.TempDir()
	t.Setenv("CL_ROOT_BASE", base)
	t.Setenv(core.IdentityVar, "local-admin")
	root := filepath.Join(base, "local-admin", "PROJETS")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	var h spaceHub
	var events recorder
	u := h.get(core.StationIdentity(), "")
	u.emit = events.emit
	t.Cleanup(u.closeTerms)
	call := func(args map[string]any) map[string]any {
		b, _ := json.Marshal(args)
		res, err := u.dispatch(webCall{}, "create", b)
		if err != nil {
			t.Fatalf("create : %v", err)
		}
		m, _ := res.(map[string]any)
		return m
	}
	for _, bad := range []string{"../x", "a/b", ".caché", ""} {
		if r := call(map[string]any{"backend": "host", "category": "NEUF", "name": bad, "newCategory": true}); r["ok"] != false {
			t.Errorf("nom %q accepté : %v", bad, r)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "NEUF")); err == nil {
		t.Error("une catégorie a été créée par un appel refusé")
	}
	r := call(map[string]any{"backend": "host", "category": "NEUF", "name": "Projet-Un", "newCategory": true, "source": "empty"})
	if r["ok"] != true || r["job"] == nil {
		t.Fatalf("création : %v", r)
	}
	id := core.UserProjectID("host", "NEUF", "Projet-Un")
	until353(t, "création terminée", func() bool { j := u.jobSnap(); return j != nil && j.State == "done" })
	if j := u.jobSnap(); j.Tab != id {
		t.Errorf("onglet du job = %q, attendu %q", j.Tab, id)
	}
	if _, err := os.Stat(filepath.Join(root, "NEUF", "Projet-Un", ".git")); err != nil {
		t.Errorf("git init absent : %v", err)
	}
	until353(t, "onglet ouvert", func() bool { return u.term(id) != nil })
	// source template : /init-project proposé à la 1re ouverture (évènement), puis refusé tant que le leader n'est pas prêt
	if r := call(map[string]any{"backend": "host", "category": "NEUF", "name": "Tpl", "source": "template"}); r["ok"] != true {
		t.Fatalf("création template : %v", r)
	}
	tid := core.UserProjectID("host", "NEUF", "Tpl")
	until353(t, "proposition /init-project émise", func() bool {
		for _, e := range events.all() {
			if e["_name"] == "initProposal" {
				return true
			}
		}
		return false
	})
	if r, _ := u.initProposalAnswer(userProjArgs{Path: tid}); r.(map[string]any)["ok"] != true {
		t.Errorf("réponse « plus tard » refusée : %v", r)
	}
	until353(t, "job template terminé", func() bool { j := u.jobSnap(); return j == nil || j.State != "running" })
	// même nom : refus, rien d'écrasé
	until353(t, "job libéré", func() bool { j := u.jobSnap(); return j == nil || j.State != "running" })
	if r := call(map[string]any{"backend": "host", "category": "NEUF", "name": "Projet-Un", "source": "empty"}); r["ok"] == true && r["job"] != nil {
		until353(t, "fin du 2e job", func() bool { j := u.jobSnap(); return j != nil && j.State != "running" })
		if j := u.jobSnap(); j.State != "failed" {
			t.Errorf("projet existant écrasé : %+v", j)
		}
	}
}

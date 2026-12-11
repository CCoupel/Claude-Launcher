package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

func hostStation14(t *testing.T) (u *userSpace, dir string) {
	t.Helper()
	sandbox(t, "", "alpha")
	core.ResetStationForTest()
	t.Cleanup(core.ResetStationForTest)
	base := t.TempDir()
	t.Setenv("CL_ROOT_BASE", base)
	t.Setenv(core.IdentityVar, "local-admin")
	dir = filepath.Join(base, "local-admin", "PROJETS", "INFRA", "alpha")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var h spaceHub
	u = h.get(core.StationIdentity(), "")
	t.Cleanup(u.closeTerms)
	return u, dir
}

// Un projet du poste affecté à un backend qui n'est pas celui de l'identité ne s'ouvre JAMAIS sur l'hôte : refus nommé, aucun onglet.
func TestProjetAffecteNeSOuvrePasSurLHote14(t *testing.T) {
	u, dir := hostStation14(t)
	if err := os.WriteFile(filepath.Join(dir, "env.yaml"), []byte("image: img\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := core.WriteAssignment(dir, "fantome"); err != nil {
		t.Fatal(err)
	}
	id := core.UserProjectID("host", "INFRA", "alpha")
	res, _ := u.openUserProject(id)
	m, _ := res.(map[string]any)
	if m["ok"] != false || !strings.Contains(m["msg"].(string), "fantome") || len(u.tabInfos()) != 0 {
		t.Fatalf("ouverture d'un projet affecté : %v, onglets %v", res, u.tabInfos())
	}
	// ligne marquée, affectation et dossier intacts
	var row *userRow
	for _, r := range u.rows() {
		if r.Path == id {
			r := r
			row = &r
		}
	}
	if row == nil || row.FailKind != "legacy-assignment" || row.Dot == nil || row.Dot.Icon != "⚠" {
		t.Errorf("ligne non marquée : %+v", row)
	}
	if core.ReadAssignments()[dir] != "fantome" {
		t.Error("l'affectation a été modifiée")
	}
	// sans affectation (ni prefer) : s'ouvre
	if err := core.WriteAssignment(dir, ""); err != nil {
		t.Fatal(err)
	}
	if res, _ := u.openUserProject(id); res.(map[string]any)["tab"] != id {
		t.Errorf("projet sans affectation non ouvert : %v", res)
	}
}

// Ancien conteneur path-based v7 : arrêté ou sans session → supprimé (volumes gardés) ; en marche avec session vivante → refus, intact.
func TestAncienConteneurPathBasedV7(t *testing.T) {
	u, dir := hostStation14(t)
	if runtime.GOOS == "windows" {
		// le faux docker est un script POSIX (non exécutable sous Windows) : seul le refus « moteur illisible » est vérifiable ici — jamais d'ouverture à l'aveugle
		t.Setenv("PATH", t.TempDir()) // aucun docker trouvé : le moteur est illisible, quel que soit le poste
		e := core.Engine{B: core.BackendConf{Name: "loc", Type: "docker"}}
		if msg := u.legacyContainer(e, "INFRA", "alpha"); !strings.Contains(msg, "lecture des conteneurs") {
			t.Fatalf("moteur illisible : msg=%q", msg)
		}
		return
	}
	tools := t.TempDir()
	log := filepath.Join(tools, "calls.log")
	script := "#!/bin/sh\necho \"$*\" >> " + log + "\ncase \"$1\" in\n" +
		"ps) echo abc ;;\n" +
		"inspect) echo \"/" + core.CtrName(dir) + "|$(cat " + tools + "/state)|" + dir + "\" ;;\n" +
		"exec) [ -f " + tools + "/live ] ;;\n" +
		"*) : ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(tools, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	e := core.Engine{B: core.BackendConf{Name: "loc", Type: "docker"}}
	removed := func() bool { b, _ := os.ReadFile(log); return strings.Contains(string(b), "rm -f "+core.CtrName(dir)) }
	set := func(state string, live bool) {
		_ = os.WriteFile(filepath.Join(tools, "state"), []byte(state), 0o644)
		if live {
			_ = os.WriteFile(filepath.Join(tools, "live"), nil, 0o644)
		} else {
			_ = os.Remove(filepath.Join(tools, "live"))
		}
	}
	set("running", true)
	if msg := u.legacyContainer(e, "INFRA", "alpha"); !strings.Contains(msg, "en cours d'exécution") || removed() {
		t.Fatalf("en marche avec session : msg=%q supprimé=%v", msg, removed())
	}
	set("exited", false)
	if msg := u.legacyContainer(e, "INFRA", "alpha"); msg != "" || !removed() {
		t.Fatalf("arrêté : msg=%q supprimé=%v", msg, removed())
	}
}

// Façade du hub : instance de l'identité du poste ; le backend host n'est jamais rendu (tmux local du hub) ; refus nommés (backend inconnu, id invalide).
func TestFacadeDuHub14(t *testing.T) {
	_, _ = hostStation14(t)
	h, err := NewHubUser()
	if err != nil {
		t.Fatal(err)
	}
	if ps := h.Projects(); len(ps) != 0 {
		t.Errorf("projets conteneur attendus aucun, reçu %v", ps)
	}
	if _, err := h.Open("fantome/infra/alpha", core.CtrOpenIO{}); err == nil || !strings.Contains(err.Error(), "backend inconnu") {
		t.Errorf("backend inconnu : %v", err)
	}
	if _, err := h.Open("../x", core.CtrOpenIO{}); err == nil {
		t.Error("id invalide accepté")
	}
	if h.Live("fantome/infra/alpha") {
		t.Error("projet inconnu « vivant »")
	}
	if q, msg := h.AskClose("fantome/infra/alpha"); q != "" || msg == "" {
		t.Errorf("fermeture d'un inconnu : %q %q", q, msg)
	}
	if err := h.ConfirmClose("fantome/infra/alpha", func(string) {}); err == nil {
		t.Error("confirmation sans question acceptée")
	}
}

// F5 d'un projet de l'hôte : accepté, évènements refresh (done:true), projet inconnu refusé sans évènement.
func TestRafraichirUnProjetDeLHote14(t *testing.T) {
	u, _ := hostStation14(t)
	var ev recorder
	u.emit = ev.emit
	id := core.UserProjectID("host", "INFRA", "alpha")
	if r, _ := u.refreshProject(id); r.(map[string]any)["ok"] != true {
		t.Fatalf("F5 : %v", r)
	}
	done := false
	for _, e := range ev.all() {
		done = done || e["_name"] == "refresh" && e["done"] == true
	}
	if !done {
		t.Error("évènement refresh final absent")
	}
	n := ev.count()
	if r, _ := u.refreshProject(core.UserProjectID("host", "INFRA", "absent")); r.(map[string]any)["ok"] != false {
		t.Errorf("projet inconnu accepté : %v", r)
	}
	for _, e := range ev.since(n) {
		if e["_name"] == "refresh" {
			t.Errorf("évènement pour un projet inconnu : %v", e)
		}
	}
}

// Arrêt : les onglets de l'instance sont détachés EN PARALLÈLE sous une échéance bornée (#221), les sessions continuent.
func TestArretDeLInstanceDetacheLesOngletsEnParallele14(t *testing.T) {
	u, dir := hostStation14(t)
	fakeClaudeSession214(t)
	root := filepath.Dir(filepath.Dir(dir)) // …/PROJETS
	ids := []string{core.UserProjectID("host", "INFRA", "alpha")}
	for _, n := range []string{"beta", "gamma"} {
		if err := os.MkdirAll(filepath.Join(root, "INFRA", n), 0o755); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, core.UserProjectID("host", "INFRA", n))
	}
	for _, id := range ids {
		if r, _ := u.openUserProject(id); r.(map[string]any)["tab"] != id {
			t.Fatalf("ouverture %s : %v", id, r)
		}
	}
	until353(t, "3 onglets prêts", func() bool {
		for _, id := range ids {
			if tt := u.term(id); tt == nil || tt.info().State != "ready" {
				return false
			}
		}
		return true
	})
	t0 := time.Now()
	u.closeTermsBy(time.Now().Add(2*time.Second), time.Now().Add(3*time.Second))
	if d := time.Since(t0); d > 4*time.Second {
		t.Errorf("détachement des 3 onglets : %v, attendu ≤ 4 s (échéance partagée)", d)
	}
	for _, id := range ids {
		if !hostSessionAlive(deskSocket(), hostSession(filepath.Join(root, "INFRA", filepath.Base(id)))) {
			t.Errorf("la session de %s doit survivre au détachement", id)
		}
	}
}

// Création : une catégorie qui est un lien vers un autre endroit refuse un projet qui n'existe pas encore (contrôle du plus proche ancêtre existant).
func TestCategorieLienRefuseeAvantCreation14(t *testing.T) {
	u, dir := hostStation14(t)
	root := filepath.Dir(filepath.Dir(dir)) // …/PROJETS
	dehors := t.TempDir()
	if err := os.Symlink(dehors, filepath.Join(root, "SORTIE")); err != nil {
		t.Skip("liens symboliques indisponibles : " + err.Error())
	}
	if _, ok := u.hostProjectDir(core.HostBackendName, "SORTIE", "neuf"); ok {
		t.Error("catégorie-lien acceptée pour un projet à créer")
	}
	if _, ok := u.hostProjectDir(core.HostBackendName, "INFRA", "neuf"); !ok {
		t.Error("catégorie normale refusée")
	}
}

// App.Stop : coque lente (détachement bloqué) ET onglets de l'instance du poste — détachés EN PARALLÈLE sous la même échéance #221 : l'arrêt reste borné et l'instance
// obtient toute sa grâce (ses clients tmux sont fermés pendant l'attente de la coque, pas après), les sessions survivent.
func TestArretCoqueLenteEtInstanceEnParallele14(t *testing.T) {
	defer detachWait.Set(detachWait.Set(1500 * time.Millisecond))
	_, dir := hostStation14(t)
	fakeClaudeSession214(t)
	var rec recorder
	a := newApp(t, rec.emit)
	u := a.local.get(core.StationIdentity(), "") // l'instance que App.Stop détache
	id := core.UserProjectID("host", "INFRA", "alpha")
	if r, _ := u.openUserProject(id); r.(map[string]any)["tab"] != id {
		t.Fatalf("ouverture : %v", r)
	}
	until353(t, "onglet prêt", func() bool { tt := u.term(id); return tt != nil && tt.info().State == "ready" })
	n := core.Node{Name: "lent", Path: t.TempDir(), Project: true, Key: "lent"}
	term := newProjTerm(a, n, core.LaunchNormal)
	a.mu.Lock()
	a.terms[n.Path] = term
	a.mu.Unlock()
	term.mu.Lock() // détachement de la coque bloqué jusqu'à l'échéance
	defer term.mu.Unlock()
	done := make(chan struct{})
	t0 := time.Now()
	go func() { a.Stop(); close(done) }()
	instanceDetached := time.Duration(0)
	for time.Since(t0) < 5*time.Second && instanceDetached == 0 {
		if !u.tabs.shut.Load() {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if tt := u.term(id); tt != nil {
			tt.mu.Lock()
			det := tt.detaching
			tt.mu.Unlock()
			if det {
				instanceDetached = time.Since(t0)
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	<-done
	if d := time.Since(t0); d > 4*time.Second {
		t.Errorf("Stop non borné : %v", d)
	}
	if instanceDetached == 0 || instanceDetached > 1400*time.Millisecond {
		t.Errorf("onglet de l'instance détaché après %v : attendu pendant l'attente de la coque (< 1,4 s)", instanceDetached)
	}
	if !hostSessionAlive(deskSocket(), hostSession(dir)) {
		t.Error("la session doit survivre au détachement")
	}
}

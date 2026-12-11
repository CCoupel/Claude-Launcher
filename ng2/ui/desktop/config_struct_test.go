package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// Écriture structurée par les appels de l'interface (#118, LOT-3.1) : modèle,
// changements appliqués avec commentaires conservés (critical), validation
// unique, conflit, avertissements hubs relus, test d'un backend sans outil,
// états. Aucun accès réseau ni vrai moteur.
func TestConfigStructuredCalls(t *testing.T) {
	sandbox(t, "", "alpha")
	var r recorder
	a := newApp(t, r.emit)
	call := func(m string, args map[string]any) map[string]any {
		t.Helper()
		b, _ := json.Marshal(args)
		res, err := a.Dispatch(m, b)
		if err != nil {
			t.Fatalf("%s : %v", m, err)
		}
		out, _ := json.Marshal(res)
		var v map[string]any
		_ = json.Unmarshal(out, &v)
		return v
	}
	set := func(at []string, v any) map[string]any {
		return map[string]any{"op": "set", "at": at, "value": v}
	}
	// fichier absent : modèle vide, pas de problème
	m := call("configModel", map[string]any{"kind": "backends.yaml"})
	if m["exists"] != false || len(m["problems"].([]any)) != 0 || m["model"] == nil {
		t.Fatalf("modèle d'un fichier absent : %v", m)
	}
	if _, err := a.Dispatch("configModel", json.RawMessage(`{"kind":"project-env"}`)); err == nil {
		t.Fatal("modèle d'un type sans modèle structuré accepté")
	}
	// création par changements, puis relecture du modèle
	s := call("configApply", map[string]any{"kind": "backends.yaml", "mtime": "", "changes": []any{
		set([]string{"backends", "srv1"}, map[string]any{"type": "docker", "host": "tcp://10.0.0.1:2375", "shared": []any{"/share/MFS/ROOT"}}),
		set([]string{"pools", "labo"}, map[string]any{"hosts": []any{"srv1", "srv2"}}),
	}})
	if s["saved"] != true || s["mtime"] == "" {
		t.Fatalf("création : %v", s)
	}
	m = call("configModel", map[string]any{"kind": "backends.yaml"})
	bes := m["model"].(map[string]any)["backends"].([]any)
	if len(bes) == 0 || bes[len(bes)-1].(map[string]any)["name"] != "srv1" || m["mtime"] != s["mtime"] {
		t.Fatalf("modèle relu : %v", m)
	}
	// critical : un commentaire ajouté à la main survit à un changement
	path := core.StationIdentity().BackendsPath() // v8 : la page Backends édite le fichier de l'identité
	b, _ := os.ReadFile(path)
	withComment := "# ne pas toucher à l'IP de srv1\n" + string(b)
	if err := os.WriteFile(path, []byte(withComment), 0o644); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(path)
	mt := st.ModTime().Format(time.RFC3339Nano)
	s2 := call("configApply", map[string]any{"kind": "backends.yaml", "mtime": mt, "changes": []any{
		set([]string{"defaults", "backend"}, "srv1"),
	}})
	if s2["saved"] != true {
		t.Fatalf("changement : %v", s2)
	}
	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), "# ne pas toucher à l'IP de srv1") || !strings.Contains(string(got), "backend: srv1") {
		t.Fatalf("commentaire perdu :\n%s", got)
	}
	if bak, _ := os.ReadFile(path + ".bak"); string(bak) != withComment {
		t.Fatal("copie .bak absente")
	}
	// invalide : refusé par la validation existante, fichier intact
	before, _ := os.ReadFile(path)
	bad := call("configApply", map[string]any{"kind": "backends.yaml", "mtime": s2["mtime"], "changes": []any{
		set([]string{"backends", "z"}, map[string]any{"type": "vapeur"}),
	}})
	if bad["invalid"] != true || len(bad["problems"].([]any)) == 0 {
		t.Fatalf("invalide accepté : %v", bad)
	}
	badOp := call("configApply", map[string]any{"kind": "backends.yaml", "mtime": s2["mtime"], "changes": []any{
		map[string]any{"op": "boum", "at": []string{"x"}},
	}})
	if badOp["invalid"] != true {
		t.Fatalf("opération inconnue : %v", badOp)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Fatal("fichier modifié malgré l'erreur")
	}
	// conflit : fichier modifié depuis l'ouverture
	future := time.Now().Add(5 * time.Second)
	_ = os.Chtimes(path, future, future)
	c := call("configApply", map[string]any{"kind": "backends.yaml", "mtime": s2["mtime"], "changes": []any{
		set([]string{"defaults", "image"}, "x:1"),
	}})
	if c["conflict"] != true || c["mtime"] == "" {
		t.Fatalf("conflit : %v", c)
	}
	// avertissements de hubs: recalculés à chaque enregistrement de backends.yaml
	// fichier de la PLATEFORME (hubs:, éditable par fichier seulement en v8 : on l'écrit directement)
	ppath := core.BackendsPath()
	pmt := ""
	if pst, perr := os.Stat(ppath); perr == nil {
		pmt = pst.ModTime().Format(time.RFC3339Nano)
	}
	if _, err := a.configSave(core.ConfBackends, "", "backends: {}\nhubs:\n  PC1:\n    pathz: []\n", pmt); err != nil {
		t.Fatal(err)
	}
	warns := func() int { // relus hors de la réponse (a.mu) : attente conditionnelle
		a.mu.Lock()
		defer a.mu.Unlock()
		return len(a.hubWarns)
	}
	waitWarns := func(want func(int) bool) int {
		end := time.Now().Add(5 * time.Second)
		for !want(warns()) && time.Now().Before(end) {
			time.Sleep(20 * time.Millisecond)
		}
		return warns()
	}
	if waitWarns(func(n int) bool { return n > 0 }) == 0 {
		t.Fatal("faute de frappe dans hubs: non signalée après l'enregistrement")
	}
	st, _ = os.Stat(ppath)
	if _, err := a.configSave(core.ConfBackends, "", "backends: {}\n", st.ModTime().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	if n := waitWarns(func(n int) bool { return n == 0 }); n != 0 {
		t.Fatalf("avertissement conservé après correction : %d", n)
	}
}

// Réglages (#118) : les méthodes de la fenêtre ne doivent attendre aucun
// verrou tenu pendant une opération lente (rafraîchissement des conteneurs,
// partage réseau). a.mu est tenu 3 s : chaque appel répond tout de suite.
func TestSettingsCallsDoNotWaitForAppLock(t *testing.T) {
	sandbox(t, "", "alpha")
	t.Setenv("PATH", t.TempDir())
	var r recorder
	a := newApp(t, r.emit)
	a.storeBackends() // lecture des conteneurs déjà passée
	release := make(chan struct{})
	held := make(chan struct{})
	go func() {
		a.mu.Lock()
		close(held)
		<-release
		a.mu.Unlock()
	}()
	<-held
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	calls := map[string]string{
		"configModel":   `{"kind":"backends.yaml"}`,
		"backendStates": `null`,
		"backendTest":   `{"backend":{"name":"x","type":"docker","host":"tcp://10.9.9.9:2375"}}`,
		"configApply":   `{"kind":"backends.yaml","mtime":"","changes":[{"op":"set","at":["backends","a"],"value":{"type":"podman"}}]}`,
	}
	for _, m := range []string{"configModel", "backendStates", "backendTest", "configApply"} {
		done := make(chan error, 1)
		go func() { _, err := a.Dispatch(m, json.RawMessage(calls[m])); done <- err }()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("%s : %v", m, err)
			}
			// preuve déterministe (#320 nit 8) : l'appel a RÉPONDU alors que a.mu est encore tenu (release n'est fermé qu'après la boucle) — aucun seuil de durée
		case <-time.After(time.Minute): // garde anti-blocage seulement, jamais un critère de latence
			t.Fatalf("%s attend a.mu", m)
		}
	}
	close(release)
}

// Deux relectures des avertissements hubs qui se chevauchent : l'ancienne, qui
// finit après la récente, ne l'écrase pas.
func TestHubWarnsOnlyLatestGenerationApplies(t *testing.T) {
	sandbox(t, "", "alpha")
	var r recorder
	a := newApp(t, r.emit)
	slow := make(chan struct{})
	first := a.refreshHubWarns(func() []string { <-slow; return []string{"ancien"} })
	second := a.refreshHubWarns(func() []string { return []string{"récent"} })
	<-second
	close(slow) // l'ancienne finit après la récente
	<-first
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.hubWarns) != 1 || a.hubWarns[0] != "récent" {
		t.Fatalf("avertissements : %v (l'ancienne relecture a écrasé la récente)", a.hubWarns)
	}
}

// La vérification d'un projet ouvert par un autre launcher est bornée : au délai,
// backend et image sont refusés (jamais laissés passer) ; la couleur et env.yaml
// ne dépendent pas de cette vérification.
func TestProjectApplyForeignOwnerTimeout(t *testing.T) {
	ps := sandbox(t, "", "alpha")
	proj := ps[0]
	var r recorder
	a := newApp(t, r.emit)
	_ = os.WriteFile(core.BackendsPath(), []byte("backends:\n  lab: { type: docker, host: 'tcp://10.0.0.1:2375', shared: [/share] }\n"), 0o644)
	release, started, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	oldO, oldT := foreignOwner.Get(), foreignOwnerTimeout.Get()
	foreignOwner.Set(func(string) string { // moteur injoignable : ne répond pas
		close(started) // la goroutine de projectApply a lu foreignOwner : synchronise avec le test (-race)
		<-release
		close(finished)
		return ""
	})
	foreignOwnerTimeout.Set(150 * time.Millisecond)
	// Restauration des variables de paquet APRÈS la fin de la goroutine de projectApply (#164) : sinon
	// l'écriture de nettoyage et la lecture de foreignOwner par cette goroutine sont une data race.
	t.Cleanup(func() {
		close(release)
		select {
		case <-started: // la goroutine a démarré : on attend qu'elle ait fini
			<-finished
		default: // jamais lancée (échec précoce du test) : rien à attendre
		}
		foreignOwner.Set(oldO)
		foreignOwnerTimeout.Set(oldT)
	})
	res, err := a.projectApply(proj, core.ProjectChange{Backend: ptr("lab"), Image: ptr("docker.io/library/debian:12")})
	if err != nil || res["ok"] != false || !strings.Contains(res["msg"].(string), "impossible de vérifier si le projet est ouvert ailleurs") {
		t.Fatalf("délai : %v %v", res, err)
	}
	// borné, preuve déterministe (#320 nit 8) : projectApply a répondu alors que foreignOwner est ENCORE bloqué (release n'est fermé qu'au nettoyage) — aucun seuil de durée
	<-started // happens-before : la lecture de foreignOwner par la goroutine précède la restauration
	if core.Assigned(proj) {
		t.Fatal("affectation écrite malgré l'impossibilité de vérifier")
	}
	// la couleur ne passe pas par cette vérification
	if res, _ := a.projectApply(proj, core.ProjectChange{Color: ptr("22")}); res["ok"] != true {
		t.Fatalf("couleur : %v", res)
	}
}

func ptr(s string) *string { return &s }

// Couleur écrite puis backend en échec SANS changement d'env : la réponse
// partielle dit colorSaved (et pas d'env), config.conf est relue à chaud.
func TestProjectApplyColorSavedWhenBackendFails(t *testing.T) {
	ps := sandbox(t, "", "alpha")
	proj := ps[0]
	var r recorder
	a := newApp(t, r.emit)
	// projects.json est un dossier : l'écriture de l'affectation échoue
	if err := os.MkdirAll(filepath.Join(core.Ng2ConfigDir(), "projects.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := a.projectApply(proj, core.ProjectChange{Color: ptr("22"), Backend: ptr("host")})
	if err != nil || res["ok"] != false || res["msg"] == nil || res["colorSaved"] != true || res["env"] != nil {
		t.Fatalf("partiel : %v %v", res, err)
	}
	if a.conf().ProjectColors["alpha"] != "22" {
		t.Errorf("config.conf non relue à chaud : %v", a.conf().ProjectColors)
	}
}

// #285 : le découpage Launcher / Plateforme de l'interface (ST_COMMON_KEYS de settings.js) coïncide EXACTEMENT avec la liste blanche du serveur
// (core.UserConfKeyAllowed) sur toutes les clés du modèle de config.conf — sinon une clé commune tomberait en Plateforme (inaccessible à l'utilisateur) ou
// une clé réservée s'afficherait dans Launcher.
func TestLauncherScindeCoincideAvecListeBlanche285(t *testing.T) {
	sandbox(t, "", "alpha")
	var r recorder
	a := newApp(t, r.emit)
	res, err := a.Dispatch("configModel", json.RawMessage(`{"kind":"config.conf"}`))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(res)
	var m struct {
		Model struct {
			Settings []struct{ Key string } `json:"settings"`
		} `json:"model"`
	}
	if err := json.Unmarshal(b, &m); err != nil || len(m.Model.Settings) == 0 {
		t.Fatalf("modèle de config.conf illisible : %v", err)
	}
	js, err := os.ReadFile(filepath.Join("frontend", "settings.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	i := strings.Index(src, "const ST_COMMON_KEYS = new Set([")
	if i < 0 {
		t.Fatal("ST_COMMON_KEYS absent de settings.js")
	}
	blk := src[i : i+strings.Index(src[i:], "]);")]
	common := map[string]bool{}
	for _, f := range strings.Split(blk, "'") {
		if f != "" && strings.ToUpper(f) == f && !strings.ContainsAny(f, " ()[]=") {
			common[f] = true
		}
	}
	for _, s := range m.Model.Settings {
		if got, want := common[s.Key], core.UserConfKeyAllowed(s.Key); got != want {
			t.Errorf("%s : ST_COMMON_KEYS=%v, liste blanche du serveur=%v", s.Key, got, want)
		}
	}
	for k := range common {
		found := false
		for _, s := range m.Model.Settings {
			found = found || s.Key == k
		}
		if !found {
			t.Errorf("ST_COMMON_KEYS cite %s, absent du modèle de config.conf", k)
		}
	}
}

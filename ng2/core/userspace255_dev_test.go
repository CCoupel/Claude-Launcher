package core

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// #255 (dev) : identifiant GitHub, espace par utilisateur. Dossiers temporaires, API GitHub factice.

func dev255Env(t *testing.T) {
	t.Helper()
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
}

// dev255API : API factice ; ids : login → identifiant ; hits compte les appels.
func dev255API(t *testing.T, ids map[string]*atomic.Int64) *atomic.Int64 {
	t.Helper()
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		login := strings.TrimPrefix(r.URL.Path, "/")
		id, ok := ids[login]
		if !ok {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, `{"id":%d,"login":%q}`, id.Load(), login)
	}))
	t.Cleanup(srv.Close)
	old := GithubUsersURL
	GithubUsersURL = srv.URL + "/"
	t.Cleanup(func() { GithubUsersURL = old })
	return &hits
}

func TestResolveUIDCacheEtLoginRepris255(t *testing.T) {
	dev255Env(t)
	id := &atomic.Int64{}
	id.Store(42)
	hits := dev255API(t, map[string]*atomic.Int64{"alice": id})
	uid, err := ResolveUID("Alice")
	if err != nil || uid != "github-42" {
		t.Fatalf("ResolveUID = %q, %v", uid, err)
	}
	if uid, _ = ResolveUID("alice"); uid != "github-42" || hits.Load() != 1 {
		t.Errorf("le cache doit servir : uid %q, %d appel(s) API", uid, hits.Load())
	}
	// entrée périmée, même compte : revérifiée, acceptée
	defer ghidTTL.Set(ghidTTL.Set(time.Nanosecond))
	time.Sleep(2 * time.Millisecond)
	if uid, err = ResolveUID("alice"); err != nil || uid != "github-42" || hits.Load() != 2 {
		t.Fatalf("revérification : %q, %v, %d appel(s)", uid, err, hits.Load())
	}
	// le login est repris par un autre compte : refusé, jusqu'à l'action de l'admin
	id.Store(99)
	time.Sleep(2 * time.Millisecond)
	if _, err = ResolveUID("alice"); !errors.Is(err, ErrLoginReused) {
		t.Fatalf("login repris : %v, ErrLoginReused attendu", err)
	}
	if _, err = ResolveUID("alice"); !errors.Is(err, ErrLoginReused) {
		t.Errorf("le refus doit durer : %v", err)
	}
	if err := ForgetUserLogin("alice"); err != nil {
		t.Fatal(err)
	}
	if uid, err = ResolveUID("alice"); err != nil || uid != "github-99" {
		t.Errorf("après l'action de l'admin : %q, %v", uid, err)
	}
}

func TestResolveUIDInconnuEtApiHorsLigne255(t *testing.T) {
	dev255Env(t)
	hits := dev255API(t, map[string]*atomic.Int64{})
	if _, err := ResolveUID("nobody"); !errors.Is(err, ErrLoginUnresolved) {
		t.Errorf("login inconnu : %v", err)
	}
	if _, err := ResolveUID("../etc"); err == nil {
		t.Error("login invalide accepté")
	}
	if hits.Load() != 1 {
		t.Errorf("login invalide : aucun appel API attendu (%d)", hits.Load())
	}
	// API hors ligne mais entrée connue (périmée) : l'identifiant connu sert
	id := &atomic.Int64{}
	id.Store(7)
	dev255API(t, map[string]*atomic.Int64{"bob": id})
	if uid, err := ResolveUID("bob"); err != nil || uid != "github-7" {
		t.Fatal(uid, err)
	}
	GithubUsersURL = "http://127.0.0.1:1/"
	defer ghidTTL.Set(ghidTTL.Set(time.Nanosecond))
	time.Sleep(2 * time.Millisecond)
	if uid, err := ResolveUID("bob"); err != nil || uid != "github-7" {
		t.Errorf("API hors ligne : %q, %v", uid, err)
	}
}

func TestSpaceOfEtChemins255(t *testing.T) {
	dev255Env(t)
	if sp, err := IdentityOf(Principal{Login: LocalAdminLogin, Role: RoleAdmin}); err != nil || !sp.IsAdmin() || sp.ID != "local-admin" || sp.BackendsPath() != filepath.Join(UsersDir(), "local-admin", "backends.json") {
		t.Errorf("admin@local : %+v, %v", sp, err)
	}
	for _, bad := range []string{"", "..", "github-1/../x", "github-0", "github-01", "admin", "github-1x"} {
		if _, err := NewIdentity(bad); err == nil {
			t.Errorf("espace %q accepté", bad)
		}
	}
	sp, err := NewIdentity("github-5")
	if err != nil {
		t.Fatal(err)
	}
	if sp.Dir() != filepath.Join(UsersDir(), "github-5") || sp.BackendsPath() != filepath.Join(sp.Dir(), "backends.json") ||
		sp.VaultDir() != filepath.Join(sp.Dir(), "vault") {
		t.Errorf("chemins : %s %s %s", sp.Dir(), sp.BackendsPath(), sp.VaultDir())
	}
}

func TestEspaceUtilisateurDroitsEtSchema255(t *testing.T) {
	dev255Env(t)
	sp, _ := NewIdentity("github-5")
	if err := sp.Ensure(); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		for _, d := range []string{sp.Dir(), sp.VaultDir()} {
			if st, _ := os.Stat(d); st == nil || st.Mode().Perm() != 0o700 {
				t.Errorf("%s : droits %v, 0700 attendu", d, st.Mode().Perm())
			}
		}
	}
	// sans fichier : aucun backend (ni host implicite, ni moteur détecté)
	if bs, err := sp.LoadBackends(); err != nil || len(bs) != 0 {
		t.Errorf("espace vide : %v, %v", bs, err)
	}
	if _, err := sp.SaveBackends([]byte("backends:\n  k:\n    type: k8s\n    namespace: ns\n    pvc: pvc\n    kubeconfig: true\n"), time.Time{}); err != nil {
		t.Fatal(err)
	}
	bs, err := sp.LoadBackends()
	if err != nil || len(bs) != 1 || bs[0].Name != "k" {
		t.Fatalf("backends : %v, %v", bs, err)
	}
	// conflit : le fichier a changé depuis l'ouverture
	if _, err := sp.SaveBackends([]byte("backends: {}\n"), time.Time{}); !errors.Is(err, ErrConfigConflict) {
		t.Errorf("conflit attendu : %v", err)
	}
	if err := sp.SaveSettings(UserSettings{GithubToken: "oauth", ClaudeOptions: "--x"}); err != nil {
		t.Fatal(err)
	}
	if err := sp.SaveSettings(UserSettings{GithubToken: "jeton"}); err == nil {
		t.Error("choix de jeton invalide accepté")
	}
	if err := sp.RecordTrace(Trace{Backend: "k", Kind: "k8s", Object: "o", Project: "p", Category: "c"}); err != nil {
		t.Fatal(err)
	}
	// aucune donnée projet : seuls les fichiers du contrat
	ents, _ := os.ReadDir(sp.Dir())
	for _, e := range ents {
		switch n := e.Name(); {
		case n == "backends.json", n == "backends.json.bak", n == "vault", n == "config.json", n == "traces.json",
			strings.HasSuffix(n, ".lock"):
		default:
			t.Errorf("fichier hors contrat dans l'espace : %s", n)
		}
	}
}

func TestTracesSchemaEtPurge255(t *testing.T) {
	dev255Env(t)
	sp, _ := NewIdentity("github-5")
	t1 := Trace{Backend: "k", Kind: "k8s", Object: "sts-p", Project: "p", Category: "c"}
	if err := sp.RecordTrace(t1); err != nil {
		t.Fatal(err)
	}
	first, _ := sp.LoadTraces()
	time.Sleep(5 * time.Millisecond)
	_ = sp.RecordTrace(t1)
	_ = sp.RecordTrace(Trace{Backend: "k2", Kind: "docker", Object: "o2", Project: "q", Category: "c"})
	ts, _ := sp.LoadTraces()
	if len(ts) != 2 || !ts[0].FirstSeen.Equal(first[0].FirstSeen) || !ts[0].LastSeen.After(first[0].LastSeen) {
		t.Errorf("mise à jour d'une trace : %+v", ts)
	}
	b, _ := os.ReadFile(sp.TracesPath())
	for _, k := range []string{`"backend"`, `"kind"`, `"object"`, `"project"`, `"category"`, `"first_seen"`, `"last_seen"`} {
		if !strings.Contains(string(b), k) {
			t.Errorf("champ %s absent de traces.json", k)
		}
	}
	if n, err := sp.PurgeTrace("k", "p"); err != nil || n != 1 {
		t.Errorf("PurgeTrace = %d, %v", n, err)
	}
	if n, _ := sp.PurgeBackendTraces("k2"); n != 1 {
		t.Errorf("PurgeBackendTraces = %d", n)
	}
	if ts, _ = sp.LoadTraces(); len(ts) != 0 {
		t.Errorf("traces restantes : %+v", ts)
	}
}

// Échec fermé : un backends.yaml illisible est tenu pour touchant un champ R1 ; il n'est jamais enregistré ni validé comme bon.
func TestUserAdminFieldsEchecFerme255(t *testing.T) {
	dev255Env(t)
	for _, bad := range []string{"backends: [", "backends:\n  k: {type: k8s\n", "\tx: : :"} {
		if !UserAdminFields([]byte(bad)) {
			t.Errorf("YAML illisible %q : vrai attendu", bad)
		}
	}
	if UserAdminFields([]byte("backends:\n  k:\n    type: k8s\n    namespace: ns\n")) || UserAdminFields(nil) {
		t.Error("contenu sain tenu pour R1")
	}
	sp, _ := NewIdentity("github-5")
	if ps := sp.ValidateBackends([]byte("backends: [")); !HasErrors(ps) {
		t.Errorf("validation d'un YAML illisible : %v", ps)
	}
	if _, err := sp.SaveBackends([]byte("backends: ["), time.Time{}); !errors.Is(err, ErrConfigInvalid) {
		t.Errorf("enregistrement d'un YAML illisible : %v", err)
	}
	if _, err := os.Stat(sp.BackendsPath()); err == nil {
		t.Error("fichier écrit malgré un YAML illisible")
	}
}

// Revue LOT-2 : un appel API lent ne bloque ni les autres logins, ni les autres requêtes du même login ; un seul vol par login ;
// après un échec, pas de nouvel appel avant ghidRetry.
func TestResolveUIDApiLenteSansBlocage255(t *testing.T) {
	dev255Env(t)
	release := make(chan struct{})
	var slowHits, otherHits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/") {
		case "slow":
			slowHits.Add(1)
			<-release
			fmt.Fprint(w, `{"id":5,"login":"slow"}`)
		case "fast":
			otherHits.Add(1)
			fmt.Fprint(w, `{"id":6,"login":"fast"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	defer func(old string) { GithubUsersURL = old }(GithubUsersURL)
	GithubUsersURL = srv.URL + "/"
	var wg sync.WaitGroup
	defer wg.Wait() // les goroutines lisent GithubUsersURL : jamais restaurée tant qu'elles tournent (data race sous charge quand le test échoue)
	defer close(release)

	// trois requêtes concurrentes du login lent : un seul appel API
	res := make(chan string, 3)
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); uid, _ := ResolveUID("slow"); res <- uid }()
	}
	for slowHits.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	// pendant ce temps, un autre login est résolu sans attendre
	done := make(chan string, 1)
	wg.Add(1)
	go func() { defer wg.Done(); uid, _ := ResolveUID("fast"); done <- uid }()
	select {
	case uid := <-done:
		if uid != "github-6" {
			t.Errorf("fast = %q", uid)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("un login lent bloque les autres utilisateurs")
	}
	release <- struct{}{}
	for i := 0; i < 3; i++ {
		if uid := <-res; uid != "github-5" {
			t.Errorf("slow = %q", uid)
		}
	}
	if slowHits.Load() != 1 {
		t.Errorf("%d appels API pour un login, 1 attendu (un seul vol)", slowHits.Load())
	}
}

func TestResolveUIDEchecPasDeNouvelEssaiAvant5Min255(t *testing.T) {
	dev255Env(t)
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "rate limit", http.StatusForbidden)
	}))
	defer srv.Close()
	defer func(old string) { GithubUsersURL = old }(GithubUsersURL)
	GithubUsersURL = srv.URL + "/"
	clock := time.Now()
	defer ghidNow.Set(ghidNow.Set(func() time.Time { return clock }))
	for i := 0; i < 5; i++ {
		if _, err := ResolveUID("carol"); !errors.Is(err, ErrLoginUnresolved) {
			t.Fatalf("essai %d : %v", i, err)
		}
	}
	if hits.Load() != 1 {
		t.Errorf("%d appels pendant l'attente, 1 attendu", hits.Load())
	}
	clock = clock.Add(6 * time.Minute) // le délai est passé : nouvel essai
	_, _ = ResolveUID("carol")
	if hits.Load() != 2 {
		t.Errorf("%d appels après 6 min, 2 attendus", hits.Load())
	}
	// entrée connue périmée + API en panne : l'entrée sert, une seule tentative par fenêtre
	id := &atomic.Int64{}
	id.Store(8)
	dev255API(t, map[string]*atomic.Int64{"dave": id})
	if uid, _ := ResolveUID("dave"); uid != "github-8" {
		t.Fatal(uid)
	}
	GithubUsersURL = srv.URL + "/"
	hits.Store(0)
	clock = clock.Add(48 * time.Hour)
	for i := 0; i < 4; i++ {
		if uid, err := ResolveUID("dave"); err != nil || uid != "github-8" {
			t.Fatalf("dave : %q %v", uid, err)
		}
	}
	if hits.Load() != 1 {
		t.Errorf("%d appels pour une entrée périmée en panne, 1 attendu", hits.Load())
	}
}

// Contrat §3 : « unix:// » refusé à un utilisateur (socket local = calcul sur la plateforme) ; tcp:// et k8s acceptés.
func TestUserAdminFieldsUnixRefuse255(t *testing.T) {
	for _, bad := range []string{
		"backends:\n  d: {type: docker, host: 'unix:///var/run/docker.sock'}\n",
		"backends:\n  d: {type: podman, host: UNIX:///run/podman/podman.sock}\n",
		"backends:\n  d: {type: docker, engine_host: ' unix:///x'}\n",
		"backends:\n  d: {type: docker, hosts: ['tcp://a:2376', 'unix:///x']}\n",
	} {
		if !UserAdminFields([]byte(bad)) {
			t.Errorf("unix:// accepté : %q", bad)
		}
	}
	for _, ok := range []string{
		"backends:\n  d: {type: docker, host: 'tcp://nas.lan:2376'}\n",
		"backends:\n  k: {type: k8s, namespace: ns}\n",
	} {
		if UserAdminFields([]byte(ok)) {
			t.Errorf("contenu légitime refusé : %q", ok)
		}
	}
}

// Revue LOT-2 cycle 2 : liste blanche — chaque contournement de la liste noire est refusé ; les déclarations légitimes passent.
func TestUserAdminFieldsListeBlanche255(t *testing.T) {
	for name, bad := range map[string]string{
		"pool et socket local": "pools:\n  p:\n    hosts: ['unix:///var/run/docker.sock']\nbackends:\n  b: {type: docker, pool: p, host: '{}'}\n",
		"docker sans host":     "backends:\n  d: {type: docker}\n",
		"podman sans host":     "backends:\n  d: {type: podman, volume: v}\n",
		"chemin nu":            "backends:\n  d: {type: docker, host: /var/run/docker.sock}\n",
		"npipe":                "backends:\n  d: {type: docker, host: 'npipe:////./pipe/docker_engine'}\n",
		"fd":                   "backends:\n  d: {type: docker, host: 'fd://'}\n",
		"ssh://":               "backends:\n  d: {type: docker, host: 'ssh://root@h'}\n",
		"https://":             "backends:\n  d: {type: docker, host: 'https://h:2376'}\n",
		"modèle de pool":       "backends:\n  d: {type: docker, host: 'tcp://{}:2375'}\n",
		"type ssh":             "backends:\n  s: {type: ssh, host: h}\n",
		"type host":            "backends:\n  s: {type: host}\n",
		"type absent":          "backends:\n  s: {namespace: ns}\n",
		"type inconnu":         "backends:\n  s: {type: lxc, host: 'tcp://h:1'}\n",
		"pool inconnu":         "backends:\n  d: {type: docker, pool: nope, host: 'tcp://{}:2375'}\n", // pools: ouverte à l'utilisateur depuis #285, mais bornée
		"pool cité par k8s":    "pools:\n  p: {hosts: [a.example.net]}\nbackends:\n  k: {type: k8s, namespace: ns, pool: p}\n",
		"pool ssh":             "pools:\n  p: {hosts: [a.example.net]}\nbackends:\n  s: {type: ssh, pool: p, host: 'u@{}'}\n",
		"pool sans modèle":     "pools:\n  p: {hosts: [a.example.net]}\nbackends:\n  d: {type: docker, pool: p, host: 'tcp://a.example.net:2375'}\n",
		"pool hors plafond":    poolYAMLOver255(),
		"rubrique hubs":        "hubs:\n  m: {}\nbackends:\n  k: {type: k8s, namespace: ns}\n",
		"rubrique defaults":    "defaults:\n  browser_server: {listen: off}\nbackends:\n  k: {type: k8s, namespace: ns}\n",
		"images pas une liste": "images: x\nbackends:\n  k: {type: k8s, namespace: ns}\n", // images:/defaults:{backend,image} : socles de l'utilisateur (conformité LOT-3.2) ; seule la forme relève de R1
		"k8s kubeconfig":       "backends:\n  k: {type: k8s, namespace: ns, kubeconfig: /etc/k3s.yaml}\n",
		"k8s context":          "backends:\n  k: {type: k8s, namespace: ns, context: c}\n",
		"k8s volumes":          "backends:\n  k: {type: k8s, namespace: ns, volumes: {/a: p}}\n",
		"k8s host":             "backends:\n  k: {type: k8s, namespace: ns, host: 'tcp://h:1'}\n",
		"k8s pod sensible":     "backends:\n  k: {type: k8s, namespace: ns, pod: {serviceAccountName: x}}\n",
		"k8s pod tolerations":  "backends:\n  k: {type: k8s, namespace: ns, pod: {tolerations: []}}\n",
		"docker engine_host":   "backends:\n  d: {type: docker, host: 'tcp://h:1', engine_host: 'unix:///x'}\n",
		"docker hosts":         "backends:\n  d: {type: docker, host: 'tcp://h:1', hosts: ['unix:///x']}\n",
		"docker shared":        "backends:\n  d: {type: docker, host: 'tcp://h:1', shared: [/a]}\n",
		"docker volumes":       "backends:\n  d: {type: docker, host: 'tcp://h:1', volumes: {/a: b}}\n",
		"docker champ inconnu": "backends:\n  d: {type: docker, host: 'tcp://h:1', privileged: true}\n",
		"tls hors schéma":      "backends:\n  d: {type: docker, host: 'tcp://h:1', tls: {ca: /etc/ca.pem}}\n",
		"backends pas une map": "backends: [a]\n",
		"backend pas une map":  "backends:\n  d: oui\n",
		"racine pas une map":   "- backends\n",
		"fusion YAML (<<)":     "x: &a {type: docker}\nbackends:\n  d:\n    <<: *a\n    host: 'unix:///x'\n",
	} {
		if !UserAdminFields([]byte(bad)) {
			t.Errorf("%s : accepté", name)
		}
	}
	for name, ok := range map[string]string{
		"vide":                "",
		"backends vide":       "backends: {}\n",
		"backends null":       "backends:\n",
		"k8s namespace":       "backends:\n  k: {type: k8s, namespace: ns}\n",
		"k8s pvc, ressources": "backends:\n  k: {type: k8s, namespace: ns, pvc: p, spread: true, pod: {resources: {requests: {cpu: '1'}}, nodeSelector: {a: b}}}\n",
		"docker tcp + TLS":    "backends:\n  d:\n    type: docker\n    host: tcp://nas.lan:2376\n    volume: v\n    tls: {enabled: true, verify: true}\n",
		"podman tcp":          "backends:\n  p: {type: podman, host: 'TCP://h:8080'}\n",
		"pools (#285)":        "pools:\n  p: {hosts: [a.example.net, b.example.net], drain: [b.example.net]}\nbackends:\n  d: {type: docker, pool: p, host: 'tcp://{}:2376'}\n",
		"pools sans backend":  "pools:\n  p: {hosts: [a.example.net]}\n",
	} {
		if UserAdminFields([]byte(ok)) {
			t.Errorf("%s : refusé à tort", name)
		}
	}
}

// 11b : l'éditeur de l'ADMIN lit et écrit les mêmes champs que celui de l'utilisateur (pvc, volume, tls), sans bornage d'hôte.
func TestModeleAdminPVCVolumeTLS257(t *testing.T) {
	content := "backends:\n  k:\n    type: k8s\n    namespace: ns\n    pvc: projets\n  d:\n    type: docker\n    host: tcp://nas.lan:2376\n    volume: v\n    tls:\n      enabled: true\n      verify: false\n"
	m, err := ReadBackendsModel([]byte(content))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]BackendEntry{}
	for _, b := range m.Backends {
		got[b.Name] = b
	}
	if got["k"].PVC != "projets" || got["d"].Volume != "v" || got["d"].TLS == nil || !got["d"].TLS.Enabled || got["d"].TLS.Verify == nil || *got["d"].TLS.Verify {
		t.Errorf("modèle : %+v", got)
	}
	out, err := ApplyConfigChanges(ConfBackends, []byte(content), []ConfigChange{
		{Op: "set", At: []string{"backends", "n"}, Value: map[string]any{"type": "docker", "host": "tcp://10.0.0.5:2375", "volume": "w", "tls": map[string]any{"enabled": true, "verify": true}}}})
	if err != nil || !strings.Contains(string(out), `"volume": "w"`) || !strings.Contains(string(out), `"verify": true`) {
		t.Fatalf("écriture : %v\n%s", err, out)
	}
	if ms := errMsgs(ValidateConfig(ConfBackends, out)); len(ms) != 0 { // admin : hôte LAN accepté
		t.Errorf("admin : %v", ms)
	}
}

// Audit LOT-3.1 M1 : résolution en erreur = refus (échec FERMÉ), non mis en cache ; l'admin n'est jamais soumis à la résolution.
func TestDNSEchecFerme257(t *testing.T) {
	s257Tools(t)
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	var calls atomic.Int64
	fail := true
	defer userHostResolver.Set(userHostResolver.Set(func(string) ([]net.IP, error) {
		calls.Add(1)
		if fail {
			return nil, errors.New("SERVFAIL")
		}
		return []net.IP{net.ParseIP("93.184.216.34")}, nil
	}))
	resetResolveCache()
	if err := CheckUserHost("tcp://docker.example.org:2376"); err == nil || err.Error() != HostRefusal {
		t.Errorf("CheckUserHost avec résolution en erreur : %v", err)
	}
	if err := CheckUserServer("https://k8s.example.org:6443"); err == nil {
		t.Error("CheckUserServer avec résolution en erreur accepté")
	}
	sp := s15Space(t, "github-9", "backends:\n  d:\n    type: docker\n    host: tcp://docker.example.org:2376\n    volume: v\n")
	bs, err := sp.LoadBackends()
	if err != nil || len(bs) == 0 {
		t.Fatal(err)
	}
	if err := (Engine{bs[0]}).cmd("version").Run(); err == nil {
		t.Error("docker lancé alors que la résolution échoue")
	}
	// l'erreur n'est pas mise en cache : le nom qui résout de nouveau est admis tout de suite
	fail = false
	if err := CheckUserHost("tcp://docker.example.org:2376"); err != nil {
		t.Errorf("après retour du DNS : %v", err)
	}
	// admin : aucune résolution
	fail = true
	calls.Store(0)
	if ms := errMsgs(ValidateConfig(ConfBackends, hb("tcp://nas.example.org:2375"))); len(ms) != 0 || calls.Load() != 0 {
		t.Errorf("admin : %v, %d résolution(s)", ms, calls.Load())
	}
}

// Audit m3 / m6 : DOCKER_CONFIG vide et privé ; fichier du coffre : lien symbolique ou droits larges refusés.
func TestAuditM3M6Docker257(t *testing.T) {
	f := s257Tools(t)
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	t.Setenv("CL_CACHE_DIR", t.TempDir())
	_, b := s257Docker(t, true)
	_ = (Engine{b}).cmd("version").Run()
	if !strings.Contains(f.text(), "DOCKER_CONFIG="+dockerEmptyConfig()) {
		t.Errorf("DOCKER_CONFIG doit désigner le dossier vide privé :\n%s", f.text())
	}
	if ents, _ := os.ReadDir(dockerEmptyConfig()); len(ents) != 0 {
		t.Errorf("dossier de config docker non vide : %v", ents)
	}
	// droits trop larges sur la CA : refus, docker non lancé
	ca := filepath.Join(b.vault, "d", "ca.pem")
	_ = os.Chmod(ca, 0o644)
	_ = os.Remove(f.log)
	if err := (Engine{b}).cmd("version").Run(); err == nil || strings.Contains(f.text(), "ARGV") {
		t.Errorf("CA en 0644 acceptée : %v\n%s", err, f.text())
	}
	// lien symbolique à la place du fichier
	_ = os.Remove(ca)
	target := filepath.Join(t.TempDir(), "autre.pem")
	_ = os.WriteFile(target, []byte("x"), 0o600)
	_ = os.Symlink(target, ca)
	if err := (Engine{b}).cmd("version").Run(); err == nil || strings.Contains(f.text(), "ARGV") {
		t.Errorf("lien symbolique accepté : %v", err)
	}
}

// Audit m5 : LoadBackends d'un utilisateur revalide les champs lus du fichier (posé hors API).
func TestAuditM5LoadBackendsRevalide257(t *testing.T) {
	s15Setup(t)
	for name, y := range map[string]string{
		"namespace":   "backends:\n  k:\n    type: k8s\n    namespace: 'a;b'\n    kubeconfig: true\n",
		"pvc":         "backends:\n  k:\n    type: k8s\n    namespace: ns\n    pvc: '../x'\n    kubeconfig: true\n",
		"volume":      "backends:\n  d:\n    type: docker\n    host: tcp://93.184.216.34:2376\n    volume: /etc\n",
		"host":        "backends:\n  d:\n    type: docker\n    host: tcp://10.0.0.1:2376\n",
		"type ssh":    "backends:\n  d:\n    type: ssh\n    host: srv1\n",
		"sans namesp": "backends:\n  k:\n    type: k8s\n    kubeconfig: true\n",
	} {
		sp := s15Space(t, "github-12", y)
		if _, err := sp.LoadBackends(); err == nil {
			t.Errorf("%s : chargé sans refus", name)
		}
	}
}

// Audit m6 : certificat expiré ou proche de l'expiration → avertissement.
func TestAuditM6Expiration257(t *testing.T) {
	now := time.Now()
	w, expired := tlsExpiry(map[string]TLSCertInfo{"ca": {NotAfter: now.Add(-time.Hour).Format(time.RFC3339)}, "cert": {NotAfter: now.Add(10 * 24 * time.Hour).Format(time.RFC3339)}}, now)
	if !expired || len(w) != 2 {
		t.Errorf("expiration : %v expired=%v", w, expired)
	}
	if w, expired = tlsExpiry(map[string]TLSCertInfo{"ca": {NotAfter: now.Add(90 * 24 * time.Hour).Format(time.RFC3339)}}, now); expired || len(w) != 0 {
		t.Errorf("certificat sain : %v", w)
	}
}

// v8 : users.enabled n'existe plus. Une valeur résiduelle fait échouer le démarrage avec un message nommé ; l'identité d'un utilisateur ne dépend jamais de ce réglage.
func TestUsersEnabledSupprime257(t *testing.T) {
	for _, v := range []string{"false", "FALSE", "0", "no"} {
		t.Setenv(UsersEnabledVar, v)
		err := ValidateRemovedSettings()
		if err == nil || !strings.Contains(err.Error(), UsersEnabledVar) || !strings.Contains(err.Error(), "n'existe plus en v8") || !strings.Contains(err.Error(), "auth.users") {
			t.Errorf("%s=%s : refus nommé attendu, vu %v", UsersEnabledVar, v, err)
		}
	}
	for _, v := range []string{"", "true"} { // absent, ou « true » posé par le chart v7 : sans effet
		t.Setenv(UsersEnabledVar, v)
		if err := ValidateRemovedSettings(); err != nil {
			t.Errorf("%q : %v", v, err)
		}
	}
	dev255Env(t)
	id := &atomic.Int64{}
	id.Store(9)
	dev255API(t, map[string]*atomic.Int64{"alice": id})
	sp, err := IdentityOf(Principal{Login: "alice", Role: RoleUser})
	if err != nil || sp.IsAdmin() || sp.ID != "github-9" {
		t.Errorf("identité de l'utilisateur : %+v %v", sp, err)
	}
}

// Revue LOT-3.1 : clés en double (casse comprise) → refus ; « Server » / « server » ne contournent pas le bornage d'hôte, quel que soit l'ordre.
func TestKubeconfigDoublonsCasse257(t *testing.T) {
	for i := 0; i < 30; i++ { // lecture déterministe : plus de dépendance à l'ordre de parcours d'une map
		for _, order := range []string{
			"    server: https://93.184.216.34:6443\n    Server: https://10.0.0.1:6443\n",
			"    Server: https://10.0.0.1:6443\n    server: https://93.184.216.34:6443\n",
		} {
			kc := "apiVersion: v1\nkind: Config\nclusters:\n- name: c\n  cluster:\n" + order +
				"users:\n- name: u\n  user:\n    token: t\ncontexts:\n- name: ctx\n  context:\n    cluster: c\n    user: u\ncurrent-context: ctx\n"
			if _, _, _, err := parseUserKubeconfig([]byte(kc)); err == nil {
				t.Fatalf("doublon Server/server accepté :\n%s", order)
			}
		}
	}
	if !UserAdminFields([]byte("backends:\n  k: {type: k8s, namespace: a, Namespace: b, kubeconfig: true}\n")) {
		t.Error("doublon de clé (casse) dans backends.yaml accepté")
	}
	sp, _ := NewIdentity("github-5")
	if ms := errMsgs(sp.ValidateBackends([]byte("backends:\n  k: {type: k8s, namespace: a, Namespace: b, kubeconfig: true}\n"))); len(ms) == 0 {
		t.Error("ValidateBackends : doublon de clé accepté")
	}
}

// Revue LOT-3.1 : résolution de validation bornée (aucun nom ne bloque plus de resolveBudget) ; résolution en parallèle.
func TestResolutionValidationBornee257(t *testing.T) {
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	block := make(chan struct{})
	defer close(block)
	defer userHostResolver.Set(userHostResolver.Set(func(string) ([]net.IP, error) { <-block; return nil, errors.New("tard") }))
	defer resolveBudget.Set(resolveBudget.Set(300 * time.Millisecond))
	resetResolveCache()
	var y strings.Builder
	y.WriteString("backends:\n")
	for i := 0; i < 10; i++ {
		fmt.Fprintf(&y, "  d%d:\n    type: docker\n    host: tcp://h%d.example.org:2376\n    volume: v\n", i, i)
	}
	sp, _ := NewIdentity("github-5")
	t0 := time.Now()
	ms := errMsgs(sp.ValidateBackends([]byte(y.String())))
	if d := time.Since(t0); d > 2*time.Second {
		t.Errorf("validation de 10 noms bloquants : %v (bornée à %v)", d, resolveBudget.Get())
	}
	if !strings.Contains(strings.Join(ms, "\n"), HostRefusal) {
		t.Errorf("noms non résolus dans le délai acceptés : %v", ms)
	}
}

// Serveur d'API avec chemin (Rancher /k8s/clusters/…) : admis si l'hôte et le port sont bornés ; chemins douteux refusés.
func TestServeurAvecCheminRancher257(t *testing.T) {
	for _, ok := range []string{"https://93.184.216.34:443/k8s/clusters/c-m-abc12345", "https://rancher.example.org:443/k8s/clusters/local/"} {
		if err := CheckUserServer(ok); err != nil {
			t.Errorf("%q refusé : %v", ok, err)
		}
	}
	for _, bad := range []string{"https://10.0.0.1:443/k8s/clusters/x", "https://93.184.216.34:443/../x", "https://93.184.216.34:443/a?b=1", "https://93.184.216.34:443/a#f",
		"https://93.184.216.34:443/a b", "https://93.184.216.34/k8s/clusters/x", "https://u@93.184.216.34:443/x", "https://93.184.216.34:443//x"} {
		if err := CheckUserServer(bad); err == nil {
			t.Errorf("%q accepté", bad)
		}
	}
	// un docker « host » n'admet jamais de chemin
	if err := CheckUserHost("tcp://93.184.216.34:2376/x"); err == nil {
		t.Error("chemin accepté pour un hôte docker")
	}
}

// GATE LOT-3.1 (1) : adresses publiques réelles (IPv4 ET IPv6, dont celles de yahoo.fr) acceptées avec un résolveur factice ; formes tolérées ;
// catégories de refus distinguées côté serveur, texte unique côté utilisateur.
func TestHotesPublicsReels257(t *testing.T) {
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	byName := map[string][]net.IP{
		"yahoo.fr":    {net.ParseIP("76.223.84.192"), net.ParseIP("13.248.158.7")},
		"example.com": {net.ParseIP("172.66.147.243"), net.ParseIP("104.20.23.154"), net.ParseIP("2606:4700:10::6814:179a"), net.ParseIP("2606:4700:10::ac42:93f3")},
		"github.com":  {net.ParseIP("140.82.121.3")},
		"v6.example":  {net.ParseIP("2a00:1288:110:1c::1"), net.ParseIP("2001:4860:4860::8888")},
	}
	defer userHostResolver.Set(userHostResolver.Set(func(h string) ([]net.IP, error) {
		if ips, ok := byName[h]; ok {
			return ips, nil
		}
		return nil, errors.New("NXDOMAIN")
	}))
	resetResolveCache()
	sp, _ := NewIdentity("github-5")
	for _, h := range []string{"tcp://yahoo.fr:2375", "tcp://yahoo.fr:2376", "tcp://example.com:2376", "tcp://github.com:2375", "tcp://v6.example:2376",
		"  tcp://yahoo.fr:2375\n", "tcp://yahoo.fr:2375/", "TCP://Yahoo.FR:2375", "tcp://yahoo.fr.:2375", "tcp://[2606:4700:10::6814:179a]:2376", "tcp://[2a00:1288:110:1c::1]:2376"} {
		if err := CheckUserHost(h); err != nil {
			t.Errorf("hôte public %q refusé : %v", h, err)
		}
		if ms := errMsgs(sp.ValidateBackends(hb(h))); len(ms) != 0 {
			t.Errorf("ValidateBackends %q : %v", h, ms)
		}
	}
	// catégories : forme / plage / résolution ; le texte reste unique
	for h, want := range map[string]string{"tcp://yahoo.fr": "form", "yahoo.fr:2375": "form", "tcp://10.0.0.1:2375": "range", "tcp://nas.lan:2375": "range",
		"tcp://inconnu.example.org:2375": "dns"} {
		err := CheckUserHost(h)
		if err == nil || HostRefusalCategory(err) != want {
			t.Errorf("%q : %v raison %q, attendu %q", h, err, HostRefusalCategory(err), want)
		}
		if uniform := want != "form"; HostRefusalUniform(err) != uniform {
			t.Errorf("%q : texte unique = %v attendu %v (%v)", h, HostRefusalUniform(err), uniform, err)
		}
	}
	for host, want := range map[string]string{"tcp://yahoo.fr": "port obligatoire", "yahoo.fr:2375": "schéma obligatoire"} {
		ps := sp.ValidateBackends(hb(host))
		if j := strings.Join(errMsgs(ps), "\n"); !strings.Contains(j, want) || strings.Contains(j, hostRefusal) || FirstProblemCat(ps) != "form" {
			t.Errorf("%q : message de forme « %s » attendu (distinct du refus d'adresse), raison form : %v", host, want, ps)
		}
	}
}

// Résolveur RÉEL (réseau requis) : un hôte public connu est accepté. Ignoré hors réseau (CL_NET_TESTS=1 pour l'exiger).
func TestHotesPublicsResolveurReel257(t *testing.T) {
	if _, err := net.LookupIP("example.com"); err != nil {
		if os.Getenv("CL_NET_TESTS") == "1" {
			t.Fatalf("pas de DNS : %v", err)
		}
		t.Skip("pas de DNS dans cet environnement")
	}
	resetResolveCache()
	for _, h := range []string{"tcp://yahoo.fr:2375", "tcp://example.com:2376", "tcp://github.com:2375"} {
		if err := CheckUserHost(h); err != nil {
			t.Errorf("%q refusé avec le vrai résolveur : %v (catégorie %q)", h, err, HostRefusalCategory(err))
		}
	}
}

// Revue cycle 2 : coffre orphelin purgé par Remove d'un nom non déclaré ; Remove/Add concurrents ne perdent jamais les secrets de l'Add ;
// un coffre qui ne peut pas être supprimé est une erreur.
func TestRemoveOrphelinEtCourseAdd257(t *testing.T) {
	dev255Env(t)
	sp, _ := NewIdentity("github-5")
	_ = sp.Ensure()
	w := SecretWrite{Source: "test", User: "alice"}
	// orphelin : dossier de coffre sans déclaration
	orph := filepath.Join(sp.VaultDir(), "orph")
	_ = os.MkdirAll(orph, 0o700)
	_ = os.WriteFile(filepath.Join(orph, "kubeconfig"), []byte("SECRET"), 0o600)
	if e := sp.RemoveBackend("orph", w); e != nil {
		t.Fatalf("purge d'un orphelin : %v", e)
	}
	if _, err := os.Stat(orph); err == nil {
		t.Error("coffre orphelin non supprimé")
	}
	if e := sp.RemoveBackend("orph", w); e == nil || e.Msg != "backend inconnu" {
		t.Errorf("nom sans déclaration ni coffre : %v", e)
	}
	// course Remove/Add du même nom : si l'Add réussit, ses secrets sont intacts (jamais effacés par un Remove qui le précède d'un instant)
	kc := "apiVersion: v1\nkind: Config\nclusters:\n- name: c\n  cluster:\n    server: https://93.184.216.34:6443\nusers:\n- name: u\n  user:\n    token: t\ncontexts:\n- name: ctx\n  context:\n    cluster: c\n    user: u\ncurrent-context: ctx\n"
	add := func() *AddError {
		var req AddRequest
		req.Backend = map[string]any{"name": "k", "type": "k8s", "namespace": "ns", "pvc": "pvc"}
		req.Secrets.Kubeconfig = kc
		if st, err := os.Stat(sp.BackendsPath()); err == nil {
			req.MTime = st.ModTime().Format(time.RFC3339Nano)
		}
		_, e := sp.AddBackend(req, w)
		return e
	}
	for i := 0; i < 30; i++ {
		if e := add(); e != nil && e.Code != "conflict" {
			t.Fatalf("add initial : %v", e)
		}
		var wg sync.WaitGroup
		var addErr *AddError
		wg.Add(2)
		go func() { defer wg.Done(); _ = sp.RemoveBackend("k", w) }()
		go func() { defer wg.Done(); addErr = add() }()
		wg.Wait()
		if addErr == nil { // l'Add a réussi : sa déclaration et son coffre vont ensemble
			declared := false
			if b, err := os.ReadFile(sp.BackendsPath()); err == nil {
				declared = strings.Contains(string(b), "k:")
			}
			_, kerr := os.Stat(filepath.Join(sp.VaultDir(), "k", secretKubeFile))
			if declared != (kerr == nil) && declared {
				t.Fatalf("itération %d : backend déclaré sans son kubeconfig (secrets effacés par le Remove concurrent)", i)
			}
		}
		_ = sp.RemoveBackend("k", w)
	}
	// suppression du coffre en échec : erreur claire, pas de succès affiché (échec injecté : indépendant des droits Unix et de Windows)
	_ = add()
	defer removeAll.Set(removeAll.Set(func(string) error { return errors.New("verrouillé") }))
	if e := sp.RemoveBackend("k", w); e == nil || !strings.Contains(e.Msg, "coffre") {
		t.Errorf("échec de suppression du coffre invisible : %v", e)
	}
	removeAll.Set(os.RemoveAll)
	if e := sp.RemoveBackend("k", w); e != nil { // le nom reste réutilisable : le coffre orphelin est purgé au retrait suivant
		t.Errorf("purge de l'orphelin après l'échec : %v", e)
	}
}

// poolYAMLOver255 : un pool de 11 machines (plafond de 10 par défaut, #285).
func poolYAMLOver255() string {
	h := make([]string, 11)
	for i := range h {
		h[i] = "m" + string(rune('a'+i)) + ".example.net"
	}
	return "pools:\n  p: {hosts: [" + strings.Join(h, ", ") + "]}\nbackends:\n  d: {type: docker, pool: p, host: 'tcp://{}:2376'}\n"
}

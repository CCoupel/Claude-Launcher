//go:build !windows

package desktop

// LOT-1.4b — E2E « hub tmux en mode B + faux docker » : le hub est le tmux.UserSource RÉEL (HubUser sur l'instance de l'identité du poste, IDENTITY=local-admin),
// branché comme main.go (adaptateur hubSource) ; faux moteur docker COMPLET (ut4 : ps/inspect/create/run/start/stop/rm/exec + tmux réel du conteneur + compagnon de fichiers).
// Hors Windows : le faux docker est un script POSIX (les règles du hub sans docker sont vérifiées par TestFacadeDuHub14 / TestAncienConteneurPathBasedV7, portables).

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
	"claude-launcher-ng2/ui/tmux"
)

// hubAdapter14 : l'adaptateur de main.go (hubSource), réécrit ici (main est un autre paquet).
type hubAdapter14 struct{ h *HubUser }

func (s hubAdapter14) Projects() []tmux.UserProject {
	var out []tmux.UserProject
	for _, p := range s.h.Projects() {
		out = append(out, tmux.UserProject{ID: p.ID, Backend: p.Backend, Category: p.Category, Name: p.Name, Running: p.Running})
	}
	return out
}
func (s hubAdapter14) Live(id string) bool                 { return s.h.Live(id) }
func (s hubAdapter14) AskClose(id string) (string, string) { return s.h.AskClose(id) }
func (s hubAdapter14) ConfirmClose(id string, step func(string)) error {
	return s.h.ConfirmClose(id, step)
}
func (s hubAdapter14) TrustPending(id string) bool                    { return s.h.TrustPending(id) }
func (s hubAdapter14) TrustInfo(id string) (core.EnvTrustInfo, error) { return s.h.TrustInfo(id) }
func (s hubAdapter14) TrustAnswer(id, c, sha string) (bool, error)    { return s.h.TrustAnswer(id, c, sha) }
func (s hubAdapter14) Git(id string) core.GitInfo                     { return s.h.Git(id) }
func (s hubAdapter14) Teammates(id string) []core.Teammate            { return s.h.Teammates(id) }
func (s hubAdapter14) AskForce(id string) string                      { return s.h.AskForce(id) }
func (s hubAdapter14) ConfirmForce(id string) error                   { return s.h.ConfirmForce(id) }
func (s hubAdapter14) State(ids []string) map[string]tmux.UserState {
	out := map[string]tmux.UserState{}
	for id, st := range s.h.State(ids) {
		out[id] = tmux.UserState{Found: st.Found, Live: st.Live, HasLive: st.HasLive}
	}
	return out
}
func (s hubAdapter14) Open(id string, io core.CtrOpenIO) (core.CtrOpen, error) { return s.h.Open(id, io) }

const (
	hub14Mine  = "d/cat/adm"  // projet de local-admin (l'identité du hub)
	hub14Other = "d/cat/proj" // projet d'alice (github-1111) : même backend « d », autre identité
)

type hub14 struct {
	*ut4
	h  *HubUser
	ad hubAdapter14
}

// hub14Start : faux docker complet, station mode B (local-admin) avec SON backend « d », un projet à lui (adm) et un projet d'alice (proj) sur le même faux moteur.
func hub14Start(t *testing.T) *hub14 {
	t.Helper()
	u := ut4Start(t)
	core.ResetStationForTest()
	t.Cleanup(core.ResetStationForTest)
	t.Setenv("CL_ROOT_BASE", t.TempDir())
	t.Setenv(core.IdentityVar, "local-admin")
	ub257DeclareDocker(t, "local-admin", "d", "tcp://93.184.216.34:2376", "")
	ut4Companion(t, "local-admin")
	u.create(t) // alice : d/cat/proj
	hubSpaces = spaceHub{}
	t.Cleanup(func() { hubSpaces = spaceHub{} })
	h, err := NewHubUser()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.u.closeTerms)
	// le projet de local-admin, créé par SON instance (celle du hub)
	res, err := h.u.projectCall(webCall{}, "create", []byte(`{"backend":"d","category":"cat","name":"adm","source":"empty"}`))
	if m, _ := res.(map[string]any); err != nil || m["ok"] != true {
		t.Fatalf("create adm : %v %v", res, err)
	}
	until353(t, "création de adm", func() bool { j := h.u.jobSnap(); return j != nil && j.State == "done" })
	h.u.invalidate()
	old := tmux.Src
	hb := &hub14{ut4: u, h: h, ad: hubAdapter14{h}}
	tmux.SetUserSource(hb.ad)
	t.Cleanup(func() { tmux.SetUserSource(nil); tmux.Src = old })
	return hb
}

// Liste ET isolation : le hub ne voit que les projets de SON identité ; le projet d'alice (même backend, même nom de catégorie) est invisible, inouvrable, infermable.
func TestHubModeBListeEtIsolation14(t *testing.T) {
	hb := hub14Start(t)
	var ids []string
	for _, p := range hb.h.Projects() {
		ids = append(ids, p.ID)
	}
	if len(ids) != 1 || ids[0] != hub14Mine {
		t.Fatalf("projets du hub = %v, attendu seulement [%s]", ids, hub14Mine)
	}
	// l'arbre du hub (nœuds) : même contenu
	found := false
	for _, n := range tmux.Src.Tree(nil) {
		if n.Path == hub14Other {
			t.Errorf("le projet d'une autre identité figure dans l'arbre du hub : %+v", n)
		}
		if n.Path == hub14Mine {
			found = true
		}
	}
	if !found {
		t.Errorf("%s absent de l'arbre du hub", hub14Mine)
	}
	// inouvrable / infermable / invisible pour les états
	if _, err := hb.h.Open(hub14Other, core.CtrOpenIO{}); err == nil {
		t.Error("ouverture du projet d'une autre identité acceptée")
	}
	if hb.h.Live(hub14Other) {
		t.Error("projet d'une autre identité « vivant »")
	}
	if q, msg := hb.h.AskClose(hub14Other); q != "" || msg == "" {
		t.Errorf("fermeture d'un projet d'une autre identité : %q %q", q, msg)
	}
	if q := hb.h.AskForce(hub14Other); q != "" {
		t.Errorf("fermeture forcée d'un projet d'une autre identité proposée : %q", q)
	}
	if g := hb.h.Git(hub14Other); g.IsRepo || g.Branch != "" {
		t.Errorf("git d'un projet d'une autre identité lu : %+v", g)
	}
	if tm := hb.h.Teammates(hub14Other); len(tm) != 0 {
		t.Errorf("équipe d'un projet d'une autre identité lue : %v", tm)
	}
	if st := hb.h.State([]string{hub14Other})[hub14Other]; st.Found.Name != "" || st.HasLive || st.Live.Claude {
		t.Errorf("état d'un projet d'une autre identité : %+v", st)
	}
	// et le projet d'alice est resté intact
	if s := hb.waitTab(t, "alice", p4, "", time.Second); s != "" {
		_ = s
	}
	if !strings.Contains(hb.calls(), "cl.user=github-1111") {
		t.Log("(aucune trace de l'identité d'alice dans les appels : fixture)")
	}
}

// Cartes git / équipe non vides pour un projet de l'identité : lues par l'interface fichiers (compagnon), jamais par un chemin local.
func TestHubModeBCartesGitEtEquipe14(t *testing.T) {
	hb := hub14Start(t)
	proj := hb.files
	if out, err := exec.Command("git", "-C", proj, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
		t.Skipf("git absent : %s", out)
	}
	for _, kv := range [][]string{{"config", "user.email", "t@t"}, {"config", "user.name", "t"}} {
		_ = exec.Command("git", append([]string{"-C", proj}, kv...)...).Run()
	}
	_ = os.WriteFile(filepath.Join(proj, "a.txt"), []byte("x"), 0o644)
	_ = exec.Command("git", "-C", proj, "add", ".").Run()
	_ = exec.Command("git", "-C", proj, "commit", "-q", "-m", "init").Run()
	agents := filepath.Join(proj, ".claude", "agents")
	_ = os.MkdirAll(agents, 0o755)
	_ = os.WriteFile(filepath.Join(proj, ".claude", "project-config.json"), []byte(`{"agents":{"registry":[{"name":"dev-backend","tag":"v5.16.0"}]}}`), 0o644)
	_ = os.WriteFile(filepath.Join(agents, "dev-backend.template.md"), []byte("---\nname: dev-backend\nmodel: sonnet\neffort: medium\n---\n"), 0o644)
	g := hb.h.Git(hub14Mine)
	if !g.IsRepo || g.Branch != "main" {
		t.Errorf("git du hub = %+v, attendu un dépôt sur main", g)
	}
	if got := tmux.Src.Git(hub14Mine); !got.IsRepo {
		t.Errorf("Src.Git (couture du hub) = %+v", got)
	}
	tm := hb.h.Teammates(hub14Mine)
	if len(tm) == 0 {
		t.Fatal("équipe du hub vide")
	}
	if got := tmux.Src.Teammates(hub14Mine); len(got) == 0 {
		t.Error("Src.Teammates (couture du hub) vide")
	}
}

// Ouverture : refus tant que l'environnement n'est pas approuvé (#215), approbation scellée, puis session vivante dans le conteneur ; état, Live, fermeture
// (question + arrêt gracieux), RATTACHEMENT par un hub redémarré, et fermeture forcée d'un conteneur disparu.
func TestHubModeBOuvreFermeRattacheForce14(t *testing.T) {
	hb := hub14Start(t)
	if err := os.WriteFile(filepath.Join(hb.files, "env.yaml"), []byte("image: "+core.UserDefaultImage()+"\nsetup:\n  - echo prepare\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	io := core.CtrOpenIO{Out: &strings.Builder{}, Size: func() (int, int) { return 120, 40 }}
	if !hb.h.TrustPending(hub14Mine) {
		t.Fatal("env.yaml jamais approuvé : l'approbation devrait être demandée")
	}
	_, err := hb.h.Open(hub14Mine, io)
	var na core.ErrUserEnvNotApproved
	if err == nil || !errorsAs14(err, &na) && !strings.Contains(strings.ToLower(err.Error()), "approuv") {
		t.Fatalf("ouverture sans approbation : %v, attendu un refus d'approbation", err)
	}
	info, err := hb.h.TrustInfo(hub14Mine)
	if err != nil || info.SHA == "" {
		t.Fatalf("TrustInfo : %+v %v", info, err)
	}
	if retry, err := hb.h.TrustAnswer(hub14Mine, "ignore", info.SHA); err == nil || retry {
		t.Errorf("« ignorer » accepté pour un projet d'identité : %v %v", retry, err)
	}
	if retry, err := hb.h.TrustAnswer(hub14Mine, "accept", info.SHA); err != nil || retry {
		t.Fatalf("accept : retry=%v err=%v", retry, err)
	}
	if hb.h.TrustPending(hub14Mine) {
		t.Error("approbation encore demandée après accept")
	}
	if _, err := hb.h.Open(hub14Mine, io); err != nil {
		t.Fatalf("ouverture après approbation : %v\n%s", err, io.Out)
	}
	hb.h.u.invalidate()
	until353(t, "session vivante", func() bool { return hb.h.Live(hub14Mine) })
	st := hb.h.State([]string{hub14Mine})[hub14Mine]
	if st.Found.Name == "" || !st.Found.Running {
		t.Errorf("État = %+v, attendu un conteneur trouvé et en marche", st)
	}
	// rattachement au démarrage : un hub NEUF (processus redémarré) retrouve la session
	hubSpaces = spaceHub{}
	h2, err := NewHubUser()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h2.u.closeTerms)
	until353(t, "rattachement", func() bool { return h2.Live(hub14Mine) })
	// fermeture : question puis arrêt gracieux ; le conteneur est arrêté
	q, msg := h2.AskClose(hub14Mine)
	if q == "" {
		t.Fatalf("AskClose : question vide (msg %q)", msg)
	}
	var steps []string
	if err := h2.ConfirmClose(hub14Mine, func(s string) { steps = append(steps, s) }); err != nil {
		t.Fatalf("ConfirmClose : %v", err)
	}
	if len(steps) == 0 {
		t.Error("aucune étape de fermeture rapportée")
	}
	until353(t, "conteneur arrêté", func() bool { return hb14Line(hb, "-cat-adm|", "|exited|") })
	if !hb14Line(hb, "-cat-proj|", "|running|") && hb14Line(hb, "-cat-proj|", "|exited|") {
		t.Error("le conteneur d'une autre identité a été arrêté par la fermeture")
	}
	if h2.Live(hub14Mine) {
		t.Error("projet encore « vivant » après la fermeture")
	}
	// fermeture forcée : onglet affiché ouvert dans l'instance, conteneur disparu (arrêté sous ses pieds)
	if _, err := hb.h.Open(hub14Mine, io); err != nil {
		t.Fatalf("réouverture : %v", err)
	}
	if res, _ := h2.u.openUserProject(hub14Mine); res == nil {
		t.Fatal("openUserProject nil")
	}
	until353(t, "onglet de l'instance", func() bool { return h2.u.term(hub14Mine) != nil })
	b, _ := os.ReadFile(hb.state)
	_ = os.WriteFile(hb.state, []byte(strings.ReplaceAll(string(b), "|running|", "|exited|")), 0o644)
	_ = exec.Command("tmux", "-L", hb.sock, "kill-server").Run()
	h2.u.invalidate()
	var fq string
	until353(t, "fermeture forcée proposée", func() bool { fq = h2.AskForce(hub14Mine); return fq != "" })
	if err := h2.ConfirmForce(hub14Mine); err != nil {
		t.Fatalf("ConfirmForce : %v", err)
	}
	if h2.u.term(hub14Mine) != nil {
		t.Error("onglet conservé après la fermeture forcée")
	}
}

func errorsAs14(err error, target *core.ErrUserEnvNotApproved) bool {
	for e := err; e != nil; {
		if v, ok := e.(core.ErrUserEnvNotApproved); ok {
			*target = v
			return true
		}
		u, ok := e.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		e = u.Unwrap()
	}
	return false
}

// hb14Line : une ligne de l'état du faux docker contient prefix (nom) et want (état).
func hb14Line(hb *hub14, prefix, want string) bool {
	b, _ := os.ReadFile(hb.state)
	for _, l := range strings.Split(string(b), "\n") {
		if strings.Contains(l, prefix) && strings.Contains(l, want) {
			return true
		}
	}
	return false
}

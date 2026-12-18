package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// v8.2.1 LOT-2.2 (#419, T8) — lecture de la config de team via le montage .claude du compagnon. API ATTENDUE (adaptateur teamCfg419, seul à ajuster) :
//
//	Engine.ReadTeamConfig(ctx, team string) ([]byte, error)  — JSON validé de /space/.claude/teams/<team>/config.json ; rien d'autre de .claude n'est lisible.

func teamCfg419(e Engine, team string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return e.ReadTeamConfig(ctx, team)
}

func teamDir419(t *testing.T, d, team string) string {
	t.Helper()
	p := filepath.Join(d, "space", ".claude", "teams", team)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestV821ReadTeamConfig419(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	ccRunning(t, e, d)
	cfg := filepath.Join(teamDir419(t, d, "equipe"), "config.json")
	if err := os.WriteFile(cfg, []byte(`{"members":[{"name":"qa","paneId":"%3"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := teamCfg419(e, "equipe")
	if err != nil || !strings.Contains(string(b), `"paneId"`) {
		t.Fatalf("lecture : %q %v", b, err)
	}
	// JSON invalide : refusé
	if err := os.WriteFile(cfg, []byte(`{pas du json`), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, err = teamCfg419(e, "equipe"); err == nil {
		t.Errorf("JSON invalide accepté : %q", b)
	}
	// > 64 Kio : refusé, jamais tronqué
	if err := os.WriteFile(cfg, []byte(`{"x":"`+strings.Repeat("a", 70<<10)+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, err = teamCfg419(e, "equipe"); err == nil {
		t.Errorf("fichier de %d octets accepté", len(b))
	}
	// config.json lien : refusé
	secret := filepath.Join(t.TempDir(), "secret.json")
	if err := os.WriteFile(secret, []byte(`{"CANARY":"HORS-TEAMS"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(cfg)
	if err := os.Symlink(secret, cfg); err != nil {
		t.Fatal(err)
	}
	if b, err = teamCfg419(e, "equipe"); err == nil || strings.Contains(string(b), "CANARY") {
		t.Errorf("lien config.json suivi : %q %v", b, err)
	}
	// dossier de la team = lien vers l'extérieur de teams/ : refusé
	out := t.TempDir()
	if err := os.WriteFile(filepath.Join(out, "config.json"), []byte(`{"CANARY":"HORS-TEAMS"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, filepath.Join(d, "space", ".claude", "teams", "evasion")); err != nil {
		t.Fatal(err)
	}
	if b, err = teamCfg419(e, "evasion"); err == nil || strings.Contains(string(b), "CANARY") {
		t.Errorf("team lien suivie : %q %v", b, err)
	}
	// teams lui-même lien (teams → ..) : refusé
	root := filepath.Join(d, "space", ".claude")
	if err := os.RemoveAll(filepath.Join(root, "teams")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "x"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(out, "equipe"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "equipe", "config.json"), []byte(`{"CANARY":"HORS-TEAMS"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, filepath.Join(root, "teams")); err != nil {
		t.Fatal(err)
	}
	if b, err = teamCfg419(e, "equipe"); err == nil || strings.Contains(string(b), "CANARY") {
		t.Errorf("teams lien suivi : %q %v", b, err)
	}
}

// Noms de team invalides : refus AVANT tout exec ; jamais un autre fichier de .claude (credentials, settings, inboxes).
func TestV821ReadTeamConfigNomsInvalides419(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	ccRunning(t, e, d)
	if err := os.WriteFile(filepath.Join(d, "space", ".claude", ".credentials.json"), []byte("CANARYCRED"), 0o600); err != nil && !os.IsNotExist(err) {
		_ = os.MkdirAll(filepath.Join(d, "space", ".claude"), 0o755)
		_ = os.WriteFile(filepath.Join(d, "space", ".claude", ".credentials.json"), []byte("CANARYCRED"), 0o600)
	}
	before := execCount821(t, d)
	for _, team := range []string{"", "..", "../teams/x", "a/b", "equipe/inboxes", ".", "x y", strings.Repeat("a", 70), "-x"} {
		b, err := teamCfg419(e, team)
		if err == nil || strings.Contains(string(b), "CANARYCRED") {
			t.Errorf("team %q acceptée : %q", team, b)
		}
	}
	if execCount821(t, d) != before {
		t.Error("un exec a été lancé pour un nom de team invalide")
	}
}

// FindProjectTeam : la team la plus récente dont le leader est dans le dossier du projet ; sans team : (nil, nil) ; liens et JSON invalide ignorés.
func TestV821FindProjectTeam419(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	ccRunning(t, e, d)
	w := func(team, body string) {
		if err := os.WriteFile(filepath.Join(teamDir419(t, d, team), "config.json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	find := func() *TeamConfig {
		tc, err := e.FindProjectTeam(ccCtx(t), "perso", "p")
		if err != nil {
			t.Fatal(err)
		}
		return tc
	}
	if tc := find(); tc != nil {
		t.Fatalf("aucune team : %+v", tc)
	}
	w("autre", `{"members":[{"name":"team-lead","cwd":"/space/PROJETS/perso/autre"}]}`)
	w("cassee", `{pas du json`)
	if tc := find(); tc != nil {
		t.Fatalf("team d'un autre projet : %+v", tc)
	}
	w("equipe", `{"members":[{"name":"team-lead","cwd":"/space/PROJETS/perso/p","tmuxPaneId":"%1"},{"name":"qa","tmuxPaneId":"%3"}]}`)
	tc := find()
	if tc == nil || len(tc.Members) != 2 || tc.Members[1].PaneID != "%3" {
		t.Fatalf("team du projet : %+v", tc)
	}
	// la team du projet reste trouvée derrière plus de 20 teams plus récentes d'autres projets
	for i := 0; i < 30; i++ {
		w(fmt.Sprintf("autre%02d", i), `{"members":[{"name":"team-lead","cwd":"/space/PROJETS/perso/autre"}]}`)
		_ = os.Chtimes(filepath.Join(d, "space", ".claude", "teams", fmt.Sprintf("autre%02d", i), "config.json"), time.Now().Add(time.Hour), time.Now().Add(time.Hour))
		_ = os.Chtimes(filepath.Join(d, "space", ".claude", "teams", fmt.Sprintf("autre%02d", i)), time.Now().Add(time.Hour), time.Now().Add(time.Hour))
	}
	if tc := find(); tc == nil || len(tc.Members) != 2 {
		t.Fatalf("team ancienne introuvable derrière 30 autres : %+v", tc)
	}
	// lien vers l'extérieur : jamais lu
	out := t.TempDir()
	if err := os.WriteFile(filepath.Join(out, "config.json"), []byte(`{"members":[{"name":"team-lead","cwd":"/space/PROJETS/perso/p","tmuxPaneId":"%9"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(d, "space", ".claude", "teams", "equipe", "config.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(out, "config.json"), filepath.Join(d, "space", ".claude", "teams", "equipe", "config.json")); err != nil {
		t.Fatal(err)
	}
	if tc := find(); tc != nil {
		t.Errorf("config lien suivie : %+v", tc)
	}
	if _, err := e.FindProjectTeam(ccCtx(t), "..", "p"); err == nil {
		t.Error("nom de projet invalide accepté")
	}
}

// Projet non ouvert : les membres de la config de team sans pane sont « démarrés d'après la team » ; le leader n'est jamais une ligne du registre ; sans config : rien ne change.
func TestV821MarkStartedFromTeam419(t *testing.T) {
	mk := func() []TeamLine {
		return []TeamLine{{Name: "qa", Agent: "qa"}, {Name: "deployer", Agent: "deploy"}, {Name: "dev-backend", Agent: "dev-backend"}}
	}
	if l := MarkStartedFromTeam(mk(), nil); l[0].Started || l[1].Started || l[2].Started {
		t.Fatalf("sans config : %+v", l)
	}
	tc := &TeamConfig{Members: []TeamMember{{Name: "team-lead"}, {Name: "qa", AgentType: "qa"}, {Name: "deployer"}}}
	l := MarkStartedFromTeam(mk(), tc)
	if !l[0].Started || !l[1].Started || l[2].Started {
		t.Errorf("qa et deployer (agent deploy) démarrés, dev-backend non : %+v", l)
	}
}

// Un config.json en LIEN DUR vers un autre fichier de .claude (ex. .credentials.json) est refusé : aucun octet du fichier cible, ni en sortie ni en erreur ; une team légitime (1 lien) reste lue.
func TestV821ReadTeamConfigLienDur419(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	ccRunning(t, e, d)
	root := filepath.Join(d, "space", ".claude")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	cred := filepath.Join(root, ".credentials.json")
	if err := os.WriteFile(cred, []byte(`{"members":[],"CANARYCRED":"secret"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(teamDir419(t, d, "dur"), "config.json")
	if err := os.Link(cred, cfg); err != nil {
		t.Skipf("lien dur impossible ici : %v", err)
	}
	b, err := teamCfg419(e, "dur")
	if err == nil || strings.Contains(string(b), "CANARYCRED") || strings.Contains(fmt.Sprint(err), "CANARYCRED") {
		t.Errorf("lien dur lu : %q %v", b, err)
	}
	// le scan ne le voit pas non plus
	tc, serr := e.FindProjectTeam(ccCtx(t), "perso", "p")
	if serr != nil || tc != nil {
		t.Errorf("scan : %+v %v", tc, serr)
	}
	// team légitime inchangée
	if err := os.WriteFile(filepath.Join(teamDir419(t, d, "ok"), "config.json"), []byte(`{"members":[{"name":"team-lead","cwd":"/space/PROJETS/perso/p"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, err := teamCfg419(e, "ok"); err != nil || !strings.Contains(string(b), "team-lead") {
		t.Errorf("team légitime : %q %v", b, err)
	}
	if tc, _ := e.FindProjectTeam(ccCtx(t), "perso", "p"); tc == nil {
		t.Error("team légitime non trouvée par le scan")
	}
}

// Carte Projet d'un projet de conteneur : « géré » = registre d'agents ; version = tag du .template-source.json, jamais inventée.
func TestV821SnapshotTemplate419(t *testing.T) {
	reg := []byte(`{"agents":{"registry":[{"name":"qa"}]}}`)
	cases := []struct {
		name string
		s    ProjectSnapshot
		st   TemplateState
		tag  string
	}{
		{"sans registre", ProjectSnapshot{Config: []byte(`{}`), TemplateSource: []byte(`{"tag":"v1.2.3"}`)}, TplNone, ""},
		{"registre vide", ProjectSnapshot{Config: []byte(`{"agents":{"registry":[]}}`)}, TplNone, ""},
		{"géré sans version", ProjectSnapshot{Config: reg}, TplManaged, ""},
		{"géré avec version", ProjectSnapshot{Config: reg, TemplateSource: []byte(`{"tag":"v5.24.1"}`)}, TplOK, "v5.24.1"},
		{"JSON illisible", ProjectSnapshot{Config: []byte(`{pas`), TemplateSource: []byte(`{"tag":"v1.0.0"}`)}, TplNone, ""},
	}
	for _, c := range cases {
		if st, tag := SnapshotTemplate(c.s); st != c.st || tag != c.tag {
			t.Errorf("%s : (%v, %q), attendu (%v, %q)", c.name, st, tag, c.st, c.tag)
		}
	}
}

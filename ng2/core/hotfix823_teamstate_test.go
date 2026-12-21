package core

import (
	"os"
	"path/filepath"
	"testing"
)

// Hotfix v8.2.3, partie 4 (test-writer, #433) — régression : la carte « team » n'affiche plus l'état d'activité des teammates. Cause : claude récent n'écrit plus `isActive`
// dans sa config de team ; l'activité vient alors du titre du pane tmux (spinner braille U+2800-U+28FF = travaille, « ✳ » = au repos). Chemin complet, sans tmux :
// config de team JSON réelle (sans isActive) + lignes de `tmux list-panes` (titre en 11e champ) → parsePaneLine → LiveMembers → TeamLinesFor → TeamLine.Active.

func teamCard823(t *testing.T, cfg string, paneLines ...string) map[string]bool {
	t.Helper()
	f := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(f, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	tc, err := ReadTeam(f)
	if err != nil {
		t.Fatal(err)
	}
	var panes []ProjPane
	for _, l := range paneLines {
		p, _, ok := parsePaneLine(l, false)
		if !ok {
			t.Fatalf("ligne de pane refusée : %q", l)
		}
		panes = append(panes, p)
	}
	lines := TeamLinesFor(nil, LiveMembers(&tc, panes), panes, nil, 0, 1_700_000_000)
	got := map[string]bool{}
	for _, l := range lines {
		got[l.Name] = l.Active
	}
	return got
}

// pane : ligne `list-panes` — id, pid, commande, actif, idle_at, home, panevis, largeur, hauteur, « . », titre (1er caractère).
func pane823(id, title string) string {
	return id + "\t100\tclaude\t0\t\t\t\t80\t24\t.\t" + title
}

const teamNoIsActive823 = `{"members":[
 {"name":"team-lead","agentType":"teamleader","tmuxPaneId":"%1"},
 {"name":"dev-backend","agentType":"dev-backend","tmuxPaneId":"%2"},
 {"name":"qa","agentType":"qa","tmuxPaneId":"%3"},
 {"name":"planner","agentType":"planner","tmuxPaneId":"%4"}]}`

// Teammates dans des états différents, config SANS isActive : la carte porte l'état de chacun d'après le titre du pane.
func TestHotfix823TeamCardStateFromPaneTitle(t *testing.T) {
	got := teamCard823(t, teamNoIsActive823,
		pane823("%1", "✳"), pane823("%2", "⠂"), pane823("%3", "✳"), pane823("%4", "⠐"))
	want := map[string]bool{"leader": false, "dev-backend": true, "qa": false, "planner": true}
	for n, w := range want {
		if g, ok := got[n]; !ok || g != w {
			t.Errorf("%s : actif=%v (présent %v), attendu %v — état perdu dans la carte de team (%v)", n, g, ok, w, got)
		}
	}
}

// Le leader aussi : un titre à spinner le montre actif (sa ligne est « leader »).
func TestHotfix823TeamCardLeaderBusy(t *testing.T) {
	got := teamCard823(t, teamNoIsActive823, pane823("%1", "⠙"), pane823("%2", "✳"))
	if !got["leader"] || got["dev-backend"] {
		t.Errorf("leader occupé, dev-backend au repos attendus : %v", got)
	}
}

// Compatibilité : un claude plus ancien écrit isActive:true — il reste prioritaire, même si le titre est celui du repos.
func TestHotfix823TeamCardFileIsActiveStillWins(t *testing.T) {
	cfg := `{"members":[{"name":"team-lead","agentType":"teamleader","tmuxPaneId":"%1"},{"name":"qa","agentType":"qa","tmuxPaneId":"%2","isActive":true}]}`
	if got := teamCard823(t, cfg, pane823("%1", "✳"), pane823("%2", "✳")); !got["qa"] {
		t.Errorf("isActive du fichier ignoré : %v", got)
	}
}

// Sans titre relevé (tmux ancien ou format réduit à 10 champs) ou titre inconnu : au repos, jamais d'erreur ni d'activité inventée.
func TestHotfix823TeamCardNoTitleMeansIdle(t *testing.T) {
	old := "%2\t100\tclaude\t0\t\t\t\t80\t24\t." // 10 champs : ancien format
	got := teamCard823(t, teamNoIsActive823, pane823("%1", "✳"), old, pane823("%3", "x"), pane823("%4", ""))
	for _, n := range []string{"dev-backend", "qa", "planner"} {
		if g, ok := got[n]; !ok || g {
			t.Errorf("%s : actif=%v (présent %v), au repos attendu", n, g, ok)
		}
	}
}

// #433 — trois états par teammate dans la carte : déclaré (dans la config, aucun pane vivant : Started faux), spawné (pane vivant au repos : Started vrai, Active faux),
// actif (pane vivant en travail : Started et Active vrais). Transitions déclaré → spawné → actif → spawné sur la MÊME config.
func TestHotfix823TeamCardThreeStatesAndTransitions(t *testing.T) {
	f := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(f, []byte(teamNoIsActive823), 0o600); err != nil {
		t.Fatal(err)
	}
	tc, err := ReadTeam(f)
	if err != nil {
		t.Fatal(err)
	}
	reg := []Teammate{{Name: "dev-backend"}, {Name: "qa"}, {Name: "planner"}}
	state := func(panes ...string) map[string]TeamLine {
		var ps []ProjPane
		for _, l := range panes {
			p, _, ok := parsePaneLine(l, false)
			if !ok {
				t.Fatalf("pane refusé : %q", l)
			}
			ps = append(ps, p)
		}
		out := map[string]TeamLine{}
		for _, l := range TeamLinesFor(reg, LiveMembers(&tc, ps), ps, nil, 0, 1_700_000_000) {
			out[l.Name] = l
		}
		return out
	}
	kind := func(l TeamLine, ok bool) string {
		switch {
		case !ok || !l.Started:
			return "declared"
		case l.Active:
			return "active"
		}
		return "spawned"
	}
	leader := pane823("%1", "✳")
	steps := []struct {
		name  string
		panes []string
		want  string
	}{
		{"déclaré : membre de la config, aucun pane", []string{leader}, "declared"},
		{"spawné : pane vivant au repos", []string{leader, pane823("%2", "✳")}, "spawned"},
		{"actif : pane vivant en travail", []string{leader, pane823("%2", "⠂")}, "active"},
		{"de nouveau spawné : retour au repos", []string{leader, pane823("%2", "✳")}, "spawned"},
		{"de nouveau déclaré : pane disparu", []string{leader}, "declared"},
	}
	for _, s := range steps {
		l, ok := state(s.panes...)["dev-backend"]
		if got := kind(l, ok); got != s.want {
			t.Errorf("%s : état %q (Started=%v Active=%v), attendu %q", s.name, got, l.Started, l.Active, s.want)
		}
	}
	// trois teammates à la fois dans trois états différents
	all := state(leader, pane823("%3", "✳"), pane823("%4", "⠐"))
	for n, want := range map[string]string{"dev-backend": "declared", "qa": "spawned", "planner": "active"} {
		l, ok := all[n]
		if got := kind(l, ok); got != want {
			t.Errorf("%s : %q attendu %q", n, got, want)
		}
	}
}

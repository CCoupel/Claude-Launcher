package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Hotfix v8.2.3, partie 4 (test-writer, #433) — la carte « team » doit porter l'état d'activité de chaque teammate. Décision : teammateMode=tmux imposé ; dans ce mode seulement,
// claude écrit `members[].isActive` dans le config.json de la team — l'UNIQUE source de l'état « actif » (le titre du pane n'en est plus une). Trois états par teammate :
// déclaré (dans la config, aucun pane vivant), spawné (pane vivant, isActive faux), actif (pane vivant, isActive vrai) ; in-process = spawné, jamais actif ; le leader n'est pas dans la team.
// Chemin complet, sans tmux : config JSON réelle → ReadTeam, lignes `list-panes` → parsePaneLine → LiveMembers → TeamLinesFor → TeamLine.

func cfg823(active map[string]bool) string {
	m := func(name, pane string) string {
		return fmt.Sprintf(`{"name":%q,"agentType":%q,"tmuxPaneId":%q,"isActive":%v}`, name, name, pane, active[name])
	}
	return `{"members":[{"name":"team-lead","agentType":"teamleader","tmuxPaneId":"%1"},` +
		strings.Join([]string{m("dev-backend", "%2"), m("qa", "%3"), m("planner", "%4")}, ",") + `]}`
}

// pane823 : ligne `list-panes` — id, pid, commande, actif, idle_at, home, panevis, largeur, hauteur, « . » (aucun titre : il n'est plus lu).
func pane823(id string) string { return id + "\t100\tclaude\t0\t\t\t\t80\t24\t." }

func card823(t *testing.T, cfg string, panes ...string) map[string]TeamLine {
	t.Helper()
	f := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(f, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	tc, err := ReadTeam(f)
	if err != nil {
		t.Fatal(err)
	}
	var ps []ProjPane
	for _, l := range panes {
		p, _, ok := parsePaneLine(l, false)
		if !ok {
			t.Fatalf("ligne de pane refusée : %q", l)
		}
		ps = append(ps, p)
	}
	reg := []Teammate{{Name: "dev-backend"}, {Name: "qa"}, {Name: "planner"}}
	out := map[string]TeamLine{}
	for _, l := range TeamLinesFor(reg, LiveMembers(&tc, ps), ps, nil, 0, 1_700_000_000) {
		out[l.Name] = l
	}
	return out
}

func kind823(l TeamLine, ok bool) string {
	switch {
	case !ok || !l.Started:
		return "declared"
	case l.Active:
		return "active"
	}
	return "spawned"
}

// Trois teammates dans trois états différents : la carte porte l'état de chacun (actif = isActive du fichier).
func TestHotfix823TeamCardThreeStates(t *testing.T) {
	got := card823(t, cfg823(map[string]bool{"planner": true}), pane823("%1"), pane823("%3"), pane823("%4"))
	for n, want := range map[string]string{"dev-backend": "declared", "qa": "spawned", "planner": "active"} {
		l, ok := got[n]
		if g := kind823(l, ok); g != want {
			t.Errorf("%s : %q (Started=%v Active=%v), attendu %q", n, g, l.Started, l.Active, want)
		}
	}
}

// Transitions sur la MÊME équipe : déclaré → spawné → actif → spawné → déclaré.
func TestHotfix823TeamCardTransitions(t *testing.T) {
	steps := []struct {
		name   string
		active bool
		panes  []string
		want   string
	}{
		{"déclaré : membre de la config, aucun pane", false, []string{pane823("%1")}, "declared"},
		{"spawné : pane vivant, isActive faux", false, []string{pane823("%1"), pane823("%2")}, "spawned"},
		{"actif : isActive vrai", true, []string{pane823("%1"), pane823("%2")}, "active"},
		{"de nouveau spawné : isActive retombé", false, []string{pane823("%1"), pane823("%2")}, "spawned"},
		{"de nouveau déclaré : pane disparu", false, []string{pane823("%1")}, "declared"},
	}
	for _, s := range steps {
		l, ok := card823(t, cfg823(map[string]bool{"dev-backend": s.active}), s.panes...)["dev-backend"]
		if g := kind823(l, ok); g != s.want {
			t.Errorf("%s : %q (Started=%v Active=%v), attendu %q", s.name, g, l.Started, l.Active, s.want)
		}
	}
}

// isActive sans pane vivant (membre déclaré resté « actif » dans le fichier) : jamais présenté comme spawné ni actif.
func TestHotfix823TeamCardActiveWithoutPaneStaysDeclared(t *testing.T) {
	l, ok := card823(t, cfg823(map[string]bool{"qa": true}), pane823("%1"))["qa"]
	if g := kind823(l, ok); g != "declared" {
		t.Errorf("qa : %q (Started=%v Active=%v), déclaré attendu", g, l.Started, l.Active)
	}
}

// Le titre du pane n'est plus une source d'activité : un titre à spinner n'active personne, et la carte reste au repos sans isActive.
func TestHotfix823TeamCardTitleIsNotASource(t *testing.T) {
	spinner := func(id string) string { return pane823(id) + "\t⠂" }
	got := card823(t, cfg823(nil), pane823("%1"), spinner("%2"), spinner("%3"))
	for _, n := range []string{"dev-backend", "qa"} {
		if l := got[n]; !l.Started || l.Active {
			t.Errorf("%s : Started=%v Active=%v, spawné au repos attendu (le titre n'active plus)", n, l.Started, l.Active)
		}
	}
}

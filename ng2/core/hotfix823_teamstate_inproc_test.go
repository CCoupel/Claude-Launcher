package core

import "testing"

// #433 — un teammate « in-process » (tmuxPaneId ou backendType « in-process » : aucun pane tmux) d'un projet ouvert est SPAWNÉ (pastille pleine) mais jamais actif ;
// un membre tmux dont le pane n'est pas vivant reste DÉCLARÉ.
func TestHotfix823TeamInProcessIsSpawnedNeverActive(t *testing.T) {
	tc := &TeamConfig{Members: []TeamMember{
		{Name: "team-lead", AgentType: "teamleader", PaneID: "%1"},
		{Name: "qa", AgentType: "qa", PaneID: "in-process"},
		{Name: "planner", AgentType: "planner", Backend: "in-process"},
		{Name: "dev-backend", AgentType: "dev-backend", PaneID: "%9"}, // pane tmux non vivant
	}}
	lines := []TeamLine{{Name: "leader", Started: true, Pane: "%1"}, {Name: "qa", Agent: "qa"}, {Name: "planner", Agent: "planner"}, {Name: "dev-backend", Agent: "dev-backend"}}
	got := map[string]TeamLine{}
	for _, l := range MarkStartedInProcess(lines, tc) {
		got[l.Name] = l
	}
	for _, n := range []string{"qa", "planner"} {
		if !got[n].Started || got[n].Active {
			t.Errorf("%s : Started=%v Active=%v, spawné (Started) et jamais actif attendus", n, got[n].Started, got[n].Active)
		}
	}
	if got["dev-backend"].Started {
		t.Error("dev-backend : membre tmux sans pane vivant, déclaré attendu (pas spawné)")
	}
	if len(MarkStartedInProcess(lines, nil)) != len(lines) {
		t.Error("config nil : lignes inchangées attendues")
	}
}

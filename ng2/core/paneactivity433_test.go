package core

import "testing"

// #433 : l'activité d'un teammate vient de isActive (fichier) OU du titre du pane (claude récent n'écrit plus isActive).
func TestPaneBusyTitle433(t *testing.T) {
	for title, want := range map[string]bool{"": false, "✳": false, "✳ Claude Code": false, "⠂": true, "⠐ travail": true, "x": false} {
		if got := PaneBusyTitle(title); got != want {
			t.Errorf("PaneBusyTitle(%q) = %v, attendu %v", title, got, want)
		}
	}
}

func TestWithPaneActivity433(t *testing.T) {
	tc := &TeamConfig{Members: []TeamMember{
		{Name: "a", PaneID: "%1"}, {Name: "b", PaneID: "%2"}, {Name: "c", PaneID: "%3", IsActive: true}, {Name: "d"}}}
	out := WithPaneActivity(tc, map[string]string{"%1": "⠂", "%2": "✳", "%3": "✳"})
	got := map[string]bool{}
	for _, m := range out.Members {
		got[m.Name] = m.IsActive
	}
	if !got["a"] || got["b"] || !got["c"] || got["d"] { // %3 : isActive du fichier prioritaire même au repos
		t.Errorf("activité = %v", got)
	}
	if tc.Members[0].IsActive {
		t.Error("la config d'origine a été modifiée")
	}
	if WithPaneActivity(nil, nil) != nil {
		t.Error("tc nil doit rester nil")
	}
}

func TestLiveMembersTitle433(t *testing.T) {
	tc := &TeamConfig{Members: []TeamMember{{Name: "dev", PaneID: "%2"}, {Name: "qa", PaneID: "%3"}}}
	panes := []ProjPane{{PaneInfo: PaneInfo{ID: "%1"}}, {PaneInfo: PaneInfo{ID: "%2", Title: "⠐"}}, {PaneInfo: PaneInfo{ID: "%3", Title: "✳"}}}
	m := LiveMembers(tc, panes)
	if !m["%2"].IsActive || m["%3"].IsActive {
		t.Errorf("LiveMembers : %v", m)
	}
}

func TestParsePaneLineTitle433(t *testing.T) {
	p, _, ok := parsePaneLine("%2\t12\tclaude\t0\t0\t\t\t80\t24\t.\t⠂", false)
	if !ok || p.Title != "⠂" {
		t.Errorf("titre = %q (ok %v)", p.Title, ok)
	}
	p, _, ok = parsePaneLine("%2\t12\tclaude\t0\t0\t\t\t80\t24\t.", false) // ancien format / tmux factice
	if !ok || p.Title != "" {
		t.Errorf("sans titre : %q (ok %v)", p.Title, ok)
	}
}

// #433 : trois états. Déclaré (pas de pane), spawné (pane vivant au repos), actif (isActive ou titre en travail) ; leader : titre seul ; in-process : spawné sans pane.
func TestTeamLinesThreeStates433(t *testing.T) {
	tm := []Teammate{{Name: "declared"}, {Name: "idle"}, {Name: "busy"}, {Name: "inproc"}}
	tc := &TeamConfig{Members: []TeamMember{
		{Name: "idle", AgentType: "idle", PaneID: "%2"}, {Name: "busy", AgentType: "busy", PaneID: "%3"},
		{Name: "inproc", AgentType: "inproc", PaneID: "in-process", Backend: "in-process"}, {Name: "declared", AgentType: "declared", PaneID: "%9"}}}
	panes := []ProjPane{{PaneInfo: PaneInfo{ID: "%1", Title: "⠂"}}, {PaneInfo: PaneInfo{ID: "%2", Title: "✳"}}, {PaneInfo: PaneInfo{ID: "%3", Title: "⠐"}}}
	lines := MarkStartedInProcess(TeamLinesFor(tm, LiveMembers(tc, panes), panes, nil, 0, 0), tc)
	type st struct{ started, active bool }
	got := map[string]st{}
	for _, l := range lines {
		got[l.Name] = st{l.Started, l.Active}
	}
	want := map[string]st{"leader": {true, true}, "idle": {true, false}, "busy": {true, true}, "inproc": {true, false}, "declared": {false, false}}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s : %+v, attendu %+v", k, got[k], w)
		}
	}
}

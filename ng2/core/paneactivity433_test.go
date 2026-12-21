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

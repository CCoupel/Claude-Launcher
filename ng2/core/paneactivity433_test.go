package core

import (
	"encoding/json"
	"strings"
	"testing"
)

// #433 : trois états. Déclaré (pas de pane), spawné (pane vivant au repos), actif (isActive du config.json, mode tmux imposé) ; leader : jamais actif (hors team) ; in-process : spawné sans pane.
func TestTeamLinesThreeStates433(t *testing.T) {
	tm := []Teammate{{Name: "declared"}, {Name: "idle"}, {Name: "busy"}, {Name: "inproc"}}
	tc := &TeamConfig{Members: []TeamMember{
		{Name: "idle", AgentType: "idle", PaneID: "%2"}, {Name: "busy", AgentType: "busy", PaneID: "%3", IsActive: true},
		{Name: "inproc", AgentType: "inproc", PaneID: "in-process", Backend: "in-process"}, {Name: "declared", AgentType: "declared", PaneID: "%9"}}}
	panes := []ProjPane{{PaneInfo: PaneInfo{ID: "%1"}}, {PaneInfo: PaneInfo{ID: "%2"}}, {PaneInfo: PaneInfo{ID: "%3"}}}
	lines := MarkStartedInProcess(TeamLinesFor(tm, LiveMembers(tc, panes), panes, nil, 0, 0), tc)
	type st struct{ started, active bool }
	got := map[string]st{}
	for _, l := range lines {
		got[l.Name] = st{l.Started, l.Active}
	}
	want := map[string]st{"leader": {true, false}, "idle": {true, false}, "busy": {true, true}, "inproc": {true, false}, "declared": {false, false}}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s : %+v, attendu %+v", k, got[k], w)
		}
	}
}

// #433 : teammateMode=tmux imposé dans le settings.json, idempotent, autres clés conservées ; posé avec le hook navigateur, jamais retiré avec lui.
func TestEnsureTeammateMode433(t *testing.T) {
	out, ch, err := ensureTeammateMode(nil)
	if err != nil || !ch || !strings.Contains(string(out), `"teammateMode": "tmux"`) {
		t.Fatalf("fichier absent : %q %v %v", out, ch, err)
	}
	out2, ch2, err := ensureTeammateMode(out)
	if err != nil || ch2 || string(out2) != string(out) {
		t.Errorf("non idempotent : changed=%v err=%v", ch2, err)
	}
	cur := []byte(`{"env":{"A":"1"},"teammateMode":"in-process","hooks":{"X":[]}}`)
	out, ch, err = ensureTeammateMode(cur)
	var d map[string]any
	if err != nil || !ch || json.Unmarshal(out, &d) != nil || d["teammateMode"] != "tmux" || d["env"] == nil || d["hooks"] == nil {
		t.Errorf("autres clés / valeur remplacée : %s %v %v", out, ch, err)
	}
	if _, _, err := ensureTeammateMode([]byte(`{pas du json`)); err == nil {
		t.Error("JSON invalide : erreur attendue")
	}
	out, _, _ = editLauncherSettings(nil, false)
	if !strings.Contains(string(out), "teammateMode") || !strings.Contains(string(out), browserHookMark) {
		t.Errorf("pose : %s", out)
	}
	out, _, _ = editLauncherSettings(out, true)
	if !strings.Contains(string(out), "teammateMode") || strings.Contains(string(out), browserHookMark) {
		t.Errorf("retrait du hook : teammateMode doit rester : %s", out)
	}
}

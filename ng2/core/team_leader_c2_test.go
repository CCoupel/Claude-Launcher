package core

import (
	"path/filepath"
	"testing"
)

// D1/D2 (QUALIF toto/qa-v821-tpl) : registre SANS teamleader, pas de .claude/agents.
func TestLeaderHorsRegistreReglable451(t *testing.T) {
	proj := nodirProj(t)
	panes := []ProjPane{{ID: "%0"}, {ID: "%1"}}
	members := map[string]TeamMember{"%1": {Name: "teammate-idle", AgentType: "claude", PaneID: "%1"}}
	lines := TeamLinesFor(ReadTeammates(proj), members, panes, nil, 0, 0)
	var leader, other *TeamLine
	for i := range lines {
		switch lines[i].Name {
		case "leader":
			leader = &lines[i]
		case "teammate-idle":
			other = &lines[i]
		}
	}
	if leader == nil || !leader.Editable || !leader.InRegistry || leader.Agent != "teamleader" {
		t.Fatalf("leader : %+v", leader)
	}
	if other == nil || other.Editable || other.InRegistry || other.Agent != "claude" {
		t.Fatalf("teammate hors registre : %+v", other)
	}
	if lines[len(lines)-1].Name == "" || !lines[len(lines)-1].InRegistry {
		t.Errorf("ligne non démarrée du registre : %+v", lines[len(lines)-1])
	}
}

func TestSetOverrideLeaderHorsRegistre451(t *testing.T) {
	proj := nodirProj(t)
	r := c250MustSet(t, proj, "teamleader", s250("opus"), nil)
	if r["ok"] != true {
		t.Fatalf("%v", r)
	}
	if !c250Exists(filepath.Join(proj, ".claude", "settings.json")) && !c250Exists(c250Companion(proj, "teamleader")) {
		t.Error("ni settings.json ni compagnon écrits")
	}
}

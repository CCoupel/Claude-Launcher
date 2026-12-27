package core

import (
	"os"
	"path/filepath"
	"strings"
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
	r := c250MustSet(t, proj, "teamleader", s250("opus"), s250("high"))
	if r["ok"] != true {
		t.Fatalf("%v", r)
	}
	comp, err := os.ReadFile(c250Companion(proj, "teamleader"))
	if err != nil {
		t.Fatalf("compagnon teamleader.md non écrit : %v", err)
	}
	if m, e := frontKeysOf(comp); m != "opus" || e != "high" {
		t.Errorf("compagnon : model=%q effort=%q, attendu opus/high", m, e)
	}
	sj, err := os.ReadFile(filepath.Join(proj, ".claude", "settings.json"))
	if err != nil {
		t.Fatalf("settings.json non écrit : %v", err)
	}
	if !strings.Contains(string(sj), `"model"`) || !strings.Contains(string(sj), "opus") {
		t.Errorf("settings.json sans model opus : %s", sj)
	}
}

// Un type de teammate hors registre (« claude », « general-purpose ») : refus, aucune écriture.
func TestSetOverrideTypeHorsRegistreRefuse451(t *testing.T) {
	proj := nodirProj(t)
	before := snapshot250(t, proj)
	for _, a := range []string{"claude", "general-purpose", "teammate-idle"} {
		if _, err := c250Set(t, proj, a, s250("opus"), nil); err == nil {
			t.Errorf("%s : refus attendu", a)
		}
	}
	if d := diff250(before, snapshot250(t, proj)); d != "" {
		t.Errorf("fichiers écrits malgré le refus : %s", d)
	}
}

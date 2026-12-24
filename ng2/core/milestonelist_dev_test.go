package core

import (
	"encoding/json"
	"testing"
	"time"
)

func devRaw446() RawMsData {
	cur, due := "v8.3.0", "2026-12-31T00:00:00Z"
	dueP := &due
	mk := func(n int, t string, ls ...string) RawMsIssue {
		m := cur
		return RawMsIssue{Number: n, Title: t, Labels: ls, Milestone: &m}
	}
	return RawMsData{Schema: MsRawSchema, Repo: "o/r", FetchedAt: NowMs(time.Now()), By: "panel", Current: &cur,
		Milestones: []RawMsMilestone{{Title: "v8.3.0", State: "open", OpenIssues: 3, ClosedIssues: 1, DueOn: dueP}},
		IssuesOpen: []RawMsIssue{
			mk(1, "a", "LOT-1", "EN COURS"), mk(2, "b", "LOT-1.1", "LOT A VALIDER", "VALID-HUMAINE"), mk(3, "c", "BLOQUE", "PLANNING")},
		IssuesClosedCurrent: []RawMsIssue{mk(4, "d", "LOT-1")},
		Labels:              map[string]string{"LOT-1": "Socle", "LOT-1.1": "Lot du milestone"},
	}
}

func TestBuildMsList446Arbre(t *testing.T) {
	st := MsStateFromRaw(devRaw446())
	if st.By != "panel" || len(st.List) != 1 {
		t.Fatalf("By=%q list=%d", st.By, len(st.List))
	}
	row := st.List[0]
	if !row.Current || row.Title != "v8.3.0" || !row.Blocked {
		t.Errorf("ligne = %+v", row)
	}
	if len(row.Lots) != 2 || row.Lots[0].ID != "LOT-1" || row.Lots[1].ID != "SANS LOT" {
		t.Fatalf("lots = %+v", row.Lots)
	}
	l := row.Lots[0]
	if l.Title != "Socle" || l.Total != 3 || l.Done != 2 || l.Status != "à valider" || !l.Human || len(l.Subs) != 1 || l.Subs[0].Title != "" {
		t.Errorf("lot = %+v", l)
	}
}

func TestParseSnapshot446MilestonesOptionnel(t *testing.T) {
	out := []byte("@@SNAP1\n@@M 3 1700000000\nabc\n@@CARD\n\n@@END\n")
	s, err := parseSnapshot(out)
	if err != nil || string(s.Milestones) != "abc" || s.MilestonesMtime != 1700000000 {
		t.Fatalf("%v %q %d", err, s.Milestones, s.MilestonesMtime)
	}
	if s, err = parseSnapshot([]byte("@@SNAP1\n@@CARD\n\n@@END\n")); err != nil || s.Milestones != nil {
		t.Errorf("sans fichier : %v %v", err, s.Milestones)
	}
}

func TestBuildMsList446OuvertsCouleursUniteEnCours(t *testing.T) {
	d := devRaw446()
	d.Milestones = append(d.Milestones, RawMsMilestone{Title: "v7.0.0", State: "closed"})
	d.LabelColors = map[string]string{"EN COURS": "0E8A16", "x": "zz"}
	d = func() RawMsData {
		b, _ := json.Marshal(d)
		r, err := ParseMsRaw(b, "o", "r")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}()
	st := MsStateFromRaw(d)
	if len(st.List) != 1 {
		t.Errorf("milestones fermés dans la liste : %d", len(st.List))
	}
	if st.Colors["EN COURS"] != "0e8a16" || len(st.Colors) != 1 {
		t.Errorf("couleurs = %v", st.Colors)
	}
	// LOT-1 a un sous-lot LOT-1.1 « à valider » (non livré) : c'est l'unité en cours
	if l := st.List[0].Lots[0]; l.Current || !l.Subs[0].Current {
		t.Errorf("unité en cours : lot=%v sous-lot=%v", l.Current, l.Subs[0].Current)
	}
}

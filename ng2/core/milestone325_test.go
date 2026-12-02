package core

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

// v7.1.1 LOT-3 (#325) — « milestone en cours » : règle STRICTE du panneau milestone du template (v0.7.1, « sans repli »), carte Milestone et badge « ⚑ », admin et utilisateur (même `milestoneState`).
// Contrat : user-backends.md §8 [CHANGED #325]. en cours = milestone ouvert portant une due_on, le plus ancien daté ; à publier = ce milestone daté quand toutes ses issues sont fermées ;
// sans AUCUNE due_on : jamais « en cours » ni « à publier », quels que soient les labels de phase. Phases = les 10 du panneau.

var panelPhases325 = []string{"PLANNING", "PLAN A VALIDER", "PRET", "EN COURS", "EN REVIEW", "EN QA", "LOT A VALIDER", "VALIDE", "A PUBLIER", "DONE"}

func ms325(title string, o, c int, due string) rawMilestone {
	return rawMilestone{Title: title, State: "open", Open: o, Closed: c, DueOn: due}
}

func iss325(ms string, labels ...string) rawIssue {
	var i rawIssue
	if ms != "" {
		i.Milestone = &struct {
			Title string `json:"title"`
		}{ms}
	}
	for _, l := range labels {
		i.Labels = append(i.Labels, struct {
			Name string `json:"name"`
		}{l})
	}
	return i
}

// sans aucune due_on : « aucun milestone en cours » même avec des issues PRET (cas v7.1.1 / BuzzMaster) ; la liste des milestones en attente est rendue.
func TestNoDueOnNeverWorkingEvenWithPhases325(t *testing.T) {
	for _, phase := range panelPhases325 {
		st := milestoneState([]rawMilestone{ms325("v7.1.1", 5, 3, ""), ms325("v7.2.0", 2, 0, "")},
			[]rawIssue{iss325("v7.1.1", phase), iss325("v7.1.1", "PRET"), iss325("v7.2.0", "EN COURS")})
		if st.Kind != MsIdle || st.Title != "" {
			t.Errorf("phase %s sans due_on : %+v (MsIdle attendu)", phase, st)
		}
		if len(st.Pending) != 2 {
			t.Errorf("phase %s : %d milestones en attente (2 attendus)", phase, len(st.Pending))
		}
	}
}

// sans due_on, jamais « à publier » (toutes issues fermées).
func TestNoDueOnNeverReleasing325(t *testing.T) {
	st := milestoneState([]rawMilestone{ms325("v1.1.0", 0, 4, ""), ms325("v1.2.0", 3, 0, "")}, []rawIssue{iss325("v1.2.0", "A PUBLIER"), iss325("v1.1.0", "DONE")})
	if st.Kind == MsReleasing || st.Kind == MsWorking {
		t.Errorf("sans due_on : %+v (ni en cours ni à publier)", st)
	}
}

// milestone daté : en cours, même sans aucune issue labellisée ; le plus ancien daté ; un daté passe devant un non daté.
func TestDatedMilestoneIsWorking325(t *testing.T) {
	st := milestoneState([]rawMilestone{ms325("v1.1.0", 2, 0, ""), ms325("v1.3.0", 3, 1, "2026-12-20T00:00:00Z"), ms325("v1.2.0", 3, 1, "2026-12-10T00:00:00Z")}, nil)
	if st.Kind != MsWorking || st.Title != "v1.2.0" {
		t.Errorf("le plus ancien daté en cours attendu : %+v", st)
	}
}

// à publier : le milestone daté dont toutes les issues sont fermées ; un daté fermé passe devant les suivants quels que soient leurs labels.
func TestDatedAllClosedIsReleasing325(t *testing.T) {
	st := milestoneState([]rawMilestone{ms325("v1.1.0", 0, 4, "2026-12-01T00:00:00Z"), ms325("v1.2.0", 3, 0, "2026-12-15T00:00:00Z")}, []rawIssue{iss325("v1.2.0", "EN COURS")})
	if st.Kind != MsReleasing || st.Title != "v1.1.0" {
		t.Errorf("à publier attendu (v1.1.0) : %+v", st)
	}
	// milestone daté sans issue (0/0) : en cours, pas « à publier » (isDone exige des issues fermées)
	if st := milestoneState([]rawMilestone{ms325("v9.0.0", 0, 0, "2026-12-01T00:00:00Z")}, nil); st.Kind == MsReleasing {
		t.Errorf("0 issue : %+v ne peut pas être à publier", st)
	}
}

// les 10 phases du panneau, dans l'ordre du panneau, comptées sur le milestone en cours ; une issue sans phase = « SANS PHASE » ; BLOQUE compté à part.
func TestPanelPhasesAllTen325(t *testing.T) {
	if !reflect.DeepEqual(msPhases, panelPhases325) {
		t.Fatalf("msPhases = %v\nattendu (panneau) %v", msPhases, panelPhases325)
	}
	var issues []rawIssue
	for _, p := range panelPhases325 {
		issues = append(issues, iss325("v7.1.1", p))
	}
	issues = append(issues, iss325("v7.1.1", "bug"), iss325("v7.1.1", "EN QA", "BLOQUE"), iss325("v7.0.0", "PRET"))
	st := milestoneState([]rawMilestone{ms325("v7.1.1", 12, 0, "2026-12-01T00:00:00Z")}, issues)
	if st.Kind != MsWorking {
		t.Fatalf("%+v", st)
	}
	var got []string
	total := 0
	for _, p := range st.Phases {
		got = append(got, p.Name)
		total += p.N
	}
	want := append(append([]string{}, panelPhases325...), msNoPhase)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("phases = %v\nattendu %v", got, want)
	}
	if total != 12 || st.Blocked != 1 {
		t.Errorf("total %d (12 attendu : l'issue d'un autre milestone est exclue), bloquées %d (1)", total, st.Blocked)
	}
	for _, p := range st.Phases {
		if p.Name == "EN QA" && p.N != 2 {
			t.Errorf("EN QA = %d (2 : une avec BLOQUE)", p.N)
		}
	}
}

// la carte et le badge lisent le même état : sans due_on le texte de la carte ne dit pas « en cours ».
func TestCardTextNoWorkingWithoutDueOn325(t *testing.T) {
	st := milestoneState([]rawMilestone{ms325("v7.1.1", 5, 3, "")}, []rawIssue{iss325("v7.1.1", "PRET")})
	l := strings.ToLower(strings.Join(MsLines(st, 60), "\n"))
	if strings.Contains(l, "en cours") && !strings.Contains(l, "aucun") {
		t.Errorf("la carte annonce un milestone en cours sans due_on :\n%s", l)
	}
	if !strings.Contains(l, "v7.1.1") {
		t.Errorf("le milestone en attente n'est pas listé :\n%s", l)
	}
}

// commentaire de tête de milestone.go à jour (règle stricte, plus de « repli par label ») — #325 tâche 8.
func TestMilestoneCommentDescribesStrictRule325(t *testing.T) {
	raw, err := os.ReadFile("milestone.go")
	if err != nil {
		t.Fatal(err)
	}
	b := string(raw)
	if strings.Contains(strings.ToLower(b), "repli par label") || strings.Contains(strings.ToLower(b), "repli sur les labels") {
		t.Error("commentaire périmé : « repli par label » (règle stricte depuis #325)")
	}
}

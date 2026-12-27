package desktop

import (
	"fmt"
	"strings"
	"testing"
)

// #451 (LOT-5, v8.4.0) — projectSettings / projectApply (model, effort, inherit, effective), cards.teamHead.launch,
// teamHead.modelEfforts, teamAgentSet teamleader (masked, note). Écrit depuis contracts/desktop-dispatch.md
// « v8.4.0 — modèle et effort de Claude par défaut » et « … teamAgentSet sur le teamleader — champ masked ».

func eff451(t *testing.T, res map[string]any) map[string]any {
	t.Helper()
	e, _ := res["effective"].(map[string]any)
	if e == nil {
		t.Fatalf("projectSettings sans `effective` : %v", res)
	}
	return e
}

func TestProjectSettingsApplyModelEffort451(t *testing.T) {
	a, _, proj := fix250(t)
	id := idOf250(proj)
	get := func() map[string]any { return native250(t, a, "projectSettings", map[string]any{"path": id}) }
	// état initial : hérite, rien d'effectif
	r := get()
	if r["model"] != "inherit" || r["effort"] != "inherit" {
		t.Fatalf("initial : model=%v effort=%v, attendu inherit", r["model"], r["effort"])
	}
	// écriture : valeur de la liste fermée
	if res := native250(t, a, "projectApply", map[string]any{"path": id, "model": "sonnet", "effort": "high"}); res["ok"] != true {
		t.Fatalf("projectApply : %v", res)
	}
	r = get()
	e := eff451(t, r)
	if r["model"] != "sonnet" || r["effort"] != "high" || e["model"] != "sonnet" || e["modelSrc"] != "project" || e["effort"] != "high" || e["effortSrc"] != "project" {
		t.Errorf("après écriture : %v", r)
	}
	// absent = inchangé ; inherit retire une seule des deux entrées
	if res := native250(t, a, "projectApply", map[string]any{"path": id, "effort": "inherit"}); res["ok"] != true {
		t.Fatalf("inherit : %v", res)
	}
	r = get()
	if r["model"] != "sonnet" || r["effort"] != "inherit" {
		t.Errorf("inherit effort seul : model=%v effort=%v", r["model"], r["effort"])
	}
	if e := eff451(t, r); e["effortSrc"] != "none" && e["effortSrc"] != "account" && e["effortSrc"] != "settings" {
		t.Errorf("effort sans surcharge : source %v", e["effortSrc"])
	}
	// valeurs hors liste : refus nommé AVANT toute écriture
	for _, bad := range []string{"opus; id", "OPUS", "opus --effort max", "$(id)", "inconnu", "-- x", "opus\nid"} {
		for _, k := range []string{"model", "effort"} {
			before := get()
			res := native250(t, a, "projectApply", map[string]any{"path": id, k: bad})
			if res["ok"] != false || fmt.Sprint(res["msg"]) == "" {
				t.Errorf("%s=%q accepté : %v", k, bad, res)
			}
			if after := get(); fmt.Sprint(after) != fmt.Sprint(before) {
				t.Errorf("%s=%q : écriture malgré le refus", k, bad)
			}
		}
	}
	// retour complet à l'héritage
	native250(t, a, "projectApply", map[string]any{"path": id, "model": "inherit"})
	if r := get(); r["model"] != "inherit" {
		t.Errorf("model inherit : %v", r["model"])
	}
}

// teamAgentSet teamleader : sans source prioritaire, masked vide ; avec une surcharge du projet, masked.model = project et
// la note le dit ; les autres agents n'ont pas de champ masked.
func TestTeamAgentSetTeamleaderMasked451(t *testing.T) {
	a, _, proj := fix250(t)
	id := idOf250(proj)
	res := native250(t, a, "teamAgentSet", set250(proj, "teamleader", "model", "opus"))
	if res["ok"] != true {
		t.Fatalf("teamAgentSet : %v", res)
	}
	if m, _ := res["masked"].(map[string]any); m != nil && (m["model"] != "" || m["effort"] != "") {
		t.Errorf("sans source prioritaire, masked = %v", m)
	}
	if res := native250(t, a, "projectApply", map[string]any{"path": id, "model": "sonnet"}); res["ok"] != true {
		t.Fatalf("projectApply : %v", res)
	}
	res = native250(t, a, "teamAgentSet", set250(proj, "teamleader", "model", "haiku"))
	m, _ := res["masked"].(map[string]any)
	if res["ok"] != true || m == nil || m["model"] != "project" {
		t.Fatalf("surcharge du projet : %v, attendu masked.model = project", res)
	}
	if n, _ := res["note"].(string); !strings.Contains(n, "masqué par : surcharge du projet") {
		t.Errorf("note : %q", n)
	}
	if _, has := native250(t, a, "teamAgentSet", set250(proj, "dev-backend", "model", "haiku"))["masked"]; has {
		t.Error("masked présent pour un teammate")
	}
}

// cards.teamHead.launch (valeur effective + source) et teamHead.modelEfforts complet pour un projet du poste ouvert.
func TestCardsTeamHeadLaunch451(t *testing.T) {
	a, _, proj := fix250(t)
	id := idOf250(proj)
	native250(t, a, "projectApply", map[string]any{"path": id, "model": "sonnet", "effort": "high"})
	th, _ := native250(t, a, "cardsFor", map[string]any{"path": id})["teamHead"].(map[string]any)
	l, _ := th["launch"].(map[string]any)
	if l["model"] != "sonnet" || l["modelSrc"] != "project" || l["effort"] != "high" || l["effortSrc"] != "project" {
		t.Errorf("teamHead.launch = %v, attendu la surcharge du projet (même calcul que projectSettings.effective)", l)
	}
	if me, _ := th["modelEfforts"].(map[string]any); len(me) < 5 || me["*"] == nil {
		t.Errorf("teamHead.modelEfforts = %v, attendu la table complète avec « * »", me)
	}
}

// projectApply « default » : écrit, relu par projectSettings (model = default), refus inchangé pour une valeur inconnue ;
// l'effectif n'ajoute aucune source `account`.
func TestProjectApplyDefault451(t *testing.T) {
	a, _, proj := fix250(t)
	id := idOf250(proj)
	if res := native250(t, a, "projectApply", map[string]any{"path": id, "model": "default", "effort": "default"}); res["ok"] != true {
		t.Fatalf("projectApply default : %v", res)
	}
	r := native250(t, a, "projectSettings", map[string]any{"path": id})
	if r["model"] != "default" || r["effort"] != "default" {
		t.Errorf("projectSettings : model=%v effort=%v, attendu default", r["model"], r["effort"])
	}
	if e := eff451(t, r); e["modelSrc"] == "account" || e["effortSrc"] == "account" {
		t.Errorf("effectif : %v, le compte ne doit pas s'appliquer", e)
	}
	if res := native250(t, a, "projectApply", map[string]any{"path": id, "model": "defaut"}); res["ok"] != false {
		t.Errorf("valeur inconnue acceptée : %v", res)
	}
	native250(t, a, "projectApply", map[string]any{"path": id, "model": "inherit", "effort": "inherit"})
	if r := native250(t, a, "projectSettings", map[string]any{"path": id}); r["model"] != "inherit" || r["effort"] != "inherit" {
		t.Errorf("retour inherit : %v %v", r["model"], r["effort"])
	}
}

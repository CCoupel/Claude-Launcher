package main

import (
	"strconv"
	"testing"
)

// #246 (v8.1.0, test-writer) — users.maxRunningProjects (contracts/helm-values.md v8.1.0) : entier 1–1000, défaut 5, pose
// CL_USERS_MAX_RUNNING_PROJECTS, variable réservée à extraEnv. Réutilise u257Vals / u257Env (chart_users_test.go).

func TestChartLimits246Defaut(t *testing.T) {
	needHelm(t)
	if got, ok := u257Env(t, u257Vals(), "MAX", "RUNNING", "PROJECTS"); !ok || got != "5" {
		t.Errorf("users.maxRunningProjects par défaut : %q (présent=%v), 5 attendu", got, ok)
	}
}

func TestChartLimits246ValeursEtBornes(t *testing.T) {
	needHelm(t)
	for _, n := range []int{1, 8, 1000} {
		v := u257Vals()
		sub(v, "users")["maxRunningProjects"] = n
		if got, ok := u257Env(t, v, "MAX", "RUNNING", "PROJECTS"); !ok || got != strconv.Itoa(n) {
			t.Errorf("maxRunningProjects=%d : rendu %q", n, got)
		}
	}
	for name, val := range map[string]any{"0": 0, "1001": 1001, "négatif": -1, "texte": "beaucoup", "décimal": 2.5} {
		v := u257Vals()
		sub(v, "users")["maxRunningProjects"] = val
		if _, _, err := render(t, v); err == nil {
			t.Errorf("maxRunningProjects %s accepté", name)
		}
	}
}

// Les deux limites sont indépendantes ; extraEnv ne peut pas poser la variable.
func TestChartLimits246IndependantesEtReservee(t *testing.T) {
	needHelm(t)
	v := u257Vals()
	sub(v, "users")["maxProjects"], sub(v, "users")["maxRunningProjects"] = 12, 3
	e := env(t, must(t, v))
	if e["CL_USERS_MAX_PROJECTS"] != "12" || e["CL_USERS_MAX_RUNNING_PROJECTS"] != "3" {
		t.Errorf("CL_USERS_MAX_PROJECTS=%q CL_USERS_MAX_RUNNING_PROJECTS=%q", e["CL_USERS_MAX_PROJECTS"], e["CL_USERS_MAX_RUNNING_PROJECTS"])
	}
	w := t172Values()
	w["extraEnv"] = []any{m{"name": "CL_USERS_MAX_RUNNING_PROJECTS", "value": "99"}}
	t172Refused(t, w, "CL_USERS_MAX_RUNNING_PROJECTS")
}

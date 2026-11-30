package main

import "testing"

// #285 (audit sécurité cycle 3, M1) : users.maxPools et users.maxPoolHosts — 5 et 10 par défaut, réglables, bornés par le schéma ; variables réservées.
func TestChartPlafondsDePools285(t *testing.T) {
	needHelm(t)
	e := t172Env(t172Container(t, must(t, t172Values()), "launcher"))
	if e["CL_USERS_MAX_POOLS"] != "5" || e["CL_USERS_MAX_POOL_HOSTS"] != "10" {
		t.Errorf("défauts : %q %q", e["CL_USERS_MAX_POOLS"], e["CL_USERS_MAX_POOL_HOSTS"])
	}
	v := t172Values()
	v["users"] = m{"maxPools": 3, "maxPoolHosts": 20}
	e = t172Env(t172Container(t, must(t, v), "launcher"))
	if e["CL_USERS_MAX_POOLS"] != "3" || e["CL_USERS_MAX_POOL_HOSTS"] != "20" {
		t.Errorf("valeurs réglées : %q %q", e["CL_USERS_MAX_POOLS"], e["CL_USERS_MAX_POOL_HOSTS"])
	}
	for _, bad := range []m{{"maxPools": 0}, {"maxPools": 51}, {"maxPoolHosts": 0}, {"maxPoolHosts": 101}, {"maxPools": "cinq"}} {
		v := t172Values()
		v["users"] = bad
		if _, _, err := render(t, v); err == nil {
			t.Errorf("%v accepté par le schéma", bad)
		}
	}
}

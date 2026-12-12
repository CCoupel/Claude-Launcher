package main

import (
	"strings"
	"testing"
)

// #246 / #261 (v8.1.0, test-writer) — auth.registration (contracts/helm-values.md v8.1.0, accounts.md §4) :
// inscription fermée (défaut) = filtre du proxy comme en 8.0 ; ouverte = --github-user omis, CL_AUTH_REGISTRATION=1.

func t261Reg(v m, enabled bool, maxPending any) m {
	r := m{"enabled": enabled}
	if maxPending != nil {
		r["maxPending"] = maxPending
	}
	sub(v, "auth")["registration"] = r
	return v
}

// Fermée (défaut) : --github-user = admins ∪ users sur les deux proxys, aucune variable d'inscription.
func TestChartRegistration261ClosedByDefault(t *testing.T) {
	needHelm(t)
	for name, v := range map[string]m{"défaut": t254Values(), "false explicite": t261Reg(t254Values(), false, nil)} {
		t.Run(name, func(t *testing.T) {
			o := must(t, v)
			for _, px := range []string{"auth-proxy", "auth-proxy-ext"} {
				if got := t172ArgPrefix(t172Args(t172Container(t, o, px)), "--github-user="); got != "--github-user="+t172Admin {
					t.Errorf("%s : %q, attendu --github-user=%s", px, got, t172Admin)
				}
			}
			e := t172Env(t172Container(t, o, "launcher"))
			for _, k := range []string{"CL_AUTH_REGISTRATION", "CL_AUTH_MAX_PENDING"} {
				if _, has := e[k]; has {
					t.Errorf("%s posée inscription fermée", k)
				}
			}
			if n := t172Notes(t, v); strings.Contains(n, "inscription ouverte") {
				t.Error("avertissement d'inscription ouverte dans NOTES.txt alors qu'elle est fermée")
			}
		})
	}
}

// Ouverte : --github-user omis des DEUX proxys, CL_AUTH_REGISTRATION=1, plafond par défaut 20, avertissement dans NOTES.txt.
func TestChartRegistration261Open(t *testing.T) {
	needHelm(t)
	v := t261Reg(t254Values(), true, nil)
	o := must(t, v)
	for _, px := range []string{"auth-proxy", "auth-proxy-ext"} {
		c := t172Container(t, o, px)
		if c == nil {
			t.Fatalf("%s absent", px)
		}
		if a := t172ArgPrefix(t172Args(c), "--github-user="); a != "" {
			t.Errorf("%s : --github-user présent (%s) inscription ouverte", px, a)
		}
		if !t172HasArg(t172Args(c), "--provider=github") {
			t.Errorf("%s : l'authentification GitHub doit rester active", px)
		}
	}
	e := t172Env(t172Container(t, o, "launcher"))
	if e["CL_AUTH_REGISTRATION"] != "1" || e["CL_AUTH_MAX_PENDING"] != "20" {
		t.Errorf("CL_AUTH_REGISTRATION=%q CL_AUTH_MAX_PENDING=%q, attendu 1 / 20", e["CL_AUTH_REGISTRATION"], e["CL_AUTH_MAX_PENDING"])
	}
	// les listes Helm restent transmises au launcher (prioritaires, accounts.md §3)
	if e["CL_AUTH_ADMINS"] != t172Admin {
		t.Errorf("CL_AUTH_ADMINS = %q, attendu %s", e["CL_AUTH_ADMINS"], t172Admin)
	}
	if n := t172Notes(t, v); !strings.Contains(n, "inscription ouverte") || !strings.Contains(n, "Any account") {
		t.Errorf("NOTES.txt sans l'avertissement (inscription ouverte, Any account) : %.300s", n)
	}
}

func TestChartRegistration261MaxPending(t *testing.T) {
	needHelm(t)
	e := t172Env(t172Container(t, must(t, t261Reg(t172Values(), true, 7)), "launcher"))
	if e["CL_AUTH_MAX_PENDING"] != "7" {
		t.Errorf("CL_AUTH_MAX_PENDING = %q, attendu 7", e["CL_AUTH_MAX_PENDING"])
	}
	for _, ok := range []int{1, 1000} {
		if _, out, err := render(t, t261Reg(t172Values(), true, ok)); err != nil {
			t.Errorf("maxPending %d refusé : %.200s", ok, out)
		}
	}
	for _, bad := range []any{0, 1001, -1, "x", 1.5} {
		if _, _, err := render(t, t261Reg(t172Values(), true, bad)); err == nil {
			t.Errorf("maxPending %v accepté", bad)
		}
	}
}

// Refus : inscription ouverte sans authentification GitHub (ni auth.enabled, ni auth.github.enabled).
func TestChartRegistration261RefusedWithoutGithubAuth(t *testing.T) {
	needHelm(t)
	v := t261Reg(t172Values(), true, nil)
	sub(v, "auth", "github")["enabled"] = false
	delete(sub(v, "auth"), "existingSecret")
	delete(sub(v, "auth"), "admins")
	t.Run("github coupé", func(t *testing.T) {
		t172Refused(t, t172WithLocal(v), "auth.registration.enabled", "auth.github.enabled")
	})

	w := baseValues()
	w["auth"] = m{"enabled": false, "registration": m{"enabled": true}}
	t.Run("auth coupée", func(t *testing.T) { t172Refused(t, w, "auth.registration.enabled") })
}

func t172WithLocal(v m) m {
	sub(v, "auth")["localAdmin"] = m{"enabled": true}
	return v
}

// Variables réservées : extraEnv ne peut pas les poser (contracts/launcher-env.md v8.1.0).
func TestChartRegistration261ReservedEnv(t *testing.T) {
	needHelm(t)
	for _, name := range []string{"CL_AUTH_REGISTRATION", "CL_AUTH_MAX_PENDING"} {
		v := t172Values()
		v["extraEnv"] = []any{m{"name": name, "value": "1"}}
		t.Run(name, func(t *testing.T) { t172Refused(t, v, name) })
	}
}

// Schéma : clé inconnue sous auth.registration refusée ; enabled non booléen refusé.
func TestChartRegistration261Schema(t *testing.T) {
	needHelm(t)
	v := t172Values()
	sub(v, "auth")["registration"] = m{"enabled": true, "inconnue": 1}
	if _, _, err := render(t, v); err == nil {
		t.Error("clé inconnue sous auth.registration acceptée")
	}
	v = t172Values()
	sub(v, "auth")["registration"] = m{"enabled": "oui"}
	if _, _, err := render(t, v); err == nil {
		t.Error("enabled « oui » accepté")
	}
}

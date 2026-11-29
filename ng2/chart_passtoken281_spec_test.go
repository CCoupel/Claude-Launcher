package main

import (
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// LOT-3.3 (#281) J5 — `auth.passAccessToken` (contracts/helm-values.md) : défaut false ; true → `--pass-access-token=true` sur LES DEUX
// oauth2-proxy (interne et externe) et `CL_AUTH_PASS_ACCESS_TOKEN=1` dans le conteneur launcher ; schéma booléen ; NOTES.txt prévient
// (GitHub App, 8 h) ; QUALIF à true. Écrits avant le code : ROUGE attendu pour la valeur true tant que J5 n'est pas livré.

func t281Values(pass any) m {
	v := t172Ext()
	if pass != nil {
		sub(v, "auth")["passAccessToken"] = pass
	}
	return v
}

func t281Check(t *testing.T, v m, want bool) {
	t.Helper()
	o := must(t, v)
	flag := "--pass-access-token=false"
	env := ""
	if want {
		flag, env = "--pass-access-token=true", "1"
	}
	for _, name := range []string{"auth-proxy", "auth-proxy-ext"} {
		c := t172Container(t, o, name)
		if c == nil {
			t.Fatalf("conteneur %s absent", name)
		}
		args := t172Args(c)
		if got := t172ArgPrefix(args, "--pass-access-token="); got != flag {
			t.Errorf("%s : %q, attendu %q", name, got, flag)
		}
		if n := strings.Count(strings.Join(args, "\n"), "--pass-access-token"); n != 1 {
			t.Errorf("%s : --pass-access-token présent %d fois, attendu 1", name, n)
		}
	}
	got, has := t172Env(t172Container(t, o, "launcher"))["CL_AUTH_PASS_ACCESS_TOKEN"]
	if want && got != env {
		t.Errorf("CL_AUTH_PASS_ACCESS_TOKEN = %q, attendu %q", got, env)
	}
	if !want && has {
		t.Errorf("CL_AUTH_PASS_ACCESS_TOKEN posé (%q) alors que passAccessToken est false", got)
	}
}

func TestChartPass281DefaultFalse(t *testing.T) {
	needHelm(t)
	t281Check(t, t281Values(nil), false)
	t281Check(t, t281Values(false), false)
}

func TestChartPass281TrueBothProxiesAndEnv(t *testing.T) {
	needHelm(t)
	t281Check(t, t281Values(true), true)
}

// Sans accès externe : un seul sidecar, même règle.
func TestChartPass281TrueInternalOnly(t *testing.T) {
	needHelm(t)
	v := t172Values()
	sub(v, "auth")["passAccessToken"] = true
	o := must(t, v)
	if got := t172ArgPrefix(t172Args(t172Container(t, o, "auth-proxy")), "--pass-access-token="); got != "--pass-access-token=true" {
		t.Errorf("auth-proxy : %q", got)
	}
	if t172Env(t172Container(t, o, "launcher"))["CL_AUTH_PASS_ACCESS_TOKEN"] != "1" {
		t.Error("CL_AUTH_PASS_ACCESS_TOKEN absent")
	}
}

// Valeur non booléenne refusée au rendu (schéma), nommant la clé.
func TestChartPass281NonBooleanRefused(t *testing.T) {
	needHelm(t)
	for name, val := range map[string]any{"chaîne": "true", "oui": "yes", "entier": 1} {
		t.Run(name, func(t *testing.T) { t172Refused(t, t281Values(val), "passAccessToken") })
	}
}

// (Secret exclu : secrets générés au hasard à chaque rendu.) Le sidecar est le seul à porter l'option : jamais dans un ConfigMap, Secret ni autre conteneur ; rien d'autre ne change entre false et true.
func TestChartPass281OnlyProxyArgsAndEnvDiffer(t *testing.T) {
	needHelm(t)
	a, b := must(t, t281Values(false)), must(t, t281Values(true))
	for _, kind := range []string{"ConfigMap", "Service", "Ingress", "Middleware"} {
		x, _ := yaml.Marshal(a[kind])
		y, _ := yaml.Marshal(b[kind])
		if string(x) != string(y) {
			t.Errorf("%s diffère entre passAccessToken false et true", kind)
		}
	}
	if t172Env(t172Container(t, a, "auth-proxy"))["CL_AUTH_PASS_ACCESS_TOKEN"] != "" || t172Env(t172Container(t, b, "auth-proxy"))["CL_AUTH_PASS_ACCESS_TOKEN"] != "" {
		t.Error("CL_AUTH_PASS_ACCESS_TOKEN posé sur un sidecar : réservé au conteneur launcher")
	}
}

// NOTES.txt : avertissement GitHub App + 8 h quand true ; rien quand false.
func TestChartPass281Notes(t *testing.T) {
	needHelm(t)
	on := t172Notes(t, t281Values(true))
	for _, w := range []string{"GitHub App", "8 h"} {
		if !strings.Contains(on, w) {
			t.Errorf("NOTES.txt (true) ne mentionne pas « %s »", w)
		}
	}
	if off := t172Notes(t, t281Values(false)); strings.Contains(off, "passAccessToken") || strings.Contains(off, "jeton de la connexion") {
		t.Error("NOTES.txt (false) parle du jeton de la connexion")
	}
}

// values.yaml : défaut false documenté ; values-qualif.yaml : true (le vrai sidecar est testé en QUALIF).
func TestChartPass281ValuesFiles(t *testing.T) {
	read := func(p string) m {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var v m
		if err := yaml.Unmarshal(b, &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	def := read("../deploy/helm/claude-launcher/values.yaml")
	if p, ok := get(def, "auth", "passAccessToken").(bool); !ok || p {
		t.Errorf("values.yaml auth.passAccessToken = %v, attendu false déclaré", get(def, "auth", "passAccessToken"))
	}
	if q, ok := get(read("../deploy/helm/values-qualif.yaml"), "auth", "passAccessToken").(bool); !ok || !q {
		t.Errorf("values-qualif.yaml auth.passAccessToken = %v, attendu true", get(read("../deploy/helm/values-qualif.yaml"), "auth", "passAccessToken"))
	}
}

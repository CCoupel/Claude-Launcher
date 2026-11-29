package main

import "testing"

// #281 (v7.1.0) : auth.passAccessToken — --pass-access-token sur les DEUX oauth2-proxy et CL_AUTH_PASS_ACCESS_TOKEN=1 dans le launcher ; faux par défaut.
func TestChartPassAccessToken281(t *testing.T) {
	needHelm(t)
	for _, on := range []bool{false, true} {
		v := t254Values()
		if on {
			sub(v, "auth")["passAccessToken"] = true
		}
		o := must(t, v)
		want := "--pass-access-token=false"
		if on {
			want = "--pass-access-token=true"
		}
		for _, name := range []string{"auth-proxy", "auth-proxy-ext"} {
			px := t172Container(t, o, name)
			if px == nil {
				t.Fatalf("%s absent", name)
			}
			args := t172Args(px)
			if !t172HasArg(args, want) {
				t.Errorf("passAccessToken=%v : %s sans %s (%v)", on, name, want, args)
			}
			if t172HasArg(args, "--pass-access-token=true") != on {
				t.Errorf("passAccessToken=%v : %s a l'autre valeur", on, name)
			}
		}
		e := t172Env(t172Container(t, o, "launcher"))
		if got, has := e["CL_AUTH_PASS_ACCESS_TOKEN"]; has != on || (on && got != "1") {
			t.Errorf("passAccessToken=%v : CL_AUTH_PASS_ACCESS_TOKEN = %q (présent : %v)", on, got, has)
		}
	}
}

// Valeur non booléenne refusée par le schéma ; la variable est réservée (jamais posée par extraEnv).
func TestChartPassAccessTokenRefus281(t *testing.T) {
	needHelm(t)
	v := t172Values()
	sub(v, "auth")["passAccessToken"] = "oui"
	if _, _, err := render(t, v); err == nil {
		t.Error("passAccessToken « oui » accepté")
	}
}

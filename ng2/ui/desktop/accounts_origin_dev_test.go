package desktop

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"claude-launcher-ng2/core"
)

// GATE LOT 1, retour 1 : « origine refusée » sur POST /access-request derrière oauth2-proxy sous /claude-qualif. Cause : la page porte
// Referrer-Policy: no-referrer, donc le navigateur envoie « Origin: null » pour le POST du formulaire (navigation) ; seuls les fetch()
// (mode cors) portent l'origine réelle. En-têtes ci-dessous = ceux de Chrome derrière coupel.net.
func TestAccessRequestFormPostUnderSubpath(t *testing.T) {
	sandbox(t, "", "alpha")
	t.Setenv("CL_AUTH_REGISTRATION", "1")
	t.Cleanup(core.SetRegistryStatEveryForTest(0))
	a := newApp(t, (&recorder{}).emit)
	pub, err := core.ParsePublicURL("https://coupel.net/claude-qualif")
	if err != nil {
		t.Fatal(err)
	}
	auth, _ := core.ParseAuthConf("", "", "launcher-qualif.local")
	reg := core.NewAccountRegistry(auth)
	w := &webBridge{app: a, subs: map[chan []byte]bool{}, strictHost: true, access: core.AccessProxy, public: &pub, auth: auth, accounts: reg, audit: core.NewAudit(t.TempDir())}
	srv := httptest.NewServer(w.handler())
	defer srv.Close()
	do := func(method, path, body string, hdr map[string]string) (*http.Response, string) {
		r, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		r.Host = "coupel.net"
		r.Header.Set("X-Forwarded-User", "compte-b")
		r.Header.Set("X-Forwarded-Host", "coupel.net")
		r.Header.Set("X-Forwarded-Proto", "https")
		if method == "POST" {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, string(b)
	}
	const p = "/claude-qualif/access-request"
	resp, page := do("GET", p, "", map[string]string{"Sec-Fetch-Site": "none", "Sec-Fetch-Mode": "navigate"})
	if resp.StatusCode != 200 || !strings.Contains(page, `action="/claude-qualif/access-request"`) {
		t.Fatalf("page : %d %.300s", resp.StatusCode, page)
	}
	if resp.Header.Get("Referrer-Policy") != "same-origin" {
		t.Errorf("Referrer-Policy = %q, same-origin attendu sur la page (le formulaire doit envoyer son origine)", resp.Header.Get("Referrer-Policy"))
	}
	// jeton CSRF : cookie limité à la page (SameSite=Strict, HttpOnly) et champ caché identique
	var ck *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == accessCSRFCookie {
			ck = c
		}
	}
	m := regexp.MustCompile(`name="csrf" value="([0-9a-f]{64})"`).FindStringSubmatch(page)
	if ck == nil || m == nil || ck.Value != m[1] || !ck.HttpOnly || ck.SameSite != http.SameSiteStrictMode || ck.Path != p || !ck.Secure {
		t.Fatalf("jeton CSRF : cookie %+v, champ %v", ck, m)
	}
	form := "message=bonjour&csrf=" + m[1]
	withCookie := func(h map[string]string) map[string]string { h["Cookie"] = accessCSRFCookie + "=" + ck.Value; return h }
	for name, c := range map[string]struct {
		hdr  map[string]string
		form string
		want int
	}{
		// le cas de la QUALIF : Origin: null, AUCUN Sec-Fetch-Site (perdu par l'ingress ou le proxy) — le jeton suffit
		"Origin: null, sans Sec-Fetch-Site, jeton": {withCookie(map[string]string{"Origin": "null"}), form, 303},
		"Origin: null, same-origin, jeton":         {withCookie(map[string]string{"Origin": "null", "Sec-Fetch-Site": "same-origin"}), form, 303},
		"Origin réelle":                            {map[string]string{"Origin": "https://coupel.net", "Sec-Fetch-Site": "same-origin"}, "message=x", 303},
		"Origin: null sans jeton":                  {map[string]string{"Origin": "null", "Sec-Fetch-Site": "same-origin"}, "message=x", 403},
		"Origin: null, champ sans cookie":          {map[string]string{"Origin": "null"}, form, 403},
		"Origin: null, jeton différent":            {withCookie(map[string]string{"Origin": "null"}), "message=x&csrf=" + strings.Repeat("0", 64), 403},
		"Origin: null, cross-site, jeton":          {withCookie(map[string]string{"Origin": "null", "Sec-Fetch-Site": "cross-site"}), form, 403},
		"Origin d'un autre site":                   {map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "same-origin"}, "message=x", 403},
		"Origin: null, same-site (sous-domaine)":   {withCookie(map[string]string{"Origin": "null", "Sec-Fetch-Site": "same-site"}), form, 403},
	} {
		resp, _ := do("POST", p, c.form, c.hdr)
		if resp.StatusCode != c.want {
			t.Errorf("%s : %d, attendu %d", name, resp.StatusCode, c.want)
		}
	}
	// les autres POST du mode proxy (fetch /api/call, mode cors) portent l'origine réelle : non refusés pour l'origine
	resp, _ = do("POST", "/claude-qualif/api/call", `{"method":"init","args":{}}`, map[string]string{"Content-Type": "application/json", "Origin": "https://coupel.net", "Sec-Fetch-Site": "same-origin", "Sec-Fetch-Mode": "cors"})
	if resp.Header.Get("X-Launcher-Refusal") == "origin" {
		t.Errorf("POST /api/call refusé pour l'origine : %d", resp.StatusCode)
	}
}

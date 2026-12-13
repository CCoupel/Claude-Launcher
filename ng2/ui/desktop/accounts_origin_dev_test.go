package desktop

import (
	"io"
	"net/http"
	"net/http/httptest"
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
	form := "message=bonjour"
	for name, c := range map[string]struct {
		hdr  map[string]string
		want int
	}{
		"navigateur, Origin: null (no-referrer)": {map[string]string{"Origin": "null", "Sec-Fetch-Site": "same-origin", "Sec-Fetch-Mode": "navigate"}, 303},
		"navigateur, Origin réelle":              {map[string]string{"Origin": "https://coupel.net", "Sec-Fetch-Site": "same-origin"}, 303},
		"Origin: null sans Sec-Fetch-Site":       {map[string]string{"Origin": "null"}, 403},
		"Origin: null, cross-site":               {map[string]string{"Origin": "null", "Sec-Fetch-Site": "cross-site"}, 403},
		"Origin d'un autre site":                 {map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "same-origin"}, 403},
		"Origin: null, same-site (sous-domaine)": {map[string]string{"Origin": "null", "Sec-Fetch-Site": "same-site"}, 403},
	} {
		resp, _ := do("POST", p, form, c.hdr)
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

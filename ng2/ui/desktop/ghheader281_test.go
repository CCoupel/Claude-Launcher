package desktop

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// #281 : X-Forwarded-Access-Token n'est lu que si le drapeau du chart est posé, pour un rôle user (ni admin ni admin@local), en exactement une valeur valide.
func TestCaptureJetonDeConnexion281(t *testing.T) {
	sp := core.Identity{ID: "github-7"}
	user := core.Principal{Login: "alice", Role: core.RoleUser}
	cases := []struct {
		name  string
		flag  string
		id    core.Principal
		space core.Identity
		vals  []string
		want  string
	}{
		{"utilisateur", "1", user, sp, []string{"gho_OAUTHCANARY"}, "gho_OAUTHCANARY"},
		{"drapeau absent", "", user, sp, []string{"gho_OAUTHCANARY"}, ""},
		{"drapeau à 0", "0", user, sp, []string{"gho_OAUTHCANARY"}, ""},
		{"deux valeurs", "1", user, sp, []string{"gho_a", "gho_b"}, ""},
		{"forme invalide", "1", user, sp, []string{"gho a"}, ""},
		{"admin GitHub (v8 : même jeton de connexion que toute identité)", "1", core.Principal{Login: "root", Role: core.RoleAdmin}, core.Identity{ID: "github-7", Caps: core.AdminCaps}, []string{"gho_x"}, "gho_x"},
		{"admin@local : aucun jeton de connexion", "1", core.Principal{Login: core.LocalAdminLogin, Role: core.RoleAdmin}, core.AdminIdentity(), []string{"gho_x"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("CL_AUTH_PASS_ACCESS_TOKEN", c.flag)
			w := &webBridge{}
			r := httptest.NewRequest("GET", "/api/call", nil)
			w.captureAccessToken(r, c.id, c.space, c.vals)
			got := ""
			if u := w.spaces.m[c.space.ID]; u != nil {
				got = u.ghOAuth.Get()
			}
			if got != c.want {
				t.Errorf("jeton gardé %q, attendu %q", got, c.want)
			}
			if c.want == "" && len(w.spaces.m) > 0 {
				t.Error("instance créée sans jeton gardé")
			}
		})
	}
}

// Le jeton n'apparaît ni dans l'état exposé au navigateur ni dans une mise en forme de l'instance.
func TestEtatJetonSansValeur281(t *testing.T) {
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	t.Setenv("CL_AUTH_PASS_ACCESS_TOKEN", "1")
	u := &userSpace{sp: core.Identity{ID: "github-7"}}
	u.ghOAuth.Offer("gho_OAUTHCANARY", timeNow())
	st := u.githubStatus()
	b := strings.Join([]string{formatAny(st), formatAny(&u.ghOAuth)}, "|")
	if strings.Contains(b, "OAUTHCANARY") {
		t.Fatalf("jeton visible : %s", b)
	}
	oa := st["oauth"].(map[string]any)
	if oa["available"] != true || oa["present"] != true || oa["expired"] != false {
		t.Errorf("état oauth : %v", oa)
	}
}

func formatAny(v any) string { return fmt.Sprintf("%v %+v %#v", v, v, v) }
func timeNow() time.Time     { return time.Now() }

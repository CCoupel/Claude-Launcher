package desktop

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// v8.2.1 LOT-1 — tests de reproduction (RED avant le fix, verts après). Plan : .claude/workflow/plan-8.2.1.md.

// #400 : personalizeState reconnaît l'évènement « state » sous ses DEUX formes de sérialisation (json.Marshal d'une map trie les clés : « name » en tête ou en queue).
func TestV821PersonalizeStateDeuxFormes400(t *testing.T) {
	a := newApp(t, (&recorder{}).emit)
	for name, in := range map[string]string{
		"name en tête":  `{"name":"state","data":{"alerts":[]}}`,
		"name en queue": `{"data":{"alerts":[]},"name":"state"}`, // la forme réellement émise par emitTo / sendTo
	} {
		out := a.personalizeState([]byte(in), "acct-400")
		var ev struct {
			Data struct {
				Alerts []Alert `json:"alerts"`
			} `json:"data"`
		}
		if err := json.Unmarshal(out, &ev); err != nil {
			t.Fatalf("%s : %v", name, err)
		}
		found := false
		for _, al := range ev.Data.Alerts {
			found = found || al.Kind == "claude-absent"
		}
		if !found && !core.HubClaudeLogin() {
			t.Errorf("%s : le bandeau claude-absent n'est pas superposé (état inchangé : %s)", name, out)
		}
	}
}

// #416 : compagnon indisponible (rien ne dit que le jeton manque) → AUCUNE fausse note « claude sans jeton ».
func TestV821ClaudeForOpenSansCompagnonPasDeFausseAlerte416(t *testing.T) {
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	u := &userSpace{sp: core.Identity{ID: "github-8216"}}
	_, notes := u.claudeForOpen()
	for _, n := range notes {
		if strings.Contains(n, "claude sans jeton") {
			t.Fatalf("fausse alerte avec compagnon indisponible : %q", n)
		}
	}
}

// #418 : jeton de connexion reçu il y a 9 h, aucune preuve d'expiration → pas de note « expiré ».
func TestV821GithubForOpenJetonVieuxSansPreuve418(t *testing.T) {
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	u := &userSpace{sp: core.Identity{ID: "github-8218"}}
	if err := u.sp.SaveSettings(core.UserSettings{GithubToken: core.GithubTokenOAuth}); err != nil {
		t.Fatal(err)
	}
	u.ghOAuth.Offer("gho_OAUTHCANARY", time.Now().Add(-9*time.Hour))
	_, notes := u.githubForOpen()
	for _, n := range notes {
		if strings.Contains(n, "expiré") {
			t.Errorf("expiration déclarée sans preuve : %q", n)
		}
	}
	for _, al := range u.githubAlerts() {
		if al.Kind == "github-expire" {
			t.Errorf("bandeau d'expiration sans preuve : %+v", al)
		}
	}
}

// #418 : plateforme qui ne transmet pas le jeton → « non transmis par la plateforme » (et non « absent »).
func TestV821LibelleJetonNonTransmis418(t *testing.T) {
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	t.Setenv("CL_AUTH_PASS_ACCESS_TOKEN", "0")
	u := &userSpace{sp: core.Identity{ID: "github-8218"}}
	if err := u.sp.SaveSettings(core.UserSettings{GithubToken: core.GithubTokenOAuth}); err != nil {
		t.Fatal(err)
	}
	oa, _ := u.githubStatus()["oauth"].(map[string]any)
	if oa["available"] != false {
		t.Fatalf("available : %v", oa)
	}
	if r, _ := oa["reason"].(string); !strings.Contains(r, "non transmis") {
		t.Errorf("libellé attendu « non transmis par la plateforme » : %q", r)
	}
	_, notes := u.githubForOpen()
	for _, n := range notes {
		if strings.Contains(n, "absent") {
			t.Errorf("note « absent » alors que la plateforme ne transmet pas : %q", n)
		}
		if !strings.Contains(n, "non transmis") {
			t.Errorf("note attendue « non transmis par la plateforme » : %q", n)
		}
	}
}

// #417 : un abonné admin (identité ≠ poste) reçoit sur un flux les `state` de la coque PUIS ceux de son espace : même `tpl` (jamais l'alternance version / « — »).
func TestV821TplStableEntreLesDeuxFlux417(t *testing.T) {
	w := &webBridge{subs: map[chan []byte]bool{}}
	a := newApp(t, w.emit)
	w.app = a
	u := admin392(t, w, "github-8217")
	ch := sub392(w, "github-8217", true)
	ownState, _ := json.Marshal(map[string]any{"name": "state", "data": u.snapshotWith(u.rows())})
	for i := 0; i < 5; i++ {
		raw, _ := json.Marshal(map[string]any{"name": "state", "data": a.uiState()})
		w.sendTo("", raw)
		w.sendTo("github-8217", ownState)
	}
	seen := map[string]bool{}
	for {
		select {
		case b := <-ch:
			var e struct {
				Name string `json:"name"`
				Data struct {
					Tpl string `json:"tpl"`
				} `json:"data"`
			}
			if json.Unmarshal(b, &e) == nil && e.Name == "state" {
				seen[e.Data.Tpl] = true
			}
			continue
		default:
		}
		break
	}
	if len(seen) != 1 {
		t.Fatalf("`tpl` alterné entre les deux flux : %v", seen)
	}
}

// #416 (revue) : « inconnu » est mis en cache court — pas de nouvelle sonde à chaque ouverture ; au-delà du délai court, la sonde est refaite ; un état sûr garde 60 s.
func TestV821ClaudeLoginCacheInconnuCourt416(t *testing.T) {
	u := &userSpace{}
	u.credLogin = map[string]claudeLoginEntry{
		"b-frais":  {loginUnknown, time.Now().Add(-5 * time.Second)},
		"b-perime": {loginUnknown, time.Now().Add(-claudeLoginUnknownTTL - time.Second)},
		"b-sur":    {loginPresent, time.Now().Add(-claudeLoginUnknownTTL - time.Second)},
	}
	if st := u.claudeLogin("b-sur"); st != loginPresent {
		t.Errorf("état sûr gardé 60 s : %v", st)
	}
	u.claudeLogin("b-frais")
	if e := u.credLogin["b-frais"]; time.Since(e.at) < 4*time.Second {
		t.Error("inconnu frais : ne doit pas être resondé")
	}
	t.Setenv("CL_CONFIG_DIR", t.TempDir())
	u.sp = core.Identity{ID: "github-8216"}
	u.claudeLogin("b-perime") // sonde refaite (backend introuvable : inconnu) → horodatage renouvelé
	if e := u.credLogin["b-perime"]; time.Since(e.at) > 2*time.Second {
		t.Error("inconnu périmé : la sonde devait être refaite")
	}
}

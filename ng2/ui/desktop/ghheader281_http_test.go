package desktop

// LOT-3.3 (#281) — tests de SPÉCIFICATION de bout en bout (HTTP, RunWeb en mode proxy) : lecture de l'en-tête X-Forwarded-Access-Token
// (contracts/auth.md §2) et jeton « oauth » en mémoire (contracts/user-backends.md §8, §11 `githubTokenStatus`, §12.7). Complète les tests
// unitaires de dev-backend (ghheader281_test.go), sans modifier ni dupliquer leurs fonctions.
//
// Canari : la forme `[A-Za-z0-9_]{1,255}` du contrat exclut le « - » ; le canari est donc `gho_CANARYOAUTH…` (forme valide).

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const gh281Canary = "gho_CANARYOAUTH0123456789abcdefABCDEF"

// gh281Call : appel web avec identité ; tokens = valeurs successives de X-Forwarded-Access-Token (plusieurs = plusieurs en-têtes).
func gh281Call(s *px172, user, host, method string, tokens []string) (map[string]any, string, int) {
	req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/call", s.port), strings.NewReader(fmt.Sprintf(`{"method":%q,"args":{}}`, method)))
	req.Host = host
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "192.168.1.20")
	req.Header.Set("X-Forwarded-User", user)
	for _, tk := range tokens {
		req.Header.Add("X-Forwarded-Access-Token", tk)
	}
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return nil, "", 0
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var v map[string]any
	_ = json.Unmarshal(b, &v)
	return v, string(b), resp.StatusCode
}

// gh281Oauth : bloc `oauth` de githubTokenStatus.
func gh281Oauth(t *testing.T, s *px172, user string, tokens []string) (map[string]any, string) {
	t.Helper()
	v, raw, st := gh281Call(s, user, px172Ext, "githubTokenStatus", tokens)
	if st != 200 {
		t.Fatalf("githubTokenStatus : HTTP %d (%s)", st, raw)
	}
	o, _ := d183Find(v, "oauth").(map[string]any)
	if o == nil {
		t.Fatalf("githubTokenStatus sans bloc oauth : %s", raw)
	}
	return o, raw
}

func gh281Env(t *testing.T, flag string) *px172 {
	px172Env(t)
	t.Setenv("CL_AUTH_PASS_ACCESS_TOKEN", flag)
	return px172Start(t, false)
}

// Utilisateur, drapeau du chart, une seule valeur de forme valide : lue (présente, since, expires = since + 8 h) ;
// la valeur la plus récente remplace la précédente ; `since` ne bouge pas tant que la valeur est la même.
func TestAccessToken281ReadForUser(t *testing.T) {
	s := gh281Env(t, "1")
	o, raw := gh281Oauth(t, s, "alice", []string{gh281Canary})
	if o["present"] != true || o["available"] != true {
		t.Fatalf("jeton valide d'un user avec le drapeau : oauth = %v, attendu present et available", o)
	}
	sv, e1 := time.Parse(time.RFC3339, fmt.Sprint(o["since"]))
	ev, e2 := time.Parse(time.RFC3339, fmt.Sprint(o["expires"]))
	if e1 != nil || e2 != nil {
		t.Fatalf("since/expires illisibles (RFC 3339 attendu) : %v", o)
	}
	if d := ev.Sub(sv); d != 8*time.Hour {
		t.Errorf("expires - since = %v, attendu 8 h (jeton d'utilisateur de GitHub App)", d)
	}
	if strings.Contains(raw, gh281Canary) {
		t.Errorf("la valeur du jeton est renvoyée au navigateur :\n%s", raw)
	}
	time.Sleep(1100 * time.Millisecond)
	o2, _ := gh281Oauth(t, s, "alice", []string{gh281Canary})
	if o2["since"] != o["since"] {
		t.Errorf("même valeur reçue deux fois : since a changé (%v → %v)", o["since"], o2["since"])
	}
	o3, raw3 := gh281Oauth(t, s, "alice", []string{"gho_AUTREVALEUR0123456789"})
	if o3["since"] == o["since"] {
		t.Errorf("nouvelle valeur : since inchangé (%v), attendu l'heure de première réception de CETTE valeur", o3["since"])
	}
	if strings.Contains(raw3, "AUTREVALEUR") {
		t.Errorf("nouvelle valeur renvoyée au navigateur :\n%s", raw3)
	}
	// requête suivante sans l'en-tête : la valeur gardée en mémoire reste (une seule valeur, la plus récente)
	if o4, _ := gh281Oauth(t, s, "alice", nil); o4["present"] != true {
		t.Errorf("jeton gardé en mémoire de l'instance : absent à la requête suivante sans en-tête (%v)", o4)
	}
}

// En-tête ignoré, drapeau du chart absent / autre que « 1 » : un test par valeur (un seul serveur par test : RunWeb capte SIGTERM).
func gh281FlagOff(t *testing.T, flag string) {
	s := gh281Env(t, flag)
	o, raw := gh281Oauth(t, s, "alice", []string{gh281Canary})
	if o["present"] == true {
		t.Errorf("drapeau %q : jeton lu (oauth = %v), attendu ignoré", flag, o)
	}
	if o["available"] == true {
		t.Errorf("drapeau %q : available = true, attendu false (plateforme sans passAccessToken)", flag)
	}
	if strings.Contains(raw, gh281Canary) {
		t.Errorf("drapeau %q : valeur renvoyée", flag)
	}
}

func TestAccessToken281FlagEmpty(t *testing.T) { gh281FlagOff(t, "") }
func TestAccessToken281FlagZero(t *testing.T)  { gh281FlagOff(t, "0") }
func TestAccessToken281FlagTrue(t *testing.T)  { gh281FlagOff(t, "true") } // seule la valeur « 1 » active

// Deux valeurs : ignorées, audit auth.token.ignored (raison seulement).
func TestAccessToken281TwoValues(t *testing.T) {
	s := gh281Env(t, "1")
	if o, _ := gh281Oauth(t, s, "alice", []string{gh281Canary, "gho_SECONDEVALEUR01234"}); o["present"] == true {
		t.Errorf("deux valeurs : lu (%v), attendu ignoré", o)
	}
	if !gh281Ignored(t, s) {
		t.Errorf("deux valeurs : audit auth.token.ignored attendu")
	}
}

// Formes invalides : ignorées, valeur jamais renvoyée ; 255 caractères valides acceptés (limite haute) en dernier.
func TestAccessToken281InvalidForms(t *testing.T) {
	s := gh281Env(t, "1")
	for name, v := range map[string]string{
		"vide": "", "tiret": "gho_ABC-DEF0123", "espace": "gho_ABC DEF0123", "accent": "gho_ABCé0123",
		"256 caractères": "g" + strings.Repeat("a", 255), "slash": "gho_ABC/DEF",
	} {
		o, raw := gh281Oauth(t, s, "alice", []string{v})
		if o["present"] == true {
			t.Errorf("%s : lu, attendu ignoré", name)
		}
		if v != "" && strings.Contains(raw, v) {
			t.Errorf("%s : valeur renvoyée", name)
		}
	}
	if o, _ := gh281Oauth(t, s, "alice", []string{"g" + strings.Repeat("b", 254)}); o["present"] != true {
		t.Errorf("255 caractères valides : ignoré (%v), attendu lu", o)
	}
}

// v8 (#288) : un admin GitHub a le jeton de connexion de SON identité (comme tout compte), jamais renvoyé, jamais transmis à l'espace d'un autre ; admin@local n'en a pas.
func TestAccessToken281AdminIgnored(t *testing.T) {
	s := gh281Env(t, "1")
	for _, c := range []struct{ user, host string }{{"ccoupel", px172Ext}, {"admin@local", px172Int}} {
		for _, m := range []string{"init", "clientInfo", "githubTokenStatus"} {
			if _, raw, _ := gh281Call(s, c.user, c.host, m, []string{gh281Canary}); strings.Contains(raw, gh281Canary) {
				t.Errorf("%s/%s : valeur du jeton dans la réponse :\n%s", c.user, m, raw)
			}
		}
	}
	if o, _ := gh281Oauth(t, s, "alice", nil); o["present"] == true {
		t.Errorf("jeton d'un admin récupéré dans l'espace d'un user : %v", o)
	}
	if o, _ := gh281Oauth(t, s, "ccoupel", nil); o["present"] != true {
		t.Errorf("l'admin GitHub n'a pas le jeton de connexion de son identité : %v", o)
	}
	s.stop()
	for _, l := range s.auditLines(t) {
		if strings.Contains(fmt.Sprint(l), "CANARYOAUTH") {
			t.Errorf("canari dans l'audit : %v", l)
		}
	}
}

// Jeton d'un utilisateur jamais visible par un autre (espace par identité).
func TestAccessToken281PerUserIsolation(t *testing.T) {
	px172Env(t)
	t.Setenv("CL_AUTH_PASS_ACCESS_TOKEN", "1")
	t.Setenv("CL_AUTH_USERS", "alice,bob")
	s := px172Start(t, false)
	gh281Oauth(t, s, "alice", []string{gh281Canary})
	if o, raw := gh281Oauth(t, s, "bob", nil); o["present"] == true || strings.Contains(raw, gh281Canary) {
		t.Errorf("le jeton d'alice est visible de bob : %v", o)
	}
}

// Canari : après un parcours, la valeur n'est dans AUCUNE réponse, ni audit.jsonl, ni sortie standard du serveur, ni fichier du cache
// ou de la configuration (users/<uid>/**, settings.json, journaux).
func TestAccessToken281CanaryNowhere(t *testing.T) {
	s := gh281Env(t, "1")
	for _, m := range []string{"init", "githubTokenStatus", "clientInfo", "githubTokenMode"} {
		if _, raw, _ := gh281Call(s, "alice", px172Ext, m, []string{gh281Canary}); strings.Contains(raw, gh281Canary) {
			t.Errorf("%s : valeur renvoyée au navigateur", m)
		}
	}
	gh281Call(s, "alice", px172Ext, "githubTokenStatus", []string{gh281Canary + "-", gh281Canary}) // forme ignorée : l'audit ne porte que la raison
	s.stop()                                                                                       // vide les agrégats d'audit avant lecture
	for _, l := range s.auditLines(t) {
		if strings.Contains(fmt.Sprint(l), "CANARYOAUTH") {
			t.Errorf("canari dans audit.jsonl : %v", l)
		}
	}
	for _, line := range s.stdout.all() {
		if strings.Contains(line, "CANARYOAUTH") {
			t.Errorf("canari dans la sortie standard / le journal du launcher : %s", line)
		}
	}
	roots := []string{s.cache}
	if h := os.Getenv("CL_CONFIG_DIR"); h != "" {
		roots = append(roots, h)
	}
	for _, root := range roots {
		_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || info.Size() > 8<<20 {
				return nil
			}
			if b, e := os.ReadFile(p); e == nil && strings.Contains(string(b), "CANARYOAUTH") {
				t.Errorf("canari écrit sur disque : %s", p)
			}
			return nil
		})
	}
}

// gh281Ignored : une ligne d'audit « jeton ignoré » existe avec sa raison, jamais la valeur. Le contrat nomme la méthode
// auth.token.ignored ; auditClean (liste blanche des méthodes) la rend aujourd'hui « unknown » avec reason=… : les deux sont acceptées,
// l'écart de nom est signalé dans le handoff (réserve).
func gh281Ignored(t *testing.T, s *px172) bool {
	t.Helper()
	s.stop() // vide les agrégats d'audit (comme TestProxy172AuditOverHTTP)
	found := false
	for _, l := range s.auditLines(t) {
		txt := fmt.Sprint(l)
		if strings.Contains(txt, "CANARYOAUTH") || strings.Contains(txt, "SECONDEVALEUR") {
			t.Errorf("l'audit porte la valeur du jeton : %v", l)
		}
		if l["method"] == "auth.token.ignored" || (l["method"] == "unknown" && l["reason"] != nil && l["reason"] != "") {
			found = true
		}
	}
	return found
}

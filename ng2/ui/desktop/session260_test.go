package desktop

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// #260 (v8.1.0, test-writer) — état d'interface PAR NAVIGATEUR (contracts/desktop-dispatch.md « v8.1.0 — Client = navigateur », décision P9) :
// cookie cl_client (128 bits, HttpOnly, SameSite=Strict, Secure en https, Path = préfixe, cookie de session), sélection et cartes par client,
// isolation entre identités. Écrits avant le code : rouges jusqu'à la livraison du LOT-5.

var clientCookieRE260 = regexp.MustCompile(`^(__Host-|__Secure-)?cl_client(_\d+)?$`)
var hex32RE260 = regexp.MustCompile(`^[0-9a-f]{32}$`)

type br260 struct {
	u    *ut4
	name string // nom du cookie lu au premier Set-Cookie
}

func (b *br260) url(path string) string {
	return fmt.Sprintf("http://127.0.0.1:%d%s", b.u.s.port, path)
}

// do : requête d'un navigateur (cookie = valeur du cookie de client, vide : aucun cookie envoyé) ; rend la réponse et le corps.
func (b *br260) do(t *testing.T, method, path, user, cookie, body string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(method, b.url(path), strings.NewReader(body))
	req.Host = px172Ext
	req.Header.Set("X-Forwarded-For", "192.168.1.20")
	if user != "" {
		req.Header.Set("X-Forwarded-User", user)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		n := b.name
		if n == "" {
			n = "cl_client"
		}
		req.AddCookie(&http.Cookie{Name: n, Value: cookie})
	}
	resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var sb strings.Builder
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		sb.WriteString(sc.Text())
		sb.WriteString("\n")
	}
	return resp, sb.String()
}

// clientCookie : le cookie cl_client posé par une réponse (nil si aucun).
func clientCookie(resp *http.Response) *http.Cookie {
	for _, c := range resp.Cookies() {
		if clientCookieRE260.MatchString(c.Name) {
			return c
		}
	}
	return nil
}

// newClient : un navigateur neuf — première requête authentifiée sans cookie ; rend sa valeur de cookie.
func (b *br260) newClient(t *testing.T, user string) string {
	t.Helper()
	resp, _ := b.do(t, "POST", "/api/call", user, "", `{"method":"clientInfo","args":{}}`)
	c := clientCookie(resp)
	if c == nil {
		t.Fatalf("%s : aucun cookie cl_client posé à la première requête authentifiée (Set-Cookie : %v)", user, resp.Header["Set-Cookie"])
	}
	b.name = c.Name
	return c.Value
}

func (b *br260) call(t *testing.T, user, cookie, method string, args any) map[string]any {
	t.Helper()
	ab, _ := json.Marshal(args)
	_, body := b.do(t, "POST", "/api/call", user, cookie, `{"method":"`+method+`","args":`+string(ab)+`}`)
	var v map[string]any
	_ = json.Unmarshal([]byte(strings.TrimSpace(body)), &v)
	if r, ok := v["result"].(map[string]any); ok {
		return r
	}
	return v
}

// stream : flux SSE d'un navigateur ; rend les évènements « cards » reçus (data.path).
type st260 struct {
	mu    sync.Mutex
	cards []string
}

func (b *br260) stream(t *testing.T, user, cookie string) (*st260, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", b.url("/api/events"), nil)
	req.Host = px172Ext
	req.Header.Set("X-Forwarded-User", user)
	req.Header.Set("X-Forwarded-For", "192.168.1.20")
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: b.name, Value: cookie})
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	s := &st260{}
	go func() {
		defer resp.Body.Close()
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			l := sc.Text()
			if !strings.HasPrefix(l, "data: ") {
				continue
			}
			var m map[string]any
			if json.Unmarshal([]byte(strings.TrimPrefix(l, "data: ")), &m) == nil && m["name"] == "cards" {
				if d, _ := m["data"].(map[string]any); d != nil {
					s.mu.Lock()
					s.cards = append(s.cards, fmt.Sprint(d["path"]))
					s.mu.Unlock()
				}
			}
		}
	}()
	return s, cancel
}

func (s *st260) has(path string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.cards {
		if p == path {
			return true
		}
	}
	return false
}

func (s *st260) waitFor(path string, d time.Duration) bool {
	for dl := time.Now().Add(d); time.Now().Before(dl); time.Sleep(50 * time.Millisecond) {
		if s.has(path) {
			return true
		}
	}
	return false
}

const (
	pA260 = "d/cat/proj"
	pB260 = "d/cat/autre"
)

func start260(t *testing.T) *br260 {
	t.Helper()
	defer userCardEvery.set(150 * time.Millisecond)()
	u := ut4Start(t)
	u.create(t)
	if r := u.do(t, "alice", "create", map[string]any{"backend": "d", "category": "cat", "name": "autre"}); r["ok"] != true {
		t.Fatalf("create autre : %v", r)
	}
	return &br260{u: u}
}

// Cookie : attributs, valeur de 128 bits en hexadécimal, posé UNE fois, jamais pour une requête non authentifiée, mal formé → remplacé.
func TestClient260CookieAttributes(t *testing.T) {
	b := start260(t)
	resp, body := b.do(t, "POST", "/api/call", "alice", "", `{"method":"clientInfo","args":{}}`)
	c := clientCookie(resp)
	if c == nil {
		t.Fatalf("pas de cookie cl_client : %v", resp.Header["Set-Cookie"])
	}
	if !hex32RE260.MatchString(c.Value) {
		t.Errorf("valeur %q : 32 caractères hexadécimaux attendus (128 bits)", c.Value)
	}
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Errorf("attributs : HttpOnly=%v SameSite=%v (HttpOnly et Strict attendus)", c.HttpOnly, c.SameSite)
	}
	if c.MaxAge != 0 || !c.Expires.IsZero() {
		t.Errorf("cookie persistant (MaxAge %d, Expires %v) : cookie de session attendu", c.MaxAge, c.Expires)
	}
	if c.Path == "" || !strings.HasPrefix(c.Path, "/") {
		t.Errorf("Path %q", c.Path)
	}
	// préfixe de nom et Secure vont ensemble : __Host- exige Secure et Path=/ ; __Secure- exige Secure
	if strings.HasPrefix(c.Name, "__Host-") && (!c.Secure || c.Path != "/") {
		t.Errorf("%s : Secure=%v Path=%q (Secure et Path=/ attendus avec __Host-)", c.Name, c.Secure, c.Path)
	}
	if strings.HasPrefix(c.Name, "__Secure-") && !c.Secure {
		t.Errorf("%s sans Secure", c.Name)
	}
	if !strings.HasPrefix(c.Name, "__") && c.Secure {
		t.Errorf("%s : Secure sur un cookie sans préfixe (http attendu)", c.Name)
	}
	if strings.Contains(body, c.Value) {
		t.Error("la valeur du cookie est renvoyée dans un corps de réponse")
	}
	b.name = c.Name
	// posé une fois : un cookie valide n'est pas réémis
	if resp2, _ := b.do(t, "POST", "/api/call", "alice", c.Value, `{"method":"clientInfo","args":{}}`); clientCookie(resp2) != nil {
		t.Error("cookie réémis alors qu'un cookie valide est présent")
	}
	// valeur mal formée : ignorée et remplacée par un cookie valide
	for _, bad := range []string{"zz", strings.Repeat("a", 31), strings.Repeat("a", 33), strings.Repeat("G", 32), "../../etc"} {
		resp3, _ := b.do(t, "POST", "/api/call", "alice", bad, `{"method":"clientInfo","args":{}}`)
		n := clientCookie(resp3)
		if n == nil || !hex32RE260.MatchString(n.Value) || n.Value == bad {
			t.Errorf("valeur mal formée %q : remplacement attendu, reçu %v", bad, n)
		}
	}
	// deux navigateurs : deux valeurs distinctes
	if b.newClient(t, "alice") == c.Value {
		t.Error("deux navigateurs reçoivent la même valeur")
	}
	// requête NON authentifiée : aucun cookie de client
	if resp4, _ := b.do(t, "POST", "/api/call", "", "", `{"method":"clientInfo","args":{}}`); clientCookie(resp4) != nil {
		t.Error("cookie cl_client posé à une requête non authentifiée")
	}
}

// Isolation de la sélection entre deux navigateurs de la même identité : chacun garde la sienne, l'autre ne la voit pas.
func TestClient260SelectionPerBrowser(t *testing.T) {
	b := start260(t)
	c1, c2 := b.newClient(t, "alice"), b.newClient(t, "alice")
	b.call(t, "alice", c1, "select", map[string]any{"path": pA260})
	b.call(t, "alice", c2, "select", map[string]any{"path": pB260})
	for name, want := range map[string]struct{ ck, sel string }{"navigateur 1": {c1, pA260}, "navigateur 2": {c2, pB260}} {
		st, _ := b.call(t, "alice", want.ck, "init", map[string]any{})["state"].(map[string]any)
		if st["selected"] != want.sel {
			t.Errorf("%s : sélection %v, %s attendue (sélection d'un autre navigateur lue)", name, st["selected"], want.sel)
		}
	}
	// deux onglets du MÊME navigateur (même cookie) partagent leur sélection
	b.call(t, "alice", c1, "select", map[string]any{"path": pB260})
	st, _ := b.call(t, "alice", c1, "init", map[string]any{})["state"].(map[string]any)
	if st["selected"] != pB260 {
		t.Errorf("même navigateur : sélection %v, %s attendue", st["selected"], pB260)
	}
	if st2, _ := b.call(t, "alice", c2, "init", map[string]any{})["state"].(map[string]any); st2["selected"] != pB260 {
		t.Errorf("navigateur 2 : %v", st2["selected"])
	}
}

// Cartes envoyées aux seuls flux du client dont c'est la sélection ; deux flux du même navigateur reçoivent la même carte.
func TestClient260CardsOnlyToOwnerStreams(t *testing.T) {
	b := start260(t)
	c1, c2 := b.newClient(t, "alice"), b.newClient(t, "alice")
	s1, cancel1 := b.stream(t, "alice", c1)
	defer cancel1()
	s1bis, cancel1b := b.stream(t, "alice", c1) // second onglet du même navigateur
	defer cancel1b()
	s2, cancel2 := b.stream(t, "alice", c2)
	defer cancel2()
	b.call(t, "alice", c1, "select", map[string]any{"path": pA260})
	b.call(t, "alice", c2, "select", map[string]any{"path": pB260})
	if !s1.waitFor(pA260, 8*time.Second) || !s1bis.waitFor(pA260, 8*time.Second) {
		t.Fatalf("les deux onglets du navigateur 1 doivent recevoir la carte de %s (flux 1 : %v, flux 1bis : %v)", pA260, s1.cards, s1bis.cards)
	}
	if !s2.waitFor(pB260, 8*time.Second) {
		t.Fatalf("le navigateur 2 ne reçoit pas la carte de sa sélection %s : %v", pB260, s2.cards)
	}
	time.Sleep(600 * time.Millisecond) // quelques tours de la boucle de cartes (150 ms) : aucune carte étrangère ne doit arriver
	if s1.has(pB260) || s1bis.has(pB260) {
		t.Errorf("le navigateur 1 reçoit la carte de la sélection du navigateur 2 : %v", s1.cards)
	}
	if s2.has(pA260) {
		t.Errorf("le navigateur 2 reçoit la carte de la sélection du navigateur 1 : %v", s2.cards)
	}
}

// Un client n'est valable que pour l'identité qui l'a reçu : le cookie d'alice présenté par bob ne donne ni sa sélection ni ses cartes, et bob
// reçoit son propre cookie.
func TestClient260CookieNotValidForAnotherIdentity(t *testing.T) {
	b := start260(t)
	ca := b.newClient(t, "alice")
	b.call(t, "alice", ca, "select", map[string]any{"path": pA260})
	resp, _ := b.do(t, "POST", "/api/call", "bob", ca, `{"method":"clientInfo","args":{}}`)
	if c := clientCookie(resp); c == nil || c.Value == ca {
		t.Errorf("bob avec le cookie d'alice : %v (un cookie à lui, différent, attendu)", c)
	}
	st, _ := b.call(t, "bob", ca, "init", map[string]any{})["state"].(map[string]any)
	if st["selected"] == pA260 {
		t.Errorf("bob lit la sélection d'alice : %v", st["selected"])
	}
	// la sélection de bob ne change pas celle d'alice
	b.call(t, "bob", ca, "select", map[string]any{"path": "e/cat/zzz"})
	if sa, _ := b.call(t, "alice", ca, "init", map[string]any{})["state"].(map[string]any); sa["selected"] != pA260 {
		t.Errorf("la sélection d'alice a été modifiée par bob : %v", sa["selected"])
	}
}

// Sans cookie lisible (refusé par le navigateur) : client éphémère propre au flux — jamais la sélection d'un autre navigateur.
func TestClient260NoCookieNeverReadsAnotherSelection(t *testing.T) {
	b := start260(t)
	c1 := b.newClient(t, "alice")
	b.call(t, "alice", c1, "select", map[string]any{"path": pA260})
	st, _ := b.call(t, "alice", "", "init", map[string]any{})["state"].(map[string]any)
	if st["selected"] == pA260 {
		t.Errorf("une requête sans cookie lit la sélection d'un navigateur : %v", st["selected"])
	}
}

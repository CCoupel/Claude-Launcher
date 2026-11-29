package core

// LOT-3.3 (#281) J3 — milestones d'un projet d'utilisateur par l'API REST de GitHub (contracts/user-backends.md §8 « Milestones »).
// Spécification : analyse de l'origine (github.com seulement, userinfo retiré), 4 familles d'appels REST avec le jeton en en-tête (jamais dans l'URL),
// erreurs nommées sans fuite du jeton, aucune redirection suivie, résultat dans un MsState (même présentation que l'admin).

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const msTok281 = "ghp_MSCANARY0123456789abcdefghij"

func TestMilestone281ParseOrigin(t *testing.T) {
	ok := map[string][2]string{
		"https://github.com/CCoupel/Claude-Launcher.git":      {"CCoupel", "Claude-Launcher"},
		"https://github.com/o/r":                              {"o", "r"},
		"https://github.com/o/r/":                             {"o", "r"},
		"git@github.com:o/r.git":                              {"o", "r"},
		"ssh://git@github.com/o/r.git":                        {"o", "r"},
		"https://x-access-token:SECRETPAT@github.com/o/r.git": {"o", "r"}, // userinfo ignoré
		"https://user:pw@github.com/o/r":                      {"o", "r"},
		"https://GITHUB.COM/o/r":                              {"o", "r"},
		"https://github.com/o/r.with.dots-and_under":          {"o", "r.with.dots-and_under"},
	}
	for in, want := range ok {
		o, r, good := ParseGithubRepo(in)
		if !good || o != want[0] || r != want[1] {
			t.Errorf("%q → %q %q %v, attendu %v", in, o, r, good, want)
		}
	}
	for _, in := range []string{
		"", "   ", "https://gitlab.com/o/r", "git@gitlab.com:o/r.git", "https://github.com.evil.com/o/r", "https://evil.com/github.com/o/r",
		"https://github.com/o", "https://github.com/o/r/extra", "https://github.com/../r", "https://github.com/o/..", "file:///etc/passwd",
		"/srv/git/repo", "https://github.com/o/r s", "https://github.com/o/r?x=1", "ftp://github.com/o/r",
		"https://github.com/" + strings.Repeat("a", 101) + "/r", "https://github.com/o/" + strings.Repeat("r", 600),
		"https://github.com.:443@evil.com/o/r", "git@github.com@evil.com:o/r",
	} {
		if o, r, good := ParseGithubRepo(in); good {
			t.Errorf("%q accepté (%q/%q), attendu refusé", in, o, r)
		}
	}
}

// fakeGithubMs281 : faux GitHub REST. Rend les 4 familles ; hits liste les chemins appelés ; auth les en-têtes Authorization.
type fakeMs281 struct {
	mu    sync.Mutex
	hits  []string
	auth  []string
	query []string
}

func (f *fakeMs281) serve(t *testing.T, status map[string]int) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.hits = append(f.hits, r.URL.Path)
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		f.query = append(f.query, r.URL.RawQuery)
		f.mu.Unlock()
		for suffix, code := range status {
			if strings.HasSuffix(r.URL.Path, suffix) {
				w.WriteHeader(code)
				return
			}
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/milestones"):
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"title": "v7.1.0", "state": "open", "open_issues": 3, "closed_issues": 5, "due_on": "2026-12-01T00:00:00Z"},
				{"title": "v7.0.0", "state": "closed", "open_issues": 0, "closed_issues": 9, "closed_at": "2026-11-26T10:00:00Z"},
			})
		case strings.HasSuffix(r.URL.Path, "/issues"):
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"labels": []map[string]string{{"name": "EN COURS"}}, "milestone": map[string]string{"title": "v7.1.0"}},
				{"labels": []map[string]string{{"name": "EN COURS"}}, "milestone": map[string]string{"title": "v7.1.0"}, "pull_request": map[string]any{}}, // une PR : écartée
			})
		case strings.HasSuffix(r.URL.Path, "/pulls"):
			_ = json.NewEncoder(w).Encode([]map[string]any{{"draft": false}, {"draft": true}, {"draft": false}})
		case strings.HasSuffix(r.URL.Path, "/releases/latest"):
			_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "v7.0.0", "published_at": "2026-11-26T12:00:00Z"})
		default:
			http.NotFound(w, r)
		}
	}))
	old := githubAPIBase
	githubAPIBase = srv.URL
	t.Cleanup(func() { githubAPIBase = old; srv.Close() })
}

func TestMilestone281ReadsFourFamiliesWithTokenInHeaderOnly(t *testing.T) {
	f := &fakeMs281{}
	f.serve(t, nil)
	st, err := ReadUserMilestones(context.Background(), msTok281, "o", "r")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(f.hits, " ")
	for _, want := range []string{"/repos/o/r/milestones", "/repos/o/r/issues", "/repos/o/r/pulls", "/repos/o/r/releases/latest"} {
		if !strings.Contains(joined, want) {
			t.Errorf("appel manquant : %s (reçus : %s)", want, joined)
		}
	}
	for i, a := range f.auth {
		if a != "Bearer "+msTok281 {
			t.Errorf("appel %s : Authorization = %q", f.hits[i], a)
		}
	}
	for i, q := range f.query {
		if strings.Contains(f.hits[i]+q, "MSCANARY") {
			t.Errorf("jeton dans l'URL : %s?%s", f.hits[i], q)
		}
	}
	if st.Kind == MsNone || st.Title != "v7.1.0" || st.Open != 3 || st.Closed != 5 {
		t.Errorf("milestone en cours : %+v", st.MsRow)
	}
	if st.PRs != 3 || st.Drafts != 1 {
		t.Errorf("PR ouvertes/brouillons = %d/%d, attendu 3/1", st.PRs, st.Drafts)
	}
	if st.Release != "v7.0.0" || st.ReleaseAt.IsZero() {
		t.Errorf("dernière release = %q %v", st.Release, st.ReleaseAt)
	}
	if st.At.IsZero() {
		t.Error("At (date de lecture) non renseigné")
	}
	// les PR de l'API issues ne comptent pas comme issues ouvertes d'une phase
	n := 0
	for _, p := range st.Phases {
		n += p.Count
	}
	if n != 1 {
		t.Errorf("issues par phase = %d, attendu 1 (la PR est écartée)", n)
	}
}

// Sans release : pas une erreur.
func TestMilestone281NoReleaseIsNotAnError(t *testing.T) {
	(&fakeMs281{}).serve(t, map[string]int{"/releases/latest": 404})
	st, err := ReadUserMilestones(context.Background(), msTok281, "o", "r")
	if err != nil || st.Release != "" {
		t.Errorf("sans release : %+v %v", st.Release, err)
	}
}

// Erreurs nommées, sans le jeton ni l'URL complète.
func TestMilestone281NamedErrors(t *testing.T) {
	cases := []struct {
		name   string
		status map[string]int
		want   error
	}{
		{"jeton refusé", map[string]int{"/milestones": 401}, ErrMsRefused},
		{"dépôt introuvable", map[string]int{"/milestones": 404}, ErrMsNotFound},
		{"erreur serveur", map[string]int{"/pulls": 500}, ErrMsUnreachable},
	}
	for _, c := range cases {
		(&fakeMs281{}).serve(t, c.status)
		_, err := ReadUserMilestones(context.Background(), msTok281, "o", "r")
		if err == nil || !strings.Contains(err.Error(), strings.TrimSuffix(c.want.Error(), ")")[:18]) {
			t.Errorf("%s : %v, attendu %v", c.name, err, c.want)
		}
		if err != nil && (strings.Contains(err.Error(), "MSCANARY") || strings.Contains(err.Error(), "127.0.0.1")) {
			t.Errorf("%s : l'erreur divulgue le jeton ou l'URL : %v", c.name, err)
		}
	}
	if _, err := ReadUserMilestones(context.Background(), "", "o", "r"); err != ErrMsNoToken {
		t.Errorf("sans jeton : %v, attendu « milestones : jeton GitHub absent »", err)
	}
	if ErrMsNoToken.Error() != "milestones : jeton GitHub absent" || ErrMsRefused.Error() != "milestones : jeton refusé par GitHub" {
		t.Error("libellés des erreurs différents du contrat")
	}
}

// Aucune redirection suivie : le jeton n'est jamais présenté à un autre hôte.
func TestMilestone281NoRedirectFollowed(t *testing.T) {
	hit := false
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit = true }))
	defer evil.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, evil.URL+r.URL.Path, http.StatusFound)
	}))
	defer srv.Close()
	old := githubAPIBase
	githubAPIBase = srv.URL
	defer func() { githubAPIBase = old }()
	if _, err := ReadUserMilestones(context.Background(), msTok281, "o", "r"); err == nil {
		t.Error("redirection acceptée")
	}
	if hit {
		t.Error("jeton présenté à l'hôte de redirection")
	}
}

// Noms invalides refusés avant tout appel (pas d'injection de chemin dans l'URL REST).
func TestMilestone281BadNamesNoCall(t *testing.T) {
	f := &fakeMs281{}
	f.serve(t, nil)
	for _, c := range [][2]string{{"o/../x", "r"}, {"o", "r?x=1"}, {"o", "../../user"}, {"", "r"}, {"o", "r s"}} {
		if _, err := ReadUserMilestones(context.Background(), msTok281, c[0], c[1]); err == nil {
			t.Errorf("%v accepté", c)
		}
	}
	if len(f.hits) != 0 {
		t.Errorf("appels réseau pour des noms invalides : %v", f.hits)
	}
}

// Le sémaphore de l'admin (3 en vol) s'applique : jamais plus de 3 lectures simultanées.
func TestMilestone281SharedSemaphore(t *testing.T) {
	var mu sync.Mutex
	cur, max := 0, 0
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/milestones") {
			_, _ = w.Write([]byte("[]"))
			return
		}
		mu.Lock()
		cur++
		if cur > max {
			max = cur
		}
		mu.Unlock()
		<-release
		mu.Lock()
		cur--
		mu.Unlock()
		_, _ = w.Write([]byte("[]"))
	}))
	defer srv.Close()
	old := githubAPIBase
	githubAPIBase = srv.URL
	defer func() { githubAPIBase = old }()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = ReadUserMilestones(context.Background(), msTok281, "o", "r") }()
	}
	for i := 0; i < 200; i++ {
		mu.Lock()
		c := cur
		mu.Unlock()
		if c >= 3 {
			break
		}
		sleepMs281(10)
	}
	sleepMs281(100)
	close(release)
	wg.Wait()
	if max > 3 {
		t.Errorf("%d lectures simultanées, attendu 3 au plus (MsSem)", max)
	}
}

func sleepMs281(n int) { time.Sleep(time.Duration(n) * time.Millisecond) }

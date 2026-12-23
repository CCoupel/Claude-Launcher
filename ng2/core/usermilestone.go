package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Milestones d'un projet d'utilisateur (contracts/user-backends.md §8, #281) : l'origine (remote.origin.url) est lue dans le conteneur, analysée ICI ;
// l'API REST de GitHub est appelée par net/http avec le jeton en mémoire (jamais de processus gh du launcher, jamais de jeton en argv). Le résultat
// est un MsState, présenté par le composant de l'admin.

var (
	// ErrMsNoToken : aucun jeton GitHub à utiliser.
	ErrMsNoToken = errors.New("milestones : jeton GitHub absent")
	// ErrMsRefused : GitHub refuse le jeton (401).
	ErrMsRefused = errors.New("milestones : jeton refusé par GitHub")
	// ErrMsUnreachable : API injoignable ou réponse inattendue.
	ErrMsUnreachable = errors.New("milestones : GitHub injoignable")
	// ErrMsNotFound : dépôt introuvable avec ce jeton.
	ErrMsNotFound = errors.New("milestones : dépôt introuvable ou inaccessible avec ce jeton")
)

// userMsSem : lectures de milestones des UTILISATEURS, distinctes de MsSem (celui de l'admin, 3 places) : les utilisateurs ne peuvent pas affamer les lectures de
// l'admin. Deux places en tout pour la plateforme ; une lecture en attente abandonne avec son contexte.
var userMsSem = make(chan struct{}, 2)

var ghNameRE = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

// ParseGithubRepo : propriétaire et dépôt d'après remote.origin.url — github.com seulement (https, ssh://, scp git@github.com:o/r) ; les identifiants
// (userinfo) sont ignorés. Autre hôte, forme inconnue ou noms invalides : ok faux (pas de milestones).
func ParseGithubRepo(origin string) (owner, repo string, ok bool) {
	o := strings.TrimSpace(origin)
	if o == "" || len(o) > 500 {
		return "", "", false
	}
	var path string
	if u, err := url.Parse(o); err == nil && u.Scheme != "" && u.Host != "" {
		if (u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "ssh" && u.Scheme != "git") || !strings.EqualFold(u.Hostname(), "github.com") {
			return "", "", false
		}
		path = u.Path
	} else if i := strings.Index(o, ":"); i > 0 && !strings.Contains(o[:i], "/") && strings.EqualFold(o[strings.LastIndex(o[:i], "@")+1:i], "github.com") {
		path = o[i+1:]
	} else {
		return "", "", false
	}
	path = strings.Trim(strings.TrimSuffix(strings.Trim(path, "/"), ".git"), "/")
	p := strings.Split(path, "/")
	if len(p) != 2 || !ghNameRE.MatchString(p[0]) || !ghNameRE.MatchString(p[1]) || p[0] == "." || p[0] == ".." || p[1] == "." || p[1] == ".." {
		return "", "", false
	}
	return p[0], p[1], true
}

// GhRateLimitError : GitHub impose un délai (403 ou 429 de quota, #448) ; Until = l'heure d'un nouvel essai possible.
type GhRateLimitError struct{ Until time.Time }

func (e *GhRateLimitError) Error() string {
	return "quota GitHub : nouvel essai possible vers " + e.Until.Format("15:04")
}

// ghRateLimited : la réponse est un refus de quota (429, ou 403 avec Retry-After ou quota épuisé).
func ghRateLimited(r *http.Response) bool {
	if r.StatusCode == http.StatusTooManyRequests {
		return true
	}
	return r.StatusCode == http.StatusForbidden && (r.Header.Get("Retry-After") != "" || r.Header.Get("X-RateLimit-Remaining") == "0")
}

// ghRetryAt : heure d'un nouvel essai d'après Retry-After (secondes) ou X-RateLimit-Reset (epoch) ; à défaut une minute après now.
func ghRetryAt(r *http.Response, now time.Time) time.Time {
	if v, err := strconv.Atoi(strings.TrimSpace(r.Header.Get("Retry-After"))); err == nil && v >= 0 {
		return now.Add(time.Duration(v) * time.Second)
	}
	if v, err := strconv.ParseInt(strings.TrimSpace(r.Header.Get("X-RateLimit-Reset")), 10, 64); err == nil && v > 0 {
		return time.Unix(v, 0)
	}
	return now.Add(time.Minute)
}

// ghGet : GET REST de l'API GitHub avec le jeton ; corps borné (4 Mio). Aucune redirection suivie.
func ghGet(ctx context.Context, token, path string, v any) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, githubAPIBase+path, nil)
	if err != nil {
		return ErrMsUnreachable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "claude-launcher-ng2")
	cl := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := cl.Do(req)
	if err != nil {
		return ErrMsUnreachable
	}
	defer resp.Body.Close()
	switch {
	case ghRateLimited(resp):
		return &GhRateLimitError{Until: ghRetryAt(resp, time.Now())}
	case resp.StatusCode == http.StatusUnauthorized:
		return ErrMsRefused
	case resp.StatusCode == http.StatusNotFound:
		return ErrMsNotFound
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("%w (%d)", ErrMsUnreachable, resp.StatusCode)
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(v) != nil {
		return ErrMsUnreachable
	}
	return nil
}

// ReadUserMilestones : état des milestones du dépôt owner/repo (4 familles d'appels REST en parallèle : milestones, issues ouvertes, PR ouvertes,
// dernière release). Le sémaphore userMsSem (distinct de MsSem) limite les lectures simultanées.
func ReadUserMilestones(ctx context.Context, token, owner, repo string) (MsState, error) {
	if token == "" {
		return MsState{}, ErrMsNoToken
	}
	if !ghNameRE.MatchString(owner) || !ghNameRE.MatchString(repo) {
		return MsState{}, ErrMsNotFound
	}
	select {
	case userMsSem <- struct{}{}:
		defer func() { <-userMsSem }()
	case <-ctx.Done():
		return MsState{}, ErrMsUnreachable
	}
	base := "/repos/" + owner + "/" + repo
	var ms []rawMilestone
	var issues []rawIssue
	var prs []RawPR
	var rel struct {
		Tag string    `json:"tag_name"`
		At  time.Time `json:"published_at"`
	}
	var e1, e2, e3, e4 error
	hasRel := true
	var wg sync.WaitGroup
	wg.Add(4)
	go func() { defer wg.Done(); e1 = ghGet(ctx, token, base+"/milestones?state=all&per_page=100", &ms) }()
	go func() {
		defer wg.Done()
		for page := 1; page <= 5 && e2 == nil; page++ { // 500 issues au plus, comme l'admin
			var raw []struct {
				rawIssue
				PullRequest *struct{} `json:"pull_request"`
			}
			if e2 = ghGet(ctx, token, fmt.Sprintf("%s/issues?state=open&per_page=100&page=%d", base, page), &raw); e2 != nil {
				return
			}
			for _, r := range raw {
				if r.PullRequest == nil { // l'API issues mêle les PR : écartées ici, comptées par /pulls
					issues = append(issues, r.rawIssue)
				}
			}
			if len(raw) < 100 {
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for page := 1; page <= 2 && e3 == nil; page++ {
			var raw []struct {
				Draft bool `json:"draft"`
			}
			if e3 = ghGet(ctx, token, fmt.Sprintf("%s/pulls?state=open&per_page=100&page=%d", base, page), &raw); e3 != nil {
				return
			}
			for _, r := range raw {
				prs = append(prs, RawPR{IsDraft: r.Draft})
			}
			if len(raw) < 100 {
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		if e4 = ghGet(ctx, token, base+"/releases/latest", &rel); errors.Is(e4, ErrMsNotFound) { // aucune release publiée : pas une erreur
			e4, hasRel = nil, false
		}
	}()
	wg.Wait()
	for _, e := range []error{e1, e2, e3, e4} {
		if e != nil {
			return MsState{}, e
		}
	}
	st := milestoneState(ms, issues)
	st.PRs, st.Drafts = CountPRs(prs)
	if hasRel && rel.Tag != "" {
		st.Release, st.ReleaseAt = rel.Tag, rel.At
	}
	st.At = time.Now()
	return st, nil
}

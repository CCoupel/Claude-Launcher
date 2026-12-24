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

// ReadUserMilestones : état des milestones du dépôt owner/repo (voir ReadUserMsRaw) ; l'état porte son brut (st.Raw), écrit tel quel dans le fichier partagé (#446).
func ReadUserMilestones(ctx context.Context, token, owner, repo string) (MsState, error) {
	d, err := ReadUserMsRaw(ctx, token, owner, repo)
	if err != nil {
		return MsState{}, err
	}
	st := MsStateFromRaw(d)
	st.Raw = &d
	return st, nil
}

type restIssue struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
	Milestone *struct {
		Title string `json:"title"`
	} `json:"milestone"`
	PullRequest *struct{} `json:"pull_request"`
}

func (r restIssue) out() RawMsIssue {
	o := RawMsIssue{Number: r.Number, Title: clipTitle(r.Title), Labels: []string{}}
	for _, l := range r.Labels {
		o.Labels = append(o.Labels, l.Name)
	}
	if r.Milestone != nil {
		t := r.Milestone.Title
		o.Milestone = &t
	}
	return o
}

// ReadUserMsRaw : le brut des milestones du dépôt owner/repo (REST, jeton en mémoire) : milestones state=all, issues ouvertes (500 au plus), issues fermées du milestone en cours,
// labels (200 au plus), PR ouvertes, dernière release. Le sémaphore userMsSem (distinct de MsSem) limite les lectures simultanées.
func ReadUserMsRaw(ctx context.Context, token, owner, repo string) (RawMsData, error) {
	if token == "" {
		return RawMsData{}, ErrMsNoToken
	}
	if !ghNameRE.MatchString(owner) || !ghNameRE.MatchString(repo) {
		return RawMsData{}, ErrMsNotFound
	}
	select {
	case userMsSem <- struct{}{}:
		defer func() { <-userMsSem }()
	case <-ctx.Done():
		return RawMsData{}, ErrMsUnreachable
	}
	base := "/repos/" + owner + "/" + repo
	var ms []RawMsMilestone
	var issues []RawMsIssue
	var prs []RawMsPR
	var labels, colors map[string]string
	var rel struct {
		Tag string `json:"tag_name"`
		At  string `json:"published_at"`
	}
	var e1, e2, e3, e4, e5 error
	hasRel := true
	var wg sync.WaitGroup
	wg.Add(5)
	go func() { defer wg.Done(); e1 = ghGet(ctx, token, base+"/milestones?state=all&per_page=100", &ms) }()
	go func() {
		defer wg.Done()
		for page := 1; page <= 5 && e2 == nil; page++ { // 500 issues au plus, comme l'admin
			var raw []restIssue
			if e2 = ghGet(ctx, token, fmt.Sprintf("%s/issues?state=open&per_page=100&page=%d", base, page), &raw); e2 != nil {
				return
			}
			for _, r := range raw {
				if r.PullRequest == nil { // l'API issues mêle les PR : écartées ici, comptées par /pulls
					issues = append(issues, r.out())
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
				Number int    `json:"number"`
				Title  string `json:"title"`
				Draft  bool   `json:"draft"`
			}
			if e3 = ghGet(ctx, token, fmt.Sprintf("%s/pulls?state=open&per_page=100&page=%d", base, page), &raw); e3 != nil {
				return
			}
			for _, r := range raw {
				prs = append(prs, RawMsPR{Number: r.Number, Title: clipTitle(r.Title), Draft: r.Draft})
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
	go func() {
		defer wg.Done()
		labels, colors = map[string]string{}, map[string]string{}
		for page := 1; page <= 2 && e5 == nil; page++ {
			var raw []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				Color       string `json:"color"`
			}
			if e5 = ghGet(ctx, token, fmt.Sprintf("%s/labels?per_page=100&page=%d", base, page), &raw); e5 != nil {
				return
			}
			for _, r := range raw {
				if msColorLabel(r.Name) {
					colors[r.Name] = r.Color
				}
				if msLotRE.MatchString(r.Name) && len(labels) < msRawMaxLabels {
					labels[strings.ToUpper(r.Name)] = clipTitle(r.Description)
				}
			}
			if len(raw) < 100 {
				return
			}
		}
	}()
	wg.Wait()
	for _, e := range []error{e1, e2, e3, e4} {
		if e != nil {
			return RawMsData{}, e
		}
	}
	var rl *GhRateLimitError
	if errors.As(e5, &rl) {
		return RawMsData{}, e5
	}
	if e5 != nil { // objectifs des lots : accessoires, leur absence ne rend pas le relevé en échec
		labels, colors = map[string]string{}, map[string]string{}
	}
	d := RawMsData{Schema: MsRawSchema, Repo: owner + "/" + repo, FetchedAt: NowMs(time.Now()), By: "launcher", Milestones: ms, IssuesOpen: issues,
		IssuesClosedCurrent: []RawMsIssue{}, Labels: labels, LabelColors: colors, PRsOpen: prs}
	if d.Milestones == nil {
		d.Milestones = []RawMsMilestone{}
	}
	if d.IssuesOpen == nil {
		d.IssuesOpen = []RawMsIssue{}
	}
	if d.PRsOpen == nil {
		d.PRsOpen = []RawMsPR{}
	}
	for i := range d.Milestones {
		d.Milestones[i].Title = clipTitle(d.Milestones[i].Title)
	}
	if hasRel && rel.Tag != "" {
		d.Release = &RawMsRelease{Tag: rel.Tag, PublishedAt: rel.At}
	}
	// milestone en cours (règle du panneau) puis ses issues fermées : un lot livré reste dans l'arbre
	if cur := MsStateFromRawNoList(d); cur.Kind == MsWorking || cur.Kind == MsReleasing {
		t := cur.Title
		d.Current = &t
		for _, m := range d.Milestones {
			if m.Title == t && m.Number > 0 {
				for page := 1; page <= 5; page++ {
					var raw []restIssue
					if err := ghGet(ctx, token, fmt.Sprintf("%s/issues?state=closed&milestone=%d&per_page=100&page=%d", base, m.Number, page), &raw); err != nil {
						if errors.As(err, &rl) {
							return RawMsData{}, err
						}
						break // issues fermées : accessoires (lots livrés), leur absence ne rend pas le relevé en échec
					}
					for _, r := range raw {
						if r.PullRequest == nil && len(d.IssuesClosedCurrent) < msRawMaxIssues {
							d.IssuesClosedCurrent = append(d.IssuesClosedCurrent, r.out())
						}
					}
					if len(raw) < 100 {
						break
					}
				}
			}
		}
	}
	return d, nil
}

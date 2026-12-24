package core

import (
	"claude-launcher-ng2/platform"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Milestones GitHub d'un projet : badge « ⚑ » du navigateur et carte
// « Milestone » de la vue État. Même règle que le panneau milestone des
// projets (skills/milestone-panel/hooks/lib.ts, buildView), pour que le
// launcher et le projet ouvert disent la même chose :
//   - en cours    : le milestone ouvert portant une due date (GITHUB.md 3.0 :
//     `due_on` = date de démarrage, posée par MILESTONE START), la plus
//     ancienne ; toutes ses issues fermées, il est « à publier » jusqu'à sa
//     clôture, même si le suivant a déjà des issues en PLANNING ;
//   - à publier   : le milestone daté dont toutes les issues sont fermées (le
//     panneau : « — publication », jusqu'à sa clôture) ;
//   - AUCUN repli (règle stricte, #325) : sans due date, un milestone n'est ni en
//     cours ni « à publier », quelles que soient les phases de ses issues ;
//   - en attente  : des milestones ouverts, aucun en cours (le panneau :
//     « Aucun milestone en cours » et la liste des milestones ouverts) ;
//   - publié      : plus aucun milestone ouvert, le dernier est clos.
// Sans milestone (ou hors GitHub), pas de badge. Deux appels gh par projet,
// ceux du panneau : milestones (ici state=all) et issues ouvertes.

type MsKind int

const (
	MsNone MsKind = iota
	MsWorking
	MsReleasing
	MsIdle
	MsDone
)

// MsRow : un milestone et sa progression.
type MsRow struct {
	Title  string `json:"title"`
	Open   int    `json:"open"`
	Closed int    `json:"closed"`
}

// MsPhase : issues ouvertes du milestone en cours dans une phase.
type MsPhase struct {
	Name string `json:"name"`
	N    int    `json:"n"`
}

type MsState struct {
	Kind    MsKind    `json:"kind"`
	MsRow             // milestone en cours / à publier / dernier publié
	Phases  []MsPhase `json:"phases,omitempty"`  // en cours : issues ouvertes par phase
	Blocked int       `json:"blocked,omitempty"` // en cours : issues BLOQUE
	Pending []MsRow   `json:"pending,omitempty"` // en attente : milestones ouverts
	DoneAt  time.Time `json:"done_at"`           // publié : date de clôture
	PRs     int       `json:"prs,omitempty"`     // pull requests ouvertes (badge ⇄)
	Drafts  int       `json:"drafts,omitempty"`  // dont brouillons
	// Release : dernière release publiée sur GitHub (ni brouillon ni pré-release)
	Release   string    `json:"release,omitempty"`
	ReleaseAt time.Time `json:"release_at,omitzero"`
	At        time.Time `json:"at"` // lecture GitHub
	// By : producteur de la donnée retenue (« launcher » ou « panel ») ; List : l'arbre milestones → lots → états → issues de la carte (#446)
	By     string            `json:"by,omitempty"`
	Colors map[string]string `json:"colors,omitempty"` // couleurs des labels de phase et de lot (rrggbb)
	List   []MsListRow       `json:"list,omitempty"`
	// Raw : le brut dont l'état vient (jamais sérialisé) — sert à écrire le fichier partagé
	Raw *RawMsData `json:"-"`
}

type rawMilestone struct {
	Title    string    `json:"title"`
	State    string    `json:"state"`
	Open     int       `json:"open_issues"`
	Closed   int       `json:"closed_issues"`
	DueOn    string    `json:"due_on"`
	ClosedAt time.Time `json:"closed_at"`
}

type rawIssue struct {
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
	Milestone *struct {
		Title string `json:"title"`
	} `json:"milestone"`
}

// msPhases : les 10 phases du panneau (PHASES de skills/milestone-panel/hooks/lib.ts), dans son ordre.
var msPhases = []string{"PLANNING", "PLAN A VALIDER", "PRET", "EN COURS", "EN REVIEW", "EN QA", "LOT A VALIDER", "VALIDE", "A PUBLIER", "DONE"}

const (
	MsRefresh = 5 * time.Minute
	msNoPhase = "SANS PHASE"
	msMaxRows = 6
	msBarMin  = 10 // barre d'avancement : de 10 cellules…
	msBarMax  = 40 // … à 40, selon la largeur du pane
)

var MsSem = make(chan struct{}, 3)

// panelSemver : version comme le panneau (« v » ôté, découpe sur « . »,
// parseInt de chaque morceau, 0 s'il ne commence pas par un nombre).
func panelSemver(title string) []int {
	t := title
	if len(t) > 0 && (t[0] == 'v' || t[0] == 'V') {
		t = t[1:]
	}
	var out []int
	for _, part := range strings.Split(t, ".") {
		part = strings.TrimLeft(part, " \t")
		n, i := 0, 0
		for ; i < len(part) && part[i] >= '0' && part[i] <= '9'; i++ {
			n = n*10 + int(part[i]-'0')
		}
		out = append(out, n)
	}
	return out
}

func compareTitles(a, b string) int {
	x, y := panelSemver(a), panelSemver(b)
	for i := 0; i < max(len(x), len(y)); i++ {
		var p, q int
		if i < len(x) {
			p = x[i]
		}
		if i < len(y) {
			q = y[i]
		}
		if p != q {
			return p - q
		}
	}
	return 0
}

// lessMilestone : échéance d'abord, puis version (compareMilestones du panneau).
func lessMilestone(a, b rawMilestone) bool {
	if a.DueOn != b.DueOn {
		if a.DueOn == "" || b.DueOn == "" {
			return a.DueOn != ""
		}
		return a.DueOn < b.DueOn
	}
	return compareTitles(a.Title, b.Title) < 0
}

// unversioned : version pas encore fixée (« vX.0.x ») : un segment du premier
// mot du titre est un « x » ; placé en dernier dans la liste des ouverts.
func unversioned(title string) bool {
	f := strings.Fields(title)
	if len(f) == 0 {
		return false
	}
	for _, seg := range strings.Split(strings.TrimLeft(f[0], "vV"), ".") {
		if strings.EqualFold(seg, "x") {
			return true
		}
	}
	return false
}

func phaseOf(i rawIssue) string {
	for _, l := range i.Labels {
		for _, p := range msPhases {
			if l.Name == p {
				return p
			}
		}
	}
	return ""
}

func Ratio(r MsRow) float64 {
	if t := r.Open + r.Closed; t > 0 {
		return float64(r.Closed) / float64(t)
	}
	return 0
}

// milestoneState : buildView du panneau, plus l'état « publié ».
func milestoneState(ms []rawMilestone, issues []rawIssue) MsState {
	var open []rawMilestone
	var last *rawMilestone
	for i, m := range ms {
		if m.State == "open" {
			open = append(open, m)
		} else if last == nil || m.ClosedAt.After(last.ClosedAt) {
			last = &ms[i]
		}
	}
	sort.SliceStable(open, func(i, j int) bool { return lessMilestone(open[i], open[j]) })
	row := func(m rawMilestone) MsRow { return MsRow{m.Title, m.Open, m.Closed} }

	isDone := func(m rawMilestone) bool { return m.Open == 0 && m.Closed > 0 }
	var dated *rawMilestone
	for i := range open {
		if open[i].DueOn != "" {
			dated = &open[i]
			break
		}
	}
	var working, releasing *rawMilestone // règle stricte du panneau (v0.7.1), sans repli : pas de due date, pas de milestone en cours ni « à publier »
	if dated != nil {
		if isDone(*dated) {
			releasing = dated
		} else {
			working = dated
		}
	}
	if m := working; m != nil {
		st := MsState{Kind: MsWorking, MsRow: row(*m)}
		count := map[string]int{}
		for _, i := range issues {
			if i.Milestone == nil || i.Milestone.Title != m.Title {
				continue
			}
			p := phaseOf(i)
			if p == "" {
				p = msNoPhase
			}
			count[p]++
			for _, l := range i.Labels {
				if l.Name == "BLOQUE" {
					st.Blocked++
					break
				}
			}
		}
		for _, p := range append(append([]string{}, msPhases...), msNoPhase) {
			if count[p] > 0 {
				st.Phases = append(st.Phases, MsPhase{p, count[p]})
			}
		}
		return st
	}
	if releasing != nil {
		return MsState{Kind: MsReleasing, MsRow: row(*releasing)}
	}
	if len(open) > 0 {
		// ordre du panneau : sans version en dernier, avancement décroissant, version
		sorted := append([]rawMilestone{}, open...)
		sort.SliceStable(sorted, func(i, j int) bool {
			a, b := sorted[i], sorted[j]
			if ua, ub := unversioned(a.Title), unversioned(b.Title); ua != ub {
				return ub
			}
			if ra, rb := Ratio(row(a)), Ratio(row(b)); ra != rb {
				return ra > rb
			}
			if c := compareTitles(a.Title, b.Title); c != 0 {
				return c < 0
			}
			return a.Title < b.Title
		})
		st := MsState{Kind: MsIdle}
		for _, m := range sorted {
			st.Pending = append(st.Pending, row(m))
		}
		return st
	}
	if last != nil {
		return MsState{Kind: MsDone, MsRow: row(*last), DoneAt: last.ClosedAt}
	}
	return MsState{}
}

// ── lecture GitHub ─────────────────────────────────────────────────────────

// OnGitHub : le dépôt a un remote GitHub (évite d'appeler gh pour rien).
func OnGitHub(dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, ".git", "config"))
	return err == nil && strings.Contains(string(b), "github.com")
}

// Natures d'une erreur de lecture GitHub (GHKind).
const (
	GHAbsent    = "absent"    // gh (GitHub CLI) introuvable sur ce poste
	GHAuth      = "auth"      // gh non connecté ou jeton refusé
	GHNoRepo    = "norepo"    // le dépôt n'a aucun remote GitHub reconnu
	GHTimeout   = "timeout"   // gh n'a pas répondu à temps
	GHOwnership = "ownership" // git refuse le dépôt (dubious ownership) : rouge, avec la commande d'aide
	GHOther     = "other"     // autre échec : à montrer tel quel
)

// GHError : échec d'un appel gh, avec la cause réelle (stderr de gh), pas le seul
// « exit status N ».
type GHError struct {
	Kind string
	Msg  string
}

func (e *GHError) Error() string { return e.Msg }

// GHKind : nature de l'erreur et si elle est légitime (rien à réparer côté
// launcher : gh absent ou non connecté, dépôt hors GitHub) plutôt qu'une panne.
func GHKind(err error) (kind string, benign bool) {
	var ge *GHError
	if !errors.As(err, &ge) {
		return GHOther, false
	}
	return ge.Kind, ge.Kind == GHAbsent || ge.Kind == GHAuth || ge.Kind == GHNoRepo
}

func ghFail(ctx context.Context, err error, stderr []byte, args []string, dir string) error {
	say := strings.TrimSpace(string(stderr))
	if i := strings.LastIndex(say, "\n"); i >= 0 && len(say) > 400 {
		say = strings.TrimSpace(say[i:])
	}
	say, _, _ = strings.Cut(say, "\n")
	low := strings.ToLower(say)
	cmd := "gh " + strings.Join(args[:min(len(args), 2)], " ")
	switch {
	case strings.Contains(low, "dubious ownership"):
		return &GHError{GHOwnership, "git refuse le dépôt (dubious ownership : dossier d'un autre compte) — à lancer une fois : " + SafeDirectoryHelp(dir)}
	case errors.Is(err, exec.ErrNotFound):
		return &GHError{GHAbsent, "gh (GitHub CLI) introuvable sur ce poste : l'installer pour lire les milestones"}
	case ctx.Err() == context.DeadlineExceeded:
		return &GHError{GHTimeout, cmd + " : pas de réponse en 20 s" + NetBlockedHint()}
	case NetworkErrorText(low):
		return &GHError{GHOther, "GitHub injoignable (" + say + ")" + NetBlockedHint()}
	case strings.Contains(low, "gh auth login") || strings.Contains(low, "bad credentials") ||
		strings.Contains(low, "http 401") || strings.Contains(low, "authentication") || strings.Contains(low, "gh_token"):
		return &GHError{GHAuth, "gh non connecté ou jeton refusé (" + say + ") : GITHUB_TOKEN ou gh auth login"}
	case strings.Contains(low, "none of the git remotes") || strings.Contains(low, "no git remotes") ||
		strings.Contains(low, "known github host"):
		return &GHError{GHNoRepo, "pas de dépôt GitHub pour ce projet (" + say + ")"}
	case say != "":
		return &GHError{GHOther, cmd + " : " + say}
	}
	return &GHError{GHOther, cmd + " : " + err.Error()}
}

func ghJSON(dir, token string, v any, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := platform.NoWindow(exec.CommandContext(ctx, "gh", args...))
	cmd.Dir = dir
	cmd.Env = WithSafeDirectory(os.Environ(), dir) // gh appelle git pour trouver le remote
	if token != "" && os.Getenv("GH_TOKEN") == "" {
		cmd.Env = append(cmd.Env, "GH_TOKEN="+token)
	}
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		var stderr []byte
		if errors.As(err, &ee) {
			stderr = ee.Stderr
		}
		return ghFail(ctx, err, stderr, args, dir)
	}
	return json.Unmarshal(out, v)
}

type rawRelease struct {
	Tag string    `json:"tagName"`
	At  time.Time `json:"publishedAt"`
}

type RawPR struct {
	IsDraft bool `json:"isDraft"`
}

// GitHubRepoOf : propriétaire et dépôt GitHub du projet dir, d'après l'origine de .git/config (aucun processus git) ; ok faux : hors GitHub.
func GitHubRepoOf(dir string) (owner, repo string, ok bool) {
	b, err := os.ReadFile(filepath.Join(dir, ".git", "config"))
	if err != nil {
		return "", "", false
	}
	inOrigin := false
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			inOrigin = l == `[remote "origin"]`
			continue
		}
		if inOrigin && strings.HasPrefix(l, "url") {
			if _, v, found := strings.Cut(l, "="); found {
				return ParseGithubRepo(strings.TrimSpace(v))
			}
		}
	}
	return "", "", false
}

type ghRawIssue struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
	Milestone *struct {
		Title string `json:"title"`
	} `json:"milestone"`
}

func (g ghRawIssue) out() RawMsIssue {
	o := RawMsIssue{Number: g.Number, Title: clipTitle(g.Title), Labels: []string{}}
	for _, l := range g.Labels {
		o.Labels = append(o.Labels, l.Name)
	}
	if g.Milestone != nil {
		t := g.Milestone.Title
		o.Milestone = &t
	}
	return o
}

// ReadMilestonesRaw : le brut des milestones du projet par gh (owner/repo donné) : milestones state=all, issues ouvertes, issues fermées du milestone en cours, labels de lots, PR, release.
func ReadMilestonesRaw(dir, token, owner, repo string) (RawMsData, error) {
	var ms []RawMsMilestone
	var issues []ghRawIssue
	var prs []struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
		Draft  bool   `json:"isDraft"`
	}
	var rels []rawRelease
	var labs []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Color       string `json:"color"`
	}
	var e1, e2, e3, e4, e5 error
	var wg sync.WaitGroup
	wg.Add(5)
	go func() {
		defer wg.Done()
		e4 = ghJSON(dir, token, &rels, "release", "list", "--exclude-drafts", "--exclude-pre-releases",
			"--limit", "1", "--json", "tagName,publishedAt")
	}()
	go func() {
		defer wg.Done()
		e1 = ghJSON(dir, token, &ms, "api", "repos/{owner}/{repo}/milestones?state=all&per_page=100")
	}()
	go func() {
		defer wg.Done()
		e2 = ghJSON(dir, token, &issues, "issue", "list", "--state", "open", "--limit", "500", "--json", "number,title,labels,milestone")
	}()
	go func() {
		defer wg.Done()
		e3 = ghJSON(dir, token, &prs, "pr", "list", "--state", "open", "--limit", "200", "--json", "number,title,isDraft")
	}()
	go func() {
		defer wg.Done()
		e5 = ghJSON(dir, token, &labs, "label", "list", "--limit", "200", "--json", "name,description,color")
	}()
	wg.Wait()
	for _, e := range []error{e1, e2, e3, e4} {
		if e != nil {
			return RawMsData{}, e
		}
	}
	d := RawMsData{Schema: MsRawSchema, Repo: owner + "/" + repo, FetchedAt: NowMs(time.Now()), By: "launcher", Milestones: ms, IssuesOpen: []RawMsIssue{},
		IssuesClosedCurrent: []RawMsIssue{}, Labels: map[string]string{}, LabelColors: map[string]string{}, PRsOpen: []RawMsPR{}}
	if d.Milestones == nil {
		d.Milestones = []RawMsMilestone{}
	}
	for i := range d.Milestones {
		d.Milestones[i].Title = clipTitle(d.Milestones[i].Title)
	}
	for _, i := range issues {
		d.IssuesOpen = append(d.IssuesOpen, i.out())
	}
	for _, p := range prs {
		d.PRsOpen = append(d.PRsOpen, RawMsPR{Number: p.Number, Title: clipTitle(p.Title), Draft: p.Draft})
	}
	if len(rels) > 0 {
		d.Release = &RawMsRelease{Tag: rels[0].Tag, PublishedAt: rels[0].At.UTC().Format(time.RFC3339)}
	}
	if e5 == nil { // objectifs des lots : accessoires
		for _, l := range labs {
			if msColorLabel(l.Name) {
				d.LabelColors[l.Name] = l.Color
			}
			if msLotRE.MatchString(l.Name) && len(d.Labels) < msRawMaxLabels {
				d.Labels[strings.ToUpper(l.Name)] = clipTitle(l.Description)
			}
		}
	}
	if cur := MsStateFromRawNoList(d); cur.Kind == MsWorking || cur.Kind == MsReleasing {
		t := cur.Title
		d.Current = &t
		var closed []ghRawIssue
		if ghJSON(dir, token, &closed, "issue", "list", "--state", "closed", "--milestone", t, "--limit", "500", "--json", "number,title,labels,milestone") == nil {
			for _, i := range closed {
				d.IssuesClosedCurrent = append(d.IssuesClosedCurrent, i.out())
			}
		}
	}
	return d, nil
}

// ReadMilestones : état des milestones du projet, ses PR ouvertes et sa dernière release GitHub (gh), avec son brut (st.Raw). Hors GitHub (origine illisible) : erreur.
func ReadMilestones(dir, token string) (MsState, error) {
	owner, repo, known := GitHubRepoOf(dir) // origine illisible : gh la résout lui-même (remotes), sans fichier partagé faute de dépôt connu
	d, err := ReadMilestonesRaw(dir, token, owner, repo)
	if err != nil {
		return MsState{}, err
	}
	st := MsStateFromRaw(d)
	if known {
		st.Raw = &d
	}
	return st, nil
}

// ReleaseText : dernière release GitHub et sa date ; à défaut (pas encore lue,
// dépôt hors GitHub) le dernier tag git de la branche principale. Un tag local
// différent de la release est signalé (tags non récupérés, ou tag sans release).
func ReleaseText(ms MsState, tag string) string {
	if ms.Release == "" {
		if tag == "" {
			return OrNone(tag)
		}
		return tag + Dim.Render(" (tag git)")
	}
	s := ms.Release
	if !ms.ReleaseAt.IsZero() {
		s += Dim.Render(" GitHub, il y a " + AgeLabel(time.Since(ms.ReleaseAt)))
	}
	if tag != "" && tag != ms.Release {
		s += Yellow.Render(" · tag git " + tag)
	}
	return s
}

func CountPRs(prs []RawPR) (n, drafts int) {
	for _, p := range prs {
		n++
		if p.IsDraft {
			drafts++
		}
	}
	return
}

// WithoutAt : l'état sans l'heure de lecture (pour savoir s'il a changé).
func (s MsState) WithoutAt() MsState {
	s.At = time.Time{}
	s.Raw = nil             // le brut ne dit rien de plus que l'état (#446)
	if len(s.Phases) == 0 { // nil et [] sont le même état (omitempty : le cache JSON relu rend nil) — #365, point 33
		s.Phases = nil
	}
	if len(s.Pending) == 0 {
		s.Pending = nil
	}
	return s
}

// ── affichage (navigateur et vue État) ─────────────────────────────────────

var MsPurple = lipgloss.NewStyle().Foreground(lipgloss.Color("#a371f7"))

// msBar : « ███████░░░  70% 7/10[ titre] », comme le panneau. La barre prend la
// largeur laissée par le pourcentage, le compte et le titre (titre vide : aucun),
// entre msBarMin et msBarMax cellules.
func msBar(r MsRow, width int, title string) string {
	t := r.Open + r.Closed
	tail := fmt.Sprintf(" %3d%%", 0) + fmt.Sprintf(" %d/%d", r.Closed, t)
	if title != "" {
		tail += " " + title
	}
	bw := width - lipgloss.Width(tail)
	bw = max(msBarMin, min(msBarMax, bw))
	n, pct := 0, 0
	if t > 0 {
		n = int(float64(r.Closed)/float64(t)*float64(bw) + 0.5)
		pct = int(float64(r.Closed)/float64(t)*100 + 0.5)
	}
	s := MsPurple.Render(strings.Repeat("█", n)) + Dim.Render(strings.Repeat("░", bw-n)) +
		Bold.Render(fmt.Sprintf(" %3d%%", pct)) + Dim.Render(fmt.Sprintf(" %d/%d", r.Closed, t))
	if title != "" {
		s += " " + title
	}
	return s
}

// msListRows : la liste des milestones ouverts, une ligne chacun, colonnes
// alignées : « v1.2.0 — Titre  n/m  ███░░░░  P% ». Quand la largeur manque, on
// retire dans l'ordre : la barre, puis la fin du titre (« … », la version reste
// entière), puis le pourcentage ; au plus étroit : « v1.2.0 n/m ».
func msListRows(rows []MsRow, width int) []string {
	const pctW = 4 // « 100% »
	titleW, verW, cw := 0, 0, 0
	for _, r := range rows {
		titleW = max(titleW, lipgloss.Width(r.Title))
		if f := strings.Fields(r.Title); len(f) > 0 {
			verW = max(verW, lipgloss.Width(f[0]))
		}
		cw = max(cw, len(fmt.Sprintf("%d/%d", r.Closed, r.Open+r.Closed)))
	}
	bar, pct := 0, true
	switch tail := 1 + cw + 1 + pctW; {
	case titleW+tail+1+msBarMin <= width: // tout tient : la barre prend le reste
		bar = min(msBarMax, width-titleW-tail-1)
	case titleW+tail <= width: // sans barre
	case verW+tail <= width: // titre tronqué
		titleW = width - tail
	default: // sans pourcentage, titre réduit jusqu'à la version
		pct = false
		titleW = max(verW, width-1-cw)
	}
	var out []string
	for _, r := range rows {
		t := r.Open + r.Closed
		n, p := 0, 0
		if t > 0 {
			n = int(float64(r.Closed)/float64(t)*float64(bar) + 0.5)
			p = int(float64(r.Closed)/float64(t)*100 + 0.5)
		}
		title := r.Title
		if lipgloss.Width(title) > titleW {
			// tronqué ; s'il ne reste que la version (et un « — »), la version seule
			ver := strings.Fields(title)[0]
			title = ansi.Truncate(title, titleW, "…")
			if titleW < lipgloss.Width(ver)+2 || strings.TrimRight(strings.TrimSuffix(title, "…"), " —–-") == ver {
				title = ver
			}
		}
		s := PadRight(title, titleW) + Dim.Render(" "+fmt.Sprintf("%*s", cw, fmt.Sprintf("%d/%d", r.Closed, t)))
		if bar > 0 {
			s += " " + MsPurple.Render(strings.Repeat("█", n)) + Dim.Render(strings.Repeat("░", bar-n))
		}
		if pct {
			s += Bold.Render(fmt.Sprintf(" %3d%%", p))
		}
		out = append(out, s)
	}
	return out
}

// MsLines : milestone en cours et son avancement (titre, barre, phases), ou
// liste des milestones ouverts quand aucun n'est en cours ; nil sans milestone.
// width : largeur disponible (les barres s'y adaptent).
func MsLines(st MsState, width int) []string {
	switch st.Kind {
	case MsWorking:
		l := []string{Yellow.Render("⚑ ") + Cyan.Render(st.Title), msBar(st.MsRow, width, "")}
		var ph []string
		for _, p := range st.Phases {
			s := fmt.Sprintf("%s %d", strings.ToLower(p.Name), p.N)
			if p.Name == msNoPhase {
				s = Dim.Render(s)
			}
			ph = append(ph, s)
		}
		if len(ph) > 0 {
			l = append(l, strings.Join(ph, Dim.Render(" · ")))
		}
		if st.Blocked > 0 {
			l = append(l, Red.Render(fmt.Sprintf("⛔ %d bloquée(s)", st.Blocked)))
		}
		return l
	case MsReleasing:
		return []string{Orange.Render("⚑ ") + Cyan.Render(st.Title) + Orange.Render(" — à publier"), msBar(st.MsRow, width, "")}
	case MsIdle:
		l := []string{Dim.Render("⚑ aucun milestone en cours")}
		rows := st.Pending
		if len(rows) > msMaxRows {
			rows = rows[:msMaxRows]
		}
		l = append(l, msListRows(rows, width)...)
		if n := len(st.Pending) - len(rows); n > 0 {
			l = append(l, Dim.Render(fmt.Sprintf("  … %d autre(s)", n)))
		}
		return l
	case MsDone:
		return []string{Green.Render("⚑ "+st.Title+" publié") + Dim.Render(" (il y a "+AgeLabel(time.Since(st.DoneAt))+")")}
	}
	return nil
}

// ── cache disque : partagé avec la vue État, badges dès le lancement ───────

var msCacheMu sync.Mutex

func MsCachePath() string {
	if CacheDirOverride() != "" { // CL_CACHE_DIR : le cache des milestones y est aussi (#169)
		return filepath.Join(CacheDir(), "milestones-v2.json")
	}
	base := os.Getenv("XDG_CACHE_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".cache")
	}
	return filepath.Join(base, "claude-launcher-ng2", "milestones-v2.json")
}

func ReadMsCache() map[string]MsState {
	out := map[string]MsState{}
	if b, err := os.ReadFile(MsCachePath()); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

func WriteMsCache(m map[string]MsState) {
	msCacheMu.Lock()
	defer msCacheMu.Unlock()
	b, err := json.Marshal(m)
	if err != nil {
		return
	}
	p := MsCachePath()
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	tmp := p + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, p)
	}
	_ = os.Remove(filepath.Join(filepath.Dir(p), "milestones.json")) // format v4.6.0
}

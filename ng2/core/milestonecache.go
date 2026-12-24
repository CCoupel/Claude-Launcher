package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Source partagée des milestones d'un dépôt (#446 ; contracts/milestones-cache.md) : une réponse BRUTE par dépôt dans le dossier commun du compte
// ($CLAUDE_CONFIG_DIR/claude-launcher-cache/milestones/<owner>__<repo>.json), relevée par le premier qui en a besoin, lue par tous (carte, coque, badge,
// plus tard le panneau). Modèle : usage.json.

const (
	// MsRawSchema : version du format brut.
	MsRawSchema = 1
	// MsRawFresh : un relevé périodique n'est fait que si le fichier a plus de 1,5 × 5 min.
	MsRawFresh = MsRefresh * 3 / 2
	// MsRawErrBackoff : recul commun après un échec (`.err`).
	MsRawErrBackoff = MsRefresh
	msRawMaxFile    = 1 << 20
	msRawMaxIssues  = 500
	msRawMaxLabels  = 200
	msRawMaxPRs     = 200
	msRawMaxMs      = 100
	msRawMaxTitle   = 200
)

// RawMsMilestone : un milestone GitHub tel que l'API le rend.
type RawMsMilestone struct {
	Number       int     `json:"number,omitempty"` // numéro GitHub (relevé REST des issues fermées) ; absent d'un fichier du panneau
	Title        string  `json:"title"`
	State        string  `json:"state"`
	OpenIssues   int     `json:"open_issues"`
	ClosedIssues int     `json:"closed_issues"`
	DueOn        *string `json:"due_on"`
	ClosedAt     *string `json:"closed_at"`
	Description  string  `json:"description,omitempty"`
}

// RawMsIssue : une issue (labels par nom).
type RawMsIssue struct {
	Number    int      `json:"number"`
	Title     string   `json:"title"`
	Labels    []string `json:"labels"`
	Milestone *string  `json:"milestone"`
}

// RawMsPR : une PR ouverte.
type RawMsPR struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Draft  bool   `json:"draft"`
}

// RawMsRelease : dernière release publiée.
type RawMsRelease struct {
	Tag         string `json:"tag"`
	PublishedAt string `json:"published_at"`
}

// RawMsData : le format brut partagé (schéma 1).
type RawMsData struct {
	Schema              int               `json:"schema"`
	Repo                string            `json:"repo"`
	FetchedAt           string            `json:"fetched_at"`
	By                  string            `json:"by"`
	Milestones          []RawMsMilestone  `json:"milestones"`
	IssuesOpen          []RawMsIssue      `json:"issues_open"`
	IssuesClosedCurrent []RawMsIssue      `json:"issues_closed_current"`
	Current             *string           `json:"current"`
	Labels              map[string]string `json:"labels"`
	LabelColors         map[string]string `json:"label_colors"` // label de phase ou LOT-* → rrggbb (couleur GitHub) ; absent : repli sur le thème côté interface
	PRsOpen             []RawMsPR         `json:"prs_open"`
	Release             *RawMsRelease     `json:"release"`
}

var msColorRE = regexp.MustCompile(`^[0-9a-fA-F]{6}$`)

// cleanLabelColors : ne garde que les couleurs rrggbb valides (jamais une chaîne libre vers l'interface).
func cleanLabelColors(m map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		if msColorRE.MatchString(v) && len(out) < msRawMaxLabels {
			out[k] = strings.ToLower(v)
		}
	}
	return out
}

const msTimeLayout = "2006-01-02T15:04:05.000Z"

// FetchedTime : l'instant du relevé (zéro si illisible).
func (d RawMsData) FetchedTime() time.Time {
	t, err := time.Parse(time.RFC3339Nano, d.FetchedAt)
	if err != nil {
		return time.Time{}
	}
	return t
}

// ValidMsRepoNames : propriétaire et dépôt admis dans un nom de fichier.
func ValidMsRepoNames(owner, repo string) bool {
	for _, s := range []string{owner, repo} {
		if !ghNameRE.MatchString(s) || s == "." || s == ".." {
			return false
		}
	}
	return true
}

// MsRawDir : dossier des fichiers bruts (commun au compte).
func MsRawDir() string { return filepath.Join(sharedUsageDir(), "milestones") }

// MsRawPath : le fichier du dépôt ; "" si les noms sont invalides.
func MsRawPath(owner, repo string) string {
	if !ValidMsRepoNames(owner, repo) {
		return ""
	}
	return filepath.Join(MsRawDir(), owner+"__"+repo+".json")
}

func clipTitle(s string) string {
	if r := []rune(s); len(r) > msRawMaxTitle {
		return string(r[:msRawMaxTitle])
	}
	return s
}

// ParseMsRaw : valide un fichier brut (octets) pour le dépôt owner/repo : schéma, dépôt, bornes. Toute irrégularité : erreur (l'appelant IGNORE le fichier, jamais une
// erreur affichée). Les titres trop longs sont tronqués.
func ParseMsRaw(b []byte, owner, repo string) (RawMsData, error) {
	var d RawMsData
	if len(b) == 0 || len(b) > msRawMaxFile {
		return d, errors.New("taille invalide")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	if err := dec.Decode(&d); err != nil {
		return RawMsData{}, errors.New("JSON invalide")
	}
	if d.Schema != MsRawSchema {
		return RawMsData{}, errors.New("schéma inconnu")
	}
	if !strings.EqualFold(d.Repo, owner+"/"+repo) {
		return RawMsData{}, errors.New("autre dépôt")
	}
	if d.FetchedTime().IsZero() {
		return RawMsData{}, errors.New("fetched_at illisible")
	}
	if len(d.Milestones) > msRawMaxMs || len(d.IssuesOpen) > msRawMaxIssues || len(d.IssuesClosedCurrent) > msRawMaxIssues ||
		len(d.Labels) > msRawMaxLabels || len(d.LabelColors) > msRawMaxLabels || len(d.PRsOpen) > msRawMaxPRs {
		return RawMsData{}, errors.New("bornes dépassées")
	}
	d.LabelColors = cleanLabelColors(d.LabelColors)
	for i := range d.Milestones {
		d.Milestones[i].Title = clipTitle(d.Milestones[i].Title)
	}
	for _, l := range [][]RawMsIssue{d.IssuesOpen, d.IssuesClosedCurrent} {
		for i := range l {
			l[i].Title = clipTitle(l[i].Title)
		}
	}
	return d, nil
}

// ReadMsRaw : le fichier brut du dépôt, validé ; ok faux : absent ou ignoré. mtime : date du fichier.
func ReadMsRaw(owner, repo string) (d RawMsData, mtime time.Time, ok bool) {
	p := MsRawPath(owner, repo)
	if p == "" {
		return d, mtime, false
	}
	fi, err := os.Lstat(p)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > msRawMaxFile {
		return d, mtime, false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return d, mtime, false
	}
	d, err = ParseMsRaw(b, owner, repo)
	if err != nil {
		return RawMsData{}, time.Time{}, false
	}
	return d, fi.ModTime(), true
}

// WriteMsRaw : écriture atomique ; le fetched_at le PLUS RÉCENT gagne (un écrivain lent ne remplace pas un fichier plus récent). Un relevé réussi retire `.err`. Rend si le fichier a été écrit.
var msRawWriteMu sync.Mutex // sérialise « lire la date en place puis écrire » : deux écrivains du processus ne s'écrasent pas (entre processus : dernier écrit, corrigé au relevé suivant)

func WriteMsRaw(d RawMsData) (bool, error) {
	msRawWriteMu.Lock()
	defer msRawWriteMu.Unlock()
	owner, repo, ok := strings.Cut(d.Repo, "/")
	p := MsRawPath(owner, repo)
	if !ok || p == "" {
		return false, errors.New("dépôt invalide")
	}
	if cur, _, have := ReadMsRaw(owner, repo); have && cur.FetchedTime().After(d.FetchedTime()) {
		return false, nil
	}
	d.Schema = MsRawSchema
	b, err := json.Marshal(d)
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return false, err
	}
	if err := WriteFileAtomic(p, b, 0o644); err != nil {
		return false, err
	}
	_ = os.Remove(p + ".err")
	return true, nil
}

// MsRawErr : dernier échec du dépôt (texte) et sa date ; vide : aucun. Une date FUTURE est l'heure d'un nouvel essai imposée par GitHub.
func MsRawErr(owner, repo string) (msg string, at time.Time) {
	p := MsRawPath(owner, repo)
	if p == "" {
		return "", time.Time{}
	}
	fi, err := os.Stat(p + ".err")
	if err != nil {
		return "", time.Time{}
	}
	b, _ := os.ReadFile(p + ".err")
	return strings.TrimSpace(string(b)), fi.ModTime()
}

// WriteMsRawErr : note l'échec (texte nettoyé) ; until non nul (futur) : délai imposé par GitHub — la date du fichier est cette heure.
func WriteMsRawErr(owner, repo, msg string, until time.Time) {
	p := MsRawPath(owner, repo)
	if p == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if WriteFileAtomic(p+".err", []byte(ScrubMessage(msg)+"\n"), 0o644) != nil {
		return
	}
	if !until.IsZero() {
		_ = os.Chtimes(p+".err", until, until)
	}
}

// MsRawNeedsFetch : le relevé PÉRIODIQUE est dû — fichier absent ou plus vieux que MsRawFresh, et ni `.err` récent (MsRawErrBackoff) ni délai GitHub en cours.
func MsRawNeedsFetch(owner, repo string, now time.Time) bool {
	if _, mt, ok := ReadMsRaw(owner, repo); ok && now.Sub(mt) < MsRawFresh {
		return false
	}
	if _, at := MsRawErr(owner, repo); !at.IsZero() && (at.After(now) || now.Sub(at) < MsRawErrBackoff) {
		return false
	}
	return true
}

// NowMs : fetched_at du format (UTC, millisecondes).
func NowMs(t time.Time) string { return t.UTC().Format(msTimeLayout) }

// MsStateFromRaw : l'état affiché (badge, coque, carte) d'un fichier brut, avec l'arbre `List`.
func MsStateFromRaw(d RawMsData) MsState {
	st := MsStateFromRawNoList(d)
	st.List = BuildMsList(d)
	return st
}

// MsStateFromRawNoList : MsStateFromRaw sans l'arbre.
func MsStateFromRawNoList(d RawMsData) MsState {
	ms := make([]rawMilestone, 0, len(d.Milestones))
	for _, m := range d.Milestones {
		rm := rawMilestone{Title: m.Title, State: m.State, Open: m.OpenIssues, Closed: m.ClosedIssues}
		if m.DueOn != nil {
			rm.DueOn = *m.DueOn
		}
		if m.ClosedAt != nil {
			if t, err := time.Parse(time.RFC3339, *m.ClosedAt); err == nil {
				rm.ClosedAt = t
			}
		}
		ms = append(ms, rm)
	}
	issues := make([]rawIssue, 0, len(d.IssuesOpen))
	for _, i := range d.IssuesOpen {
		ri := rawIssue{}
		for _, l := range i.Labels {
			ri.Labels = append(ri.Labels, struct {
				Name string `json:"name"`
			}{l})
		}
		if i.Milestone != nil {
			ri.Milestone = &struct {
				Title string `json:"title"`
			}{*i.Milestone}
		}
		issues = append(issues, ri)
	}
	st := milestoneState(ms, issues)
	for _, p := range d.PRsOpen {
		st.PRs++
		if p.Draft {
			st.Drafts++
		}
	}
	if d.Release != nil && d.Release.Tag != "" {
		st.Release = d.Release.Tag
		if t, err := time.Parse(time.RFC3339, d.Release.PublishedAt); err == nil {
			st.ReleaseAt = t
		}
	}
	st.At = d.FetchedTime()
	st.By = d.By
	st.Colors = d.LabelColors
	return st
}

// MsForDir : l'état des milestones du projet dir d'après le fichier PARTAGÉ de son dépôt (aucun appel réseau) ; à défaut, le cache historique milestones-v2.json (repli une version,
// #446). ok faux : rien de connu.
func MsForDir(dir string) (MsState, bool) {
	if owner, repo, ok := GitHubRepoOf(dir); ok {
		if d, _, have := ReadMsRaw(owner, repo); have {
			return MsStateFromRaw(d), true
		}
	}
	if st, ok := ReadMsCache()[dir]; ok {
		return st, true
	}
	return MsState{}, false
}

// RefreshMsDir : relève les milestones du projet dir par gh quand c'est dû — fichier absent ou périmé (1,5 × 5 min), ni `.err` récent ni délai GitHub — ou toujours si force
// (⟳ : seul un délai GitHub est respecté). Le brut est écrit dans le fichier partagé (atomique, le plus récent gagne) ; un échec est noté dans `.err`. Rend l'état connu
// (relevé ou fichier existant) ; err : l'échec du relevé tenté (l'état rendu est alors le dernier connu, ok faux s'il n'y en a pas).
func RefreshMsDir(dir, token string, force bool, now time.Time) (MsState, bool, error) {
	owner, repo, ok := GitHubRepoOf(dir)
	if !ok {
		st, have := MsForDir(dir)
		return st, have, nil
	}
	if force {
		if _, at := MsRawErr(owner, repo); at.After(now) { // délai imposé par GitHub : jamais contourné
			st, have := MsForDir(dir)
			return st, have, errors.New("quota GitHub : nouvel essai possible vers " + at.Local().Format("15:04"))
		}
	} else if !MsRawNeedsFetch(owner, repo, now) {
		st, have := MsForDir(dir)
		return st, have, nil
	}
	MsSem <- struct{}{}
	d, err := ReadMilestonesRaw(dir, token, owner, repo)
	<-MsSem
	if err != nil {
		WriteMsRawErr(owner, repo, err.Error(), time.Time{})
		st, have := MsForDir(dir)
		return st, have, err
	}
	_, _ = WriteMsRaw(d)
	st := MsStateFromRaw(d)
	st.Raw = &d
	return st, true, nil
}

// RetireMsCacheV2 : efface milestones-v2.json quand chaque projet de dirs est couvert par un fichier partagé (ou n'est pas sur GitHub) — le repli d'une version n'a plus d'objet (#446).
func RetireMsCacheV2(dirs []string) {
	if _, err := os.Stat(MsCachePath()); err != nil {
		return
	}
	for _, d := range dirs {
		if owner, repo, ok := GitHubRepoOf(d); ok {
			if _, _, have := ReadMsRaw(owner, repo); !have {
				return
			}
		}
	}
	msCacheMu.Lock()
	defer msCacheMu.Unlock()
	_ = os.Remove(MsCachePath())
}

// MsMtimeForDir : date du fichier partagé du dépôt du projet dir (zéro : aucun) — les lecteurs ne relisent que si elle a changé.
func MsMtimeForDir(dir string) time.Time {
	owner, repo, ok := GitHubRepoOf(dir)
	if !ok {
		return time.Time{}
	}
	if fi, err := os.Stat(MsRawPath(owner, repo)); err == nil {
		return fi.ModTime()
	}
	return time.Time{}
}

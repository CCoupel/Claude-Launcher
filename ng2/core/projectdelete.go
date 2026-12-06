package core

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"claude-launcher-ng2/platform"
)

// ── Suppression d'un projet (#344, contracts/project-delete.md) ────────────────────────────────────────────
//
// UNE seule suppression : la logique ci-dessous ne connaît ni rôle ni backend. Ce qui varie (où le dossier est lisible, quel objet
// d'exécution existe, quelles entrées du launcher) est injecté par DeleteTarget.

// Messages de refus (texte dit à l'utilisateur).
var (
	ErrDeleteSession = errors.New("Ferme le projet avant de le supprimer")
	ErrDeleteToken   = errors.New("vérifie à nouveau le projet")
	ErrDeleteChanged = errors.New("l'état du projet a changé : vérifie à nouveau")
)

const (
	deleteTokenTTL   = 5 * time.Minute
	deleteGitTimeout = 30 * time.Second
	deleteGitMaxOut  = 64 << 10
	deleteDirtyNames = 20
)

// DeleteFS : accès au dossier du projet LÀ OÙ il est lisible, sous l'identité qui exécute le projet (conteneur) ou en local. Toutes les
// méthodes reçoivent des chemins construits par le launcher, jamais par le client.
type DeleteFS interface {
	// Run : commande fixe (argv, jamais un shell), env en plus d'un environnement vide ; sortie bornée à deleteGitMaxOut.
	Run(ctx context.Context, env []string, argv ...string) ([]byte, error)
	// Lstat : nature du chemin sans suivre les liens : "dir", "file", "link", "" (absent). mod : date de modification (zéro si absent).
	Lstat(ctx context.Context, path string) (kind string, mod time.Time, err error)
	ReadFile(ctx context.Context, path string, max int) ([]byte, error)
	Realpath(ctx context.Context, path string) (string, error)
	// RemoveAll : suppression récursive sans suivre les liens ni changer de système de fichiers.
	RemoveAll(ctx context.Context, path string) error
}

// DeleteTarget : ce que la suppression doit savoir d'un projet.
type DeleteTarget struct {
	ID      string   // identité de l'appelant + projet (jeton lié)
	Name    string   // nom du projet (saisie de confirmation)
	Dir     string   // chemin du dossier tel que le voit FS
	Roots   []string // racines de projets (jamais supprimées, ni contenues dans le dossier)
	Protect []string // chemins à ne jamais contenir (launcher, config)
	State   string   // running | files | stopped | host
	Session func() bool
	// With : exécute fn avec le FS du projet. Projet fermé en conteneur : WithFilesAction (op read / write) ; local : appel direct.
	With func(ctx context.Context, op FilesOp, fn func(context.Context, DeleteFS) error) error
	// ValidName : règles de nom du projet (message de refus, "" = valide) ; nil : règles génériques de GuardDeleteDir.
	ValidName func(name string) string
	// Lock : verrou du projet (déplacer / recréer) ; nil : aucun.
	Lock func() (unlock func(), err error)
	// RemoveObject : objet d'exécution (nil : sans objet). Idempotent : objet absent = succès. Jamais `-v`, jamais PVC ni volume.
	RemoveObject func(ctx context.Context) error
	// PurgeEntries : entrées du launcher qui existent pour ce projet.
	PurgeEntries func() error
	// Depth : nombre de segments exigé entre la racine et le dossier (espace utilisateur : 2, <catégorie>/<projet>) ; 0 : libre.
	Depth int
	// Keep / Remove : listes montrées à l'interface (« supprimé » / « conservé »).
	Keep, Remove []DeleteItem
}

// DeleteItem : une ligne des listes « supprimé / conservé ». Optional : supprimé seulement avec deleteStorage.
type DeleteItem struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Optional bool   `json:"optional,omitempty"`
}

// ── git durci ───────────────────────────────────────────────────────────────

// GitCheck : état « tout est poussé » d'après le dernier état connu du remote (aucun réseau, aucun jeton).
type GitCheck struct {
	Checked        bool       `json:"checked"`
	Reason         string     `json:"reason,omitempty"`
	Dirty          []string   `json:"dirty"`
	DirtyCount     int        `json:"dirtyCount"`
	UntrackedCount int        `json:"untrackedCount"`
	Unpushed       []Unpushed `json:"unpushed"`
	NoUpstream     []string   `json:"noUpstream"`
	Stash          int        `json:"stash"`
	Remote         string     `json:"remote"` // ok | none
	FetchedAt      *time.Time `json:"fetchedAt"`
}

// Unpushed : branche en avance sur son suivi.
type Unpushed struct {
	Branch string `json:"branch"`
	Ahead  int    `json:"ahead"`
}

// Clean : vérifié et rien à signaler.
func (g GitCheck) Clean() bool {
	return g.Checked && g.DirtyCount == 0 && g.UntrackedCount == 0 && len(g.Unpushed) == 0 && len(g.NoUpstream) == 0 && g.Stash == 0 && g.Remote == "ok"
}

// Summary : « clean » | « unverified » | « impossible:<raison> » (audit : jamais de nom ni de contenu).
func (g GitCheck) Summary() string {
	switch {
	case !g.Checked:
		return "impossible:" + g.Reason
	case g.Clean():
		return "clean"
	}
	return "unverified"
}

// Fingerprint : empreinte de tout le résultat (un changement entre l'affichage et la confirmation la change).
func (g GitCheck) Fingerprint() string {
	b, _ := json.Marshal(g)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// gitHardEnv : variables toujours posées (le dépôt est du contenu non fiable).
func gitHardEnv(devNull string) []string {
	return []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + devNull, "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "GIT_PAGER=cat"}
}

// gitArgv : git durci dans dir.
func gitArgv(dir, devNull string, args ...string) []string {
	a := []string{"git", "-C", dir, "-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + devNull, "-c", "core.untrackedCache=false", "-c", "diff.ignoreSubmodules=all"}
	return append(a, args...)
}

// GitConfigExecutable : la configuration du dépôt (lue comme un fichier) déclare-t-elle une clé qui exécute une commande ?
func GitConfigExecutable(cfg string) (bool, string) {
	section, sub := "", ""
	sc := bufio.NewScanner(strings.NewReader(cfg))
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" || l[0] == '#' || l[0] == ';' {
			continue
		}
		if l[0] == '[' {
			end := strings.Index(l, "]")
			if end < 0 {
				return true, "configuration git illisible"
			}
			head := l[1:end]
			section, sub = head, ""
			if i := strings.IndexAny(head, " \t"); i >= 0 {
				section, sub = head[:i], strings.Trim(strings.TrimSpace(head[i:]), `"`)
			}
			// ancienne syntaxe `[filter.x]` : la section est le segment avant le premier « . » (git la lit ainsi)
			section = strings.SplitN(strings.ToLower(section), ".", 2)[0]
			_ = sub
			if section == "include" || section == "includeif" {
				return true, "configuration git du dépôt exécutable"
			}
			l = strings.TrimSpace(l[end+1:]) // une clé peut suivre l'en-tête sur la même ligne
			if l == "" {
				continue
			}
		}
		key := l
		if i := strings.IndexAny(l, "= \t"); i >= 0 {
			key = l[:i]
		}
		key = strings.ToLower(key)
		switch {
		case section == "filter" && (key == "clean" || key == "smudge" || key == "process"),
			section == "core" && (key == "fsmonitor" || key == "sshcommand"),
			section == "diff" && (key == "textconv" || key == "external"):
			return true, "configuration git du dépôt exécutable"
		}
	}
	return false, ""
}

// devNullOf : « fichier nul » du système où git s'exécute (le FS d'un conteneur Linux : /dev/null, même si le hub est Windows).
func devNullOf(fs DeleteFS) string {
	if d, ok := fs.(interface{ DevNullPath() string }); ok {
		return d.DevNullPath()
	}
	return "/dev/null"
}

// CheckGit : vérification git SANS réseau ni jeton, dans dir, par fs. Jamais d'erreur : `Checked:false` et la raison.
func CheckGit(ctx context.Context, fs DeleteFS, dir string) GitCheck {
	g := GitCheck{Dirty: []string{}, Unpushed: []Unpushed{}, NoUpstream: []string{}, Remote: "none"}
	bad := func(r string) GitCheck { g.Checked, g.Reason = false, r; return g }
	kind, _, err := fs.Lstat(ctx, dir)
	if err != nil {
		return bad("dossier illisible")
	}
	if kind == "" {
		return bad("dossier absent")
	}
	gd := dir + "/.git"
	switch k, _, err := fs.Lstat(ctx, gd); {
	case err != nil:
		return bad("dossier illisible")
	case k != "dir":
		return bad("pas un dépôt git")
	}
	cfg, err := fs.ReadFile(ctx, gd+"/config", 1<<20)
	if err != nil {
		if k, _, e := fs.Lstat(ctx, gd+"/config"); e == nil && k == "" { // `.git` sans configuration : pas un dépôt
			return bad("pas un dépôt git")
		}
		return bad("configuration git illisible")
	}
	if exec, why := GitConfigExecutable(string(cfg)); exec {
		return bad(why)
	}
	dn := devNullOf(fs)
	env := gitHardEnv(dn)
	run := func(args ...string) ([]byte, error) {
		c, cancel := context.WithTimeout(ctx, deleteGitTimeout)
		defer cancel()
		return fs.Run(c, env, gitArgv(dir, dn, args...)...)
	}
	out, err := run("status", "--porcelain=v1", "--untracked-files=normal", "--no-renames")
	if err != nil {
		if _, perr := run("rev-parse", "--git-dir"); perr != nil && !errors.Is(perr, context.DeadlineExceeded) && gitFailReason(perr) != "git absent" {
			return bad("pas un dépôt git") // `.git` inutilisable (sans HEAD, vide) : git ne reconnaît pas le dossier
		}
		return bad(gitFailReason(err))
	}
	for _, l := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if len(l) < 4 {
			continue
		}
		if strings.HasPrefix(l, "??") {
			g.UntrackedCount++
			continue
		}
		g.DirtyCount++
		if len(g.Dirty) < deleteDirtyNames {
			g.Dirty = append(g.Dirty, l[3:])
		}
	}
	out, err = run("for-each-ref", "--format=%(refname:short)%09%(upstream:short)%09%(upstream:track)", "refs/heads")
	if err != nil {
		return bad(gitFailReason(err))
	}
	for _, l := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if l == "" {
			continue
		}
		f := strings.Split(l, "\t")
		for len(f) < 3 {
			f = append(f, "")
		}
		switch {
		case f[1] == "" || strings.Contains(f[2], "gone"):
			g.NoUpstream = append(g.NoUpstream, f[0])
		default:
			if n := aheadOf(f[2]); n > 0 {
				g.Unpushed = append(g.Unpushed, Unpushed{Branch: f[0], Ahead: n})
			}
		}
	}
	out, err = run("stash", "list")
	if err != nil {
		return bad(gitFailReason(err))
	}
	for _, l := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(l) != "" {
			g.Stash++
		}
	}
	out, err = run("remote")
	if err != nil {
		return bad(gitFailReason(err))
	}
	if strings.TrimSpace(string(out)) != "" {
		g.Remote = "ok"
	}
	if k, mod, e := fs.Lstat(ctx, gd+"/FETCH_HEAD"); e == nil && k == "file" {
		t := mod.UTC()
		g.FetchedAt = &t
	}
	g.Checked = true
	return g
}

func gitFailReason(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "délai dépassé"
	}
	var ee *exec.Error
	if errors.As(err, &ee) {
		return "git absent"
	}
	if strings.Contains(err.Error(), "executable file not found") || strings.Contains(err.Error(), "not found") && strings.Contains(err.Error(), "git") {
		return "git absent"
	}
	return "git a échoué"
}

// aheadOf : « [ahead 2] », « [ahead 1, behind 3] » → 2, 1 ; autre → 0.
func aheadOf(track string) int {
	i := strings.Index(track, "ahead ")
	if i < 0 {
		return 0
	}
	s := track[i+len("ahead "):]
	j := 0
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	n, _ := strconv.Atoi(s[:j])
	return n
}

// ── garde du dossier ────────────────────────────────────────────────────────

// GuardDeleteDir : refus nommé tant qu'une condition manque ; "" = suppression permise.
func GuardDeleteDir(ctx context.Context, fs DeleteFS, dir string, roots, protect []string) error {
	return GuardDeleteDirDepth(ctx, fs, dir, roots, protect, 0)
}

// GuardDeleteDirDepth : GuardDeleteDir qui impose, si depth > 0, exactement depth segments sous la racine (jamais une catégorie entière).
func GuardDeleteDirDepth(ctx context.Context, fs DeleteFS, dir string, roots, protect []string, depth int) error {
	if dir == "" || !strings.HasPrefix(dir, "/") && !filepath.IsAbs(dir) {
		return errors.New("garde du dossier : chemin non absolu")
	}
	if filepath.Clean(dir) != dir || strings.Contains(dir, "\x00") || strings.Contains(dir, "..") {
		return errors.New("garde du dossier : chemin non canonique")
	}
	under := false
	for _, r := range roots {
		rc := filepath.Clean(r)
		if dir == rc {
			return errors.New("garde du dossier : c'est une racine de projets")
		}
		if rel, err := filepath.Rel(rc, dir); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			if depth > 0 && len(strings.Split(filepath.ToSlash(rel), "/")) != depth {
				return errors.New("garde du dossier : le dossier n'est pas à la profondeur d'un projet")
			}
			under = true
		}
		if rel, err := filepath.Rel(dir, rc); err == nil && !strings.HasPrefix(rel, "..") {
			return errors.New("garde du dossier : il contient une racine de projets")
		}
	}
	if !under {
		return errors.New("garde du dossier : hors des racines de projets")
	}
	for _, p := range protect {
		if p == "" {
			continue
		}
		if rel, err := filepath.Rel(dir, filepath.Clean(p)); err == nil && !strings.HasPrefix(rel, "..") {
			return errors.New("garde du dossier : il contient le launcher")
		}
	}
	if base := filepath.Base(dir); base == "." || base == ".." || base == "" || strings.ContainsAny(base, "\\\x00\n\r\t") {
		return errors.New("garde du dossier : nom de projet invalide")
	}
	kind, _, err := fs.Lstat(ctx, dir)
	if err != nil {
		return errors.New("garde du dossier : dossier illisible")
	}
	if kind == "link" {
		return errors.New("garde du dossier : le dossier est un lien")
	}
	rp, err := fs.Realpath(ctx, dir)
	if err != nil {
		return errors.New("garde du dossier : chemin réel illisible")
	}
	if rp != dir {
		return errors.New("garde du dossier : le chemin passe par un lien (" + rp + ")")
	}
	return nil
}

// ── jeton à usage unique ────────────────────────────────────────────────────

type deleteTok struct {
	id, fp string
	exp    time.Time
}

var (
	deleteTokMu sync.Mutex
	deleteToks  = map[string]deleteTok{}
	deleteNow   = time.Now // variable : tests
)

func newDeleteToken(id, fp string) string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	t := hex.EncodeToString(b)
	deleteTokMu.Lock()
	defer deleteTokMu.Unlock()
	now := deleteNow()
	for k, v := range deleteToks { // balayage des périmés
		if now.After(v.exp) {
			delete(deleteToks, k)
		}
	}
	for k, v := range deleteToks { // un seul jeton vivant par projet et identité
		if v.id == id {
			delete(deleteToks, k)
		}
	}
	deleteToks[t] = deleteTok{id: id, fp: fp, exp: now.Add(deleteTokenTTL)}
	return t
}

// takeDeleteToken : consomme le jeton (rejeu impossible) ; rend l'empreinte liée.
func takeDeleteToken(tok, id string) (string, error) {
	deleteTokMu.Lock()
	defer deleteTokMu.Unlock()
	v, ok := deleteToks[tok]
	delete(deleteToks, tok)
	if !ok || v.id != id || deleteNow().After(v.exp) {
		return "", ErrDeleteToken
	}
	return v.fp, nil
}

// ── lecture ─────────────────────────────────────────────────────────────────

// DeleteInfoResult : réponse de projectDeleteInfo.
type DeleteInfoResult struct {
	State   string       `json:"state"`
	Session bool         `json:"session"`
	Storage string       `json:"storage"`
	Git     *GitCheck    `json:"git"`
	Keep    []DeleteItem `json:"keep"`
	Remove  []DeleteItem `json:"remove"`
	Token   string       `json:"token"`
	Note    string       `json:"note"`
}

const deleteStaleNote = "comparaison avec le dernier état connu du remote : un push fait ailleurs ou un remote changé depuis n'est pas vu"

// DeleteInfo : état, session, git durci, listes, jeton. Une session existante : aucune lecture, aucun jeton.
func DeleteInfo(ctx context.Context, t DeleteTarget) (DeleteInfoResult, error) {
	r := DeleteInfoResult{State: t.State, Storage: t.Dir, Keep: nonNilItems(t.Keep), Remove: nonNilItems(t.Remove), Note: deleteStaleNote}
	if t.Session != nil && t.Session() {
		r.Session = true
		return r, nil
	}
	var g GitCheck
	err := t.With(ctx, FilesRead, func(c context.Context, fs DeleteFS) error {
		g = CheckGit(c, fs, t.Dir)
		return nil
	})
	if err != nil { // état transitoire impossible (gardes du stockage, délai, plafond) : « vérification impossible » + la raison
		g = GitCheck{Dirty: []string{}, Unpushed: []Unpushed{}, NoUpstream: []string{}, Remote: "none", Reason: deleteReason(err)}
	}
	r.Git = &g
	r.Token = newDeleteToken(t.ID, g.Fingerprint())
	return r, nil
}

func nonNilItems(l []DeleteItem) []DeleteItem {
	if l == nil {
		return []DeleteItem{}
	}
	return l
}

func deleteReason(err error) string {
	if errors.Is(err, ErrFilesProjectOpen) {
		return "Ferme le projet avant de le supprimer"
	}
	return ScrubMessage(firstLine("", err))
}

// ── suppression ─────────────────────────────────────────────────────────────

// DeleteRequest : arguments de projectDelete.
type DeleteRequest struct {
	Token            string
	DeleteStorage    bool
	AcceptUnverified bool
	ConfirmName      string
}

// DeleteStep : une étape du job.
type DeleteStep struct {
	Name string `json:"name"`
	OK   bool   `json:"ok"`
	Skip bool   `json:"skipped,omitempty"`
	Msg  string `json:"msg,omitempty"`
}

// DeleteResult : réponse de projectDelete et matière de l'audit (aucun nom de fichier, de branche ni contenu).
type DeleteResult struct {
	OK    bool         `json:"ok"`
	Steps []DeleteStep `json:"steps"`
	Msg   string       `json:"msg,omitempty"`
	Git   string       `json:"-"` // Summary()
}

func (r *DeleteResult) step(name string, err error, skipped bool) bool {
	s := DeleteStep{Name: name, OK: err == nil, Skip: skipped && err == nil}
	if err != nil {
		s.Msg = ScrubMessage(err.Error())
	}
	r.Steps = append(r.Steps, s)
	return err == nil
}

func (r DeleteResult) refuse(err error) DeleteResult {
	r.OK, r.Msg = false, err.Error()
	return r
}

// Delete : ordre du contrat §2.6. Un échec sur le dossier arrête la suite (l'objet est gardé) ; relancer saute les étapes faites.
func Delete(ctx context.Context, t DeleteTarget, req DeleteRequest) DeleteResult {
	res := DeleteResult{Steps: []DeleteStep{}}
	if t.Lock != nil {
		unlock, err := t.Lock()
		if err != nil {
			return res.refuse(err)
		}
		defer unlock()
	}
	if t.Session != nil && t.Session() {
		return res.refuse(ErrDeleteSession)
	}
	fp, err := takeDeleteToken(req.Token, t.ID)
	if err != nil {
		return res.refuse(err)
	}
	// re-vérification (git recalculé, garde, validations, suppression du dossier) dans UN cycle d'action
	dirErr := error(nil)
	err = t.With(ctx, FilesWrite, func(c context.Context, fs DeleteFS) error {
		g := CheckGit(c, fs, t.Dir)
		res.Git = g.Summary()
		if g.Fingerprint() != fp {
			dirErr = ErrDeleteChanged
			return nil
		}
		if !g.Clean() && !req.AcceptUnverified {
			dirErr = errors.New("ce qui n'est pas poussé (ou n'a pas pu être vérifié) doit être accepté")
			return nil
		}
		if req.DeleteStorage && !g.Clean() && req.ConfirmName != t.Name {
			dirErr = errors.New("saisis le nom exact du projet pour supprimer son dossier")
			return nil
		}
		res.step("verification", nil, false)
		if !req.DeleteStorage {
			return nil
		}
		kind, _, lerr := fs.Lstat(c, t.Dir)
		if lerr != nil {
			dirErr = fmt.Errorf("dossier du projet : %w", lerr)
			return nil
		}
		if kind == "" { // déjà supprimé : étape sautée
			res.step("dossier", nil, true)
			return nil
		}
		if t.ValidName != nil {
			if msg := t.ValidName(filepath.Base(t.Dir)); msg != "" {
				dirErr = errors.New("garde du dossier : " + msg)
				return nil
			}
		}
		if gerr := GuardDeleteDirDepth(c, fs, t.Dir, t.Roots, t.Protect, t.Depth); gerr != nil {
			dirErr = gerr
			return nil
		}
		if rerr := fs.RemoveAll(c, t.Dir); rerr != nil {
			dirErr = fmt.Errorf("dossier du projet non supprimé : %w", rerr)
			res.step("dossier", dirErr, false)
			dirErr = nil
			res.OK, res.Msg = false, "le dossier n'a pas été supprimé ("+ScrubMessage(rerr.Error())+") ; l'objet est gardé : relance la suppression"
			return errStopDelete
		}
		res.step("dossier", nil, false)
		if k, ok := fs.(interface{ KeptEmpty() bool }); ok && k.KeptEmpty() { // point de montage (k8s) : le contenu est supprimé, le dossier vide reste (contrat §2.5)
			res.Steps[len(res.Steps)-1].Msg = "dossier vidé, conservé"
		}
		return nil
	})
	if errors.Is(err, errStopDelete) {
		return res
	}
	if dirErr != nil {
		return res.refuse(dirErr)
	}
	if err != nil {
		return res.refuse(errors.New(deleteReason(err)))
	}
	if t.RemoveObject != nil {
		if !res.step("objet", t.RemoveObject(ctx), false) {
			res.OK, res.Msg = false, "l'objet d'exécution n'a pas été supprimé : « Purger » reste disponible, relance la suppression"
			return res
		}
	} else {
		res.step("objet", nil, true)
	}
	if t.PurgeEntries != nil {
		if !res.step("entrees", t.PurgeEntries(), false) {
			res.OK, res.Msg = false, "des entrées du launcher restent : relance la suppression"
			return res
		}
	}
	res.OK = true
	return res
}

var errStopDelete = errors.New("arrêt de la suppression")

// ── FS local ────────────────────────────────────────────────────────────────

// LocalDeleteFS : le dossier est lisible directement par le launcher (projet du partage).
type LocalDeleteFS struct{}

// DevNullPath : celui du système du launcher.
func (LocalDeleteFS) DevNullPath() string { return os.DevNull }

func (LocalDeleteFS) Run(ctx context.Context, env []string, argv ...string) ([]byte, error) {
	c := platform.NoWindow(exec.CommandContext(ctx, argv[0], argv[1:]...))
	c.Env = append(minimalEnv(), env...)
	c.WaitDelay = 2 * time.Second
	return readBounded(c, deleteGitMaxOut)
}

func minimalEnv() []string {
	var e []string
	for _, k := range []string{"PATH", "SYSTEMROOT", "TMPDIR", "TEMP", "TMP"} {
		if v := os.Getenv(k); v != "" {
			e = append(e, k+"="+v)
		}
	}
	return e
}

func (LocalDeleteFS) Lstat(_ context.Context, p string) (string, time.Time, error) {
	st, err := os.Lstat(p)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "", time.Time{}, nil
	case err != nil:
		return "", time.Time{}, err
	case st.Mode()&os.ModeSymlink != 0:
		return "link", st.ModTime(), nil
	case st.IsDir():
		return "dir", st.ModTime(), nil
	}
	return "file", st.ModTime(), nil
}

func (LocalDeleteFS) ReadFile(_ context.Context, p string, max int) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b := make([]byte, max+1)
	n, _ := f.Read(b)
	if n > max {
		return nil, errors.New("fichier trop grand")
	}
	return b[:n], nil
}

func (LocalDeleteFS) Realpath(_ context.Context, p string) (string, error) {
	return filepath.EvalSymlinks(p)
}

func (LocalDeleteFS) RemoveAll(_ context.Context, p string) error { return os.RemoveAll(p) }

// ── FS d'un conteneur (exec sous l'identité du projet) ──────────────────────

// ContainerDeleteFS : commandes fixes exécutées dans le conteneur du projet (jamais sudo, jamais un shell construit).
type ContainerDeleteFS struct {
	E    Engine
	Obj  string
	Kept *bool // optionnel : posé à vrai quand le dossier a été vidé mais conservé (point de montage), lu par KeptEmpty
}

// KeptEmpty : le dernier RemoveAll a vidé le dossier sans pouvoir le retirer (point de montage).
func (c ContainerDeleteFS) KeptEmpty() bool { return c.Kept != nil && *c.Kept }

func (c ContainerDeleteFS) run(ctx context.Context, env []string, argv ...string) ([]byte, error) {
	full := argv
	if len(env) > 0 {
		full = append(append([]string{"env", "-i", "PATH=/usr/local/bin:/usr/bin:/bin"}, env...), argv...)
	}
	cmd := c.E.newCmdCtx(ctx, deleteGitTimeout+10*time.Second, c.E.ExecArgv(c.Obj, false, false, full...))
	return readBounded(cmd, deleteGitMaxOut)
}

// DevNullPath : conteneur Linux.
func (c ContainerDeleteFS) DevNullPath() string { return "/dev/null" }

func (c ContainerDeleteFS) Run(ctx context.Context, env []string, argv ...string) ([]byte, error) {
	return c.run(ctx, env, argv...)
}

func (c ContainerDeleteFS) Lstat(ctx context.Context, p string) (string, time.Time, error) {
	// find ne suit pas les liens : %y = d | f | l ; %T@ = date en secondes
	out, err := c.run(ctx, nil, "find", p, "-maxdepth", "0", "-printf", "%y %T@\n")
	if err != nil {
		_, e1 := c.run(ctx, nil, "test", "-e", p)
		_, e2 := c.run(ctx, nil, "test", "-L", p)
		if e1 != nil && e2 != nil { // ni fichier ni lien (même cassé) : absent
			return "", time.Time{}, nil
		}
		return "", time.Time{}, err
	}
	f := strings.Fields(strings.TrimSpace(string(out)))
	if len(f) < 2 {
		return "", time.Time{}, errors.New("réponse illisible")
	}
	secs, _ := strconv.ParseFloat(f[1], 64)
	mod := time.Unix(int64(secs), 0)
	switch f[0] {
	case "d":
		return "dir", mod, nil
	case "l":
		return "link", mod, nil
	}
	return "file", mod, nil
}

func (c ContainerDeleteFS) ReadFile(ctx context.Context, p string, max int) ([]byte, error) {
	b, err := c.run(ctx, nil, "head", "-c", strconv.Itoa(max+1), "--", p)
	if err != nil {
		return nil, err
	}
	if len(b) > max {
		return nil, errors.New("fichier trop grand")
	}
	return b, nil
}

func (c ContainerDeleteFS) Realpath(ctx context.Context, p string) (string, error) {
	b, err := c.run(ctx, nil, "realpath", "--", p)
	return strings.TrimSpace(string(b)), err
}

// deleteRemoveTimeout : délai de la suppression récursive du dossier (un dépôt de milliers de fichiers sur un stockage réparti dépasse largement les
// 40 s des commandes de lecture) ; variable : tests.
var deleteRemoveTimeout = 15 * time.Minute

// deleteEmptyScript : vide le dossier du projet (dotfiles compris, sans suivre les liens ni sortir du système de fichiers), puis retire le dossier lui-même SI C'EST POSSIBLE. Sur k8s le dossier du
// projet est un POINT DE MONTAGE du pod (PVC en subPath sur /space/PROJETS/<cat>/<nom>) : `rm -rf <dossier>` y échoue toujours en « Device or resource busy » ; le dossier vidé reste alors (le volume
// est gardé, contrat §3) et ne compte plus comme du contenu. Réussi = dossier absent OU vide.
const deleteEmptyScript = `p="$1"; find "$p" -xdev -mindepth 1 -delete || exit 1; rmdir -- "$p" 2>/dev/null; if [ -e "$p" ]; then [ -z "$(ls -A -- "$p")" ] || exit 1; echo kept-empty; fi`

// deleteKeptEmpty : sortie du script quand le dossier est vidé mais pas retiré (point de montage).
const deleteKeptEmpty = "kept-empty"

// RemoveAll : vide le dossier puis le retire s'il n'est pas un point de montage, sous l'identité du projet, délai long, et la CAUSE de l'échec (stderr, bornée) dans l'erreur.
func (c ContainerDeleteFS) RemoveAll(ctx context.Context, p string) error {
	cmd := c.E.newCmdCtx(ctx, deleteRemoveTimeout, c.E.ExecArgv(c.Obj, false, false, "sh", "-c", deleteEmptyScript, "sh", p))
	eb := &cappedBuf{max: 2 << 10}
	cmd.Stderr = eb
	out, err := readBounded(cmd, deleteGitMaxOut)
	if c.Kept != nil {
		*c.Kept = err == nil && strings.Contains(string(out), deleteKeptEmpty)
	}
	if err != nil {
		cause, _, _ := strings.Cut(strings.TrimSpace(eb.b.String()), "\n")
		if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "killed") {
			cause = "délai dépassé (" + deleteRemoveTimeout.String() + ")" + ifNotEmpty(" : ", cause)
		}
		if cause == "" {
			return err
		}
		return fmt.Errorf("%w : %s", err, ScrubMessage(cause))
	}
	return nil
}

func ifNotEmpty(sep, s string) string {
	if s == "" {
		return ""
	}
	return sep + s
}

// ── entrées du launcher d'un projet (chemin local) ──────────────────────────

// DeleteTrustEntry : retire la clé du projet de trust.json (absente : rien).
func DeleteTrustEntry(proj string) error {
	return WithFileLock(trustPath(), func() error {
		m, raw, err := readTrustLocked()
		if err != nil {
			if errors.Is(err, ErrTrustBroken) && !HasEnv(proj) {
				return nil
			}
			return err
		}
		k := RemotePath(proj)
		if _, ok := m[k]; !ok {
			return nil
		}
		delete(m, k)
		return writeTrustLocked(m, raw)
	})
}

// DeleteAssignment : retire l'affectation de backend du projet (projects.json).
func DeleteAssignment(proj string) error {
	return WithFileLock(assignPath(), func() error {
		m := ReadAssignments()
		if _, ok := m[proj]; !ok {
			return nil
		}
		delete(m, proj)
		return saveAssignments(m)
	})
}

// PurgeLocalProjectEntries : entrées du launcher d'un projet du partage — affectation, approbation, couleur / mise en page / masquage
// (clé = nom du dossier, seulement si aucun autre projet ne la partage), dossier d'attention. Idempotent. Jamais `.claude`.
func PurgeLocalProjectEntries(roots []string, proj string) error {
	var errs []string
	add := func(err error) {
		if err != nil {
			errs = append(errs, err.Error())
		}
	}
	add(DeleteAssignment(proj))
	add(DeleteTrustEntry(proj))
	name := filepath.Base(proj)
	if len(sharedConfKey(roots, name, proj)) == 0 {
		cfg := LoadConfig()
		if cfg.ProjectColors[name] != "" || cfg.ProjectLayouts[name] != "" || cfg.ProjectHideIdle[name] != "" {
			path := ConfigPath()
			b, err := os.ReadFile(path)
			if err == nil {
				var st os.FileInfo
				if st, err = os.Stat(path); err == nil {
					out := string(b)
					for _, set := range []func(src, name, v string) (string, error){SetProjectColor, SetProjectLayout, SetProjectHideIdle} {
						if out, err = set(out, name, ""); err != nil {
							break
						}
					}
					if err == nil {
						_, err = SaveConfig(ConfConf, path, []byte(out), st.ModTime())
					}
				}
			}
			add(err)
		}
	}
	sort.Strings(errs)
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, " ; "))
	}
	return nil
}

// DeleteLists : listes « supprimé / conservé » montrées par la zone (identiques pour tout projet ; l'objet n'est listé que s'il existe).
func DeleteLists(hasObject bool) (keep, remove []DeleteItem) {
	if hasObject {
		remove = append(remove, DeleteItem{Key: "object", Label: "L'objet d'exécution du projet (conteneur ou StatefulSet)"})
	}
	remove = append(remove,
		DeleteItem{Key: "dir", Label: "Le dossier du projet et ses fichiers", Optional: true},
		DeleteItem{Key: "entries", Label: "Les entrées du launcher : affectation, couleur, mise en page, approbation, trace, caches"})
	keep = []DeleteItem{
		{Key: "storage", Label: "Le stockage lui-même (PVC ou volume)"},
		{Key: "claude", Label: "L'historique des sessions claude (.claude)"},
		{Key: "others", Label: "Les autres projets et la racine des projets"},
	}
	return keep, remove
}

// RemoveObjectKeepVolumes : supprime le conteneur name (jamais `-v` : les volumes, même anonymes, restent) ou le StatefulSet du projet ; absent = succès.
func (e Engine) RemoveObjectKeepVolumes(name string) error {
	var out []byte
	var err error
	if e.B.K8s() {
		out, err = e.kcmd("delete", "statefulset", strings.TrimSuffix(name, "-0"), "--wait=true", "--timeout=60s", "--ignore-not-found").CombinedOutput()
	} else {
		_ = e.cmd("stop", name).Run()
		out, err = e.cmd("rm", "-f", name).CombinedOutput()
		if err != nil && isObjectAbsent(errors.New(string(out))) {
			err = nil
		}
	}
	if err != nil {
		return fmt.Errorf("suppression de %s : %v (%s)", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// RemoveProjectObjects : conteneurs / pods du projet local `from` sur son backend, sans `-v` ; rien à faire sans backend à moteur.
func RemoveProjectObjects(from, backend string) error {
	if backend == "" || backend == "host" {
		return nil
	}
	b, ok := FindBackend(backend)
	if !ok {
		return nil
	}
	e, ok := EngineOf(b)
	if !ok {
		return nil
	}
	found, err := e.List()
	if err != nil {
		return fmt.Errorf("conteneurs de %s illisibles : %w", backend, err)
	}
	var errs []string
	for _, f := range found {
		if f.Project != from {
			continue
		}
		if err := e.Of(f).RemoveObjectKeepVolumes(f.Name); err != nil {
			errs = append(errs, err.Error())
		}
	}
	sort.Strings(errs)
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, " ; "))
	}
	return nil
}

// LockProject : verrou du projet local (le même que déplacer / recréer) ; refus immédiat s'il est tenu.
func LockProject(path string) (func(), error) { return lockProjectsForMove(path) }

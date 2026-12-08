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
	// With : exécute fn avec le FS du projet (write : lecture seule ou suppression). Projet d'utilisateur : CompanionDeleteFS (aucun démarrage) ; local : appel direct.
	With func(ctx context.Context, write bool, fn func(context.Context, DeleteFS) error) error
	// Ready : compagnon de fichiers prêt ET git présent (projet d'utilisateur) ; erreur nommée sinon. Vérifié AVANT toute suppression ; nil : sans objet (projet local).
	Ready func(ctx context.Context) error
	// ValidName : règles de nom du projet (message de refus, "" = valide) ; nil : règles génériques de GuardDeleteDir.
	ValidName func(name string) string
	// Lock : verrou du projet (déplacer / recréer) ; nil : aucun.
	Lock func() (unlock func(), err error)
	// RemoveObject : objet d'exécution (nil : sans objet). Idempotent : objet absent = succès. Jamais `-v`, jamais PVC ni volume.
	RemoveObject func(ctx context.Context) error
	// PurgeEntries : entrées du launcher qui existent pour ce projet.
	PurgeEntries func() error
	// Resumed : reprise sur trace (l'objet n'existe plus). LoadDirID / SaveDirID : identité du dossier gardée dans la trace (preuve de propriété) — enregistrée AVANT la suppression de l'objet, exigée égale à la
	// reprise (project-delete.md §2.6) ; nil : sans preuve (projet local de l'admin).
	Resumed   bool
	LoadDirID func() string
	SaveDirID func(id string) error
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
	sc.Buffer(make([]byte, 64<<10), 4<<20) // git lit sans limite de ligne : une ligne trop longue n'est jamais « rien lu »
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
	if sc.Err() != nil { // lecture interrompue (ligne trop longue…) : échec fermé
		return true, "configuration git illisible"
	}
	return false, ""
}

// gitForEachRefFormat : format fixe de la lecture des branches (CheckGit et liste blanche de Run).
const gitForEachRefFormat = "--format=%(refname:short)%09%(upstream:short)%09%(upstream:track)"

// gitExecKeyLast : clés de configuration git qui peuvent lancer une commande (audit sécurité M1).
var gitExecKeyLast = map[string]bool{"command": true, "textconv": true, "external": true, "driver": true, "process": true, "clean": true, "smudge": true, "sshcommand": true,
	"fsmonitor": true, "pager": true, "editor": true, "gitproxy": true, "hookspath": true, "askpass": true, "helper": true, "program": true, "vcs": true, "packobjectshook": true, "cmd": true,
	"proxycommand": true, "tool": true, "mergetool": true, "difftool": true}

// gitPinnedConfig : les options -c épinglées de gitArgv, telles que `git config --list` les rend (clé en minuscules).
var gitPinnedConfig = map[string]string{"core.fsmonitor": "false", "core.hookspath": "/dev/null", "core.untrackedcache": "false", "diff.ignoresubmodules": "all"}

// GitConfigListExecutable : sortie de `git config --list --no-includes -z` (configuration EFFECTIVE, lue par git, sans rien exécuter) : déclare-t-elle une clé qui peut lancer une commande ? Échec fermé.
func GitConfigListExecutable(out []byte) (bool, string) {
	return GitConfigListExecutableDev(out, "/dev/null")
}

// GitConfigListExecutableDev : GitConfigListExecutable pour un système dont le « fichier nul » est devNull (Windows : NUL) — la valeur épinglée de core.hooksPath (gitArgv) en dépend.
func GitConfigListExecutableDev(out []byte, devNull string) (bool, string) {
	const why = "configuration git du dépôt exécutable"
	if len(out) == 0 { // jamais « sain » : nos -c épinglés figurent toujours dans la sortie
		return true, "configuration git illisible (sortie vide)"
	}
	if out[len(out)-1] != 0 {
		return true, "configuration git illisible (sortie tronquée)"
	}
	seen := map[string]bool{}
	for _, ent := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		key, val := ent, ""
		if i := strings.IndexByte(ent, '\n'); i >= 0 {
			key, val = ent[:i], ent[i+1:]
		}
		key = strings.ToLower(key)
		pv, pinned := gitPinnedConfig[key]
		if key == "core.hookspath" {
			pv = devNull
		}
		if pinned && pv == val { // nos propres -c (gitArgv), valeurs inoffensives : jamais une clé du dépôt
			seen[key] = true
			continue
		}
		if key == "" {
			return true, "configuration git illisible"
		}
		last := key[strings.LastIndexByte(key, '.')+1:]
		switch {
		case strings.HasPrefix(key, "filter."), strings.HasPrefix(key, "alias."), strings.HasPrefix(key, "include."), strings.HasPrefix(key, "includeif."),
			strings.HasPrefix(key, "pager."), strings.HasPrefix(key, "trailer."), strings.HasPrefix(key, "trace2."),
			key == "extensions.worktreeconfig", key == "diff.external", key == "core.worktree":
			return true, why
		case gitExecKeyLast[last]:
			return true, why
		}
	}
	for k := range gitPinnedConfig {
		if !seen[k] { // sortie sans nos propres clés : lecture suspecte, échec fermé
			return true, "configuration git illisible (clés attendues absentes)"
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
	// redirections de dépôt : git lirait la configuration (ou le dépôt) d'ailleurs, au choix du contenu — jamais (échec fermé sur toute erreur)
	for _, f := range []string{"/commondir", "/config.worktree", "/gitdir"} {
		k, _, e := fs.Lstat(ctx, gd+f)
		if e != nil {
			return bad("dossier illisible")
		}
		if k != "" {
			return bad("configuration git du dépôt exécutable")
		}
	}
	dn := devNullOf(fs)
	env := gitHardEnv(dn)
	run := func(args ...string) ([]byte, error) {
		c, cancel := context.WithTimeout(ctx, deleteGitTimeout)
		defer cancel()
		return fs.Run(c, env, gitArgv(dir, dn, args...)...)
	}
	// configuration EFFECTIVE lue par git lui-même, sans exécution (audit sécurité M1) : le pré-scan du fichier ne suffit pas
	cfgOut, cerr := run("config", "--list", "--no-includes", "-z")
	if cerr != nil {
		if gitFailReason(cerr) == "git absent" {
			return bad(gitFailReason(cerr))
		}
		return bad("configuration git illisible")
	}
	if exec, why := GitConfigListExecutableDev(cfgOut, dn); exec {
		return bad(why)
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
	out, err = run("for-each-ref", gitForEachRefFormat, "refs/heads")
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
			return errors.New("garde du dossier : il contient « " + filepath.Base(filepath.Clean(p)) + " » (launcher, configuration ou autre projet protégé)")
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
	if !samePath(rp, dir) {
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

// DeleteBlocked : suppression bloquée avant toute action (projet d'utilisateur) — Kind : "companion" (compagnon de fichiers indisponible) | "git" (git absent du compagnon). Champ `blockKind` de projectDeleteInfo.
type DeleteBlocked struct{ Kind, Msg string }

func (b DeleteBlocked) Error() string { return b.Msg }

// DeleteInfo : état, session, git durci, listes, jeton. Une session existante : aucune lecture, aucun jeton.
func DeleteInfo(ctx context.Context, t DeleteTarget) (DeleteInfoResult, error) {
	r := DeleteInfoResult{State: t.State, Storage: t.Dir, Keep: nonNilItems(t.Keep), Remove: nonNilItems(t.Remove), Note: deleteStaleNote}
	if t.Session != nil && t.Session() {
		r.Session = true
		return r, nil
	}
	if t.Ready != nil {
		if err := t.Ready(ctx); err != nil { // compagnon indisponible ou git absent : aucun jeton, la cause est nommée (project-delete.md §2.1)
			return r, err
		}
	}
	var g GitCheck
	err := t.With(ctx, false, func(c context.Context, fs DeleteFS) error {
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
	if t.Ready != nil { // rien n'est supprimé si le compagnon ou git manque (M2 A)
		if err := t.Ready(ctx); err != nil {
			return res.refuse(fmt.Errorf("suppression impossible : %s — rien n'a été supprimé", ScrubMessage(err.Error())))
		}
	}
	// 1. re-vérification : git recalculé, validations, garde du dossier — AVANT toute suppression
	dirErr := error(nil)
	provedID := ""
	err = t.With(ctx, false, func(c context.Context, fs DeleteFS) error {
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
		if req.DeleteStorage {
			if dirErr = t.guardDir(c, fs); dirErr == nil {
				provedID, dirErr = t.proveDir(c, fs)
			}
		}
		return nil
	})
	if dirErr != nil {
		return res.refuse(dirErr)
	}
	if err != nil {
		return res.refuse(errors.New(deleteReason(err)))
	}
	res.step("verification", nil, false)
	// 2. objet d'exécution (le dossier n'est plus monté par le projet)
	if t.RemoveObject != nil {
		if !res.step("objet", t.RemoveObject(ctx), false) {
			res.OK, res.Msg = false, "l'objet d'exécution n'a pas été supprimé : rien d'autre n'a été supprimé, relance la suppression"
			return res
		}
	} else {
		res.step("objet", nil, true)
	}
	// 3. dossier entier, par le compagnon (ou en local) ; échec : l'objet est supprimé, la trace est gardée, la relance reprend ici
	if req.DeleteStorage {
		err = t.With(ctx, true, func(c context.Context, fs DeleteFS) error {
			kind, _, lerr := fs.Lstat(c, t.Dir)
			if lerr != nil {
				return fmt.Errorf("dossier du projet : %w", lerr)
			}
			if kind == "" { // déjà supprimé (reprise) : étape sautée
				res.step("dossier", nil, true)
				return nil
			}
			if gerr := t.guardDir(c, fs); gerr != nil {
				return gerr
			}
			var rerr error
			if ir, ok := fs.(idRemover); ok && provedID != "" {
				rerr = ir.RemoveAllWithID(c, t.Dir, provedID) // l'identité prouvée est opposée dans le même exec que la suppression
			} else {
				rerr = fs.RemoveAll(c, t.Dir)
			}
			if rerr != nil {
				return fmt.Errorf("dossier du projet non supprimé : %w", rerr)
			}
			res.step("dossier", nil, false)
			return nil
		})
		if err != nil {
			res.step("dossier", err, false)
			res.OK, res.Msg = false, "le dossier n'a pas été supprimé ("+ScrubMessage(err.Error())+") ; l'objet est supprimé : relance la suppression"
			return res
		}
	}
	// 4. entrées du launcher (la trace en dernier)
	if t.PurgeEntries != nil {
		if !res.step("entrees", t.PurgeEntries(), false) {
			res.OK, res.Msg = false, "des entrées du launcher restent : relance la suppression"
			return res
		}
	}
	res.OK = true
	return res
}

// dirIDer : un FS qui sait donner l'identité du dossier (compagnon).
type dirIDer interface {
	DirID(ctx context.Context, path string) (string, error)
}

// proveDir : preuve de propriété du dossier AVANT toute suppression. Premier passage (objet présent, propriété prouvée par son étiquette) : l'identité du dossier est enregistrée dans la trace ; reprise sur trace
// (objet absent) : elle doit être égale à celle de la trace, sinon refus — jamais le dossier d'un autre (volume partagé, même uid). Dossier absent : rien à prouver.
func (t DeleteTarget) proveDir(c context.Context, fs DeleteFS) (string, error) {
	d, ok := fs.(dirIDer)
	if !ok || t.SaveDirID == nil {
		return "", nil
	}
	kind, _, err := fs.Lstat(c, t.Dir)
	if err != nil {
		return "", fmt.Errorf("dossier du projet : %w", err)
	}
	if kind == "" {
		return "", nil
	}
	id, err := d.DirID(c, t.Dir)
	if err != nil {
		return "", err
	}
	if t.Resumed {
		if t.LoadDirID == nil || t.LoadDirID() == "" || t.LoadDirID() != id {
			return "", errors.New("reprise impossible : le dossier n'est pas celui du projet supprimé (identité absente ou différente) — rien n'a été supprimé. Dossier conservé : « Purger » n'efface que la trace")
		}
		return id, nil
	}
	if err := t.SaveDirID(id); err != nil {
		return "", fmt.Errorf("identité du dossier non enregistrée dans la trace : %w", err)
	}
	return id, nil
}

// idRemover : un FS qui oppose l'identité prouvée du dossier DANS LE MÊME exec que la suppression (audit sécurité M2).
type idRemover interface {
	RemoveAllWithID(ctx context.Context, path, id string) error
}

// guardDir : nom valide, garde du dossier (chemin, profondeur, liens, racines) — refuse sans rien supprimer.
func (t DeleteTarget) guardDir(c context.Context, fs DeleteFS) error {
	kind, _, lerr := fs.Lstat(c, t.Dir)
	if lerr != nil {
		return fmt.Errorf("dossier du projet : %w", lerr)
	}
	if kind == "" { // absent (reprise) : rien à garder
		return nil
	}
	if t.ValidName != nil {
		if msg := t.ValidName(filepath.Base(t.Dir)); msg != "" {
			return errors.New("garde du dossier : " + msg)
		}
	}
	return GuardDeleteDirDepth(c, fs, t.Dir, t.Roots, t.Protect, t.Depth)
}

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

// RemoveAll : suppression locale, REVÉRIFIÉE juste avant (#365, F2) : ni lien, ni chemin passant par un lien — la garde du dossier de l'appelant n'est jamais la seule barrière entre la lecture et la suppression.
func (LocalDeleteFS) RemoveAll(_ context.Context, p string) error {
	if p == "" || !filepath.IsAbs(p) || filepath.Clean(p) != p || filepath.Dir(p) == p || strings.Contains(p, "\x00") { // absolu, nettoyé, jamais une racine (#365, audit m4)
		return errors.New("suppression refusée : chemin non absolu, non nettoyé ou racine")
	}
	st, err := os.Lstat(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return errors.New("suppression refusée : le dossier est un lien")
	}
	if rp, rerr := filepath.EvalSymlinks(p); rerr != nil || !samePath(rp, p) {
		return errors.New("suppression refusée : le chemin passe par un lien")
	}
	return os.RemoveAll(p)
}

// ── FS d'un conteneur (exec sous l'identité du projet) ──────────────────────

// deleteRemoveTimeout : délai de la suppression récursive du dossier (un dépôt de milliers de fichiers sur un stockage réparti dépasse largement les 40 s des commandes de lecture) ; variable : tests.
var deleteRemoveTimeout = 15 * time.Minute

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

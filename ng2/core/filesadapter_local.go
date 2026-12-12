package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"claude-launcher-ng2/platform"
)

// Adaptateur LOCAL de l'interface fichiers (contrat v8 §5.3) : backend « host » du mode poste. Pas de conteneur : le launcher fait les opérations lui-même, derrière la MÊME
// interface (ProjectFiles) et les MÊMES gardes que le compagnon :
//   - chemin construit par le launcher sous <racine d'identité>/PROJETS/<cat>/<proj> (profondeur 2, segments validés comme pour le compagnon) ;
//   - realpath du dossier égal au chemin construit, aucun lien dans le chemin relatif ;
//   - propriétaire = uid du launcher (Unix) ;
//   - verrou par projet (le même que le compagnon) ;
//   - écriture atomique.
//
// En mode serveur « host » reste refusé (contrat §1.2) : cet adaptateur n'y sert jamais.
type localFiles struct {
	root string // racine d'identité (absolue) ; les projets sont sous <root>/PROJETS
}

// NewLocalFiles : l'adaptateur local d'une racine d'identité. Racine vide, relative ou absente : Ready échoue et tout est refusé.
func NewLocalFiles(identityRoot string) ProjectFiles { return localFiles{root: identityRoot} }

func (l localFiles) base() string { return filepath.Join(l.root, "PROJETS") }

// segsOK : catégorie et projet = un segment chacun (profondeur 2), jamais « .. », vide ni imbriqué.
func segsOK(cat, proj string) bool { return userSegRE.MatchString(cat) && userSegRE.MatchString(proj) }

// projectDir : dossier réel du projet, après les gardes. Absent : (chemin, false, nil).
func (l localFiles) projectDir(cat, proj string) (dir string, exists bool, err error) {
	if l.root == "" || !filepath.IsAbs(l.root) || !segsOK(cat, proj) {
		return "", false, errors.New("chemin de projet invalide")
	}
	dir = filepath.Join(l.base(), cat, proj)
	st, err := os.Lstat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return dir, false, nil
		}
		return "", false, err
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return "", false, errors.New("le dossier du projet est un lien ou n'est pas un dossier")
	}
	rb, berr := filepath.EvalSymlinks(l.base())
	rd, derr := filepath.EvalSymlinks(dir)
	if berr != nil || derr != nil || !samePath(rd, filepath.Join(rb, cat, proj)) {
		return "", false, errors.New("le chemin du projet passe par un lien")
	}
	if !projectDirOwnedByMe(st) {
		return "", false, errors.New("le dossier du projet n'appartient pas à l'utilisateur du launcher")
	}
	return dir, true, nil
}

// target : fichier rel sous le dossier du projet, sans lien dans le chemin relatif (les sous-dossiers existants doivent être de vrais dossiers). Projet absent : os.ErrNotExist.
func (l localFiles) target(cat, proj, rel string) (dir, t string, err error) {
	if err = companionRel(rel); err != nil {
		return "", "", err
	}
	dir, ok, err := l.projectDir(cat, proj)
	if err != nil {
		return "", "", err
	}
	if !ok {
		return "", "", os.ErrNotExist
	}
	cur := dir
	segs := strings.Split(rel, "/")
	for i, s := range segs {
		cur = filepath.Join(cur, s)
		st, serr := os.Lstat(cur)
		if serr != nil {
			if os.IsNotExist(serr) {
				break
			}
			return "", "", serr
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return "", "", errors.New("un lien symbolique se trouve dans le chemin du dossier")
		}
		if i < len(segs)-1 && !st.IsDir() {
			return "", "", errors.New("un élément du chemin n'est pas un dossier")
		}
	}
	return dir, filepath.Join(dir, filepath.FromSlash(rel)), nil
}

func (l localFiles) Ready(context.Context) error {
	if l.root == "" || !filepath.IsAbs(l.root) {
		return errors.New("racine d'identité invalide")
	}
	if st, err := os.Stat(l.root); err != nil || !st.IsDir() {
		return errors.New("racine d'identité introuvable")
	}
	return nil
}

func (l localFiles) DeleteReady(ctx context.Context) error {
	if err := l.Ready(ctx); err != nil {
		return DeleteBlocked{Kind: "companion", Msg: err.Error()}
	}
	if _, err := exec.LookPath("git"); err != nil {
		return DeleteBlocked{Kind: "git", Msg: "git absent du poste"}
	}
	return nil
}

func (l localFiles) Read(_ context.Context, cat, proj, rel string) ([]byte, error) {
	_, t, err := l.target(cat, proj, rel)
	if err != nil {
		return nil, err
	}
	st, err := os.Lstat(t)
	switch {
	case err != nil:
		return nil, err // absent : os.ErrNotExist (= fs.ErrNotExist)
	case !st.Mode().IsRegular():
		return nil, errors.New("lecture refusée : la cible n'est pas un fichier ordinaire du projet")
	}
	f, err := os.Open(t)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, companionMaxFile))
}

func (l localFiles) Write(ctx context.Context, cat, proj, rel string, content []byte, expectSum string) error {
	if len(content) > companionMaxFile {
		return errors.New("contenu trop gros")
	}
	if expectSum != "" && expectSum != CompanionExpectAbsent && !sha256HexRE.MatchString(expectSum) {
		return errors.New("condensé attendu invalide")
	}
	if _, _, err := l.target(cat, proj, rel); err != nil { // refus avant de prendre le verrou
		return err
	}
	unlock, err := LockProjectFiles(ctx, l.LockKey(cat, proj), projectLockWait)
	if err != nil {
		return err
	}
	defer unlock()
	dir, t, err := l.target(cat, proj, rel) // revérifié sous le verrou
	if err != nil {
		return err
	}
	if st, lerr := os.Lstat(t); lerr == nil && !st.Mode().IsRegular() {
		return errors.New("écriture refusée : la cible est un lien ou n'est pas un fichier ordinaire")
	}
	if expectSum != "" { // condensé du contenu actuel (relu sous le verrou)
		cur, rerr := os.ReadFile(t)
		switch {
		case os.IsNotExist(rerr):
			if expectSum != CompanionExpectAbsent {
				return ErrCompanionStale
			}
		case rerr != nil:
			return rerr
		default:
			h := sha256.Sum256(cur)
			if expectSum == CompanionExpectAbsent || expectSum != hex.EncodeToString(h[:]) {
				return ErrCompanionStale
			}
		}
	}
	if len(bytes.TrimSpace(content)) == 0 && strings.HasPrefix(rel, ".claude/agents/") && strings.HasSuffix(rel, ".md") { // compagnon sans clé : le fichier disparaît (retour au template, P5)
		if err := os.Remove(t); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := mkdirUnder(dir, filepath.Dir(t)); err != nil {
		return err
	}
	return WriteFileAtomic(t, content, 0o600)
}

// mkdirUnder : crée d et ses parents, sans jamais sortir de dir ni passer par un lien.
func mkdirUnder(dir, d string) error {
	rel, err := filepath.Rel(dir, d)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("chemin hors du dossier du projet")
	}
	cur := dir
	for _, s := range strings.Split(rel, string(filepath.Separator)) {
		if s == "." || s == "" {
			continue
		}
		cur = filepath.Join(cur, s)
		st, serr := os.Lstat(cur)
		switch {
		case serr == nil && st.Mode()&os.ModeSymlink != 0, serr == nil && !st.IsDir():
			return errors.New("un lien symbolique se trouve dans le chemin du dossier")
		case os.IsNotExist(serr):
			if merr := os.Mkdir(cur, 0o755); merr != nil {
				return merr
			}
		case serr != nil:
			return serr
		}
	}
	return nil
}

// openHidden : un fichier que /files ne sert jamais — l'intérieur de .git, .claude et .claude-launcher (état du launcher, sceau, configuration du dépôt).
func openHidden(rel string) bool {
	for _, s := range strings.Split(rel, "/") {
		if s == ".git" || s == ".claude" || s == ".claude-launcher" {
			return true
		}
	}
	return false
}

func (l localFiles) Open(_ context.Context, cat, proj, rel string, off, n int64) (io.ReadCloser, int64, error) {
	if off < 0 {
		return nil, 0, errors.New("plage invalide")
	}
	if err := companionRel(rel); err != nil {
		return nil, 0, err
	}
	if openHidden(rel) {
		return nil, 0, errors.New("fichier non servi")
	}
	_, t, err := l.target(cat, proj, rel)
	if err != nil {
		return nil, 0, err
	}
	st, err := os.Lstat(t)
	switch {
	case err != nil:
		return nil, 0, err
	case !st.Mode().IsRegular():
		return nil, 0, errors.New("la cible n'est pas un fichier ordinaire du projet")
	case st.Size() > companionOpenMax:
		return nil, st.Size(), ErrFileTooBig
	case off > st.Size():
		return nil, 0, errors.New("plage hors du fichier")
	}
	f, err := os.Open(t)
	if err != nil {
		return nil, 0, err
	}
	if fst, ferr := f.Stat(); ferr != nil || !os.SameFile(st, fst) { // le fichier a été remplacé entre la vérification et l'ouverture
		_ = f.Close()
		return nil, 0, errors.New("le fichier a changé pendant l'ouverture")
	}
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	if n < 0 {
		return f, st.Size(), nil
	}
	return limitedFile{Reader: io.LimitReader(f, n), f: f}, st.Size(), nil
}

type limitedFile struct {
	io.Reader
	f *os.File
}

func (l limitedFile) Close() error { return l.f.Close() }

func (l localFiles) GitCheck(ctx context.Context, cat, proj string) error {
	dir, ok, err := l.projectDir(cat, proj)
	if err != nil {
		return err
	}
	if !ok {
		return os.ErrNotExist
	}
	return gitCheckErr(CheckGit(ctx, LocalDeleteFS{}, dir))
}

func (l localFiles) RemoveDir(ctx context.Context, cat, proj string) error {
	unlock, err := LockProjectFiles(ctx, l.LockKey(cat, proj), projectLockWait)
	if err != nil {
		return err
	}
	defer unlock()
	dir, ok, err := l.projectDir(cat, proj)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	return LocalDeleteFS{}.RemoveAll(ctx, dir)
}

// Move : renomme le dossier du projet (même système de fichiers, sous PROJETS) ; jamais sur un projet existant, jamais hors de PROJETS, jamais par un lien.
func (l localFiles) Move(ctx context.Context, cat, proj, newCat, newProj string) error {
	if !segsOK(newCat, newProj) {
		return errors.New("destination invalide")
	}
	unlock, err := LockProjectFiles(ctx, l.LockKey(cat, proj), projectLockWait)
	if err != nil {
		return err
	}
	defer unlock()
	src, ok, err := l.projectDir(cat, proj)
	if err != nil {
		return err
	}
	if !ok {
		return os.ErrNotExist
	}
	dst := filepath.Join(l.base(), newCat, newProj)
	if _, lerr := os.Lstat(dst); lerr == nil {
		return errors.New("destination déjà occupée")
	} else if !os.IsNotExist(lerr) {
		return lerr
	}
	cd := filepath.Join(l.base(), newCat)
	if st, lerr := os.Lstat(cd); lerr == nil && (st.Mode()&os.ModeSymlink != 0 || !st.IsDir()) {
		return errors.New("la catégorie de destination est un lien ou n'est pas un dossier")
	} else if os.IsNotExist(lerr) {
		if merr := os.Mkdir(cd, 0o755); merr != nil {
			return merr
		}
	} else if lerr != nil {
		return lerr
	}
	return os.Rename(src, dst)
}

func (l localFiles) DeleteFS(_, _ string) DeleteFS { return LocalDeleteFS{} }

func (l localFiles) LockKey(cat, proj string) string {
	return ProjectFileKey(l.root, "host", cat, proj)
}

// ── FS local du flux de suppression (absorbé : DeleteFS de l'adaptateur local) ─────────────────────────────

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
	case linkLike(st):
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
	if linkLike(st) {
		return errors.New("suppression refusée : le dossier est un lien")
	}
	// liens SOUS la racine seulement (catégorie, projet) : un ascendant de la racine d'identité peut être une jonction, un nom court 8.3 ou un profil redirigé (légitime)
	rp, rerr := filepath.EvalSymlinks(p)
	pst, perr := os.Lstat(filepath.Dir(p))
	if rerr != nil || perr != nil || linkLike(pst) ||
		!samePath(filepath.Join(filepath.Base(filepath.Dir(rp)), filepath.Base(rp)), filepath.Join(filepath.Base(filepath.Dir(p)), filepath.Base(p))) {
		return errors.New("suppression refusée : le chemin passe par un lien")
	}
	return os.RemoveAll(p)
}

// linkLike : lien symbolique OU point d'analyse (jonction, dossier monté : ModeIrregular en Go sous Windows) — jamais suivi ni supprimé à travers.
func linkLike(st os.FileInfo) bool { return st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 }

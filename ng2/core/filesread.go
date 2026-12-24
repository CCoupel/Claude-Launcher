package core

import (
	"claude-launcher-ng2/platform"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// API de lecture de l'interface fichiers (#298, contrat v8 §5.4) : cartes, arbre et teammates lus PAR l'interface, jamais par le disque du launcher ni par un exec dans le conteneur du projet.

// DirEntry : une entrée d'un dossier (jamais un lien : omis).
type DirEntry struct {
	Name string
	Dir  bool
	Size int64
}

// ProjectRef : un projet de l'arbre PROJETS.
type ProjectRef struct{ Cat, Proj string }

const (
	maxDirEntries = 2000
	maxCardFiles  = 300
)

func sortEntries(es []DirEntry) {
	sort.Slice(es, func(i, j int) bool { return es[i].Name < es[j].Name })
}

// ── compagnon ──

const companionDirSrc = `t="$p"; [ -z "$2" ] || t="$p/$2"
[ -e "$t" ] || exit 20
[ -d "$t" ] && [ ! -L "$t" ] || exit 5
rt=$(realpath -- "$t") || exit 4; case "$rt" in "$p"|"$p"/*) ;; *) exit 4 ;; esac
ls -1AF -- "$rt" | head -n 2001`

func (f companionFiles) ReadDir(ctx context.Context, cat, proj, rel string) ([]DirEntry, error) {
	if rel != "" {
		if err := companionRel(rel); err != nil {
			return nil, err
		}
	}
	if err := f.E.companionUsable(ctx); err != nil {
		return nil, err
	}
	uid, gid, uerr := f.E.companionUID(cat, proj)
	if uerr != nil {
		return nil, uerr
	}
	out, err := f.E.companionExecArgs(ctx, int(uid), int(gid), cat, proj, nil, companionDirSrc, rel)
	if errors.Is(err, errCompanionNoProject) {
		return nil, fs.ErrNotExist
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		switch ee.ExitCode() {
		case 20:
			return nil, fs.ErrNotExist
		case 4, 5:
			return nil, errors.New("lecture refusée : la cible n'est pas un dossier du projet")
		}
	}
	if err != nil && !errors.Is(err, ErrOutputTooLarge) {
		return nil, err
	}
	var es []DirEntry
	for _, l := range strings.Split(string(out), "\n") {
		if l == "" || len(es) >= maxDirEntries {
			continue
		}
		e := DirEntry{Name: l}
		switch l[len(l)-1] {
		case '/':
			e.Dir, e.Name = true, l[:len(l)-1]
		case '*':
			e.Name = l[:len(l)-1]
		case '@', '=', '|', '>': // lien, socket, tube : jamais listés
			continue
		}
		if e.Name == "" || strings.ContainsAny(e.Name, "\x00\r") {
			continue
		}
		es = append(es, e)
	}
	sortEntries(es)
	return es, nil
}

func (f companionFiles) ReadCard(ctx context.Context, cat, proj string) (UserCard, error) {
	if err := f.E.companionUsable(ctx); err != nil {
		return UserCard{}, err
	}
	uid, gid, uerr := f.E.companionUID(cat, proj)
	if uerr != nil {
		return UserCard{}, uerr
	}
	out, err := f.E.companionExecArgs(ctx, int(uid), int(gid), cat, proj, nil, userCardScript)
	if err != nil && !errors.Is(err, ErrOutputTooLarge) {
		return UserCard{}, errors.New("lecture du projet impossible")
	}
	return parseUserCard(out), nil
}

func (f companionFiles) ReadTeammates(ctx context.Context, cat, proj string) ([]Teammate, error) {
	return readTeammatesVia(ctx, f, cat, proj)
}

const companionTreeSrc = `cd /space/PROJETS 2>/dev/null || exit 0
for c in *; do [ -d "$c" ] && [ ! -L "$c" ] || continue
for p in "$c"/*; do [ -d "$p" ] && [ ! -L "$p" ] && printf '%s\n' "$p"; done; done | head -n 5000`

func (f companionFiles) ListProjects(ctx context.Context) ([]ProjectRef, error) {
	if err := f.E.companionUsable(ctx); err != nil {
		return nil, err
	}
	uid, gid, uerr := f.E.companionRunAs() // #444 : uid réel du compagnon, relu sur l'objet
	if uerr != nil {
		return nil, uerr
	}
	out, err := f.E.companionRun(ctx, 2*time.Minute, false, int(uid), int(gid), "", "", nil, "sh", "-c", companionTreeSrc)
	if err != nil && !errors.Is(err, ErrOutputTooLarge) {
		return nil, err
	}
	return parseTree(string(out)), nil
}

func parseTree(out string) []ProjectRef {
	var ps []ProjectRef
	for _, l := range strings.Split(out, "\n") {
		c, p, ok := strings.Cut(l, "/")
		if ok && segsOK(c, p) {
			ps = append(ps, ProjectRef{c, p})
		}
	}
	sort.Slice(ps, func(i, j int) bool {
		if ps[i].Cat != ps[j].Cat {
			return ps[i].Cat < ps[j].Cat
		}
		return ps[i].Proj < ps[j].Proj
	})
	return ps
}

// ── commun : teammates lus par Read/ReadDir ──

type ifaceAgentSrc struct {
	ctx       context.Context
	pf        ProjectFiles
	cat, proj string
}

func (s ifaceAgentSrc) file(rel string) ([]byte, bool) {
	b, err := s.pf.Read(s.ctx, s.cat, s.proj, rel)
	return b, err == nil
}

func (s ifaceAgentSrc) names() []string {
	es, err := s.pf.ReadDir(s.ctx, s.cat, s.proj, ".claude/agents")
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range es {
		if n, ok := strings.CutSuffix(e.Name, ".template.md"); ok && !e.Dir {
			out = append(out, n)
		}
	}
	return out
}

func (s ifaceAgentSrc) tag() string {
	for _, c := range []string{"TEMPLATE_claude/.template-source.json", ".claude/.template-source.json"} {
		if b, ok := s.file(c); ok {
			return tagOf(b)
		}
	}
	return ""
}

func readTeammatesVia(ctx context.Context, pf ProjectFiles, cat, proj string) ([]Teammate, error) {
	if ValidUserProjectName(cat) != "" || ValidUserProjectName(proj) != "" {
		return nil, errors.New("nom de projet invalide")
	}
	return readTeammatesChecked(ctx, pf, cat, proj)
}

// readTeammatesChecked : noms déjà validés par l'adaptateur (le backend local « host » accepte les noms de dossiers du poste, §5.3).
func readTeammatesChecked(ctx context.Context, pf ProjectFiles, cat, proj string) ([]Teammate, error) {
	if err := pf.Ready(ctx); err != nil {
		return nil, err
	}
	return teammatesFrom(ifaceAgentSrc{ctx, pf, cat, proj}), nil
}

// ── local ──

func (l localFiles) ReadDir(_ context.Context, cat, proj, rel string) ([]DirEntry, error) {
	var dir string
	if rel == "" {
		d, ok, err := l.projectDir(cat, proj)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fs.ErrNotExist
		}
		dir = d
	} else {
		_, t, err := l.target(cat, proj, rel)
		if err != nil {
			return nil, err
		}
		dir = t
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, errors.New("lecture refusée : la cible n'est pas un dossier du projet")
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var es []DirEntry
	for _, e := range ents {
		if len(es) >= maxDirEntries {
			break
		}
		if e.Type()&fs.ModeSymlink != 0 || !(e.IsDir() || e.Type().IsRegular()) {
			continue
		}
		var size int64
		if info, ierr := e.Info(); ierr == nil && !e.IsDir() {
			size = info.Size()
		}
		es = append(es, DirEntry{Name: e.Name(), Dir: e.IsDir(), Size: size})
	}
	sortEntries(es)
	return es, nil
}

func (l localFiles) ReadCard(ctx context.Context, cat, proj string) (UserCard, error) {
	dir, ok, err := l.projectDir(cat, proj)
	if err != nil {
		return UserCard{}, err
	}
	if !ok {
		return UserCard{}, fs.ErrNotExist
	}
	if runtime.GOOS != "windows" { // le MÊME script durci que le compagnon (-c épinglés, aucun hook ni moniteur) : jamais une commande de la configuration du dépôt
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		out, rerr := readBounded(platform.NoWindow(exec.CommandContext(cctx, "sh", "-c", userCardScript, "sh", dir)), 128<<10)
		if rerr != nil && !errors.Is(rerr, ErrOutputTooLarge) {
			return UserCard{}, errors.New("lecture du projet impossible")
		}
		return parseUserCard(out), nil
	}
	var c UserCard
	if gerr := l.GitCheck(ctx, cat, proj); gerr != nil { // poste Windows : lecture native seulement après la vérification de la configuration du dépôt
		es, _ := l.ReadDir(ctx, cat, proj, "")
		for _, e := range es {
			if len(c.Files) < maxCardFiles && !strings.HasPrefix(e.Name, ".") && !sensitiveRel(e.Name) {
				c.Files = append(c.Files, UserCardFile{Name: cleanLine(e.Name, 200), Dir: e.Dir})
			}
		}
		return c, nil
	}
	g := ReadGit(dir)
	var d GitDetail
	if g.IsRepo {
		d = ReadDetail(dir)
		c = UserCard{IsRepo: true, Branch: cleanLine(g.Branch, 200), Dirty: g.Dirty, Upstream: g.Upstream, Ahead: g.Ahead, Behind: g.Behind,
			LastMsg: cleanLine(d.LastMsg, 300), VerLocal: cleanLine(d.VerLocal, 100)}
		if b, oerr := gitCmd(ctx, dir, "config", "--get", "remote.origin.url").Output(); oerr == nil {
			c.Origin = cleanLine(strings.TrimSpace(string(b)), 500)
		}
	}
	es, _ := l.ReadDir(ctx, cat, proj, "")
	for _, e := range es {
		if len(c.Files) >= maxCardFiles {
			break
		}
		if e.Name == ".git" || strings.HasPrefix(e.Name, ".") || sensitiveRel(e.Name) {
			continue
		}
		c.Files = append(c.Files, UserCardFile{Name: cleanLine(e.Name, 200), Dir: e.Dir, Change: d.Changes[e.Name]})
	}
	return c, nil
}

func (l localFiles) ReadTeammates(ctx context.Context, cat, proj string) ([]Teammate, error) {
	if !segsOK(cat, proj) {
		return nil, errors.New("nom de projet invalide")
	}
	return readTeammatesChecked(ctx, l, cat, proj)
}

func (l localFiles) ListProjects(context.Context) ([]ProjectRef, error) {
	if err := l.Ready(context.Background()); err != nil {
		return nil, err
	}
	var out strings.Builder
	cats, _ := os.ReadDir(l.base())
	for _, c := range cats {
		if c.Type()&fs.ModeSymlink != 0 || !c.IsDir() {
			continue
		}
		ps, _ := os.ReadDir(filepath.Join(l.base(), c.Name()))
		for _, p := range ps {
			if p.Type()&fs.ModeSymlink == 0 && p.IsDir() {
				out.WriteString(c.Name() + "/" + p.Name() + "\n")
			}
		}
	}
	return parseTree(out.String()), nil
}

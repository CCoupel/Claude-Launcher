package core

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Suppression d'un projet PAR LE COMPAGNON (LOT-2.3, #373) : contracts/project-delete.md §2.5/§2.6, user-backends.md §4 bis « Suppression d'un projet par le compagnon ».

// CompanionDeleteFS : DeleteFS d'un projet d'utilisateur — toutes les commandes s'exécutent dans le compagnon de fichiers, sous l'uid du projet, jamais dans le conteneur du projet ni en root.
// Les lectures (Lstat, ReadFile, Realpath, git) sont des commandes fixes sous /space/PROJETS ; la suppression passe TOUJOURS par les gardes du dossier (chemin reconstruit, présent, propriétaire, sans lien).
type CompanionDeleteFS struct {
	E         Engine
	Cat, Proj string
}

func (c CompanionDeleteFS) ids() (int, int) {
	u, g := c.E.B.runAs()
	return int(u), int(g)
}

// readOnly : un chemin lu doit rester sous /space/PROJETS (jamais /space/.claude ni ailleurs).
func readOnlyPath(p string) error {
	if p != companionMount && !strings.HasPrefix(p, companionMount+"/") || strings.Contains(p, "/../") || strings.HasSuffix(p, "/..") {
		return fmt.Errorf("chemin hors de %s refusé", companionMount)
	}
	return nil
}

func (c CompanionDeleteFS) run(ctx context.Context, env []string, argv ...string) ([]byte, error) {
	full := argv
	if len(env) > 0 {
		full = append(append([]string{"env", "-i", "PATH=/usr/local/bin:/usr/bin:/bin"}, env...), argv...)
	}
	u, g := c.ids()
	return c.E.companionRun(ctx, deleteGitTimeout+10*time.Second, false, u, g, c.Cat, c.Proj, nil, full[0], full[1:]...)
}

func (c CompanionDeleteFS) DevNullPath() string { return "/dev/null" }

func (c CompanionDeleteFS) Run(ctx context.Context, env []string, argv ...string) ([]byte, error) {
	return c.run(ctx, env, argv...)
}

func (c CompanionDeleteFS) Lstat(ctx context.Context, p string) (string, time.Time, error) {
	if err := readOnlyPath(p); err != nil {
		return "", time.Time{}, err
	}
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
	switch f[0] {
	case "d":
		return "dir", time.Unix(int64(secs), 0), nil
	case "l":
		return "link", time.Unix(int64(secs), 0), nil
	}
	return "file", time.Unix(int64(secs), 0), nil
}

func (c CompanionDeleteFS) ReadFile(ctx context.Context, p string, max int) ([]byte, error) {
	if err := readOnlyPath(p); err != nil {
		return nil, err
	}
	b, err := c.run(ctx, nil, "head", "-c", strconv.Itoa(max+1), "--", p)
	if err != nil {
		return nil, err
	}
	if len(b) > max {
		return nil, errors.New("fichier trop grand")
	}
	return b, nil
}

func (c CompanionDeleteFS) Realpath(ctx context.Context, p string) (string, error) {
	if err := readOnlyPath(p); err != nil {
		return "", err
	}
	b, err := c.run(ctx, nil, "realpath", "--", p)
	return strings.TrimSpace(string(b)), err
}

// companionRemoveScript : après les gardes (companionGuardSrc : chemin, présence, propriétaire, realpath, aucun lien) — contenu (dotfiles compris, sans suivre de lien ni changer de système de
// fichiers), puis le dossier lui-même. Le dossier n'est plus un point de montage : il est supprimé ENTIÈREMENT.
const companionRemoveScript = `find "$p" -xdev -mindepth 1 -delete || exit 1
rmdir -- "$p"
`

// RemoveAll : supprime le dossier du projet (et seulement lui : le chemin doit être exactement /space/PROJETS/<cat>/<proj>), délai long, cause de l'échec dans l'erreur. Dossier déjà absent : succès
// (reprise après interruption).
func (c CompanionDeleteFS) RemoveAll(ctx context.Context, p string) error {
	want, err := companionPath(c.Cat, c.Proj)
	if err != nil {
		return err
	}
	if p != want {
		return fmt.Errorf("suppression refusée : %s n'est pas le dossier du projet", p)
	}
	u, g := c.ids()
	rctx, cancel := context.WithTimeout(ctx, deleteRemoveTimeout)
	defer cancel()
	_, rerr := c.E.companionRun(rctx, deleteRemoveTimeout, true, u, g, c.Cat, c.Proj, nil, companionRemoveScript)
	if rerr != nil {
		if strings.Contains(rerr.Error(), "dossier du projet absent") { // déjà supprimé
			return nil
		}
		if errors.Is(rerr, context.DeadlineExceeded) || strings.Contains(rerr.Error(), "killed") {
			return fmt.Errorf("délai dépassé (%s) : %w", deleteRemoveTimeout, rerr)
		}
		return rerr
	}
	return nil
}

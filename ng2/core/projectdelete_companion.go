package core

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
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

// deleteRunAllowed : commandes de LECTURE que Run accepte (jamais une suppression sans les gardes de RemoveAll).
var deleteRunAllowed = map[string]bool{"git": true, "find": true, "head": true, "realpath": true, "test": true, "stat": true}

func (c CompanionDeleteFS) Run(ctx context.Context, env []string, argv ...string) ([]byte, error) {
	if len(argv) == 0 || !deleteRunAllowed[argv[0]] {
		return nil, fmt.Errorf("commande %q refusée (lecture seulement : git, find, head, realpath, test, stat)", firstOf(argv))
	}
	for _, a := range argv[1:] {
		if a == "-delete" || a == "-exec" || a == "-execdir" || a == "-ok" || a == "-fprint" {
			return nil, fmt.Errorf("option %q refusée (lecture seulement)", a)
		}
	}
	return c.run(ctx, env, argv...)
}

func firstOf(a []string) string {
	if len(a) == 0 {
		return ""
	}
	return a[0]
}

// lstatScript : nature du chemin (sans suivre les liens) et date. Réponse DÉFINITIVE « absent » : `ABSENT` sur la sortie ET code 3 ; toute autre issue est une erreur (jamais un « absent » déduit d'un échec).
const lstatScript = `p="$1"
if [ -L "$p" ]; then k=l; elif [ -d "$p" ]; then k=d; elif [ -e "$p" ]; then k=f; else echo ABSENT; exit 3; fi
printf '%s %s\n' "$k" "$(stat -c %Y -- "$p" 2>/dev/null || echo 0)"
`

func (c CompanionDeleteFS) Lstat(ctx context.Context, p string) (string, time.Time, error) {
	if err := readOnlyPath(p); err != nil {
		return "", time.Time{}, err
	}
	u, g := c.ids()
	out, err := c.E.companionRun(ctx, deleteGitTimeout+10*time.Second, false, u, g, c.Cat, c.Proj, nil, "sh", "-c", lstatScript, "sh", p)
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 3 && strings.TrimSpace(string(out)) == "ABSENT" {
			return "", time.Time{}, nil
		}
		return "", time.Time{}, fmt.Errorf("sondage du dossier impossible : %w", err)
	}
	f := strings.Fields(strings.TrimSpace(string(out)))
	if len(f) != 2 {
		return "", time.Time{}, errors.New("réponse du compagnon illisible")
	}
	secs, _ := strconv.ParseFloat(f[1], 64)
	switch f[0] {
	case "d":
		return "dir", time.Unix(int64(secs), 0), nil
	case "l":
		return "link", time.Unix(int64(secs), 0), nil
	case "f":
		return "file", time.Unix(int64(secs), 0), nil
	}
	return "", time.Time{}, errors.New("réponse du compagnon illisible")
}

// DirID : identité du dossier du projet (`<périphérique>:<inode>`) — preuve de propriété d'une reprise sur trace (project-delete.md §2.6). Erreur si illisible.
func (c CompanionDeleteFS) DirID(ctx context.Context, p string) (string, error) {
	if err := readOnlyPath(p); err != nil {
		return "", err
	}
	out, err := c.run(ctx, nil, "stat", "-c", "%d:%i", "--", p)
	if err != nil {
		return "", fmt.Errorf("identité du dossier illisible : %w", err)
	}
	id := strings.TrimSpace(string(out))
	if id == "" || strings.ContainsAny(id, " \n") {
		return "", errors.New("identité du dossier illisible")
	}
	return id, nil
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
const companionRemoveScript = `cd -- "$p" || exit 14
[ "$(pwd -P)" = "$p" ] || exit 14
find . -xdev -mindepth 1 -delete || exit 1
cd / || exit 1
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
		var ee *exec.ExitError
		if errors.As(rerr, &ee) && ee.ExitCode() == 14 {
			return errors.New("le chemin du projet a changé pendant la suppression : rien de plus n'est supprimé")
		}
		if errors.Is(rerr, context.DeadlineExceeded) || strings.Contains(rerr.Error(), "killed") {
			return fmt.Errorf("délai dépassé (%s) : %w", deleteRemoveTimeout, rerr)
		}
		return rerr
	}
	return nil
}

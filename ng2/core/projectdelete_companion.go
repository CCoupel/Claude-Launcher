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

// inProject : le chemin lu est le dossier de CE projet ou dessous (jamais un autre projet, ni /space/.claude).
func (c CompanionDeleteFS) inProject(p string) error {
	if err := readOnlyPath(p); err != nil {
		return err
	}
	pd, err := companionPath(c.Cat, c.Proj)
	if err != nil {
		return err
	}
	if p != pd && !strings.HasPrefix(p, pd+"/") {
		return fmt.Errorf("chemin hors du dossier du projet refusé")
	}
	return nil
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
	out, err := c.E.companionRun(ctx, deleteGitTimeout+10*time.Second, false, u, g, c.Cat, c.Proj, nil, full[0], full[1:]...)
	return out, c.E.translateExecErr(ctx, err, 3, 4) // jamais « exit status N » seul ; 3 (absent) et 4 (lien) restent les preuves des scripts de lecture
}

func (c CompanionDeleteFS) DevNullPath() string { return "/dev/null" }

// deleteGitSubs : sous-commandes git de LECTURE que Run admet (celles de CheckGit), avec leurs arguments exacts quand ils sont fixes.
var deleteGitSubs = map[string][]string{
	"status":       {"--porcelain=v1", "--untracked-files=normal", "--no-renames"},
	"rev-parse":    {"--git-dir"},
	"for-each-ref": {gitForEachRefFormat, "refs/heads"},
	"stash":        {"list"},
	"remote":       {},
	"config":       {"--list", "--no-includes", "-z"},
}

// Run : UNIQUEMENT le git durci de CheckGit (`gitArgv`) — préfixe épinglé (-C dir, options -c fixes : aucun autre -c, pas de --exec-path), sous-commande de lecture connue. Toute autre commande (find, rm, sh…) est refusée : les lectures passent par Lstat/ReadFile/Realpath/DirID, la suppression par RemoveAll (gardée).
func (c CompanionDeleteFS) Run(ctx context.Context, env []string, argv ...string) ([]byte, error) {
	const pre = 11 // git -C <dir> + 4 × (-c clé)
	if len(argv) <= pre || argv[0] != "git" || argv[1] != "-C" {
		return nil, fmt.Errorf("commande %q refusée (lecture git seulement)", firstOf(argv))
	}
	if pd, perr := companionPath(c.Cat, c.Proj); perr != nil || argv[2] != pd { // git ne s'exécute QUE dans le dossier de ce projet
		return nil, fmt.Errorf("répertoire git %q refusé (le dossier du projet seulement)", argv[2])
	}
	want := gitArgv(argv[2], c.DevNullPath())
	for i := 0; i < pre; i++ {
		if argv[i] != want[i] {
			return nil, fmt.Errorf("option git %q refusée (préfixe durci imposé)", argv[i])
		}
	}
	fixed, ok := deleteGitSubs[argv[pre]]
	if !ok {
		return nil, fmt.Errorf("sous-commande git %q refusée (lecture seulement)", argv[pre])
	}
	if strings.Join(argv[pre+1:], "\x00") != strings.Join(fixed, "\x00") {
		return nil, fmt.Errorf("arguments git refusés pour %q", argv[pre])
	}
	for _, a := range argv[pre+1:] {
		if strings.HasPrefix(a, "-c") || strings.HasPrefix(a, "--exec-path") || strings.HasPrefix(a, "--output") {
			return nil, fmt.Errorf("option git %q refusée", a)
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
if [ -L "$p" ]; then k=l; elif [ -d "$p" ]; then k=d; elif [ -e "$p" ]; then k=f; else
  q="${p%/*}"
  while [ -n "$q" ] && [ ! -e "$q" ] && [ ! -L "$q" ]; do q="${q%/*}"; done
  [ -n "$q" ] || q=/
  if [ -d "$q" ] && [ ! -L "$q" ] && [ -x "$q" ]; then echo ABSENT; exit 3; fi
  echo "ancetre non traversable" >&2; exit 4
fi
printf '%s %s\n' "$k" "$(stat -c %Y -- "$p" 2>/dev/null || echo 0)"
`

func (c CompanionDeleteFS) Lstat(ctx context.Context, p string) (string, time.Time, error) {
	if err := c.inProject(p); err != nil {
		return "", time.Time{}, err
	}
	u, g := c.ids()
	out, err := c.E.companionRun(ctx, deleteGitTimeout+10*time.Second, false, u, g, c.Cat, c.Proj, nil, "sh", "-c", lstatScript, "sh", p)
	err = c.E.translateExecErr(ctx, err, 3, 4) // 3 + ABSENT = réponse définitive « absent » ; 4 = ancêtre non traversable (erreur, jamais « absent »)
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

// DirID : identité du dossier du projet — inode + date de naissance (`v2:<inode>[:<naissance>]`), SANS numéro de périphérique (instable sur FUSE/MooseFS/NFS/k8s multi-nœuds) — preuve de propriété d'une reprise sur trace (project-delete.md §2.6). Une trace d'un ancien format est donc refusée (échec fermé). Erreur si illisible.
func (c CompanionDeleteFS) DirID(ctx context.Context, p string) (string, error) {
	if err := c.inProject(p); err != nil {
		return "", err
	}
	out, err := c.run(ctx, nil, "stat", "-c", "%i %W", "--", p)
	if err != nil {
		return "", fmt.Errorf("identité du dossier illisible : %w", err)
	}
	f := strings.Fields(strings.TrimSpace(string(out)))
	if len(f) != 2 {
		return "", errors.New("identité du dossier illisible")
	}
	if _, e := strconv.ParseUint(f[0], 10, 64); e != nil || f[0] == "0" {
		return "", errors.New("identité du dossier illisible")
	}
	id := "v2:" + f[0]
	if w, e := strconv.ParseUint(f[1], 10, 64); e == nil && w > 0 {
		id += ":" + f[1]
	}
	return id, nil
}

// readFileScript : lecture d'un fichier ordinaire, sans lien (ni lui ni un composant : le chemin réel est le chemin demandé), sur le chemin réel.
const readFileScript = `[ ! -L "$1" ] || exit 4
[ -f "$1" ] || exit 3
r=$(realpath -- "$1") || exit 4
[ "$r" = "$1" ] || exit 4
head -c "$2" -- "$r"
`

func (c CompanionDeleteFS) ReadFile(ctx context.Context, p string, max int) ([]byte, error) {
	if err := c.inProject(p); err != nil {
		return nil, err
	}
	b, err := c.run(ctx, nil, "sh", "-c", readFileScript, "sh", p, strconv.Itoa(max+1))
	if err != nil {
		return nil, err
	}
	if len(b) > max {
		return nil, errors.New("fichier trop grand")
	}
	return b, nil
}

func (c CompanionDeleteFS) Realpath(ctx context.Context, p string) (string, error) {
	if err := c.inProject(p); err != nil {
		return "", err
	}
	b, err := c.run(ctx, nil, "realpath", "--", p)
	return strings.TrimSpace(string(b)), err
}

// companionRemoveScript : après les gardes (companionGuardSrc : chemin, présence, propriétaire, realpath, aucun lien) — contenu (dotfiles compris, sans suivre de lien ni changer de système de
// fichiers), puis le dossier lui-même. Le dossier n'est plus un point de montage : il est supprimé ENTIÈREMENT.
const companionRemoveScript = `exp="$2"
cd -- "$p" || exit 14
[ "$(pwd -P)" = "$p" ] || exit 14
if [ -n "$exp" ]; then
  v=$(stat -c '%i %W' .) || exit 15
  id="v2:${v% *}"; w=${v#* }; [ "$w" -gt 0 ] 2>/dev/null && id="$id:$w"
  [ "$id" = "$exp" ] || exit 15
fi
find . -xdev -mindepth 1 -delete || exit 16
cd / || exit 17
rmdir -- "$p" || exit 17
`

// RemoveAll : supprime le dossier du projet (et seulement lui : le chemin doit être exactement /space/PROJETS/<cat>/<proj>), délai long, cause de l'échec dans l'erreur. Dossier déjà absent : succès
// (reprise après interruption).
func (c CompanionDeleteFS) RemoveAll(ctx context.Context, p string) error {
	return c.RemoveAllWithID(ctx, p, "")
}

// RemoveAllWithID : RemoveAll qui oppose, après le cd et AVANT toute suppression, l'identité prouvée du dossier (id vide : sans contrôle d'identité) — audit sécurité M2.
func (c CompanionDeleteFS) RemoveAllWithID(ctx context.Context, p, id string) error {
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
	_, rerr := c.E.companionRun(rctx, deleteRemoveTimeout, true, u, g, c.Cat, c.Proj, nil, companionRemoveScript, id)
	if rerr != nil {
		if strings.Contains(rerr.Error(), "dossier du projet absent") { // déjà supprimé
			return nil
		}
		var ee *exec.ExitError
		if errors.As(rerr, &ee) && ee.ExitCode() == 15 {
			return errors.New("le dossier n'est plus celui qui a été vérifié (identité différente) : rien n'est supprimé")
		}
		if errors.As(rerr, &ee) && ee.ExitCode() == 14 {
			return errors.New("le chemin du projet a changé pendant la suppression : rien de plus n'est supprimé")
		}
		if errors.As(rerr, &ee) && ee.ExitCode() == 16 {
			return errors.New("contenu du projet non supprimé : permission refusée ou fichier verrouillé dans ton stockage")
		}
		if errors.As(rerr, &ee) && ee.ExitCode() == 17 {
			return errors.New("dossier du projet non supprimé : permission refusée sur le dossier parent (catégorie) ou dossier non vide — le contenu est supprimé, relance la suppression après avoir corrigé les droits")
		}
		if errors.Is(rerr, context.DeadlineExceeded) || strings.Contains(rerr.Error(), "killed") {
			return fmt.Errorf("délai dépassé (%s) : %w", deleteRemoveTimeout, rerr)
		}
		return rerr
	}
	return nil
}

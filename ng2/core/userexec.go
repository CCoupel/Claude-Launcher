package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"claude-launcher-ng2/platform"
)

// Toute commande lancée vers un backend d'UTILISATEUR (kubectl, docker, exec dans son conteneur) a un DÉLAI et toute sortie lue par le launcher est
// BORNÉE (T22, audit LOT-3.2 B1) : un projet hostile (fichier de plusieurs Gio, dépôt de millions de fichiers, FIFO, processus qui ne rend jamais la main)
// ne peut ni épuiser la mémoire du pod launcher partagé ni retenir un processus ou un compteur indéfiniment.

var (
	userCmdTimeout   = 60 * time.Second // opérations (start, stop, patch, exec courts)
	userReadTimeout  = 15 * time.Second // lectures et sondages
	userLongTimeout  = 5 * time.Minute  // installation de claude
	userCloneTimeout = 30 * time.Minute // clone d'un dépôt (la création asynchrone vit 30 min : le délai de la commande est le MÊME)
	userOpenTimeout  = 30 * time.Second // ouverture d'un fichier servi (premier octet)
	userServeTimeout = 10 * time.Minute // durée totale d'un fichier servi
)

// Plafonds de sortie lue.
const (
	maxListOut  = 8 << 20  // JSON de découverte / liste d'objets
	maxSmallOut = 64 << 10 // inspect, résolution de chemin, listing de dossier
	maxGitOut   = 4 << 10  // état git
)

// ErrOutputTooLarge : la sortie d'une commande dépasse le plafond ; la commande est tuée.
var ErrOutputTooLarge = errors.New("sortie trop volumineuse")

// newCmd : commande de l'exec argv. Backend d'utilisateur : délai d, tuée à l'échéance (et ses tubes libérés peu après).
func (e Engine) newCmd(d time.Duration, argv []string) *exec.Cmd {
	return e.newCmdCtx(context.Background(), d, argv)
}

// newCmdCtx : newCmd annulable par parent (création annulée par l'utilisateur : la commande est tuée).
func (e Engine) newCmdCtx(parent context.Context, d time.Duration, argv []string) *exec.Cmd {
	if !e.B.owned() {
		return platform.NoWindow(exec.Command(argv[0], argv[1:]...))
	}
	ctx, cancel := context.WithTimeout(parent, d)
	time.AfterFunc(d+time.Second, cancel) // libère le contexte ; l'échéance a déjà tué la commande
	c := platform.NoWindow(exec.CommandContext(ctx, argv[0], argv[1:]...))
	c.WaitDelay = 2 * time.Second
	return c
}

// readBounded : lance c, lit au plus max octets de sa sortie standard ; au-delà la commande est tuée et ErrOutputTooLarge rendue avec les max premiers octets.
func readBounded(c *exec.Cmd, max int64) ([]byte, error) {
	out, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := c.Start(); err != nil {
		return nil, err
	}
	b, _ := io.ReadAll(io.LimitReader(out, max+1))
	if int64(len(b)) > max {
		_ = c.Process.Kill()
		_ = c.Wait()
		return b[:max], ErrOutputTooLarge
	}
	return b, c.Wait()
}

// output : c.Output() borné (sortie plafonnée à max octets, délai de la commande).
func (e Engine) output(c *exec.Cmd, max int64) ([]byte, error) { return readBounded(c, max) }

// execOut : exec dans le conteneur, sortie bornée, délai d.
func (e Engine) execOut(obj string, d time.Duration, max int64, stdin []byte, argv ...string) ([]byte, error) {
	a := e.ExecArgv(obj, false, false, argv...)
	c := e.newCmd(d, a)
	if stdin != nil {
		c.Stdin = bytes.NewReader(stdin)
	}
	return readBounded(c, max)
}

// cappedBuf : tampon qui garde au plus max octets et jette le reste (messages d'erreur d'une commande : jamais plus que le plafond en mémoire).
type cappedBuf struct {
	b   bytes.Buffer
	max int
}

func (c *cappedBuf) Write(p []byte) (int, error) {
	if r := c.max - c.b.Len(); r > 0 {
		if len(p) < r {
			r = len(p)
		}
		c.b.Write(p[:r])
	}
	return len(p), nil
}

// combinedOut : sortie standard et d'erreur d'une commande, plafonnée à 64 Kio (messages d'erreur seulement).
func combinedOut(c *exec.Cmd) ([]byte, error) {
	cb := &cappedBuf{max: maxSmallOut}
	c.Stdout, c.Stderr = cb, cb
	err := c.Run()
	return cb.b.Bytes(), err
}

// userWriteScript : écriture ATOMIQUE et sans lien d'un fichier du volume de l'utilisateur, sous son uid. $1 : taille maximale ; $2 : chemin absolu (dernier argument).
// Le dossier ne contient aucun lien symbolique (realpath), la cible existante est un fichier ordinaire (jamais un lien : un dépôt hostile ne redirige pas
// l'écriture vers un autre fichier de l'utilisateur) ; le contenu va dans un fichier temporaire du MÊME dossier (mktemp : O_EXCL), puis rename(2) —
// qui remplace un lien lui-même, jamais sa cible.
const userWriteSrc = `t="$2"; d=${t%/*}
[ -n "$d" ] || exit 2
[ ! -L "$d" ] || exit 4
mkdir -p -- "$d" || exit 2
[ "$(realpath -- "$d")" = "$d" ] || exit 4
if [ -L "$t" ] || [ -d "$t" ] || [ -p "$t" ] || [ -S "$t" ] || [ -b "$t" ] || [ -c "$t" ]; then exit 5; fi
tmp=$(mktemp -- "$d/.cl-tmp.XXXXXX") || exit 2
trap 'rm -f -- "$tmp"' EXIT
head -qc "$1" | tee -- "$tmp" >/dev/null || exit 2
mv -f -- "$tmp" "$t" && trap - EXIT`

// userWriteScript : userWriteSrc sur UNE ligne (journaux d'exec lisibles : la commande et son chemin restent ensemble).
var userWriteScript = strings.ReplaceAll(userWriteSrc, "\n", "; ")

// safeWrite : écrit content (max octets au plus) dans path, dans le conteneur obj, selon userWriteScript.
func (e Engine) safeWrite(obj, path string, content []byte, max int) error {
	if len(content) > max {
		return errors.New("contenu trop gros")
	}
	if _, _, _, ok := projectRel(path); ok { // fichier du dossier d'un projet : par le compagnon (LOT-2.2), ouvert ou fermé
		return e.writeProjectFile(path, content, max, "")
	}
	deadline := time.Now().Add(goneRetryFor)
	for {
		err, gone := e.safeWriteOnce(obj, path, content, max)
		if err == nil || !gone {
			return err
		}
		// conteneur absent / pas en marche (rollout, pod en démarrage) : la commande n'a PAS tourné — reprise bornée, jamais de rejeu d'une écriture qui a eu lieu
		if r := e.bootstrapRefusal(obj); r != "" {
			return errors.New(r)
		}
		if time.Now().Add(goneRetryGap).After(deadline) {
			return err
		}
		time.Sleep(goneRetryGap)
	}
}

// safeWriteOnce : une tentative ; gone : l'échec est « conteneur absent / pas en marche ».
func (e Engine) safeWriteOnce(obj, path string, content []byte, max int) (error, bool) {
	c := e.newCmd(userCmdTimeout, e.ExecArgv(obj, false, false, "sh", "-c", userWriteScript, "sh", fmt.Sprint(max), path))
	c.Stdin = bytes.NewReader(content)
	eb := &cappedBuf{max: 1 << 10}
	c.Stdout, c.Stderr = eb, eb
	err := c.Run()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return nil, false
	case errors.As(err, &ee) && ee.ExitCode() == 4:
		return errors.New("écriture refusée : un lien symbolique se trouve dans le chemin du dossier"), false
	case errors.As(err, &ee) && ee.ExitCode() == 5:
		return errors.New("écriture refusée : la cible est un lien ou n'est pas un fichier ordinaire"), false
	}
	why, _, _ := strings.Cut(strings.TrimSpace(eb.b.String()), "\n")
	code := -1
	if ee != nil {
		code = ee.ExitCode()
	}
	// la cause est une LISTE BLANCHE (jamais la ligne brute de l'outil : elle peut citer l'API, un compte de service, un nom de pod ou un chemin)
	if cause := WriteCause(why); cause != "" {
		return errors.New("écriture impossible dans ton stockage : " + cause), isContainerGone(why)
	}
	return fmt.Errorf("écriture impossible dans ton stockage (cause non classée, code de sortie %d)", code), isContainerGone(why)
}

// WriteCause : cause nommée d'un échec d'écriture/exec d'après la sortie d'erreur de l'outil — LISTE BLANCHE ; "" si non reconnue. Le texte brut n'est jamais repris.
func WriteCause(line string) string {
	m := strings.ToLower(line)
	for _, c := range []struct{ pat, say string }{
		{"permission denied", "Permission denied"},
		{"read-only file system", "Read-only file system"},
		{"no space left on device", "No space left on device"},
		{"disk quota exceeded", "Disk quota exceeded"},
		{"operation not permitted", "Operation not permitted"},
		{"input/output error", "Input/output error"},
		{"too many open files", "Too many open files"},
	} {
		if strings.Contains(m, c.pat) {
			return c.say
		}
	}
	if isContainerGone(line) {
		return "conteneur absent ou pas en marche"
	}
	return ""
}

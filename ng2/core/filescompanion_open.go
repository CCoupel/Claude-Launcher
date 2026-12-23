package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// /files par le compagnon (contrat v8 §10, #381) : un flux de lecture par exec sous l'uid du projet, mêmes gardes que Read, jamais le conteneur du projet.

const (
	companionOpenMax     = 64 << 20         // taille servie au plus
	companionOpenTimeout = 60 * time.Second // durée totale d'un flux
)

// ErrFilesNotWired : conservé pour les tests de garde (plus rendu).
var ErrFilesNotWired = errors.New("opération de fichiers non disponible par le compagnon")

// ErrFileTooBig : fichier au-delà de la taille servie.
var ErrFileTooBig = errors.New("fichier trop gros pour /files (64 Mio au plus)")

// companionOpenStatSrc : fichier ordinaire du projet, sans lien ; sort sa taille puis son chemin réel relatif au projet.
const companionOpenStatSrc = `t="$p/$2"; [ -e "$t" ] || exit 20
[ -f "$t" ] && [ ! -L "$t" ] || exit 5
rt=$(realpath -- "$t") || exit 4; case "$rt" in "$p"/*) ;; *) exit 4 ;; esac
printf '%s\n%s\n' "$(stat -c %s -- "$rt")" "${rt#"$p"/}"`

// companionOpenStreamSrc : mêmes gardes puis le flux : $3 = premier octet (1 = début), $4 = nombre d'octets (0 = jusqu'à la fin), $5 = chemin réel relatif vérifié.
const companionOpenStreamSrc = `t="$p/$2"; [ -f "$t" ] && [ ! -L "$t" ] || exit 5
rt=$(realpath -- "$t") || exit 4; case "$rt" in "$p"/*) ;; *) exit 4 ;; esac
[ "${rt#"$p"/}" = "$5" ] || exit 4 # le chemin réel est celui qui a passé les refus (cachés, sensibles) à l'étape de taille : un lien substitué entre-temps est refusé
if [ "$4" = 0 ]; then exec tail -c +"$3" -- "$rt"; else tail -c +"$3" -- "$rt" | head -c "$4"; fi`

func (f companionFiles) Open(ctx context.Context, cat, proj, rel string, off, n int64) (io.ReadCloser, int64, error) {
	if off < 0 {
		return nil, 0, errors.New("plage invalide")
	}
	if err := companionRel(rel); err != nil {
		return nil, 0, err
	}
	if openHidden(rel) {
		return nil, 0, errors.New("fichier non servi")
	}
	if err := f.E.companionUsable(ctx); err != nil {
		return nil, 0, err // compagnon indisponible : refus nommé, jamais de lecture de repli
	}
	uid, gid, uerr := f.E.companionUID(cat, proj)
	if uerr != nil {
		return nil, 0, uerr
	}
	out, err := f.E.companionExecArgs(ctx, int(uid), int(gid), cat, proj, nil, companionOpenStatSrc, rel)
	if errors.Is(err, errCompanionNoProject) {
		return nil, 0, fs.ErrNotExist
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		switch ee.ExitCode() {
		case 20:
			return nil, 0, fs.ErrNotExist
		case 4, 5:
			return nil, 0, errors.New("lecture refusée : la cible n'est pas un fichier ordinaire du projet")
		}
	}
	if err != nil {
		return nil, 0, err
	}
	l := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	size, perr := strconv.ParseInt(l[0], 10, 64)
	if len(l) != 2 || perr != nil || size < 0 {
		return nil, 0, errors.New("réponse du compagnon illisible")
	}
	if openHidden(l[1]) || sensitiveRel(l[1]) {
		return nil, 0, errors.New("fichier non servi") // un lien interne vers un élément caché ne le contourne pas
	}
	if size > companionOpenMax {
		return nil, size, ErrFileTooBig
	}
	if off > size {
		return nil, size, errors.New("plage hors du fichier")
	}
	if n == 0 || off == size {
		return io.NopCloser(strings.NewReader("")), size, nil
	}
	if n < 0 || n > size-off {
		n = size - off
	}
	rc, err := f.E.companionStream(ctx, int(uid), int(gid), cat, proj, companionOpenStreamSrc, rel, strconv.FormatInt(off+1, 10), strconv.FormatInt(n, 10), l[1])
	if err != nil {
		return nil, size, err
	}
	return rc, size, nil
}

// companionStream : exec dans le compagnon dont la sortie standard est rendue en flux ; fermé (ou annulé, ou 60 s écoulées), le processus est tué et le cycle de vie libéré.
func (e Engine) companionStream(ctx context.Context, uid, gid int, cat, proj, script string, args ...string) (io.ReadCloser, error) {
	path, err := companionPath(cat, proj)
	if err != nil {
		return nil, err
	}
	if !validID(int64(uid)) || !validID(int64(gid)) {
		return nil, errors.New("identité du traitement invalide (jamais root)")
	}
	var rels []func()
	release := func() {
		for i := len(rels) - 1; i >= 0; i-- {
			rels[i]()
		}
	}
	if g := e.B.gate; g != nil {
		rel, gerr := g.AcquireExec(e.B.uid)
		if gerr != nil {
			return nil, gerr
		}
		rels = append(rels, rel)
	}
	c := e.supervisor()
	if lerr := c.life.RLock(ctx, companionWaitMax); lerr != nil {
		release()
		return nil, lerr
	}
	rels = append(rels, c.life.RUnlock)
	eng, found, _, eerr := e.companionEngine()
	if eerr != nil || !found {
		release()
		return nil, errors.New("compagnon injoignable ou absent")
	}
	argv := append([]string{"sh", "-c", fmt.Sprintf(companionGuardSrc, uid) + script, "sh", path}, args...)
	cmd := eng.newCmdCtx(ctx, companionOpenTimeout, eng.companionExecArgv(int64(uid), int64(gid), false, argv...))
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		release()
		return nil, err
	}
	return &companionFlow{r: out, cmd: cmd, release: release}, nil
}

type companionFlow struct {
	r       io.ReadCloser
	cmd     *exec.Cmd
	release func()
	once    sync.Once
}

func (c *companionFlow) Read(p []byte) (int, error) { return c.r.Read(p) }

func (c *companionFlow) Close() error {
	c.once.Do(func() {
		_ = c.cmd.Process.Kill()
		_ = c.cmd.Wait()
		c.release()
	})
	return nil
}

// Move : renomme le dossier du projet dans PROJETS par le compagnon (même volume : un renommage ; jamais d'exec dans le conteneur du projet, donc pas d'EBUSY).
func (f companionFiles) Move(ctx context.Context, cat, proj, newCat, newProj string) error {
	if _, err := companionPath(newCat, newProj); err != nil {
		return err
	}
	if cat == newCat && proj == newProj {
		return errors.New("même emplacement")
	}
	if err := f.E.companionUsable(ctx); err != nil {
		return err
	}
	unlock, err := LockProjectFiles(ctx, f.LockKey(cat, proj), projectLockWait)
	if err != nil {
		return err
	}
	defer unlock()
	uid, gid, uerr := f.E.companionUID(cat, proj)
	if uerr != nil {
		return uerr
	}
	const src = `d="$2"; nd="$3"
[ ! -e "$nd" ] && [ ! -L "$nd" ] || exit 6
[ ! -L "$d" ] || exit 4
mkdir -p -- "$d" || exit 2
[ "$(realpath -- "$d")" = "$d" ] || exit 4
mv -n -- "$p" "$nd" || exit 2
[ -d "$nd" ] && [ ! -e "$p" ] || exit 2`
	_, err = f.E.companionExecArgs(ctx, int(uid), int(gid), cat, proj, nil, src, companionMount+"/"+newCat, companionMount+"/"+newCat+"/"+newProj)
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		switch ee.ExitCode() {
		case 6:
			return errors.New("un projet porte déjà ce nom")
		case 4:
			return errors.New("déplacement refusé : un lien symbolique se trouve dans le chemin")
		case 2:
			return errors.New("déplacement impossible dans ton stockage")
		}
	}
	return err
}

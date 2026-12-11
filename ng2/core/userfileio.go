package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Routage des fichiers d'un projet par le compagnon (LOT-2.2, #372) : contracts/user-backends.md §4 bis « Routage des fichiers d'un projet ».

// projectRel : « /space/PROJETS/<cat>/<proj>/<rel> » → catégorie, projet et chemin relatif ; faux hors du dossier d'un projet (le .claude et le reste ne sont pas routés).
func projectRel(abs string) (cat, proj, rel string, ok bool) {
	rest, found := strings.CutPrefix(abs, companionMount+"/")
	if !found {
		return "", "", "", false
	}
	p := strings.SplitN(rest, "/", 3)
	if len(p) != 3 || p[2] == "" || !userSegRE.MatchString(p[0]) || !userSegRE.MatchString(p[1]) {
		return "", "", "", false
	}
	if companionRel(p[2]) != nil { // « .. », segments vides ou exotiques : refusés comme pour le compagnon (audit sécurité m4)
		return "", "", "", false
	}
	return p[0], p[1], p[2], true
}

// UserFileSum : condensé attendu d'une écriture d'après le contenu lu (has faux : le fichier n'existait pas).
func UserFileSum(content []byte, has bool) string {
	if !has {
		return CompanionExpectAbsent
	}
	h := sha256.Sum256(content)
	return hex.EncodeToString(h[:])
}

// companionUsable : le compagnon du backend est utilisable maintenant (cache, puis une relecture). Sinon : création lancée EN ARRIÈRE-PLAN (jamais d'attente : un affichage ne bloque pas sur un
// démarrage d'image) et refus nommé avec la cause (« en démarrage : réessaie », « en pause », « absent »…).
func (e Engine) companionUsable(ctx context.Context) error {
	cached := e.CompanionStatus()
	if cached.Usable() {
		return nil
	}
	st := cached
	if e.companionStateAge() > 5*time.Second { // une relecture au plus toutes les 5 s (30 projets arrêtés : un seul inspect par passe)
		st = e.RefreshCompanionState(ctx)
	}
	if st.Usable() {
		return nil
	}
	if st.Kind == "absent" || st.Kind == "starting" {
		e.kickCompanion()
	}
	return e.companionErr(errors.New(st.Refusal()))
}

// kickCompanion : EnsureCompanion en tâche de fond (un seul à la fois par superviseur).
func (e Engine) kickCompanion() {
	c := e.supervisor()
	if !c.kicking.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer c.kicking.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		_ = e.EnsureCompanion(ctx)
	}()
}

func (e Engine) companionErr(cause error) error {
	return errors.New("compagnon de fichiers du backend « " + shortName(e.B.Name) + " » : " + ScrubMessage(cause.Error()))
}

// readProjectFile : lit un fichier du dossier d'un projet (≤ max octets) PAR LE COMPAGNON. Compagnon indisponible : si le conteneur du projet tourne (ouverture, F5), lecture de repli EN LECTURE SEULE par exec dans
// ce conteneur — Ouvrir ne dépend pas du compagnon ; sinon refus nommé du compagnon. found faux : fichier absent.
func (e Engine) readProjectFile(abs string, max int) (b []byte, found bool, err error) {
	cat, proj, rel, ok := projectRel(abs)
	if !ok {
		return nil, false, errors.New("chemin hors du dossier d'un projet")
	}
	ctx, cancel := context.WithTimeout(context.Background(), userCmdTimeout)
	defer cancel()
	if uerr := e.companionUsable(ctx); uerr != nil {
		if st := e.CompanionStatus(); st.Kind == "starting" || st.Kind == "absent" || st.ErrKind == "unreachable" { // pool refusé, erreur, pause : tout est refusé, aucune lecture de repli
			if fb, ffound, ferr := e.readFileInContainer(e.ObjectName(cat, proj), abs, max); ferr == nil {
				return fb, ffound, nil
			}
		}
		return nil, false, uerr
	}
	uid, gid := e.B.runAs()
	b, err = e.CompanionReadFile(ctx, int(uid), int(gid), cat, proj, rel)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	}
	if len(b) > max {
		b = b[:max]
	}
	return b, true, nil
}

// readFileInContainer : lecture de repli par exec dans le conteneur du projet (Ouvrir/F5 ne dépendent pas du compagnon). Échec d'exec : fichier absent (comme avant) ; conteneur arrêté : l'appelant garde le refus du compagnon.
func (e Engine) readFileInContainer(obj, abs string, max int) ([]byte, bool, error) {
	if _, running, ok := e.UserBootState(obj); !ok || !running {
		return nil, false, errors.New("conteneur du projet arrêté")
	}
	b, err := e.execOut(obj, userReadTimeout, int64(max)+1, nil, "sh", "-c", `[ ! -L "$1" ] || exit 4; [ -f "$1" ] || exit 3; head -c $2 -- "$1"`, "sh", abs, strconv.Itoa(max+1))
	var ee *exec.ExitError
	switch {
	case err == nil || errors.Is(err, ErrOutputTooLarge):
		return b, true, nil
	case errors.As(err, &ee) && ee.ExitCode() == 3:
		return nil, false, nil // fichier absent
	}
	return nil, false, err // erreur d'exec ou lecture : jamais « absent »
}

// writeProjectFile : écrit un fichier du dossier d'un projet PAR LE COMPAGNON, sous le verrou d'écriture du projet ; expectSum : condensé attendu ("" aucun, CompanionExpectAbsent, sha256 du contenu
// lu). Compagnon indisponible : refus nommé, JAMAIS d'écriture de repli.
func (e Engine) writeProjectFile(abs string, content []byte, max int, expectSum string) error {
	cat, proj, rel, ok := projectRel(abs)
	if !ok {
		return errors.New("chemin hors du dossier d'un projet")
	}
	if len(content) > max {
		return errors.New("contenu trop gros")
	}
	ctx, cancel := context.WithTimeout(context.Background(), userCmdTimeout+projectLockWait)
	defer cancel()
	if uerr := e.companionUsable(ctx); uerr != nil {
		return uerr // jamais d'écriture hors compagnon (décision GATE 2, P5) : refus nommé
	}
	unlock, err := LockProjectFiles(ctx, ProjectFileKey(e.B.uid, e.B.Name, cat, proj), projectLockWait)
	if err != nil {
		return err
	}
	defer unlock()
	uid, gid := e.B.runAs()
	return e.CompanionWriteFile(ctx, int(uid), int(gid), cat, proj, rel, content, expectSum)
}

// projectLockWait : attente du verrou d'écriture d'un projet.
const projectLockWait = 30 * time.Second

// ProjectFilesKey : clé du verrou d'opération de fichiers d'un projet (écritures par le compagnon et suppression).
func (e Engine) ProjectFilesKey(cat, name string) string {
	return ProjectFileKey(e.B.uid, e.B.Name, cat, name)
}

// CompanionDeleteReady : le compagnon est prêt ET git y est présent (outils standard) — sinon refus nommé, rien n'est supprimé (project-delete.md §2.1). Jamais d'attente ni de démarrage du projet.
func (e Engine) CompanionDeleteReady(ctx context.Context) error {
	if err := e.companionUsable(ctx); err != nil {
		return DeleteBlocked{Kind: "companion", Msg: err.Error()}
	}
	if st := e.CompanionStatus(); !st.DeleteOK() {
		return DeleteBlocked{Kind: "git", Msg: e.companionErr(errors.New("outils standard non installés : git absent du compagnon")).Error()}
	}
	return nil
}

// companionCreateWait / companionPollEvery : attente bornée du compagnon à la création d'un projet (variables : réglées par les tests).
var (
	companionCreateWait = 2 * time.Minute
	companionPollEvery  = time.Second
)

// SetCompanionCreateWaitForTest : attente et pas de sondage du compagnon à la création (tests) ; rend la restauration.
func SetCompanionCreateWaitForTest(wait, every time.Duration) func() {
	ow, oe := companionCreateWait, companionPollEvery
	companionCreateWait, companionPollEvery = wait, every
	return func() { companionCreateWait, companionPollEvery = ow, oe }
}

// awaitCompanion : le compagnon est créé s'il manque puis ATTENDU jusqu'à Usable(), dans la limite de companionCreateWait ; progression visible, annulable par ctx ; un état terminal (erreur, pause, refus) ou le délai
// = erreur nommée (rien n'a été créé). Appelé AVANT toute création d'objet du projet.
func (e Engine) awaitCompanion(ctx context.Context, progress func(string, int)) error {
	if !e.B.owned() || e.B.uid == "" {
		return nil
	}
	if st := e.RefreshCompanionState(ctx); st.Usable() {
		return nil
	}
	progress("compagnon de fichiers", 8)
	if err := e.EnsureCompanion(ctx); err != nil {
		if ctx.Err() != nil {
			return context.Canceled
		}
		return e.companionErr(err)
	}
	deadline := time.Now().Add(companionCreateWait)
	for {
		st := e.RefreshCompanionState(ctx)
		if st.Usable() {
			return nil
		}
		if st.Kind == "error" || st.Kind == "paused" {
			return e.companionErr(errors.New(st.Refusal()))
		}
		if !time.Now().Before(deadline) {
			return e.companionErr(fmt.Errorf("pas prêt après %s : %s", companionCreateWait.Round(time.Second), st.Refusal()))
		}
		select {
		case <-ctx.Done():
			return context.Canceled
		case <-time.After(companionPollEvery):
		}
	}
}

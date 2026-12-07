package core

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"
)

// État transitoire « fichiers » d'un projet FERMÉ (#353, contrat user-backends.md §5 bis) : une action = un cycle complet — le launcher démarre le projet en mode `files`, fait UNE lecture ou UNE écriture,
// puis le referme, toujours (defer). Aucun bail, aucun bouton : l'utilisateur ne choisit rien.

// FilesOp : nature de l'action en cours (champ filesOp de la ligne de l'arbre).
type FilesOp string

const (
	FilesRead  FilesOp = "read"
	FilesWrite FilesOp = "write"
)

// MaxFilesActionsPerIdentity : actions en cours (attente du verrou comprise) par identité, tous projets confondus.
const MaxFilesActionsPerIdentity = 2

var (
	// ErrFilesTooMany : plafond par identité atteint — rien n'est démarré.
	ErrFilesTooMany = errors.New("trop d'actions en cours sur des projets fermés : réessaie dans un instant")
	// ErrFilesCloseFailed : la fermeture du projet a échoué malgré le nouvel essai — « Forcer la fermeture… » est proposé ; jamais de démarrage complet.
	ErrFilesCloseFailed = errors.New("fermeture du projet impossible : utilise « Forcer la fermeture… »")
	// ErrFilesProjectOpen : le projet tourne en démarrage COMPLET (ouvert) — une action « fichiers » ne le démarre, ni ne le ferme jamais ; l'appelant lit/écrit par le chemin du conteneur ouvert, ou refuse (#353, F12).
	ErrFilesProjectOpen = errors.New("le projet est ouvert : ferme-le ou ouvre-le pour modifier ses réglages")
	// ErrFilesStateUnreadable : l'état du conteneur (arrêté / en marche) n'a pas pu être lu — refus AVANT tout dépôt de marqueur, rien n'est démarré ni fermé (fail-closed, F17).
	ErrFilesStateUnreadable = errors.New("état du projet illisible : réessaie dans un instant (rien n'a été démarré)")
	// ErrFilesBusy : une action sur le projet dépasse le plafond (Fermer / Ouvrir ne l'attendent plus).
	ErrFilesBusy = errors.New("une action sur les fichiers du projet est en cours depuis plus de 2 minutes : utilise « Forcer la fermeture… »")
)

// filesActionCap : plafond d'une action (attente de démarrage comprise), et d'attente d'un Fermer / Ouvrir ; « Forcer » n'agit qu'au-delà (variable : tests).
var filesActionCap = 120 * time.Second

// SetFilesActionTimersForTest : règle le plafond d'une action (120 s), l'attente de la phase files et de l'exec — USAGE DES TESTS SEULEMENT ; rend la fonction qui rétablit les valeurs.
func SetFilesActionTimersForTest(actionCap, startWait time.Duration) (restore func()) {
	oc, ow, oe := filesActionCap, userFilesWait, userExecReadyWait
	filesActionCap, userFilesWait, userExecReadyWait = actionCap, startWait, startWait
	return func() { filesActionCap, userFilesWait, userExecReadyWait = oc, ow, oe }
}

type filesAction struct {
	op      FilesOp
	started time.Time
	cancel  context.CancelFunc
}

var (
	filesActions sync.Map // objet → *filesAction : registre des actions EN COURS dans ce launcher (mémoire seule)
	filesSlots   sync.Map // objet → chan struct{} (capacité 1) : verrou de l'action du projet
	filesIdents  sync.Map // uid → *int32 : actions en cours de l'identité
	filesNotify  atomic.Value
)

// SetFilesOpNotifier : fonction appelée (uid, objet) au DÉBUT et à la FIN de chaque action — l'interface y pousse un rafraîchissement de l'arbre.
func SetFilesOpNotifier(f func(uid, obj string)) { filesNotify.Store(f) }

func notifyFiles(uid, obj string) {
	if f, _ := filesNotify.Load().(func(uid, obj string)); f != nil {
		f(uid, obj)
	}
}

// FilesOpOf : accès au registre — l'action en cours sur l'objet (ok faux : aucune).
func FilesOpOf(obj string) (op FilesOp, ok bool) {
	if v, found := filesActions.Load(obj); found {
		return v.(*filesAction).op, true
	}
	return "", false
}

// FilesOpOfProject : FilesOpOf du projet cat/name de ce backend d'utilisateur.
func (e Engine) FilesOpOfProject(cat, name string) (FilesOp, bool) {
	return FilesOpOf(e.ObjectName(cat, name))
}

func filesSlot(obj string) chan struct{} {
	c, _ := filesSlots.LoadOrStore(obj, make(chan struct{}, 1))
	return c.(chan struct{})
}

// WithFilesAction : action « fichiers » sur le projet FERMÉ cat/name — verrou par projet (la 2e action attend), 2 actions au plus par identité (ErrFilesTooMany, rien n'est démarré), démarrage en mode
// `files` (StartUserFilesOnly : gardes F1/F2/F6), fn(ctx) — le ctx est annulé par « Forcer » ou la déconnexion du client —, puis fermeture GARANTIE dans un defer (succès, erreur, panique, délai) : stop
// (docker/podman) ou un seul patch replicas 0 + retrait de CL_START_MODE (k8s), deux essais, sinon ErrFilesCloseFailed. Le registre (filesOp) est posé au début et retiré dans tous les cas ; l'arbre est notifié
// (SetFilesOpNotifier) au début et à la fin.
func (e Engine) WithFilesAction(ctx context.Context, cat, name string, op FilesOp, fn func(ctx context.Context) error) (err error) {
	obj := e.ObjectName(cat, name)
	uid := e.B.uid
	if err := e.ownerOf(obj); err != nil {
		return err
	}
	cnt, _ := filesIdents.LoadOrStore(uid, new(int32))
	if atomic.AddInt32(cnt.(*int32), 1) > MaxFilesActionsPerIdentity {
		atomic.AddInt32(cnt.(*int32), -1)
		return ErrFilesTooMany
	}
	defer atomic.AddInt32(cnt.(*int32), -1)
	slot := filesSlot(obj)
	wt := time.NewTimer(filesActionCap) // l'attente du verrou est bornée comme une action : un verrou gardé (ouverture lente, action bloquée) ne fait pas attendre ni compter l'appelant indéfiniment (#357)
	defer wt.Stop()
	select { // une action à la fois par projet : la suivante attend
	case slot <- struct{}{}:
	case <-wt.C:
		return ErrFilesBusy
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-slot }()
	actx, cancel := context.WithCancel(ctx)
	defer cancel()
	a := &filesAction{op: op, started: time.Now(), cancel: cancel}
	filesActions.Store(obj, a)
	notifyFiles(uid, obj)
	defer func() { // exécuté APRÈS la fermeture (LIFO) : la ligne ne redevient « fermée » qu'une fois le projet réellement refermé
		filesActions.Delete(obj)
		notifyFiles(uid, obj)
	}()
	// F12 : un projet ouvert en démarrage complet n'est ni démarré ni FERMÉ par une action « fichiers » (session perdue) — refus avant tout, et la fermeture n'a lieu que si le conteneur est encore en mode `files`
	_, running, ok := e.userBootOutdated(obj)
	if !ok { // F17 : état illisible = refus, avant tout dépôt de marqueur / patch ; la fermeture sur échec de démarrage ne vaut que pour un état « arrêté » (ou mode fichiers) LU ici
		return ErrFilesStateUnreadable
	}
	if running && !e.UserFilesOnly(obj) {
		return ErrFilesProjectOpen
	}
	started, startFailed := false, false
	defer func() {
		if !started {
			return
		}
		if !startFailed && !e.UserFilesOnly(obj) { // plus en mode `files` (arrêté par « Forcer », ou démarré en complet par un autre launcher) : rien à refermer, jamais de stop d'une session
			return
		}
		if cerr := e.closeFilesMode(cat, name); cerr != nil {
			err = cerr // la fermeture manquée prime : le projet n'est PAS fermé
		}
	}()
	started = true // le démarrage ci-dessous peut laisser un conteneur à moitié démarré : la fermeture le rattrape
	if err := e.StartUserFilesOnly(cat, name); err != nil {
		startFailed = true // démarrage manqué à mi-chemin : le conteneur est le nôtre, il est refermé quoi qu'il en soit
		return err
	}
	if !e.UserFilesOnly(obj) { // le conteneur tourne en démarrage complet (ouvert entre-temps) : refus, rien n'est fermé
		started = false
		return ErrFilesProjectOpen
	}
	if err := actx.Err(); err != nil {
		return err
	}
	return fn(actx)
}

// closeFilesMode : referme le projet après une action — deux essais, sinon ErrFilesCloseFailed (cause journalisée, jamais affichée).
func (e Engine) closeFilesMode(cat, name string) error {
	obj := e.ObjectName(cat, name)
	var last error
	for try := 0; try < 2; try++ {
		if last = e.closeFilesOnce(obj); last == nil {
			return nil
		}
		log.Printf("fermeture du projet %s (essai %d/2) : %v", obj, try+1, last)
		time.Sleep(filesCloseRetryDelay)
	}
	return ErrFilesCloseFailed
}

// filesCloseRetryDelay : pause avant le 2e essai de fermeture (variable : tests).
var filesCloseRetryDelay = 2 * time.Second

func (e Engine) closeFilesOnce(obj string) error {
	if !e.B.K8s() {
		if out, err := combinedOut(e.cmd("stop", obj)); err != nil {
			return fmt.Errorf("stop : %w : %s", err, SanitizeFailText(ScrubMessage(string(out))))
		}
		return nil
	}
	// un seul patch : replicas 0 ET retrait de CL_START_MODE du gabarit — aucun pod recréé, donc plus de « retrait du mode » sur un pod en marche (#352)
	patch := `{"spec":{"replicas":0,"template":{"spec":{"containers":[{"name":"main","env":[{"name":"CL_START_MODE","$patch":"delete"}]}]}}}}`
	out, perr := combinedOut(e.kcmd("patch", "statefulset", obj, "-p", patch))
	if perr != nil {
		logK8sCause("fermeture (replicas 0 + retrait de CL_START_MODE) de "+obj, out, perr)
	}
	idx, gerr := e.filesModeVarIdx(obj)
	if gerr == nil && idx >= 0 { // retrait stratégique sans effet : repli JSON sur l'index lu
		jp := fmt.Sprintf(`[{"op":"remove","path":"/spec/template/spec/containers/0/env/%d"}]`, idx)
		if out2, jerr := combinedOut(e.kcmd("patch", "statefulset", obj, "--type=json", "-p", jp)); jerr != nil {
			logK8sCause("retrait de CL_START_MODE (patch JSON) de "+obj, out2, jerr)
			return jerr
		}
	}
	if perr != nil { // le patch groupé a échoué : au moins les répliques à 0
		if out3, serr := combinedOut(e.kcmd("scale", "statefulset", obj, "--replicas=0")); serr != nil {
			logK8sCause("scale 0 de "+obj, out3, serr)
			return serr
		}
		if gerr != nil {
			return perr
		}
	}
	if idx2, err := e.filesModeVarIdx(obj); err == nil && idx2 >= 0 {
		return errors.New("CL_START_MODE encore présente après le retrait")
	}
	return nil
}

// WaitFilesAction : attend la fin de l'action en cours sur le projet (Ouvrir, F5, Fermer) — sans question ; au-delà du plafond : ErrFilesBusy (« Forcer »). Aucune action : rend aussitôt.
func (e Engine) WaitFilesAction(ctx context.Context, cat, name string) error {
	obj := e.ObjectName(cat, name)
	if _, ok := filesActions.Load(obj); !ok {
		return nil
	}
	slot := filesSlot(obj)
	t := time.NewTimer(filesActionCap)
	defer t.Stop()
	select {
	case slot <- struct{}{}: // l'action a rendu le verrou (projet refermé par son defer)
		<-slot
		return nil
	case <-t.C:
		return ErrFilesBusy
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ForceFilesAction : « Forcer la fermeture » — n'agit que sur une action de plus de 120 s : annule son contexte et arrête le conteneur. forced faux : aucune action, ou pas encore au plafond.
func (e Engine) ForceFilesAction(cat, name string) (forced bool, err error) {
	obj := e.ObjectName(cat, name)
	v, ok := filesActions.Load(obj)
	if !ok {
		return false, nil
	}
	a := v.(*filesAction)
	if time.Since(a.started) < filesActionCap {
		return false, nil
	}
	a.cancel()
	return true, e.closeFilesMode(cat, name)
}

// CollectFilesMode : ramasse-miettes — referme tout projet de ce backend en marche en mode `files` SANS action en cours dans ce launcher (launcher redémarré, action interrompue). Rend les objets refermés.
// Une action qui démarre pendant le contrôle est respectée (verrou pris sans attendre).
func (e Engine) CollectFilesMode() (closed []string) {
	ps, err := e.DiscoverUserProjects()
	if err != nil {
		return nil
	}
	for _, p := range ps {
		if !p.Running && !p.FilesMode { // le mode « fichiers » n'est plus « running » (découverte) : c'est justement lui que le ramasse-miettes referme
			continue
		}
		obj := p.Object
		pe := e.ForProject(p) // pool : la machine où le conteneur est TROUVÉ (F14)
		if _, busy := filesActions.Load(obj); busy {
			continue
		}
		slot := filesSlot(obj)
		select {
		case slot <- struct{}{}:
		default:
			continue
		}
		func() {
			defer func() { <-slot }()
			if _, busy := filesActions.Load(obj); busy || !pe.UserFilesOnly(obj) {
				return
			}
			if pe.closeFilesMode(p.Category, p.Project) == nil {
				closed = append(closed, obj)
				log.Printf("ramasse-miettes : %s refermé (mode fichiers sans action en cours)", obj)
			}
		}()
	}
	return closed
}

// RunFilesGC : exécute CollectFilesMode sur chaque backend d'utilisateur de engines() au démarrage puis toutes les interval (1 minute), jusqu'à l'annulation de ctx.
func RunFilesGC(ctx context.Context, engines func() []Engine, interval time.Duration) {
	run := func() {
		for _, e := range engines() {
			if ctx.Err() != nil {
				return
			}
			e.CollectFilesMode()
		}
	}
	run()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

// holdFilesSlot : prend le verrou du projet (le même que celui des actions et du ramasse-miettes) pour toute la durée d'un démarrage complet (Ouvrir) — une action « fichiers » ne peut pas démarrer entre
// l'attente et le démarrage (F12). Plafond d'attente : filesActionCap (ErrFilesBusy).
func (e Engine) holdFilesSlot(ctx context.Context, cat, name string) (release func(), err error) {
	slot := filesSlot(e.ObjectName(cat, name))
	t := time.NewTimer(filesActionCap)
	defer t.Stop()
	select {
	case slot <- struct{}{}:
		return func() { <-slot }, nil
	case <-t.C:
		return nil, ErrFilesBusy
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// UserBootState : (obsolète, en marche) de l'objet lus sur le backend à l'instant ; ok faux : illisible. Pour les appelants hors du paquet (réglages d'un projet).
func (e Engine) UserBootState(obj string) (outdated, running, ok bool) {
	return e.userBootOutdated(obj)
}

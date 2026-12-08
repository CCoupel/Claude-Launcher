package core

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"sync"
	"time"
)

// Démarrage « fichiers seulement » (#340, GATE LOT-4, contrat §5 bis « Paramétrage de l'environnement du projet ») : un projet ARRÊTÉ démarre, sur action explicite de l'utilisateur dans les réglages, sans
// bootstrap complet (ni outils, ni paquets, ni setup, ni session) — juste de quoi lire et écrire les fichiers par exec. Phase « files », jamais « ready ». L'ouverture (démarrage complet) le remplace.

// userFilesMarker : marqueur root déposé dans le système de fichiers du conteneur arrêté (docker/podman, API archive) ; lu puis retiré par le script avant toute autre action.
const userFilesMarker = "cl-files-only"

// userExecReadyWait : délai laissé à un conteneur démarré pour accepter un exec (variable : tests).
var userExecReadyWait = 90 * time.Second

// filesMarkerTar : archive tar (un fichier root 0600 vide) à décompresser dans /etc du conteneur.
func filesMarkerTar() []byte {
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	_ = tw.WriteHeader(&tar.Header{Name: userFilesMarker, Mode: 0o600, Typeflag: tar.TypeReg, Uid: 0, Gid: 0, ModTime: time.Unix(0, 0)})
	_ = tw.Close()
	return b.Bytes()
}

// StartUserFilesOnly : démarre le projet arrêté en mode « fichiers seulement ». k8s : variable CL_START_MODE=files du gabarit (patch), puis 1 réplique ; docker/podman : marqueur déposé dans le
// conteneur arrêté, puis start. Rend quand le conteneur accepte un exec. Jamais appelé par un affichage ou un sondage.
func (e Engine) StartUserFilesOnly(cat, name string) error {
	obj := e.ObjectName(cat, name)
	if err := e.ownerOf(obj); err != nil {
		return err
	}
	mu := filesStartLock(obj) // F6 : un démarrage « fichiers seulement » à la fois par projet ; le 2e clic voit le conteneur déjà en marche (résultat du 1er)
	mu.Lock()                 // attend un démarrage en cours
	defer mu.Unlock()
	if _, running, ok := e.userBootOutdated(obj); ok && running { // F6 : l'état est relu SOUS verrou à chaque appel (le cache de l'appelant peut être périmé) : jamais un 2e marqueur dans un conteneur en marche
		return nil
	}
	// F1 : un conteneur à définition antérieure (cl.boot < 5) ignorerait le mode et jouerait le démarrage complet, interdit pour un réglage : d'abord mis à la définition courante, SANS question
	// (il est arrêté, aucune session) — k8s : patch du gabarit ; docker/podman : recréation (P27)
	started := false
	if outdated, _, ok := e.userBootOutdated(obj); ok && outdated {
		if e.B.K8s() {
			if !e.patchUserBootstrap(obj, io.Discard) {
				return errors.New("démarrage impossible : mise à niveau de la définition du conteneur refusée")
			}
		} else {
			// F10 : la recréation démarre le nouveau conteneur ; le marqueur est donc déposé AVANT ce démarrage (conteneur créé, pas encore démarré) ; échec : recréation annulée, l'ancien rétabli
			if err := e.recreateUserCtrWith(cat, name, obj, false, io.Discard, func(n string) error { return e.depositFilesMarker(n) }); err != nil {
				return errors.New("démarrage impossible : mise à niveau de la définition du conteneur impossible")
			}
			started = true
		}
	}
	if e.B.K8s() {
		patch := `{"spec":{"template":{"spec":{"containers":[{"name":"main","env":[{"name":"CL_START_MODE","value":"files"}]}]}}}}`
		if out, err := combinedOut(e.kcmd("patch", "statefulset", obj, "-p", patch)); err != nil {
			logK8sCause("pose de CL_START_MODE=files sur "+obj, out, err)
			return errors.New("démarrage impossible : le cluster a refusé la préparation du démarrage « fichiers seulement » (voir les journaux de ton backend)") // message fixe : jamais le texte de kubectl (adresse de l'API, namespace)
		}
	} else if !started {
		if err := e.depositFilesMarker(obj); err != nil {
			return err
		}
	}
	if !started {
		if err := e.startRaw(cat, name); err != nil {
			return err
		}
	}
	if err := e.waitUserExec(obj); err != nil {
		return err
	}
	// F2 : « démarré » = les gardes du stockage sont passées (phase files), pas seulement un exec qui répond ; un refus du démarrage (stockage, propriétaire…) est dit avec sa cause
	deadline := time.Now().Add(userFilesWait)
	for {
		if ph, ok := e.userPhase(context.Background(), obj); ok && ph == "files" {
			return nil
		}
		if r := e.bootstrapRefusal(obj); r != "" {
			return errors.New(r)
		}
		if time.Now().After(deadline) {
			return errors.New("le démarrage « fichiers seulement » n'a pas abouti : voir les journaux du conteneur sur ton backend")
		}
		time.Sleep(time.Second)
	}
}

// userFilesWait : délai laissé aux gardes du stockage pour atteindre la phase files (variable : tests).
var userFilesWait = 120 * time.Second

var filesStartLocks sync.Map // objet → *sync.Mutex

func filesStartLock(obj string) *sync.Mutex {
	m, _ := filesStartLocks.LoadOrStore(obj, &sync.Mutex{})
	return m.(*sync.Mutex)
}

// depositFilesMarker : marqueur root du mode « fichiers seulement » dans /etc du conteneur (arrêté ou créé), par l'API archive.
func (e Engine) depositFilesMarker(obj string) error {
	c := e.cmd("cp", "-", obj+":/etc")
	c.Stdin = bytes.NewReader(filesMarkerTar())
	if _, err := combinedOut(c); err != nil {
		return errors.New("démarrage impossible : le marqueur du démarrage « fichiers seulement » n'a pas pu être déposé dans le conteneur")
	}
	return nil
}

// waitUserExec : attend qu'un exec aboutisse dans le conteneur (démarré, répond).
func (e Engine) waitUserExec(obj string) error {
	deadline := time.Now().Add(userExecReadyWait)
	for {
		if e.Exec(obj, false, nil, io.Discard, "true") == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("le conteneur du projet ne répond pas encore : réessaie dans un instant")
		}
		time.Sleep(time.Second)
	}
}

// userPhase : phase du démarrage (marqueur phase du dossier des marqueurs) ; ok faux : illisible ou absente.
func (e Engine) userPhase(ctx context.Context, obj string) (string, bool) {
	mk, known := e.userMarkDirCtx(ctx, obj)
	if !known {
		return "", false
	}
	b, err := readBounded(e.newCmdCtx(ctx, userReadTimeout, e.ExecArgv(obj, false, false, "cat", mk+"/phase")), 64)
	if err != nil {
		return "", false
	}
	ph := strings.TrimSpace(string(b))
	return ph, ph != ""
}

// UserFilesOnly : le conteneur du projet est en mode « fichiers seulement » (phase files).
func (e Engine) UserFilesOnly(obj string) bool {
	if e.B.K8s() { // F9 : le gabarit (CL_START_MODE) fait foi, lisible même quand le pod ne l'est pas encore
		out, err := e.output(e.kcmd("get", "statefulset", obj, "-o", `jsonpath={.spec.template.spec.containers[0].env[?(@.name=="CL_START_MODE")].value}`), 64)
		if err == nil && strings.TrimSpace(string(out)) == "files" {
			return true
		}
	}
	ph, ok := e.userPhase(context.Background(), obj)
	return ok && ph == "files"
}

// OpenNow : le projet est OUVERT à l'instant (démarrage complet), lu EN DIRECT sur le backend — jamais d'après un cache de découverte, qui peut dater d'un pod en cours de fermeture ou du mode
// fichiers. k8s : une réplique demandée (spec.replicas) ; docker/podman : conteneur en marche ; dans les deux cas hors mode « fichiers ». État illisible : repli sur cached (la valeur du cache).
func (e Engine) OpenNow(obj string, cached bool) bool {
	st, ok := e.LiveState(obj)
	if !ok {
		return cached && !e.UserFilesOnly(obj)
	}
	return st == "running"
}

// LiveState : état du projet lu EN DIRECT — "stopped", "files" (mode fichiers, pas ouvert) ou "running" (démarrage complet). ok faux : illisible (l'appelant garde son cache).
func (e Engine) LiveState(obj string) (state string, ok bool) {
	_, running, ok := e.userBootOutdated(obj)
	switch {
	case !ok:
		return "", false
	case !running:
		return "stopped", true
	case e.UserFilesOnly(obj):
		return "files", true
	}
	return "running", true
}

// logK8sCause : la cause d'un refus de l'API (texte de kubectl : adresse, namespace) va au JOURNAL du launcher, assainie et tronquée — jamais dans l'erreur affichée (F8).
func logK8sCause(what string, out []byte, err error) {
	log.Printf("%s : %v : %s", what, err, SanitizeFailText(ScrubMessage(string(out))))
}

// filesModeVarIdx : index de CL_START_MODE dans l'env du conteneur main du gabarit (-1 : absente) ; err : gabarit illisible.
func (e Engine) filesModeVarIdx(obj string) (idx int, err error) {
	b, err := e.output(e.kcmd("get", "statefulset", obj, "-o", `jsonpath={range .spec.template.spec.containers[0].env[*]}{.name}{"\n"}{end}`), maxSmallOut)
	if err != nil {
		return -1, err
	}
	for i, n := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		if strings.TrimSpace(n) == "CL_START_MODE" {
			return i, nil
		}
	}
	return -1, nil
}

// removeFilesModeVar : retire CL_START_MODE du gabarit du StatefulSet (#352). Patch stratégique « $patch: delete » d'abord ; en cas d'échec (cause journalisée), repli : patch JSON « remove » à l'index lu
// dans le gabarit. Le retrait est VÉRIFIÉ en relisant le gabarit : jamais un succès annoncé avec la variable encore présente.
func (e Engine) removeFilesModeVar(obj string) error {
	patch := `{"spec":{"template":{"spec":{"containers":[{"name":"main","env":[{"name":"CL_START_MODE","$patch":"delete"}]}]}}}}`
	out, perr := combinedOut(e.kcmd("patch", "statefulset", obj, "-p", patch)) // retirer une variable absente est sans effet : le patch est toujours tenté
	if perr != nil {
		logK8sCause("retrait de CL_START_MODE (patch stratégique) de "+obj, out, perr)
	}
	idx, err := e.filesModeVarIdx(obj)
	if err != nil { // gabarit illisible : impossible de vérifier ni de viser l'index
		if perr != nil {
			return perr
		}
		return err
	}
	if idx < 0 { // retirée
		return perr // patch refusé alors que la variable est absente : l'API a refusé, dit
	}
	jp := fmt.Sprintf(`[{"op":"remove","path":"/spec/template/spec/containers/0/env/%d"}]`, idx)
	out, jerr := combinedOut(e.kcmd("patch", "statefulset", obj, "--type=json", "-p", jp))
	if jerr != nil {
		logK8sCause("retrait de CL_START_MODE (patch JSON) de "+obj, out, jerr)
		return jerr
	}
	if idx, err = e.filesModeVarIdx(obj); err != nil || idx >= 0 {
		if err == nil {
			err = errors.New("variable encore présente après le retrait")
		}
		logK8sCause("vérification du retrait de CL_START_MODE de "+obj, nil, err)
		return err
	}
	return nil
}

// migrateUserEnv : un env.yaml présent seulement à la racine du projet (emplacement lu à tort jusqu'à 7.1.1.6) est déplacé dans .claude-launcher/ par exec sous l'uid (mv sans écrasement) ; le contenu
// est inchangé : l'approbation reste valide. Si les deux existent, .claude-launcher/ fait foi (ligne signalée). env-template.yaml n'est jamais déplacé (propriété du template).
func (e Engine) migrateUserEnv(cat, name string, out io.Writer) {
	script := `r="$1/env.yaml"; n="$1/.claude-launcher/env.yaml"
[ -f "$r" ] && [ ! -L "$r" ] || exit 0
if [ -e "$n" ]; then echo ignored; exit 0; fi
[ ! -L "$1/.claude-launcher" ] && mkdir -p "$1/.claude-launcher" && mv -n "$r" "$n" && echo moved`
	ctx, cancel := context.WithTimeout(context.Background(), userCmdTimeout)
	defer cancel()
	if e.companionUsable(ctx) != nil { // par le compagnon (LOT-2.2) : compagnon indisponible, rien n'est déplacé (la lecture dit la cause)
		return
	}
	uid, gid := e.B.runAs()
	b, err := e.CompanionExec(ctx, int(uid), int(gid), cat, name, nil, script)
	if err != nil {
		return
	}
	switch strings.TrimSpace(string(b)) {
	case "moved":
		fmt.Fprintf(out, "  env.yaml déplacé de la racine du projet vers .claude-launcher/env.yaml\n")
	case "ignored":
		fmt.Fprintf(out, "  env.yaml à la racine ignoré : .claude-launcher/env.yaml fait foi\n")
	}
}

// WaitUserExec : attend que le conteneur du projet accepte un exec (démarré, répond) — pour les appelants hors du paquet (F5, #337).
func (e Engine) WaitUserExec(cat, name string) error { return e.waitUserExec(e.ObjectName(cat, name)) }

// SetExecReadyWaitForTest : règle le délai d'attente d'un exec après démarrage (userExecReadyWait) — USAGE DES TESTS SEULEMENT ; rend la fonction qui le rétablit.
func SetExecReadyWaitForTest(d time.Duration) (restore func()) {
	old := userExecReadyWait
	userExecReadyWait = d
	return func() { userExecReadyWait = old }
}

// clearStaleFilesVar : k8s — retire CL_START_MODE du gabarit si elle y est restée (action interrompue avant sa fermeture) ; sans effet ailleurs et si elle est absente. Appelé avant tout démarrage complet.
func (e Engine) clearStaleFilesVar(obj string) {
	if !e.B.K8s() {
		return
	}
	if idx, err := e.filesModeVarIdx(obj); err == nil && idx >= 0 {
		if err := e.removeFilesModeVar(obj); err != nil {
			log.Printf("retrait de CL_START_MODE restée sur %s : %v", obj, err)
		}
	}
}

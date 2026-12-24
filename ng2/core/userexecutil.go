package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"time"
)

// Restes du mode « fichiers seulement » de v7.1.1 (retiré en v7.2.0, LOT-2.3) : détection (UserFilesOnly), nettoyage unique (userfilesmigrate.go) et utilitaires d'exec. Les fichiers d'un projet sont désormais lus et écrits par le compagnon.

// userExecReadyWait : délai laissé à un conteneur démarré pour accepter un exec (variable : tests).
var userExecReadyWait = 90 * time.Second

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
		return cached
	}
	return st == "running"
}

// LiveState : état du projet lu EN DIRECT — "stopped" ou "running" (démarrage complet). ok faux : illisible (l'appelant garde son cache).
func (e Engine) LiveState(obj string) (state string, ok bool) {
	_, running, ok := e.userBootOutdated(obj)
	switch {
	case !ok:
		return "", false
	case !running:
		return "stopped", true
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
if [ -e "$n" ] || [ -e "$1/.claude-launcher/env.json" ]; then echo ignored; exit 0; fi
[ ! -L "$1/.claude-launcher" ] && mkdir -p "$1/.claude-launcher" && mv -n "$r" "$n" && echo moved`
	ctx, cancel := context.WithTimeout(context.Background(), userCmdTimeout)
	defer cancel()
	if e.companionUsable(ctx) != nil { // par le compagnon (LOT-2.2) : compagnon indisponible, rien n'est déplacé (la lecture dit la cause)
		return
	}
	uid, gid, uerr := e.companionUID(cat, name)
	if uerr != nil {
		return
	}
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

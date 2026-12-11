package core

import (
	"errors"
	"fmt"
	"log"
	"time"
)

// Nettoyage UNIQUE des restes du mode « fichiers » de v7.1.1 (LOT-2.3, #363-c) : un projet encore démarré en mode `files` (phase files, CL_START_MODE=files du gabarit k8s) est refermé, et
// CL_START_MODE est retirée du gabarit. Le script de démarrage reste inchangé (marqueur /etc/cl-files-only consommé au prochain démarrage).

// ErrFilesCloseFailed : la fermeture d'un reste du mode « fichiers » a échoué malgré le nouvel essai.
var ErrFilesCloseFailed = errors.New("fermeture du projet impossible : arrête-le sur ton backend")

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

// UserBootState : (obsolète, en marche) de l'objet lus sur le backend à l'instant ; ok faux : illisible. Pour les appelants hors du paquet (réglages d'un projet).
func (e Engine) UserBootState(obj string) (outdated, running, ok bool) {
	return e.userBootOutdated(obj)
}

// stillClosed : le projet est CERTAINEMENT fermé à l'instant (état relu sur le backend ; illisible = faux).
func (e Engine) stillClosed(obj string) bool {
	_, running, ok := e.UserBootState(obj)
	return ok && !running
}

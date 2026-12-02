package core

import (
	"context"
	"strings"
)

// Refus du bootstrap rendu lisible : quand le conteneur d'un projet s'arrête au démarrage (stockage d'un autre uid, stockage inaccessible, abandon des privilèges impossible), tout exec
// ultérieur échoue en « container not found » sans dire pourquoi. Le bootstrap écrit sa raison sur sa sortie d'erreur : elle est relue (journal du conteneur, bornée) et rendue à la place
// de l'erreur technique. Seules les lignes de NOS messages sont reprises, jamais le reste du journal.
var bootRefusalPrefixes = []string{"Le stockage ", "échec de l'abandon des privilèges", "identité du traitement invalide"}

// bootstrapRefusal : la raison du refus du bootstrap de l'objet obj ("" : aucune ou illisible).
func (e Engine) bootstrapRefusal(obj string) string {
	return e.bootstrapRefusalCtx(context.Background(), obj)
}

// bootstrapRefusalCtx : bootstrapRefusal annulable par ctx. Fenêtre lue : 50 lignes ; seul le dernier démarrage compte (marqueur « cl-boot », #317). k8s : le journal du conteneur
// précédent n'est lu que si le journal courant est VIDE (pod redémarré qui n'a encore rien écrit) — jamais en complément d'un journal courant.
func (e Engine) bootstrapRefusalCtx(ctx context.Context, obj string) string {
	var out []byte
	var err error
	if e.B.K8s() {
		pod := UserPodName(obj)
		out, err = readBounded(e.newCmdCtx(ctx, userReadTimeout, e.kubectl("logs", pod, "-c", "main", "--tail=50")), 8<<10)
		if len(strings.TrimSpace(string(out))) == 0 && ctx.Err() == nil {
			out, err = readBounded(e.newCmdCtx(ctx, userReadTimeout, e.kubectl("logs", pod, "-c", "main", "--previous", "--tail=50")), 8<<10)
		}
	} else {
		out, err = readBounded(e.newCmdCtx(ctx, userReadTimeout, e.cli("logs", "--tail", "50", obj)), 8<<10)
	}
	if err != nil && len(out) == 0 {
		return ""
	}
	return pickBootRefusal(string(out))
}

// bootMarker : première ligne de chaque démarrage du bootstrap (« cl-boot <horodatage UTC> »), écrite sur sa sortie d'erreur.
const bootMarker = "cl-boot "

// pickBootRefusal : la dernière de NOS lignes de refus du DERNIER démarrage d'un journal, nettoyée. Un journal sans marqueur (conteneur d'avant la v7.1.1, ou démarrage sorti de
// la fenêtre lue) ne rapporte rien : une ligne périmée d'un démarrage ancien n'arrête jamais un conteneur sain (#317).
func pickBootRefusal(log string) string {
	lines := strings.Split(log, "\n")
	last := -1
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), bootMarker) {
			last = i
		}
	}
	if last < 0 {
		return ""
	}
	for i := len(lines) - 1; i > last; i-- {
		l := strings.TrimSpace(lines[i])
		for _, p := range bootRefusalPrefixes {
			if strings.HasPrefix(l, p) {
				return ScrubMessage(l)
			}
		}
	}
	return ""
}

// isContainerGone : l'exec a échoué parce que le conteneur n'existe pas / n'est plus en marche (et non pour une raison de la commande).
func isContainerGone(msg string) bool {
	m := strings.ToLower(msg)
	return strings.Contains(m, "container not found") || strings.Contains(m, "is not running") || strings.Contains(m, "no such container") || strings.Contains(m, "cannot exec in a stopped") ||
		strings.Contains(m, "completed pod") || strings.Contains(m, "current phase is") || strings.Contains(m, "pod is terminating") || strings.Contains(m, "evicted") ||
		(strings.Contains(m, "pods \"") && strings.Contains(m, "not found"))
}

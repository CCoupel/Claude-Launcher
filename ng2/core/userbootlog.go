package core

import "strings"

// Refus du bootstrap rendu lisible : quand le conteneur d'un projet s'arrête au démarrage (stockage d'un autre uid, stockage inaccessible, abandon des privilèges impossible), tout exec
// ultérieur échoue en « container not found » sans dire pourquoi. Le bootstrap écrit sa raison sur sa sortie d'erreur : elle est relue (journal du conteneur, bornée) et rendue à la place
// de l'erreur technique. Seules les lignes de NOS messages sont reprises, jamais le reste du journal.
var bootRefusalPrefixes = []string{"Le stockage ", "échec de l'abandon des privilèges", "identité du traitement invalide"}

// bootstrapRefusal : la raison du refus du bootstrap de l'objet obj ("" : aucune ou illisible).
func (e Engine) bootstrapRefusal(obj string) string {
	var out []byte
	var err error
	if e.B.K8s() {
		pod := UserPodName(obj)
		out, err = e.output(e.kcmdD(userReadTimeout, "logs", pod, "-c", "main", "--tail=20"), 8<<10)
		if err != nil || len(out) == 0 {
			out, err = e.output(e.kcmdD(userReadTimeout, "logs", pod, "-c", "main", "--previous", "--tail=20"), 8<<10)
		}
	} else {
		out, err = e.output(e.cmdD(userReadTimeout, "logs", "--tail", "20", obj), 8<<10)
	}
	if err != nil && len(out) == 0 {
		return ""
	}
	return pickBootRefusal(string(out))
}

// pickBootRefusal : la dernière de NOS lignes de refus dans un journal, nettoyée.
func pickBootRefusal(log string) string {
	lines := strings.Split(log, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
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
		strings.Contains(m, "completed pod") || strings.Contains(m, "current phase is") || strings.Contains(m, "pod is terminating") || strings.Contains(m, "evicted")
}

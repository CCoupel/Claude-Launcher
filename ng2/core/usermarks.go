package core

import (
	"context"
	"strconv"
	"strings"
)

// Dossier des marqueurs du démarrage d'un conteneur de projet d'utilisateur (#318, P1, contrat §5 bis étape 4).
//
// Un conteneur créé par la v7.1.1 ou après porte le label cl.boot ≥ 2 (docker/podman : label du conteneur ; k8s : label du pod, posé par le gabarit du StatefulSet) : ses marqueurs
// (ready, tools-missing, gh-install-tried, setup-<empreinte>, hooks.lock) sont dans UserMarkDir, hors volume. Un conteneur plus ancien a un script figé qui écrit encore dans
// UserMarkDirLegacy (dossier du volume) : le launcher y lit comme avant jusqu'à sa recréation.

// userMarkDirCtx : dossier des marqueurs de l'objet obj. ok faux : l'objet est illisible (pas encore créé, pod en démarrage, backend injoignable) — l'appelant réessaie, sans rien
// supposer (jamais l'ancien dossier par défaut : il est commun aux projets d'un volume docker et ferait croire « prêt »).
func (e Engine) userMarkDirCtx(ctx context.Context, obj string) (dir string, ok bool) {
	var out []byte
	var err error
	if e.B.K8s() {
		out, err = readBounded(e.newCmdCtx(ctx, userReadTimeout, e.kubectl("get", "pod/"+UserPodName(obj), "-o", `jsonpath={.metadata.labels.cl\.boot}`)), 64)
	} else {
		out, err = readBounded(e.newCmdCtx(ctx, userReadTimeout, e.cli("inspect", "-f", `{{index .Config.Labels "`+userBootLabel+`"}}`, obj)), 64)
	}
	if err != nil {
		return "", false
	}
	if v, err := strconv.Atoi(strings.TrimSpace(string(out))); err == nil && v >= 2 { // cl.boot ≥ 2 : marqueurs hors volume (2 : #318 ; 3 : modèle sudo, #330)
		return UserMarkDir, true
	}
	return UserMarkDirLegacy, true
}

// userMarkDir : userMarkDirCtx sans annulation ; illisible → dossier courant (les lectures qui l'emploient — hooks, gh — ne bloquent jamais sur un doute).
func (e Engine) userMarkDir(obj string) string {
	if d, ok := e.userMarkDirCtx(context.Background(), obj); ok {
		return d
	}
	return UserMarkDir
}

// userSetupMarkerDir : dossier des marqueurs des hooks d un conteneur du modèle courant (cl.boot=2).
const userSetupMarkerDir = UserMarkDir

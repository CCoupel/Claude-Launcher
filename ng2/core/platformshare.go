package core

import "strings"

// Partage du stockage de la PLATEFORME (I2) : un utilisateur peut déclarer un backend qui pointe sur le PVC, le volume ou le namespace de l'administrateur ; ce n'est PAS refusé
// (le partage est accepté, sous la responsabilité du déclarant) mais il est dit — à la déclaration et au test du backend. Message nommé, aucune valeur secrète.

// PlatformShareWarning : l'avertissement quand (type, namespace, pvc, volume) désigne un stockage ou un namespace déjà utilisé par un backend de l'administrateur ; "" sinon.
func PlatformShareWarning(typ, namespace, pvc, volume string) string {
	admin, err := LoadBackends()
	if err != nil {
		return ""
	}
	return platformShare(admin, typ, namespace, pvc, volume)
}

func platformShare(admin []BackendConf, typ, namespace, pvc, volume string) string {
	var what string
	for _, a := range admin {
		if a.user {
			continue
		}
		switch typ {
		case "k8s":
			if a.Type != "k8s" {
				continue
			}
			sameNS := namespace != "" && namespace == a.Namespace
			if pvc != "" && sameNS && (pvc == a.PVC || hasVolumePVC(a.Volumes, pvc)) {
				what = "le PVC « " + pvc + " » du namespace « " + namespace + " » de l'administrateur"
			} else if what == "" && sameNS {
				what = "le namespace « " + namespace + " » de l'administrateur"
			}
		case "docker", "podman":
			if volume != "" && volume == a.Volume && (a.Type == "docker" || a.Type == "podman") {
				what = "le volume « " + volume + " » de l'administrateur"
			}
		}
		if strings.HasPrefix(what, "le PVC") || strings.HasPrefix(what, "le volume") {
			break
		}
	}
	if what == "" {
		return ""
	}
	return "Ce backend utilise " + what + " : projets, fichiers et dossier .claude sont partagés avec l'administrateur, sans isolation. Le launcher ne te le refuse pas — c'est sous ta responsabilité ; pour lire et écrire les mêmes fichiers, déclare run_as avec le même uid:gid que ses conteneurs (1000:1000 par défaut)."
}

func hasVolumePVC(v map[string]string, pvc string) bool {
	for _, p := range v {
		if p == pvc {
			return true
		}
	}
	return false
}

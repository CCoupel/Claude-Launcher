package core

// Conteneurs « path-based » d'avant la v8 : nommés d'après le CHEMIN du projet (CtrName / legacyCtrName), sans label cl.user.
// La v8 nomme les objets d'après l'identité (UserObjName) ; un ancien conteneur résiduel est repris à la 1re ouverture (contracts/v8-regle-unique.md §8.4).

// LegacyPathObject : l'ancien conteneur du dossier dir sur ce moteur (par son nom), s'il existe.
func (e Engine) LegacyPathObject(dir string) (Found, bool, error) {
	fs, err := e.List()
	if err != nil {
		return Found{}, false, err
	}
	for _, f := range fs {
		if f.Name == CtrName(dir) || f.Name == legacyCtrName(dir) {
			return f, true, nil
		}
	}
	return Found{}, false, nil
}

// RemoveLegacyPathObject : supprime l'ancien conteneur SANS toucher à ses volumes (les données sont dans le dossier du projet).
func (e Engine) RemoveLegacyPathObject(f Found) error {
	return e.Of(f).RemoveObjectKeepVolumes(f.Name)
}

// HasLiveSession : une session tmux claude vit dans ce conteneur.
func (e Engine) HasLiveSession(f Found) bool { return f.Running && e.Of(f).HasSession(f.Name) }

// AssignedBackendName : le NOM du backend auquel le projet est affecté (projects.json) ou qu'il préfère (env.yaml `prefer`), sans le résoudre : un nom
// inconnu reste un nom (ProjectBackend, lui, replie sur l'hôte — jamais acceptable pour l'ouverture v8). "" : aucune affectation.
func AssignedBackendName(dir string) string {
	if n, ok := ReadAssignments()[dir]; ok { // une affectation est honorée même sans env.yaml : jamais de repli sur l'hôte
		return n
	}
	if !HasEnv(dir) {
		return ""
	}
	if e, err := LoadEnv(dir); err == nil {
		return e.Prefer
	}
	return ""
}

// LegacyAssignmentMsg : refus d'un projet du poste porteur d'une affectation v7 à un backend conteneur (contrat §8.4).
func LegacyAssignmentMsg(bn string) string {
	return "affectation v7 vers le backend « " + bn + " » : recréez le projet sur un backend de l'identité"
}

// StationLegacyAssignment : en mode poste et en mode serveur (une seule pile, contrat §8.4), le NOM du backend conteneur d'une affectation v7 du dossier dir, "" sinon (identité non résolue comprise).
func StationLegacyAssignment(dir string) string {
	if _, err := ResolveStation(); err != nil {
		return ""
	}
	if bn := AssignedBackendName(dir); bn != HostBackendName {
		return bn
	}
	return ""
}

// ClientBinary : le client que ce moteur lance sur le poste (docker, podman, ssh, kubectl) ; "" si inconnu. Sert à distinguer « client absent » (aucun conteneur possible)
// de « moteur présent mais illisible ».
func (e Engine) ClientBinary() string {
	if e.B.K8s() {
		return "kubectl"
	}
	if argv := e.cli(); len(argv) > 0 {
		return argv[0]
	}
	return ""
}

package core

import "testing"

// Audit sécurité LOT-6 (faible) : seuls les messages de conflit de NOM d'objet des moteurs sont reconnus ; un échec voisin (réseau, volume, port) ne l'est pas — l'objet créé par l'appel est alors retiré.
func TestNameTakenOutputExact(t *testing.T) {
	for _, ok := range []string{
		`Conflict. The container name "/cl-x" is already in use by container "abc". You have to remove (or rename) that container`,
		`Error: creating container storage: the container name "cl-x" is already in use by abc. You have to remove that container`,
		`Error from server (AlreadyExists): error when creating "STDIN": statefulsets.apps "cl-x" already exists`,
		"Conflict. The container name is already in use by container abc",
	} {
		if !nameTakenOutput(ok) {
			t.Errorf("non reconnu : %q", ok)
		}
	}
	for _, no := range []string{
		`Error response from daemon: network cl-net already exists`,
		`Error response from daemon: volume name "v" is already in use`,
		`docker: Error response from daemon: Bind for 0.0.0.0:80 failed: port is already allocated`,
		`Error from server (AlreadyExists): error when creating "STDIN": configmaps "c" already exists`,
		`Error from server (AlreadyExists): error when creating "STDIN": persistentvolumeclaims "p" already exists`,
		`already in use`,
	} {
		if nameTakenOutput(no) {
			t.Errorf("reconnu à tort : %q", no)
		}
	}
}

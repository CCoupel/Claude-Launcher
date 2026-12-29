package core

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// v8.5.0 (#466) — CRITICAL : la liste à coches n'ajoute AUCUN changement au script de démarrage ni à cl.boot
// (contracts/user-backends.md §5 bis « Liste à coches » : « ni le script de démarrage ni cl.boot ne changent »).
// Les empreintes ont été relevées sur le script de la v8.4.0 (HEAD d'ouverture du milestone, d67e6c6e) ; un changement
// VOLONTAIRE du script exige un nouveau cl.boot, un contrat et de nouvelles empreintes — jamais un simple rafraîchissement ici.

func TestCriticalScriptDemarrageInchange466(t *testing.T) {
	want := map[[2]int]string{
		{1000, 1000}:   "23f29f178b59781fb81c7df95319311c1836015f36073ca242653918fce4be58",
		{0, 0}:         "b43d895e234dbd516c2b5f76136d3d79f7f7231d7a87605ff4cf3b83c75e326b",
		{12345, 23456}: "e04ec04725681f179c8bbdb3843ea6b058077c81fbb93d0841960dccda189763",
	}
	for ids, w := range want {
		sum := sha256.Sum256([]byte(UserBootstrapScript(ids[0], ids[1])))
		if got := hex.EncodeToString(sum[:]); got != w {
			t.Errorf("empreinte du script de démarrage (uid %d, gid %d) = %s, attendu %s : #466 ne doit PAS modifier le script (user-backends.md §5 bis)", ids[0], ids[1], got, w)
		}
	}
}

func TestCriticalUserBootVersionInchange466(t *testing.T) {
	if userBootVersion != "8" {
		t.Errorf("userBootVersion = %q, attendu \"8\" : #466 ne change pas cl.boot (la sonde est côté launcher)", userBootVersion)
	}
}

// La sonde est un script du LAUNCHER, exécuté par exec : elle n'entre jamais dans le script de démarrage du conteneur.
func TestScriptDemarrageSansSonde466(t *testing.T) {
	s := UserBootstrapScript(1000, 1000)
	for _, bad := range []string{"cl-probe", "dpkg-query"} {
		if strings.Contains(s, bad) {
			t.Errorf("le script de démarrage contient %q : la sonde ne doit pas y être (user-backends.md §5 bis)", bad)
		}
	}
}

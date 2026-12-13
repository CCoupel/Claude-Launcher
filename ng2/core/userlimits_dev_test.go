package core

import "testing"

// #246 : limite de projets propre à un compte, lue par les contrôles sous le verrou de création.
func TestCheckProjectLimitForPerAccount(t *testing.T) {
	t.Setenv(UsersMaxProjectsVar, "3")
	const uid = "github-4242"
	t.Cleanup(func() { SetUserProjectMax(uid, 0) })
	if CheckProjectLimitFor(uid, 2) != nil || CheckProjectLimitFor(uid, 3) == nil {
		t.Fatal("défaut global : 3 attendu")
	}
	SetUserProjectMax(uid, 5) // surcharge au-dessus du défaut : le contrôle de création ne refuse pas à 3
	if CheckProjectLimitFor(uid, 3) != nil || CheckProjectLimitFor(uid, 5) == nil || UserProjectMax(uid) != 5 {
		t.Fatal("surcharge 5 non appliquée")
	}
	if CheckProjectLimitFor("github-1", 3) == nil {
		t.Fatal("la surcharge d'un compte ne vaut pas pour un autre")
	}
	SetUserProjectMax(uid, 0)
	if UserProjectMax(uid) != 3 {
		t.Fatal("retour au défaut")
	}
}

package core

import (
	"os"
	"strings"
	"testing"
)

// LOT-2.1 (#371) — exclusion partout : le compagnon n'est ni un projet, ni une trace, ni compté (users.maxProjects, userLoad), ni purgé.

func ccProjLabels(e Engine, cat, proj string) string {
	return "cl.launcher=ng2,cl.user=" + ccUID + ",cl.category=" + cat + ",cl.project=" + proj + ",cl.backend=" + e.B.Name
}

func TestCompanionAbsentDeLaDecouverte(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	ccPut(t, d, ccHost(e), UserObjName(ccUID, "perso", "p1"), "running", ccProjLabels(e, "perso", "p1"))
	ccPut(t, d, ccHost(e), CompanionObjName(ccUID, e.B.Name), "running", "cl.companion=files,cl.user="+ccUID+",cl.backend="+e.B.Name)
	// pire cas : un compagnon qui porterait par erreur les étiquettes de projet
	ccPut(t, d, ccHost(e), "cl-"+strings.TrimPrefix(CompanionObjName(ccUID, e.B.Name), "cl-")[:8]+"-x-y", "running", "cl.companion=files,"+ccProjLabels(e, "files", "x"))
	ps, err := e.DiscoverUserProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 1 || ps[0].Project != "p1" {
		t.Errorf("seul le projet p1 est découvert (le compagnon n'est jamais un projet) : %+v", ps)
	}
}

func TestCompanionUserProjectFromRefuseEtiquettesCompagnon(t *testing.T) {
	e := ccEngine(t)
	lab := map[string]string{"cl.launcher": "ng2", "cl.user": ccUID, "cl.backend": e.B.Name, "cl.category": "files", "cl.project": "x", "cl.companion": "files"}
	if _, ok := e.userProjectFrom(UserObjName(ccUID, "files", "x"), lab); ok {
		t.Error("un objet étiqueté cl.companion=files n'est jamais un projet, même avec des étiquettes de projet")
	}
	if _, ok := e.userProjectFrom(CompanionObjName(ccUID, e.B.Name), map[string]string{"cl.companion": "files", "cl.user": ccUID, "cl.backend": e.B.Name}); ok {
		t.Error("le nom du compagnon ne redonne aucun projet")
	}
}

// Quota users.maxProjects et charge d'un pool : le compagnon n'y entre pas.
func TestCompanionNonCompteQuotaNiCharge(t *testing.T) {
	e := ccPool(t)
	d := os.Getenv("FAKE_CC")
	h0 := e.B.Hosts[0]
	ccPut(t, d, h0, UserObjName(ccUID, "perso", "p1"), "running", ccProjLabels(e, "perso", "p1"))
	ccPut(t, d, h0, CompanionObjName(ccUID, e.B.Name), "running", "cl.companion=files,cl.user="+ccUID+",cl.backend="+e.B.Name)
	ps, down, err := e.DiscoverUserProjectsPool()
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 1 {
		t.Fatalf("1 projet attendu (le compagnon n'est pas compté pour users.maxProjects) : %+v", ps)
	}
	load := e.userLoad(ps, down)
	if load[h0] != 1 {
		t.Errorf("charge de %s = %d : seul le projet pèse, pas le compagnon", h0, load[h0])
	}
}

// Purge / suppression d'un projet : le compagnon n'est jamais retenu (RemoveProjectObjects ne le voit pas) et la suppression du backend le supprime.
func TestCompanionSupprimeAvecLeBackend(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	ccRunning(t, e, d)
	ccPut(t, d, ccHost(e), UserObjName(ccUID, "perso", "p1"), "running", ccProjLabels(e, "perso", "p1"))
	if err := e.ReconcileCompanion(ccCtx(t), true, false, true); err != nil {
		t.Fatal(err)
	}
	rm := ccVerb(t, d, "rm")
	if len(rm) != 1 || !strings.Contains(rm[0], CompanionObjName(ccUID, e.B.Name)) {
		t.Errorf("seul le compagnon est supprimé à la suppression du backend (les projets sont traités par leur propre chemin) : %v", rm)
	}
}

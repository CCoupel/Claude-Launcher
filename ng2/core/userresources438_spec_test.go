package core

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #438 (v8.2.4, LOT-3), test-writer — notice « à redémarrer » (contrat §5, RS6), refus de concurrence et signal CL_PREV_OWNER (§7, RS5), moteur simulé.
// Complète userresources438_test.go / userresapply438_test.go / userowner438_test.go (dev-backend), sans les dupliquer.

func has438(c []string, w string) bool {
	for _, x := range c {
		if x == w {
			return true
		}
	}
	return false
}

// Notice : seulement si une valeur appliquée diffère de l'effective ; cause selon le niveau qui la porte ; rien sur un doute (illisible).
func TestRS6Notice438(t *testing.T) {
	dock := func(u *UserRes) Engine { e := Engine{csDocker(t, "docker", nil)}; e.B.usr = u; return e }
	applied := resApplied{Set: ResSet{Ctr: ContainerRaw{Cpus: "2", Memory: "4g", PidsLimit: "4096", ShmSize: "256m"}}, UID: "2000-2000", Classed: true, Running: true}

	// U posé, projet en marche à 4g : cause « user », changement 4g → 8g
	e := dock(&UserRes{Set: ResSet{Ctr: ContainerRaw{Memory: "8g"}}})
	n := e.restartNoticeOf(applied, ResSet{}, true)
	if n == nil || !has438(n.Causes, "user") || len(n.Changes) != 1 {
		t.Fatalf("notice attendue (cause user, 1 changement) : %+v", n)
	}
	if !strings.Contains(n.Changes[0].To, "8") || !strings.Contains(n.Changes[0].From, "4") {
		t.Errorf("changement champ ancien → nouveau : %+v", n.Changes[0])
	}
	// valeurs égales après normalisation (8g appliqué = 8192m voulu) : aucune notice
	ap2 := applied
	ap2.Set.Ctr.Memory = "8192m"
	if n := e.restartNoticeOf(ap2, ResSet{}, true); n != nil {
		t.Errorf("valeurs égales : notice inattendue %+v", n)
	}
	// rien posé, projet de la 8.2.4 : aucune notice (RS1)
	if n := dock(nil).restartNoticeOf(applied, ResSet{}, true); n != nil {
		t.Errorf("sans réglage : notice inattendue %+v", n)
	}
	// valeur propre du projet enregistrée en marche (≠ appliquée) : cause « project »
	n = dock(nil).restartNoticeOf(applied, ResSet{Ctr: ContainerRaw{Memory: "2g"}}, true)
	if n == nil || !has438(n.Causes, "project") {
		t.Errorf("cause project attendue : %+v", n)
	}
	// valeur propre du projet : U ne la change pas, aucune notice
	own := applied
	own.Set.Ctr.Memory = "2g"
	if n := e.restartNoticeOf(own, ResSet{Ctr: ContainerRaw{Memory: "2g"}}, true); n != nil {
		t.Errorf("la valeur propre l'emporte sur U : notice inattendue %+v", n)
	}
	// uid : l'uid effectif (U) diffère de l'uid appliqué : cause « owner »
	eu := dock(&UserRes{RunAs: &RunAsConf{UID: 1000, GID: 1000}})
	n = eu.restartNoticeOf(applied, ResSet{}, true)
	if n == nil || !has438(n.Causes, "owner") {
		t.Errorf("cause owner attendue : %+v", n)
	}
	// valeurs propres illisibles : seul l'uid peut produire une notice, jamais les ressources (pas de notice sur un doute)
	if n := e.restartNoticeOf(applied, ResSet{}, false); n != nil {
		t.Errorf("lecture de res impossible : notice inattendue %+v", n)
	}
	if n := eu.restartNoticeOf(applied, ResSet{}, false); n == nil || !has438(n.Causes, "owner") || has438(n.Causes, "user") {
		t.Errorf("lecture de res impossible : l'uid seul reste signalé : %+v", n)
	}
	// objet d'avant la v8.2.4 (sans cl.uid) : uid réputé = résolution d'avant, pas de notice si inchangée
	old := applied
	old.UID = ""
	if n := dock(nil).restartNoticeOf(old, ResSet{}, true); n != nil {
		t.Errorf("objet sans cl.uid, rien changé : notice inattendue %+v", n)
	}
}

// fakeK8sOwner438 : deux projets de l'identité ; other = « 1 » (en marche) ou « 0 » ; tous deux à l'uid 2000-2000 ; list indisponible si listKO.
func fakeK8sOwner438(t *testing.T, e Engine, otherReplicas string, listKO bool) resFake {
	t.Helper()
	unixOnly(t)
	dir := t.TempDir()
	lbl := func(p string) string {
		return `"labels":{"cl.launcher":"ng2","cl.user":"` + e2UID + `","cl.category":"cat","cl.project":"` + p + `","cl.uid":"2000-2000"}`
	}
	item := func(n, p, rep string) string {
		return `{"metadata":{"name":"` + n + `",` + lbl(p) + `},"spec":{"replicas":` + rep + `,"template":{"spec":{"containers":[{"name":"main","resources":{}}]}}}}`
	}
	target, other := e.ObjectName("cat", "cible"), e.ObjectName("cat", "autre")
	list := `{"items":[` + item(target, "cible", "0") + `,` + item(other, "autre", otherReplicas) + `]}`
	_ = os.WriteFile(filepath.Join(dir, "list.json"), []byte(list), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "one-"+target), []byte(item(target, "cible", "0")), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "one-"+other), []byte(item(other, "autre", otherReplicas)), 0o644)
	ko := ""
	if listKO {
		ko = `*"get statefulsets"*) exit 1 ;;`
	}
	script := `#!/bin/sh
D="` + dir + `"
echo "ARGV: $*" >> "$D/calls.log"
case "$*" in
  ` + ko + `
  *"jsonpath={.spec.replicas}|{.metadata.resourceVersion}"*) printf '0|7' ;;
  *"labels.cl\.uid"*) printf '2000-2000' ;;
  *"get statefulsets"*) cat "$D/list.json" ;;
  *"get statefulset "*"-o json") for a; do case "$a" in cl-*) cat "$D/one-$a" ;; esac; done ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return resFake{dir}
}

// Concurrence (RS5) : un autre projet du backend tourne sous l'ancien uid → refus nommé, rien n'est modifié ; arrêté → patch avec CL_PREV_OWNER et l'étiquette du nouvel uid.
func TestRS5ConcurrenceK8s438(t *testing.T) {
	e := Engine{csK8s(t, nil)}
	e.B.usr = &UserRes{RunAs: &RunAsConf{UID: 1000, GID: 1000}}
	target := e.ObjectName("cat", "cible")
	var out bytes.Buffer

	f := fakeK8sOwner438(t, e, "1", false)
	err := e.applyUserOwner("cat", "cible", target, false, &out)
	if err == nil || !strings.Contains(err.Error(), "cat/autre") || !strings.Contains(err.Error(), "tourne encore avec l'utilisateur 2000:2000") || !strings.Contains(err.Error(), "Arrête-les") {
		t.Fatalf("refus nommé attendu : %v", err)
	}
	if ps := f.patches(); len(ps) != 0 {
		t.Errorf("rien ne doit être modifié pendant le refus : %v", ps)
	}

	f = fakeK8sOwner438(t, e, "0", false)
	if err := e.applyUserOwner("cat", "cible", target, false, &out); err != nil {
		t.Fatalf("aucun autre projet en marche : %v", err)
	}
	ps := f.patches()
	if len(ps) != 1 {
		t.Fatalf("un patch attendu : %v", ps)
	}
	for _, w := range []string{"CL_PREV_OWNER", "2000:2000", `"cl.uid":"1000-1000"`, `"resourceVersion":"7"`} {
		if !strings.Contains(f.calls(), w) { // le script multi-ligne coupe la ligne du patch : on cherche dans tout le journal
			t.Errorf("patch sans %q :\n%.600s", w, f.calls())
		}
	}
	// projet en marche : rien (RS7)
	f = fakeK8sOwner438(t, e, "0", false)
	if err := e.applyUserOwner("cat", "cible", target, true, &out); err != nil || len(f.patches()) != 0 {
		t.Errorf("projet en marche modifié : %v %v", err, f.patches())
	}
	// lecture des autres projets impossible : rien n'est changé, le démarrage continue
	f = fakeK8sOwner438(t, e, "0", true)
	if err := e.applyUserOwner("cat", "cible", target, false, &out); err != nil || len(f.patches()) != 0 {
		t.Errorf("lecture impossible : aucun changement ni erreur attendus : %v %v", err, f.patches())
	}
}

// docker / podman : le changement d'uid recrée le conteneur avec CL_PREV_OWNER = ancien uid:gid (jamais sans) ; uid inchangé : rien.
func TestRS5RecreationDocker438(t *testing.T) {
	for _, typ := range []string{"docker", "podman"} {
		e := Engine{csDocker(t, typ, nil)}
		e.B.usr = &UserRes{RunAs: &RunAsConf{UID: 1000, GID: 1000}}
		f := csFakeDocker(t, "", false)
		obj := e.ObjectName("toto", "test")
		var out bytes.Buffer
		if err := e.applyUserOwner("toto", "test", obj, false, &out); err != nil {
			t.Fatalf("%s : %v\n%s", typ, err, f.calls())
		}
		c := f.calls()
		if !strings.Contains(c, " create ") || !strings.Contains(c, "CL_PREV_OWNER=2000:2000") {
			t.Errorf("%s : recréation avec CL_PREV_OWNER=2000:2000 attendue :\n%s", typ, c)
		}
		if strings.Contains(c, "rm -v") || strings.Contains(c, "--volumes") {
			t.Errorf("%s : le volume ne doit jamais être touché", typ)
		}
		// uid inchangé : aucune commande modifiante
		e = Engine{csDocker(t, typ, nil)}
		f = csFakeDocker(t, "", false)
		if err := e.applyUserOwner("toto", "test", obj, false, &out); err != nil || len(csModifying(f.calls())) > 0 {
			t.Errorf("%s : sans changement d'uid : %v %v", typ, err, csModifying(f.calls()))
		}
	}
}

// Le signal CL_PREV_OWNER n'existe que pour UNE recréation : un moteur ordinaire n'en pose jamais (RS5).
func TestRS5PasDeSignalSansChangement438(t *testing.T) {
	e := Engine{csDocker(t, "docker", nil)}
	f := csFakeDocker(t, "", false)
	obj := e.ObjectName("toto", "test")
	if err := e.recreateUserCtr("toto", "test", obj, false, &bytes.Buffer{}); err != nil {
		t.Logf("recréation : %v", err)
	}
	if strings.Contains(f.calls(), "-e CL_PREV_OWNER=") {
		t.Errorf("CL_PREV_OWNER posé sans changement d'uid :\n%s", f.calls())
	}
}

// P7 : l'identité du hub (local-admin) ne règle pas son uid dans Mes paramètres : refus nommé (Cat « hub ») ; les ressources restent permises ; les autres identités gardent leur run_as.
func TestP7HubRunAsRefuse438(t *testing.T) {
	withRunAs := []byte(`{"backends": {}, "defaults": {"run_as": {"uid": 1000, "gid": 1000}}}`)
	withRes := []byte(`{"backends": {}, "defaults": {"resources": {"container": {"memory": "8g"}}}}`)
	hub := Identity{ID: LocalAdminID}
	ps := hub.userResProblems(withRunAs)
	if len(ps) != 1 || ps[0].Cat != "hub" || !strings.Contains(ps[0].Message, "defaults.run_as") || !strings.Contains(ps[0].Message, "hub") {
		t.Errorf("refus hub nommé attendu pour local-admin : %+v", ps)
	}
	if ps := hub.userResProblems(withRes); len(ps) != 0 {
		t.Errorf("les ressources de local-admin restent réglables : %+v", ps)
	}
	if ps := (Identity{ID: "github-1111"}).userResProblems(withRunAs); len(ps) != 0 {
		t.Errorf("une autre identité règle son uid : %+v", ps)
	}
	if !hub.HubRunAsLocked() || (Identity{ID: "github-1111"}).HubRunAsLocked() {
		t.Error("HubRunAsLocked : local-admin seulement")
	}
}

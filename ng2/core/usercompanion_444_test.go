package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// #444 : l'uid ne fait plus partie de l'empreinte du compagnon, et les recréations automatiques sont plafonnées.

func TestCompanion444DefIndependanteDeLUid(t *testing.T) {
	e := ccEngine(t)
	im := e.companionImage()
	want := e.companionDef(im)
	for _, u := range []int64{1000, 2000, 3000} {
		b := e.B
		b.usr = &UserRes{RunAs: &RunAsConf{UID: u, GID: u}}
		if got := (Engine{b}).companionDef(im); got != want {
			t.Errorf("uid %d : empreinte %q ≠ %q (un changement d'uid ne doit pas recréer le compagnon)", u, got, want)
		}
	}
}

func TestCompanion444PlafondDeRecreations(t *testing.T) {
	e := ccEngine(t)
	c := e.supervisor()
	c.mu.Lock()
	c.recreated, c.loopOn, c.cfgKick = nil, false, false
	c.mu.Unlock()
	for i := 0; i < companionRecreateMax; i++ {
		if !e.recreateAllowed(c, "2.old") {
			t.Fatalf("recréation %d refusée avant le plafond", i+1)
		}
	}
	if e.recreateAllowed(c, "2.old") {
		t.Fatal("4e recréation « obsolete » dans l'heure acceptée")
	}
	if !(CompanionState{Kind: "error", ErrKind: "loop"}).Usable() {
		t.Error("l'état loop doit rester utilisable (compagnon en marche)")
	}
	c.mu.Lock()
	c.cfgKick = true
	c.mu.Unlock()
	if !e.recreateAllowed(c, "2.old") { // passe « config » : ne compte pas
		t.Error("une recréation « config » ne doit pas être plafonnée")
	}
	c.mu.Lock()
	c.cfgKick, c.recreated, c.loopOn = false, nil, false
	c.mu.Unlock()
}

// #444 résidu 1 : les opérations d'identité lisent .claude sous l'uid RÉEL du compagnon (celui de sa création, relu sur l'objet),
// ni l'uid désiré (Mes paramètres), ni celui du chart : trois valeurs distinctes ici (4321 désiré, 3000 du compagnon, 2000 chart).
func TestCompanion444OperationsIdentiteSousUidReel(t *testing.T) {
	e := ccEngine(t)
	b := e.B
	b.usr = &UserRes{RunAs: &RunAsConf{UID: 4321, GID: 4321}}
	e = Engine{b}
	d := os.Getenv("FAKE_CC")
	ccPut(t, d, ccHost(e), CompanionObjName(ccUID, e.B.Name), "running", "cl.companion=files,cl.user="+ccUID+",cl.backend="+e.B.Name+",cl.companion.uid=3000-3000")
	t.Cleanup(func() { attendFinKick(t, e) }) // la tâche de fond (kickCompanion) ne survit pas au test : elle écrirait dans le rappel d'audit d'un autre
	if err := os.MkdirAll(filepath.Join(d, "space", ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if u, g, err := e.companionRunAs(); err != nil || u != 3000 || g != 3000 {
		t.Fatalf("companionRunAs = %d:%d, %v ; 3000:3000 attendu", u, g, err)
	}
	_, _ = e.ClaudeCredPresent(ccCtx(t))
	_, _ = e.ReadTeamConfig(ccCtx(t), "t")
	_, _, _ = e.FindProjectTeamNamed(ccCtx(t), "perso", "p")
	_, _ = companionFiles{e}.ListProjects(ccCtx(t))
	_, _, _, _, _ = e.readMarks(ccCtx(t))
	n := 0
	for _, l := range ccVerb(t, d, "exec") {
		if strings.Contains(l, "0:0") {
			continue
		}
		n++
		if !strings.Contains(l, "-u 3000:3000") {
			t.Errorf("exec d'identité hors de l'uid du compagnon (3000:3000) : %q", l)
		}
	}
	if n < 5 {
		t.Fatalf("%d exec observés, 5 attendus", n)
	}
}

// Objet du compagnon absent : l'uid désiré (rien n'est encore appliqué).
func TestCompanion444RunAsCompagnonAbsent(t *testing.T) {
	e := ccEngine(t)
	b := e.B
	b.usr = &UserRes{RunAs: &RunAsConf{UID: 4321, GID: 4321}}
	e = Engine{b}
	if u, g, err := e.companionRunAs(); err != nil || u != 4321 || g != 4321 {
		t.Fatalf("compagnon absent : %d:%d, %v ; 4321:4321 attendu", u, g, err)
	}
}

// Le plafond de recréations n'a pas de fenêtre de temps : rien ne reprend seul ; seul le décompte remis à zéro (« Recréer », config) rouvre.
func TestCompanion444PlafondSansFenetre(t *testing.T) {
	e := ccEngine(t)
	c := e.supervisor()
	c.mu.Lock()
	c.recreated, c.loopOn, c.cfgKick = nil, false, false
	c.mu.Unlock()
	for i := 0; i < companionRecreateMax; i++ {
		if !e.recreateAllowed(c, "2.old") {
			t.Fatalf("recréation %d refusée", i+1)
		}
	}
	c.mu.Lock()
	for i := range c.recreated {
		c.recreated[i] = time.Now().Add(-48 * time.Hour) // bien plus d'une heure
	}
	c.mu.Unlock()
	if e.recreateAllowed(c, "2.old") {
		t.Fatal("une recréation automatique a repris seule après une heure")
	}
	e.ResetCompanionRetry()
	e.EndCompanionKick()
	if !e.recreateAllowed(c, "2.old") {
		t.Fatal("le décompte remis à zéro doit rouvrir")
	}
}

// Migration 8.2.4 → 8.3.0 (#444) : un compagnon existant SANS étiquette cl.companion.uid. Avant recréation : repli sur l'uid désiré (jamais d'erreur) ; la 1re passe ensure
// le recrée (empreinte obsolète) en l'étiquetant de l'uid de création ; ensuite plus aucune recréation (étiquetage unique).
func TestCompanion444CompagnonSansLabelRepliPuisRecreationUnique(t *testing.T) {
	e := ccEngine(t)
	b := e.B
	b.usr = &UserRes{RunAs: &RunAsConf{UID: 4321, GID: 4321}}
	e = Engine{b}
	d := os.Getenv("FAKE_CC")
	obj := CompanionObjName(ccUID, e.B.Name)
	ccPut(t, d, ccHost(e), obj, "running", "cl.companion=files,cl.user="+ccUID+",cl.backend="+e.B.Name+",cl.companion.def=empreinte-8.2.4") // aucune étiquette cl.companion.uid
	if u, g, err := e.companionRunAs(); err != nil || u != 4321 || g != 4321 {
		t.Fatalf("compagnon sans étiquette : %d:%d, %v ; repli sur l'uid désiré 4321:4321 attendu", u, g, err)
	}
	if err := e.EnsureCompanion(ccCtx(t)); err != nil {
		t.Fatal(err)
	}
	if n := len(ccRuns(t, d)); n != 1 {
		t.Fatalf("1re passe : %d création(s), 1 recréation attendue (empreinte 8.2.4 obsolète)", n)
	}
	hs := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, ccHost(e))
	raw, err := os.ReadFile(filepath.Join(d, "h", hs, obj))
	if err != nil || !strings.Contains(string(raw), "cl.companion.uid=4321-4321") {
		t.Errorf("compagnon recréé : étiquette cl.companion.uid=4321-4321 attendue, vu %q (%v)", raw, err)
	}
	if err := e.EnsureCompanion(ccCtx(t)); err != nil {
		t.Fatal(err)
	}
	if n := len(ccRuns(t, d)); n != 1 {
		t.Errorf("2e passe : %d création(s) au total, aucune recréation de plus attendue (étiquetage unique)", n)
	}
}

// attendFinKick : attend la fin de la création en tâche de fond du compagnon (kickCompanion), avec échéance.
func attendFinKick(t *testing.T, e Engine) {
	t.Helper()
	c := e.supervisor()
	for end := time.Now().Add(30 * time.Second); c.kicking.Load(); {
		if time.Now().After(end) {
			t.Error("tâche de fond du compagnon non terminée")
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

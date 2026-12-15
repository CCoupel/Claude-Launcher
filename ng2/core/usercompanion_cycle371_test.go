package core

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// LOT-2.1 (#371) — cycle de vie et concurrence du compagnon (contrat §4 bis « Cycle de vie et concurrence »). Aucun sommeil fixe :
// synchronisation par fichiers du faux docker (exec-block / exec-release, run-block / run-release) et minuteries injectées.

func TestCompanionSingletonCreationEnVolUnique(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- e.EnsureCompanion(ccCtx(t)) }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("EnsureCompanion : %v", err)
		}
	}
	if n := len(ccRuns(t, d)); n != 1 {
		t.Errorf("20 appels concurrents : %d création(s), 1 seule attendue (superviseur unique)", n)
	}
	if st := e.CompanionStatus(); st.Kind != "running" {
		t.Errorf("état = %+v, running attendu", st)
	}
}

// Création idempotente : « existe déjà » (autre launcher sur la même racine, mode poste) est un succès.
func TestCompanionCreationIdempotenteExisteDeja(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	ccRunning(t, e, d)
	if err := e.EnsureCompanion(ccCtx(t)); err != nil {
		t.Fatalf("compagnon existant : succès attendu, vu %v", err)
	}
	// course : l'autre launcher crée entre notre lecture et notre `run` → Conflict du moteur = succès
	e2 := ccEngine(t)
	d2 := os.Getenv("FAKE_CC")
	ccRunning(t, e2, d2)
	if err := e2.EnsureCompanion(ccCtx(t)); err != nil {
		t.Errorf("« existe déjà » doit valoir succès : %v", err)
	}
}

// Un launcher plus ancien ne recrée JAMAIS un compagnon d'un schéma plus récent.
func TestCompanionSchemaPlusRecentJamaisRecree(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	ccPut(t, d, ccHost(e), CompanionObjName(ccUID, e.B.Name), "running",
		"cl.companion=files,cl.user="+ccUID+",cl.backend="+e.B.Name+",cl.companion.def="+strconv.Itoa(CompanionSchema+1)+".futur")
	err := e.ReconcileCompanion(ccCtx(t), true, false, false)
	if !errors.Is(err, ErrCompanionNewer) {
		t.Fatalf("schéma plus récent : ErrCompanionNewer attendu, vu %v", err)
	}
	if !strings.Contains(err.Error(), "plus récente") {
		t.Errorf("message « compagnon d'une version plus récente du launcher » attendu : %v", err)
	}
	if n := len(ccVerb(t, d, "rm")) + len(ccRuns(t, d)); n != 0 {
		t.Errorf("aucune suppression ni création d'un compagnon plus récent : %d appel(s)", n)
	}
	if _, err := e.CompanionExec(ccCtx(t), 1000, 1000, "perso", "p", nil, `cd "$1"`); err == nil || !strings.Contains(err.Error(), "plus récente") {
		t.Errorf("les opérations sont refusées avec la même raison (« version plus récente ») : %v", err)
	}
}

// Réconciliation : absent → créé ; arrêté → démarré ; définition obsolète → recréé ; pause → arrêté ; supprimé → supprimé ; sans projet → rien.
func TestCompanionReconciliation(t *testing.T) {
	t.Run("absent est créé", func(t *testing.T) {
		e := ccEngine(t)
		d := os.Getenv("FAKE_CC")
		if err := e.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
			t.Fatal(err)
		}
		if n := len(ccRuns(t, d)); n != 1 {
			t.Errorf("%d création(s), 1 attendue", n)
		}
	})
	t.Run("aucun projet : créé quand même (P1, #405)", func(t *testing.T) {
		e := ccEngine(t)
		d := os.Getenv("FAKE_CC")
		if err := e.ReconcileCompanion(ccCtx(t), false, false, false); err != nil {
			t.Fatal(err)
		}
		if n := len(ccRuns(t, d)); n != 1 { // v8.2.0 (#405, P1, CHANGED) : le compagnon est créé dès l'ajout, même sans projet
			t.Errorf("backend sans projet : le compagnon est créé dès l'ajout (P1), %d création(s) vue(s)", n)
		}
	})
	t.Run("arrêté est démarré", func(t *testing.T) {
		e := ccEngine(t)
		d := os.Getenv("FAKE_CC")
		def := e.companionDef(e.companionImage())
		ccPut(t, d, ccHost(e), CompanionObjName(ccUID, e.B.Name), "exited", "cl.companion=files,cl.user="+ccUID+",cl.backend="+e.B.Name+",cl.companion.def="+def)
		if err := e.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
			t.Fatal(err)
		}
		if len(ccVerb(t, d, "start")) != 1 || len(ccRuns(t, d)) != 0 {
			t.Errorf("start attendu, sans recréation ; start=%d run=%d", len(ccVerb(t, d, "start")), len(ccRuns(t, d)))
		}
	})
	t.Run("définition obsolète est recréée", func(t *testing.T) {
		e := ccEngine(t)
		d := os.Getenv("FAKE_CC")
		ccPut(t, d, ccHost(e), CompanionObjName(ccUID, e.B.Name), "running", "cl.companion=files,cl.user="+ccUID+",cl.backend="+e.B.Name+",cl.companion.def="+strconv.Itoa(CompanionSchema)+".vieille")
		if err := e.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
			t.Fatal(err)
		}
		rm, run := ccVerb(t, d, "rm"), ccRuns(t, d)
		if len(rm) != 1 || len(run) != 1 {
			t.Fatalf("rm=%d run=%d : une suppression puis une création attendues", len(rm), len(run))
		}
		all := ccCalls(t, d, "")
		irm, irun := -1, -1
		for i, l := range all {
			if f := strings.Fields(l); len(f) > 1 && f[1] == "rm" {
				irm = i
			} else if len(f) > 1 && f[1] == "run" {
				irun = i
			}
		}
		if irm < 0 || irun < 0 || irm > irun {
			t.Errorf("l'ancien est supprimé AVANT la création du nouveau (nom fixe) : rm@%d run@%d", irm, irun)
		}
		for _, l := range all {
			if strings.Contains(l, " volume rm") || strings.Contains(l, "rm -v") || strings.Contains(l, "--volumes") {
				t.Errorf("une recréation ne touche jamais le volume : %q", l)
			}
		}
	})
	t.Run("backend en pause est arrêté", func(t *testing.T) {
		e := ccEngine(t)
		d := os.Getenv("FAKE_CC")
		ccPut(t, d, ccHost(e), CompanionObjName(ccUID, e.B.Name), "running", "cl.companion=files,cl.user="+ccUID+",cl.backend="+e.B.Name+",cl.companion.def="+e.companionDef(e.companionImage()))
		if err := e.ReconcileCompanion(ccCtx(t), true, true, false); err != nil {
			t.Fatal(err)
		}
		if len(ccVerb(t, d, "stop")) != 1 || len(ccRuns(t, d)) != 0 {
			t.Errorf("stop attendu (pas de création) : stop=%d run=%d", len(ccVerb(t, d, "stop")), len(ccRuns(t, d)))
		}
		if st := e.CompanionStatus(); st.Kind != "paused" {
			t.Errorf("état = %+v, paused attendu", st)
		}
	})
	t.Run("backend supprimé : compagnon supprimé", func(t *testing.T) {
		e := ccEngine(t)
		d := os.Getenv("FAKE_CC")
		ccRunning(t, e, d)
		if err := e.ReconcileCompanion(ccCtx(t), true, false, true); err != nil {
			t.Fatal(err)
		}
		if len(ccVerb(t, d, "rm")) != 1 {
			t.Errorf("rm attendu : %d", len(ccVerb(t, d, "rm")))
		}
	})
}

// Un nouveau projet créé ne modifie pas la définition et ne recrée jamais le compagnon.
func TestCompanionNouveauProjetAucuneRecreation(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	if err := e.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
		t.Fatal(err)
	}
	ccPut(t, d, ccHost(e), UserObjName(ccUID, "perso", "neuf"), "running", "cl.launcher=ng2,cl.user="+ccUID+",cl.category=perso,cl.project=neuf,cl.backend="+e.B.Name)
	if err := e.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
		t.Fatal(err)
	}
	if len(ccRuns(t, d)) != 1 || len(ccVerb(t, d, "rm")) != 0 {
		t.Errorf("run=%d rm=%d : ni recréation ni montage supplémentaire pour un nouveau projet", len(ccRuns(t, d)), len(ccVerb(t, d, "rm")))
	}
}

// N projets en parallèle : verrou de cycle de vie PARTAGÉ — les N exec sont en vol en même temps.
func TestCompanionOperationsEnParallele(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	uid := ccUser(t)
	ccRunning(t, e, d)
	const n = 6
	ccTouch(t, d, "exec-block")
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		proj := "p" + strconv.Itoa(i)
		ccProjDir(t, d, "perso", proj, true)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.CompanionExec(ccCtx(t), uid, uid, "perso", proj, nil, `cd "$1"`); err != nil {
				t.Errorf("%s : %v", proj, err)
			}
		}()
	}
	ccWaitStarted(t, d, "exec", n) // les n exec sont simultanément en cours : le verrou est bien partagé
	ccTouch(t, d, "exec-release")
	wg.Wait()
}

// Drain : une recréation AUTOMATIQUE attend la fin des opérations en cours (borne 2 min, ici 150 ms) puis est REPORTÉE.
func TestCompanionDrainDepasseRecreationAutoReportee(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	uid := ccUser(t)
	ccRunning(t, e, d)
	ccProjDir(t, d, "perso", "p", true)
	defer SetCompanionTimersForTest(150*time.Millisecond, 5*time.Second)()
	ccTouch(t, d, "exec-block")
	done := make(chan error, 1)
	go func() {
		_, err := e.CompanionExec(ccCtx(t), uid, uid, "perso", "p", nil, `cd "$1"`)
		done <- err
	}()
	ccWaitStarted(t, d, "exec", 1) // opération bloquée simulée
	err := e.RecreateCompanion(ccCtx(t), true)
	if !errors.Is(err, ErrCompanionBusy) && !errors.Is(err, errCompanionDrain) {
		t.Fatalf("drain dépassé : recréation automatique reportée (ErrCompanionBusy ou errCompanionDrain) attendue, vu %v", err)
	}
	if n := len(ccVerb(t, d, "rm")); n != 0 {
		t.Errorf("le compagnon ne doit pas être supprimé pendant une opération : %d rm", n)
	}
	ccTouch(t, d, "exec-release")
	if err := <-done; err != nil {
		t.Errorf("l'opération en cours va à son terme : %v", err)
	}
}

// « Recréer » (manuel) : attend la fin de l'opération (drain), puis recrée ; l'opération voit son résultat complet (jamais tronqué).
func TestCompanionDrainRecreerManuelAttendLaFin(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	uid := ccUser(t)
	ccRunning(t, e, d)
	pd := ccProjDir(t, d, "perso", "p", true)
	ccTouch(t, d, "exec-block")
	opDone := make(chan error, 1)
	go func() {
		_, err := e.CompanionExec(ccCtx(t), uid, uid, "perso", "p", strings.NewReader("contenu complet\n"), `cd "$1" && cat > env.yaml`)
		opDone <- err
	}()
	ccWaitStarted(t, d, "exec", 1)
	recDone := make(chan error, 1)
	go func() { recDone <- e.RecreateCompanion(ccCtx(t), false) }()
	select {
	case err := <-recDone:
		t.Fatalf("« Recréer » a abouti pendant une opération en cours (%v) : le drain doit attendre", err)
	case <-time.After(200 * time.Millisecond): // seule attente : on laisse au drain le temps (borné) de se tromper
	}
	if n := len(ccVerb(t, d, "rm")); n != 0 {
		t.Fatalf("rm avant la fin de l'opération : %d", n)
	}
	ccTouch(t, d, "exec-release")
	if err := <-opDone; err != nil {
		t.Fatalf("opération : %v", err)
	}
	if err := <-recDone; err != nil {
		t.Fatalf("Recréer : %v", err)
	}
	if b, _ := os.ReadFile(pd + "/env.yaml"); string(b) != "contenu complet\n" {
		t.Errorf("env.yaml = %q : ancien ou nouveau, jamais tronqué", b)
	}
	if len(ccVerb(t, d, "rm")) != 1 || len(ccRuns(t, d)) != 1 {
		t.Errorf("rm=%d run=%d : une recréation", len(ccVerb(t, d, "rm")), len(ccRuns(t, d)))
	}
}

// Opération arrivée PENDANT une recréation : attend au plus 30 s (ici 150 ms), puis refus nommé ; jamais de file illimitée.
func TestCompanionOperationPendantRecreationRefusNomme(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	uid := ccUser(t)
	ccRunning(t, e, d)
	ccProjDir(t, d, "perso", "p", true)
	defer SetCompanionTimersForTest(5*time.Second, 150*time.Millisecond)()
	ccTouch(t, d, "run-block") // la création du nouveau compagnon est bloquée : recréation en cours
	recDone := make(chan error, 1)
	go func() { recDone <- e.RecreateCompanion(ccCtx(t), false) }()
	ccWaitStarted(t, d, "run", 1)
	_, err := e.CompanionExec(ccCtx(t), uid, uid, "perso", "p", nil, `cd "$1"`)
	if !errors.Is(err, ErrCompanionRecreating) {
		t.Fatalf("opération pendant la recréation : ErrCompanionRecreating attendu, vu %v", err)
	}
	if !strings.Contains(err.Error(), "recréation") || !strings.Contains(err.Error(), "réessaie") {
		t.Errorf("message « compagnon en cours de recréation : réessaie dans un instant » attendu : %v", err)
	}
	ccTouch(t, d, "run-release")
	if err := <-recDone; err != nil {
		t.Errorf("Recréer : %v", err)
	}
}

// P5 (v8) : plus de repli « moteur ancien ». Un moteur qui refuse le sous-chemin (version < 26, ou refus code 125) donne l'erreur nommée « engine » ;
// aucun montage du volume entier, aucun audit de repli. Moteur ancien sans refus : le sous-chemin est tenté quand même (essai d'abord).
func TestCompanionMoteurAncienRefuseSansRepli(t *testing.T) {
	cas := []struct {
		nom, version string
		nosubpath    bool
		wantErr      bool
		wantKind     string // « engine » seulement si la version lisible est trop ancienne ; sinon cause générique, jamais un faux « moteur trop ancien »
	}{
		{"version suffisante et refus : cause générique", "27.0.0", true, true, "image"},
		{"version illisible et refus : cause générique, pas de repli", "abc", true, true, "image"},
		{"version ancienne : refus avant toute création", "25.0.0", true, true, "engine"},
		{"version ancienne sans refus du moteur : refus par la version", "25.0.0", false, true, "engine"},
		{"version suffisante sans refus : créé", "27.0.0", false, false, ""},
	}
	for _, c := range cas {
		t.Run(c.nom, func(t *testing.T) {
			e := ccEngine(t)
			d := os.Getenv("FAKE_CC")
			ccVersion(t, d, c.version)
			if c.nosubpath {
				ccTouch(t, d, "nosubpath")
			}
			var audits []string
			CompanionAuditHook = func(uid, event, backend string, f map[string]string) { audits = append(audits, event) }
			defer func() { CompanionAuditHook = nil }()
			err := e.EnsureCompanion(ccCtx(t))
			if (err != nil) != c.wantErr {
				t.Fatalf("erreur = %v, attendu erreur : %v", err, c.wantErr)
			}
			if c.wantErr {
				st := e.CompanionStatus()
				if st.ErrKind != c.wantKind || strings.Contains(st.Msg, "moteur trop ancien") != (c.wantKind == "engine") {
					t.Errorf("état error{%s} attendu, vu %+v (err %v)", c.wantKind, st, err)
				}
			}
			for _, a := range audits {
				if a == "backend.companion.fallback" {
					t.Errorf("l'audit de repli n'existe plus (audits %v)", audits)
				}
			}
			for _, r := range ccRuns(t, d) {
				if strings.Contains(r, "dst=/space ") || strings.HasSuffix(r, "dst=/space") {
					if !strings.Contains(r, "--rm") {
						t.Errorf("volume entier monté par un conteneur durable : %s", r)
					}
				}
			}
		})
	}
}

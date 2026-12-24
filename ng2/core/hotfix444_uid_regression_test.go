package core

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// HOTFIX v8.2.5 (#444) — reproduction (statut regression) : changer l'uid d'exécution (2000→1000) ne doit ni casser les fichiers des projets
// non migrés, ni recréer le compagnon, ni le recréer en boucle. « 2000 » = uid APPLIQUÉ au projet (ici l'uid du processus de test, seul propriétaire
// que la garde du dossier accepte) ; « 1000 » = uid DÉSIRÉ (Mes paramètres), toujours différent.

// h444Engine : moteur dont l'uid désiré (run_as du backend de la plateforme) vaut applied+1000.
func h444Engine(t *testing.T) (e Engine, applied int64, d string) {
	t.Helper()
	e = ccEngine(t)
	d = os.Getenv("FAKE_CC")
	applied = int64(ccUser(t))
	desired := applied + 1000
	e.B.RunAs = &RunAsConf{UID: desired, GID: desired}
	return e, applied, d
}

// h444Project : projet cat/proj dont l'objet porte l'uid appliqué (cl.uid) dans l'état donné, dossier propriétaire = uid appliqué.
func h444Project(t *testing.T, e Engine, d, cat, proj, state string, applied int64) {
	t.Helper()
	pd := ccProjDir(t, d, cat, proj, true)
	if err := os.WriteFile(filepath.Join(pd, "note.txt"), []byte("contenu-"+proj), 0o644); err != nil {
		t.Fatal(err)
	}
	u := strconv.FormatInt(applied, 10)
	ccPut(t, d, ccHost(e), UserObjName(ccUID, cat, proj), state, "cl.user="+ccUID+",cl.uid="+u+"-"+u)
}

// Scénario critique : projets NON migrés (arrêté et en marche), uid désiré ≠ appliqué : les opérations de fichiers du compagnon réussissent sous l'uid appliqué.
func TestHotfix444FichiersProjetNonMigreUidDesireDifferent(t *testing.T) {
	e, applied, d := h444Engine(t)
	h444Project(t, e, d, "perso", "enmarche", "running", applied)
	h444Project(t, e, d, "perso", "arrete", "exited", applied)
	if err := e.EnsureCompanion(ccCtx(t)); err != nil {
		t.Fatal(err)
	}
	// la lecture des marqueurs de la création s'exécute sous l'uid du compagnon (créé à l'uid désiré) : seuls les exec de fichiers de projet sont contrôlés
	if err := os.Truncate(filepath.Join(d, "exec.log"), 0); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, proj := range []string{"enmarche", "arrete"} {
		f := e.Files()
		b, err := f.Read(ccCtx(t), "perso", proj, "note.txt")
		if err != nil || string(b) != "contenu-"+proj {
			t.Errorf("%s : lecture d'un projet non migré = %q, %v (réussite attendue sous l'uid appliqué %d)", proj, b, err, applied)
		}
		if _, err := f.ReadDir(ccCtx(t), "perso", proj, ""); err != nil {
			t.Errorf("%s : listage d'un projet non migré : %v", proj, err)
		}
		if err := f.Write(ccCtx(t), "perso", proj, "w.txt", []byte("x"), ""); err != nil {
			t.Errorf("%s : écriture d'un projet non migré : %v", proj, err)
		}
	}
	// l'exec du compagnon s'est fait sous l'uid appliqué, jamais sous l'uid désiré
	log, _ := os.ReadFile(filepath.Join(d, "exec.log"))
	want := "-u=" + strconv.FormatInt(applied, 10) + ":" + strconv.FormatInt(applied, 10)
	bad := "-u=" + strconv.FormatInt(applied+1000, 10) + ":"
	if !strings.Contains(string(log), want) || strings.Contains(string(log), bad) {
		t.Errorf("exec du compagnon : uid appliqué %s attendu, jamais l'uid désiré (%s) :\n%s", want, bad, log)
	}
}

// Uid de l'objet illisible (moteur injoignable : ni lecture de l'objet, ni listage) : refus nommé, jamais un repli silencieux sur l'uid désiré (I1).
func TestHotfix444UidIllisibleRefusNomme(t *testing.T) {
	e, applied, d := h444Engine(t)
	h444Project(t, e, d, "perso", "illisible", "running", applied)
	if err := e.EnsureCompanion(ccCtx(t)); err != nil {
		t.Fatal(err)
	}
	execUIDFallbackForTests = false
	defer func() { execUIDFallbackForTests = true }()
	// le moteur devient injoignable : l'objet existe mais son uid ne peut être lu, et son absence ne peut être établie
	if err := os.WriteFile(filepath.Join(d, "down"), []byte(ccHost(e)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := e.Files().Read(ccCtx(t), "perso", "illisible", "note.txt")
	if err == nil || !strings.Contains(err.Error(), "illisible") {
		t.Errorf("uid appliqué illisible : refus nommé « illisible » attendu, vu %v", err)
	}
}

// Objet absent (dossier sans conteneur) : ce n'est PAS « illisible » — rien n'est appliqué, l'uid désiré s'applique (contrat v8.2.5) : jamais le refus « illisible ».
func TestHotfix444ObjetAbsentUidDesire(t *testing.T) {
	e, applied, d := h444Engine(t)
	h444Project(t, e, d, "perso", "sansobjet", "running", applied)
	if err := e.EnsureCompanion(ccCtx(t)); err != nil {
		t.Fatal(err)
	}
	execUIDFallbackForTests = false
	defer func() { execUIDFallbackForTests = true }()
	hs := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, ccHost(e))
	if err := os.Remove(filepath.Join(d, "h", hs, UserObjName(ccUID, "perso", "sansobjet"))); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(d, "exec.log")) // seules les exec de cette lecture comptent
	_, err := e.Files().Read(ccCtx(t), "perso", "sansobjet", "note.txt")
	if err != nil && strings.Contains(err.Error(), "illisible") {
		t.Errorf("objet absent : l'uid désiré s'applique, jamais le refus « illisible » ; vu %v", err)
	}
	// l'exec est parti sous l'uid DÉSIRÉ (le résultat de la garde du dossier, propriétaire = uid appliqué, n'est pas l'objet de ce test)
	log, _ := os.ReadFile(filepath.Join(d, "exec.log"))
	want := "-u=" + strconv.FormatInt(applied+1000, 10) + ":" + strconv.FormatInt(applied+1000, 10)
	bad := "-u=" + strconv.FormatInt(applied, 10) + ":"
	if !strings.Contains(string(log), want) || strings.Contains(string(log), bad) {
		t.Errorf("objet absent : exec sous l'uid désiré %s attendu, jamais l'uid appliqué (%s) :\n%s", want, bad, log)
	}
}

// Un changement d'uid désiré ne change pas la définition du compagnon : aucune recréation.
func TestHotfix444ChangementUidNeRecreePasLeCompagnon(t *testing.T) {
	e, applied, d := h444Engine(t)
	_ = applied
	im := e.companionImage()
	before := e.companionDef(im)
	if err := e.EnsureCompanion(ccCtx(t)); err != nil {
		t.Fatal(err)
	}
	runs := len(ccRuns(t, d))
	e2 := e
	e2.B.RunAs = &RunAsConf{UID: 1000, GID: 1000} // 2000 → 1000
	if got := e2.companionDef(im); got != before {
		t.Errorf("companionDef dépend de l'uid : %s ≠ %s", got, before)
	}
	if err := e2.EnsureCompanion(ccCtx(t)); err != nil {
		t.Fatal(err)
	}
	if n := len(ccRuns(t, d)); n != runs {
		t.Errorf("changement d'uid : %d création(s) du compagnon, aucune de plus attendue (%d)", n, runs)
	}
}

// Plafond : au plus 3 recréations « obsolete » par heure et par compagnon ; la 4e → erreur nommée (audit + état), aucune recréation.
func TestHotfix444PlafondRecreationsObsolete(t *testing.T) {
	events := captureAudit405(t)
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	if err := e.EnsureCompanion(ccCtx(t)); err != nil {
		t.Fatal(err)
	}
	pods := []string{"a", "b", "c", "d", "e"}
	var last error
	for i, disk := range pods { // chaque tour : définition différente (placement) → obsolète
		last = withPod405(e, map[string]any{"nodeSelector": map[string]any{"disk": disk}}).EnsureCompanion(ccCtx(t))
		if i < 3 && last != nil {
			t.Fatalf("recréation obsolète %d/3 : %v", i+1, last)
		}
	}
	if runs := len(ccRuns(t, d)); runs != 1+3 {
		t.Errorf("créations = %d : 1 création + 3 recréations « obsolete » au plus par heure (%d attendues)", runs, 1+3)
	}
	if last == nil {
		t.Error("4e recréation « obsolete » dans l'heure : erreur nommée attendue")
	}
	if st := e.CompanionStatus(); st.Kind != "error" || st.Msg == "" {
		t.Errorf("état = %+v, erreur nommée attendue (visible dans l'état du backend)", st)
	}
	obs, errEv := 0, 0
	for _, ev := range events() {
		switch {
		case ev.event == "backend.companion.recreate" && ev.fields["cause"] == "obsolete":
			obs++
		case ev.event == "backend.companion.error":
			errEv++
		}
	}
	if obs != 3 || errEv == 0 {
		t.Errorf("audit : %d recréation(s) obsolete (3 attendues), %d erreur(s) nommée(s) (≥ 1 attendue)", obs, errEv)
	}
}

// D : chaque recréation « obsolete » note empreinte relue, empreinte calculée, uid:gid et source de l'uid.
func TestHotfix444AuditRecreationObsoleteDiagnostic(t *testing.T) {
	events := captureAudit405(t)
	e := ccEngine(t)
	if err := e.EnsureCompanion(ccCtx(t)); err != nil {
		t.Fatal(err)
	}
	if err := withPod405(e, map[string]any{"nodeSelector": map[string]any{"disk": "ssd"}}).EnsureCompanion(ccCtx(t)); err != nil {
		t.Fatal(err)
	}
	for _, ev := range events() {
		if ev.event == "backend.companion.recreate" && ev.fields["cause"] == "obsolete" {
			n := 0
			for _, v := range ev.fields {
				if v != "" {
					n++
				}
			}
			if n < 5 { // cause + empreinte relue + empreinte calculée + uid:gid + source
				t.Errorf("audit d'une recréation obsolete trop pauvre (cause, empreinte relue, calculée, uid:gid, source attendus) : %v", ev.fields)
			}
			return
		}
	}
	t.Error("aucune recréation « obsolete » auditée")
}

package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// LOT-2.2 (#372) — lectures et écritures des fichiers d'un projet par le compagnon : écriture atomique (temporaire .cl-tmp.* puis mv), condensé attendu,
// aucune création du dossier du projet, aucun lien suivi ; verrou d'opérations de fichiers par projet. Contrat : user-backends.md §4 bis « Exécution des
// opérations » et « Atomicité ». Faux docker : companion371_fakes_test.go (exécute le vrai script, /space réécrit).

// ccFiles : moteur avec compagnon en marche et dossier de projet perso/p ; rend aussi uid et le dossier.
func ccFiles(t *testing.T) (e Engine, uid int, pd string) {
	t.Helper()
	e = ccEngine(t)
	d := os.Getenv("FAKE_CC")
	uid = ccUser(t)
	ccRunning(t, e, d)
	return e, uid, ccProjDir(t, d, "perso", "p", true)
}

func ccWrite(t *testing.T, e Engine, uid int, rel, content, sum string) error {
	t.Helper()
	return e.CompanionWriteFile(ccCtx(t), uid, uid, "perso", "p", rel, []byte(content), sum)
}

func TestCompanionWriteCondenseNominal(t *testing.T) {
	e, uid, pd := ccFiles(t)
	target := filepath.Join(pd, "env.yaml")
	if err := ccWrite(t, e, uid, "env.yaml", "v1\n", CompanionExpectAbsent); err != nil {
		t.Fatalf("création (fichier absent attendu) : %v", err)
	}
	if b, _ := os.ReadFile(target); string(b) != "v1\n" {
		t.Fatalf("contenu = %q", b)
	}
	if err := ccWrite(t, e, uid, "env.yaml", "v2\n", sha256Hex([]byte("v1\n"))); err != nil {
		t.Fatalf("écriture avec le bon condensé : %v", err)
	}
	// condensé périmé (modifié ailleurs entre l'affichage et l'enregistrement) : refus, rien n'est écrit
	err := ccWrite(t, e, uid, "env.yaml", "v3\n", sha256Hex([]byte("v1\n")))
	if !errors.Is(err, ErrCompanionStale) || !strings.Contains(err.Error(), "modifié") {
		t.Fatalf("condensé périmé : ErrCompanionStale « modifié depuis l'affichage » attendu, vu %v", err)
	}
	if b, _ := os.ReadFile(target); string(b) != "v2\n" {
		t.Errorf("le fichier ne doit pas être écrasé : %q", b)
	}
	// « absent attendu » alors que le fichier existe : même refus
	if err := ccWrite(t, e, uid, "env.yaml", "v4\n", CompanionExpectAbsent); !errors.Is(err, ErrCompanionStale) {
		t.Errorf("fichier présent alors qu'il devait être absent : ErrCompanionStale attendu, vu %v", err)
	}
	// sans condensé : écrasement permis (premier enregistrement, état.json…)
	if err := ccWrite(t, e, uid, "env.yaml", "v5\n", ""); err != nil {
		t.Errorf("sans condensé attendu : %v", err)
	}
}

func TestCompanionWriteNeCreePasLeDossierDuProjet(t *testing.T) {
	e, uid, pd := ccFiles(t)
	err := e.CompanionWriteFile(ccCtx(t), uid, uid, "perso", "absent", "env.yaml", []byte("x"), "")
	if err == nil || !strings.Contains(err.Error(), "absent") {
		t.Fatalf("projet absent : refus nommé « absent » attendu, vu %v", err)
	}
	if _, serr := os.Stat(filepath.Join(filepath.Dir(pd), "absent")); serr == nil {
		t.Error("le compagnon ne crée jamais le dossier d'un projet")
	}
	// un sous-dossier DU projet (.claude-launcher) est créé à l'écriture
	if err := ccWrite(t, e, uid, ".claude-launcher/env.yaml", "a\n", ""); err != nil {
		t.Fatalf("sous-dossier du projet : %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(pd, ".claude-launcher", "env.yaml")); string(b) != "a\n" {
		t.Errorf("contenu = %q", b)
	}
}

func TestCompanionWriteRefusLiensEtChemins(t *testing.T) {
	e, uid, pd := ccFiles(t)
	d := os.Getenv("FAKE_CC")
	autre := filepath.Join(d, "autre")
	_ = os.MkdirAll(autre, 0o755)
	_ = os.WriteFile(filepath.Join(autre, "cible"), []byte("INTACT"), 0o644)
	// la cible est un lien vers un fichier extérieur
	if err := os.Symlink(filepath.Join(autre, "cible"), filepath.Join(pd, "env.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := ccWrite(t, e, uid, "env.yaml", "PIRATE", ""); err == nil {
		t.Error("une cible qui est un lien est refusée")
	}
	// un sous-dossier qui est un lien
	if err := os.Symlink(autre, filepath.Join(pd, "lien")); err != nil {
		t.Fatal(err)
	}
	if err := ccWrite(t, e, uid, "lien/x", "PIRATE", ""); err == nil {
		t.Error("un sous-dossier qui est un lien est refusé")
	}
	if b, _ := os.ReadFile(filepath.Join(autre, "cible")); string(b) != "INTACT" {
		t.Errorf("écriture suivie à travers un lien : %q", b)
	}
	if _, serr := os.Stat(filepath.Join(autre, "x")); serr == nil {
		t.Error("écriture hors du projet à travers un sous-dossier lien")
	}
	// chemins relatifs invalides, contenu trop gros, condensé mal formé : refus avant tout appel docker
	avant := len(ccVerb(t, d, "exec"))
	for _, rel := range []string{"../autre/x", "/etc/x", "a/../../x", "", "a b", "a//b", "./x"} {
		if err := ccWrite(t, e, uid, rel, "x", ""); err == nil {
			t.Errorf("chemin %q accepté", rel)
		}
	}
	if err := ccWrite(t, e, uid, "gros", strings.Repeat("x", 64<<10+1), ""); err == nil {
		t.Error("contenu de plus de 64 Kio accepté")
	}
	if err := ccWrite(t, e, uid, "env.yaml", "x", "pas-un-sha256"); err == nil {
		t.Error("condensé attendu mal formé accepté")
	}
	if n := len(ccVerb(t, d, "exec")) - avant; n != 0 {
		t.Errorf("les refus de forme précèdent tout exec : %d exec vus", n)
	}
}

// Écriture interrompue ou disque plein : l'ancien fichier reste intact. Un `tee` qui échoue à mi-contenu ne doit JAMAIS remplacer le fichier par un temporaire tronqué.
func TestCompanionWriteInterrompueAncienFichierIntact(t *testing.T) {
	e, uid, pd := ccFiles(t)
	target := filepath.Join(pd, "env.yaml")
	if err := os.WriteFile(target, []byte("ANCIEN COMPLET\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "tee"), []byte("#!/bin/sh\nfile=\"$2\"; head -c 3 > \"$file\"; echo 'No space left on device' >&2; exit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := ccWrite(t, e, uid, "env.yaml", "NOUVEAU CONTENU LONG\n", ""); err == nil {
		t.Error("une écriture en échec (disque plein) doit être signalée")
	}
	if b, _ := os.ReadFile(target); string(b) != "ANCIEN COMPLET\n" {
		t.Errorf("env.yaml = %q : l'ancien fichier doit rester intact, jamais tronqué", b)
	}
	if m, _ := filepath.Glob(filepath.Join(pd, ".cl-tmp.*")); len(m) != 0 {
		t.Errorf("temporaire laissé après un échec nettoyé par le script : %v", m)
	}
}

func TestCompanionWriteTemporairesNettoyesAuDela10Minutes(t *testing.T) {
	e, uid, pd := ccFiles(t)
	vieux, recent := filepath.Join(pd, ".cl-tmp.vieux"), filepath.Join(pd, ".cl-tmp.recent")
	_ = os.WriteFile(vieux, []byte("x"), 0o600)
	_ = os.WriteFile(recent, []byte("x"), 0o600)
	old := time.Now().Add(-11 * time.Minute)
	_ = os.Chtimes(vieux, old, old)
	if err := ccWrite(t, e, uid, "env.yaml", "a", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(vieux); err == nil {
		t.Error("un temporaire de plus de 10 min est nettoyé à l'écriture suivante")
	}
	if _, err := os.Stat(recent); err != nil {
		t.Error("un temporaire récent (écriture d'un autre launcher en cours) est conservé")
	}
}

// Écritures concurrentes du même fichier avec le même condensé périmé : chaque appel réussit ou rend ErrCompanionStale, jamais de contenu mélangé ni tronqué.
func TestCompanionWriteConcurrentesMemeFichierJamaisMelange(t *testing.T) {
	e, uid, pd := ccFiles(t)
	if err := os.WriteFile(filepath.Join(pd, "env.yaml"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256Hex([]byte("base\n"))
	res := make([]error, 8)
	var wg sync.WaitGroup
	for i := range res {
		wg.Add(1)
		go func() { defer wg.Done(); res[i] = ccWrite(t, e, uid, "env.yaml", "ecrit-"+strconv.Itoa(i)+"\n", sum) }()
	}
	wg.Wait()
	ok := 0
	for _, err := range res {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, ErrCompanionStale):
			t.Errorf("erreur inattendue : %v", err)
		}
	}
	if ok < 1 {
		t.Error("au moins une écriture aboutit")
	}
	b, _ := os.ReadFile(filepath.Join(pd, "env.yaml"))
	if !strings.HasPrefix(string(b), "ecrit-") || strings.Count(string(b), "\n") != 1 {
		t.Errorf("env.yaml = %q : un seul contenu complet attendu", b)
	}
}

// Avec le verrou d'écriture du projet (LockProjectFiles) autour de « écrire avec le condensé lu » : EXACTEMENT une écriture aboutit, les autres sont refusées
// « modifié ailleurs » (la vérification du condensé et l'écriture ne sont plus entrelacées entre appels du même launcher).
func TestCompanionWriteVerrouDuProjetUneSeulePasse(t *testing.T) {
	e, uid, pd := ccFiles(t)
	if err := os.WriteFile(filepath.Join(pd, "env.yaml"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256Hex([]byte("base\n"))
	key := ProjectFileKey(ccUID, e.B.Name, "perso", "p")
	res := make([]error, 8)
	var wg sync.WaitGroup
	for i := range res {
		wg.Add(1)
		go func() {
			defer wg.Done()
			unlock, err := LockProjectFiles(ccCtx(t), key, 20*time.Second)
			if err != nil {
				res[i] = err
				return
			}
			defer unlock()
			res[i] = ccWrite(t, e, uid, "env.yaml", "ecrit-"+strconv.Itoa(i)+"\n", sum)
		}()
	}
	wg.Wait()
	ok, stale := 0, 0
	for _, err := range res {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, ErrCompanionStale):
			stale++
		default:
			t.Errorf("erreur inattendue : %v", err)
		}
	}
	if ok != 1 || stale != 7 {
		t.Errorf("sous le verrou du projet : 1 écriture et 7 refus « modifié ailleurs » attendus, vu %d / %d", ok, stale)
	}
}

func TestCompanionReadFile(t *testing.T) {
	e, uid, pd := ccFiles(t)
	d := os.Getenv("FAKE_CC")
	ctx := ccCtx(t)
	_ = os.WriteFile(filepath.Join(pd, "env.yaml"), []byte("lu\n"), 0o644)
	if b, err := e.CompanionReadFile(ctx, uid, uid, "perso", "p", "env.yaml"); err != nil || string(b) != "lu\n" {
		t.Errorf("lecture = %q, %v", b, err)
	}
	if _, err := e.CompanionReadFile(ctx, uid, uid, "perso", "p", "absent.yaml"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("fichier absent : fs.ErrNotExist attendu, vu %v", err)
	}
	autre := filepath.Join(d, "autre")
	_ = os.MkdirAll(autre, 0o755)
	_ = os.WriteFile(filepath.Join(autre, "secret"), []byte("SECRET"), 0o644)
	_ = os.Symlink(filepath.Join(autre, "secret"), filepath.Join(pd, "lien.yaml"))
	if b, err := e.CompanionReadFile(ctx, uid, uid, "perso", "p", "lien.yaml"); err == nil || strings.Contains(string(b), "SECRET") {
		t.Errorf("la lecture d'un lien est refusée, sans contenu : %q, %v", b, err)
	}
	if _, err := e.CompanionReadFile(ctx, uid, uid, "perso", "p", "../x"); err == nil {
		t.Error("chemin hors projet accepté")
	}
}

// ── verrou par projet des opérations de fichiers ──────────────────────────────────────────────

func TestProjectFileKeyDistinguePartout(t *testing.T) {
	base := ProjectFileKey("u1", "b1", "c", "p")
	for _, k := range []string{ProjectFileKey("u2", "b1", "c", "p"), ProjectFileKey("u1", "b2", "c", "p"), ProjectFileKey("u1", "b1", "d", "p"), ProjectFileKey("u1", "b1", "c", "q")} {
		if k == base {
			t.Errorf("deux projets distincts partagent la clé %q", k)
		}
	}
}

func TestTryLockProjectFilesRefusImmediat(t *testing.T) {
	key := ProjectFileKey("u-try", "b", "c", "p")
	rel, err := TryLockProjectFiles(key)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err2 := TryLockProjectFiles(key); err2 == nil {
		t.Error("verrou déjà tenu : refus immédiat attendu")
	} else if !strings.Contains(err2.Error(), "opération") {
		t.Errorf("refus nommé attendu : %v", err2)
	}
	if time.Since(start) > time.Second {
		t.Error("le refus ne doit jamais attendre")
	}
	// un autre projet n'est pas gêné
	rel2, err3 := TryLockProjectFiles(ProjectFileKey("u-try", "b", "c", "autre"))
	if err3 != nil {
		t.Errorf("un autre projet n'est pas verrouillé : %v", err3)
	} else {
		rel2()
	}
	rel()
	if r3, err4 := TryLockProjectFiles(key); err4 != nil {
		t.Errorf("après libération : %v", err4)
	} else {
		r3()
	}
}

func TestLockProjectFilesAttenteBorneeEtContexte(t *testing.T) {
	key := ProjectFileKey("u-lock", "b", "c", "p")
	rel, err := LockProjectFiles(ccCtx(t), key, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	// attente bornée : refus nommé
	if _, err := LockProjectFiles(ccCtx(t), key, 50*time.Millisecond); err == nil || !strings.Contains(err.Error(), "réessaie") {
		t.Errorf("attente dépassée : refus « réessaie » attendu, vu %v", err)
	}
	// contexte annulé
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := LockProjectFiles(ctx, key, time.Minute); !errors.Is(err, context.Canceled) {
		t.Errorf("contexte annulé : context.Canceled attendu, vu %v", err)
	}
	// l'attente aboutit dès la libération
	got := make(chan error, 1)
	go func() {
		r, err := LockProjectFiles(ccCtx(t), key, 10*time.Second)
		if err == nil {
			r()
		}
		got <- err
	}()
	rel()
	if err := <-got; err != nil {
		t.Errorf("l'attente doit aboutir à la libération : %v", err)
	}
}

// Le verrou d'écriture et celui de suppression sont le MÊME : suppression ⟂ écriture du même projet.
func TestVerrouEcritureEtSuppressionExclusifs(t *testing.T) {
	key := ProjectFileKey("u-excl", "b", "c", "p")
	rel, err := LockProjectFiles(ccCtx(t), key, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := TryLockProjectFiles(key); err == nil {
		t.Error("suppression pendant une écriture : refus nommé immédiat attendu")
	}
	rel()
	rel2, err := TryLockProjectFiles(key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LockProjectFiles(ccCtx(t), key, 30*time.Millisecond); err == nil {
		t.Error("écriture pendant une suppression : refus attendu")
	}
	rel2()
}

// ── cycle de vie : ordre des verrous (revue LOT-2.1 : « Recréer » manuel prenait life→flight pendant qu'Ensure prenait flight→life) ─────

func TestCompanionRecreerEtReconcilierSansInterblocage(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	uid := ccUser(t)
	ccRunning(t, e, d)
	ccProjDir(t, d, "perso", "p", true)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		var wg sync.WaitGroup
		for i := 0; i < 6; i++ {
			wg.Add(3)
			go func() { defer wg.Done(); _ = e.RecreateCompanion(ctx, false) }()
			go func() { defer wg.Done(); _ = e.EnsureCompanion(ctx) }()
			go func() { defer wg.Done(); _ = e.ReconcileCompanion(ctx, true, false, false) }()
		}
		for i := 0; i < 6; i++ {
			wg.Add(1)
			go func() { defer wg.Done(); _, _ = e.CompanionExec(ctx, uid, uid, "perso", "p", nil, `cd "$1"`) }()
		}
		wg.Wait()
	}()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("interblocage : Recréer, Ensure, Reconcile et des exec en parallèle ne rendent pas la main")
	}
	if n := len(ccRuns(t, d)); n < 1 {
		t.Error("un compagnon existe à la fin")
	}
}

func sha256Hex(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

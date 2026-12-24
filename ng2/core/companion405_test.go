package core

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// LOT-1 (#405, v8.2.0) — relance automatique du compagnon de fichiers : partie `core`. Écrits depuis le contrat contracts/user-backends.md §4 bis
// « Relance automatique après modification d'un backend » (TDD : avant le code de dev-backend). Faux moteurs : companion371_fakes_test.go.
// API attendue (à ajuster ICI seulement, voir _work/handoff/test-writer-lot1.md) :
//   - Engine.companionSite() string : forme canonique du site (type, context, kubeconfig, namespace, host, hosts/pool, tls) ;
//   - événement d'audit backend.companion.recreate avec fields["cause"] ∈ {config, site, obsolete} (CompanionAuditHook existant) ;
//   - Engine.companionDef(image) inchangé en signature.

// def81x : l'empreinte telle que 8.1.x la calcule (formule copiée du code de 8.1.2 : aucun champ de placement). C'est la référence « inchangée » : si elle change sans placement,
// TOUS les compagnons existants sont recréés à la mise à jour (risque majeur du plan).
//
// #444 (8.2.5) : l'uid/gid ne fait plus partie de l'empreinte (le compagnon opère sous l'uid de chaque projet) — une seule recréation à la mise à jour 8.2.4 → 8.2.5, puis stable quel que soit l'uid.
func def81x(e Engine, image string) string {
	mount, _ := ProjectsSub(e.B.uid)
	claude, _ := ClaudeSub(e.B.uid) // 8.2.1 (#416) : le montage .claude en lecture seule fait partie de la définition (une recréation à la mise à jour 8.2.0 → 8.2.1)
	src := strings.Join([]string{strconv.Itoa(CompanionSchema), image, mount, claude + ":ro",
		e.B.Volume, e.B.PVC, e.B.Namespace, e.B.Type, companionScript, companionResources}, "\x00")
	h := sha256.Sum256([]byte(src))
	return strconv.Itoa(CompanionSchema) + "." + hex.EncodeToString(h[:6])
}

func withPod405(e Engine, pod map[string]any) Engine {
	b := e.B
	b.Pod = pod
	return Engine{b}
}

// ── empreinte ──────────────────────────────────────────────────────────────

func TestCompanionDef405SansPlacementIdentiqueA81x(t *testing.T) {
	e := ccEngine(t)
	im := e.companionImage()
	want := def81x(e, im)
	if got := e.companionDef(im); got != want {
		t.Fatalf("sans placement l'empreinte doit rester celle de 8.1.x (aucune recréation en masse) : %q ≠ %q", got, want)
	}
	// placement vide sous toutes ses formes : toujours l'empreinte 8.1.x
	for name, pod := range map[string]map[string]any{
		"nil": nil, "vide": {}, "nodeSelector vide": {"nodeSelector": map[string]any{}}, "affinity vide": {"affinity": map[string]any{}},
		"deux vides": {"nodeSelector": map[string]any{}, "affinity": nil},
	} {
		if got := withPod405(e, pod).companionDef(im); got != want {
			t.Errorf("pod %s : empreinte %q, attendue celle de 8.1.x %q", name, got, want)
		}
	}
	// autres clés de pod (ressources, tolerations…) : jamais dans l'empreinte (le compagnon ne les reprend pas)
	for _, pod := range []map[string]any{
		{"resources": map[string]any{"limits": map[string]any{"cpu": "4"}}},
		{"tolerations": []any{map[string]any{"key": "x"}}},
		{"priorityClassName": "haute"},
	} {
		if got := withPod405(e, pod).companionDef(im); got != want {
			t.Errorf("pod %v : une clé hors placement ne change pas l'empreinte (%q ≠ %q)", pod, got, want)
		}
	}
}

func TestCompanionDef405PlacementChangeLEmpreinte(t *testing.T) {
	e := ccEngine(t)
	im := e.companionImage()
	base := def81x(e, im)
	ns := withPod405(e, map[string]any{"nodeSelector": map[string]any{"disk": "ssd"}}).companionDef(im)
	ns2 := withPod405(e, map[string]any{"nodeSelector": map[string]any{"disk": "hdd"}}).companionDef(im)
	aff := withPod405(e, map[string]any{"affinity": map[string]any{"nodeAffinity": map[string]any{"x": "y"}}}).companionDef(im)
	both := withPod405(e, map[string]any{"nodeSelector": map[string]any{"disk": "ssd"}, "affinity": map[string]any{"nodeAffinity": map[string]any{"x": "y"}}}).companionDef(im)
	seen := map[string]string{base: "base"}
	for n, d := range map[string]string{"nodeSelector ssd": ns, "nodeSelector hdd": ns2, "affinity": aff, "les deux": both} {
		if o, dup := seen[d]; dup {
			t.Errorf("« %s » et « %s » ont la même empreinte %q", n, o, d)
		}
		seen[d] = n
		if !strings.HasPrefix(d, strconv.Itoa(CompanionSchema)+".") {
			t.Errorf("forme « <schéma>.<empreinte> » conservée : %q", d)
		}
	}
	// forme canonique : l'ordre des clés ne change pas l'empreinte (JSON trié)
	a := withPod405(e, map[string]any{"nodeSelector": map[string]any{"a": "1", "b": "2", "c": "3"}}).companionDef(im)
	for i := 0; i < 20; i++ { // l'ordre d'itération d'une map Go varie : 20 essais
		if b := withPod405(e, map[string]any{"nodeSelector": map[string]any{"c": "3", "a": "1", "b": "2"}}).companionDef(im); a != b {
			t.Fatalf("empreinte instable selon l'ordre des clés : %q ≠ %q", a, b)
		}
	}
}

// Le manifeste k8s reprend le placement ; l'empreinte et le manifeste disent la même chose (sinon : recréation sans effet, ou effet sans recréation).
func TestCompanionDef405ManifesteEtEmpreinteCoherents(t *testing.T) {
	e := ccEngine(t)
	b := e.B
	b.Type, b.Namespace, b.PVC = "k8s", "ns", "pvc"
	b.Pod = map[string]any{"nodeSelector": map[string]any{"disk": "ssd"}}
	k := Engine{b}
	m1, err := k.companionK8sManifest("img")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(m1), "ssd") {
		t.Errorf("le placement doit être posé sur le pod : %s", m1)
	}
	b.Pod = map[string]any{"nodeSelector": map[string]any{"disk": "hdd"}}
	if k.companionDef("img") == (Engine{b}).companionDef("img") {
		t.Error("un autre nodeSelector change l'empreinte (recréation)")
	}
}

// ── site ───────────────────────────────────────────────────────────────────

func TestCompanionSite405ChampsPrisEnCompteEtIgnores(t *testing.T) {
	e := ccEngine(t)
	site := func(mod func(b *BackendConf)) string {
		b := e.B
		mod(&b)
		return Engine{b}.companionSite()
	}
	base := site(func(b *BackendConf) {})
	if base == "" {
		t.Fatal("le site ne doit jamais être vide")
	}
	if base != site(func(b *BackendConf) {}) {
		t.Fatal("site stable pour une même configuration")
	}
	diff := map[string]func(b *BackendConf){
		"type":      func(b *BackendConf) { b.Type = "podman" },
		"host":      func(b *BackendConf) { b.Host = "tcp://93.184.216.40:2376" },
		"context":   func(b *BackendConf) { b.Context = "autre" },
		"namespace": func(b *BackendConf) { b.Namespace = "autre-ns" },
		"hosts":     func(b *BackendConf) { b.Hosts = []string{"tcp://93.184.216.40:2376", "tcp://93.184.216.41:2376"} },
		"pool":      func(b *BackendConf) { b.Pool = "mon-pool" },
		"tls":       func(b *BackendConf) { b.TLS = &TLSConf{} },
	}
	for n, f := range diff {
		if got := site(f); got == base {
			t.Errorf("changer %s change le site (ancien compagnon à supprimer), identique vu : %q", n, got)
		}
	}
	same := map[string]func(b *BackendConf){
		"volume":    func(b *BackendConf) { b.Volume = "autre-volume" },
		"pvc":       func(b *BackendConf) { b.PVC = "autre-pvc" },
		"spread":    func(b *BackendConf) { v := false; b.Spread = &v },
		"shared":    func(b *BackendConf) { b.Shared = []string{"/data"} },
		"placement": func(b *BackendConf) { b.Pod = map[string]any{"nodeSelector": map[string]any{"a": "b"}} },
		"paused":    func(b *BackendConf) { b.Paused = true },
		"resources": func(b *BackendConf) {
			b.Pod = map[string]any{"resources": map[string]any{"limits": map[string]any{"cpu": "1"}}}
		},
	}
	for n, f := range same {
		if got := site(f); got != base {
			t.Errorf("changer %s ne change pas le site (même emplacement) : %q ≠ %q", n, got, base)
		}
	}
}

func TestCompanionSite405SansSecret(t *testing.T) {
	e := ccEngine(t)
	b := e.B
	b.Context = "ctx-prod"
	s := Engine{b}.companionSite()
	for _, bad := range []string{"password", "token", "begin", "private"} {
		if strings.Contains(strings.ToLower(s), bad) {
			t.Errorf("le site (journalisé dans l'audit, champ old) ne contient jamais de secret : %q", s)
		}
	}
}

// ── P1 : compagnon dès l'ajout, sans projet ────────────────────────────────

func TestCompanion405SansProjetCreeLeCompagnon(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	if err := e.ReconcileCompanion(ccCtx(t), false, false, false); err != nil {
		t.Fatal(err)
	}
	if n := len(ccRuns(t, d)); n != 1 {
		t.Fatalf("(P1) backend sans projet : 1 création attendue, %d vue(s)", n)
	}
	if st := e.CompanionStatus(); st.Kind != "running" && st.Kind != "starting" {
		t.Errorf("(P1) état « en marche » ou « démarrage » attendu : %+v", st)
	}
	// idempotent : la passe suivante ne recrée rien
	if err := e.ReconcileCompanion(ccCtx(t), false, false, false); err != nil {
		t.Fatal(err)
	}
	if n := len(ccRuns(t, d)); n != 1 {
		t.Errorf("une 2e passe ne recrée pas : %d création(s)", n)
	}
	if n := len(ccVerb(t, d, "rm")); n != 0 {
		t.Errorf("aucune suppression : %d", n)
	}
}

func TestCompanion405SansProjetEnPauseOuRefuseAucunCompagnon(t *testing.T) {
	t.Run("pause", func(t *testing.T) {
		e := ccEngine(t)
		d := os.Getenv("FAKE_CC")
		if err := e.ReconcileCompanion(ccCtx(t), false, true, false); err != nil {
			t.Fatal(err)
		}
		if n := len(ccRuns(t, d)); n != 0 {
			t.Errorf("backend en pause : aucun compagnon créé, %d vu(s)", n)
		}
	})
	t.Run("pool refused", func(t *testing.T) {
		e := ccPool(t) // pas de fichier « shared » : chaque machine a son dossier → refus
		d := os.Getenv("FAKE_CC")
		t.Cleanup(func() {
			poolRefusals.Lock()
			delete(poolRefusals.m, e.B.uid+"|"+e.B.Name)
			delete(poolRefusals.at, e.B.uid+"|"+e.B.Name)
			poolRefusals.Unlock()
		})
		if r := e.RefreshPoolShared(ccCtx(t)); r.Kind != "refused" { // la vérification se fait sans projet (P1)
			t.Fatalf("refus du volume non partagé attendu sans projet : %+v", r)
		}
		for _, has := range []bool{false, true} {
			if err := e.ReconcileCompanion(ccCtx(t), has, false, false); err == nil || !strings.Contains(err.Error(), "non partagé") {
				t.Errorf("hasProjects=%v : ErrCompanionRefused attendu, vu %v", has, err)
			}
		}
		for _, l := range ccRuns(t, d) {
			if !strings.Contains(l, "--rm") { // seuls les conteneurs éphémères du repère
				t.Errorf("aucun compagnon pour un pool refusé : %s", l)
			}
		}
	})
}

// Mise à jour 8.1.x → 8.2.0 : un compagnon existant (empreinte 8.1.x, backend sans placement) n'est PAS recréé, avec ou sans projet.
func TestCompanion405MiseAJourAucuneRecreation(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	ccPut(t, d, ccHost(e), CompanionObjName(ccUID, e.B.Name), "running",
		"cl.companion=files,cl.user="+ccUID+",cl.backend="+e.B.Name+",cl.companion.def="+def81x(e, e.companionImage()))
	for _, has := range []bool{true, false} {
		if err := e.ReconcileCompanion(ccCtx(t), has, false, false); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(ccRuns(t, d)) + len(ccVerb(t, d, "rm")) + len(ccVerb(t, d, "stop")); n != 0 {
		t.Errorf("l'empreinte 8.1.x est conforme : aucune création, suppression ni arrêt (vu %d appel(s) : %v)", n, ccCalls(t, d, ""))
	}
}

// ── modification du placement : recréation ; autre modification : aucune ───

func TestCompanion405PlacementModifieRecreeLeCompagnon(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	if err := e.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
		t.Fatal(err)
	}
	p := withPod405(e, map[string]any{"nodeSelector": map[string]any{"disk": "ssd"}})
	if err := p.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
		t.Fatal(err)
	}
	if n := len(ccRuns(t, d)); n != 2 {
		t.Errorf("le placement est entré dans la définition : recréation (2 créations au total), vu %d", n)
	}
	if n := len(ccVerb(t, d, "rm")); n != 1 {
		t.Errorf("l'ancien compagnon est supprimé avant la création : %d suppression(s)", n)
	}
	// même configuration : plus rien
	if err := p.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
		t.Fatal(err)
	}
	if n := len(ccRuns(t, d)); n != 2 {
		t.Errorf("définition inchangée : pas de nouvelle création (%d)", n)
	}
}

func TestCompanion405ChangementSansEffetNeRecreePas(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	if err := e.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
		t.Fatal(err)
	}
	for name, mod := range map[string]func(b *BackendConf){
		"spread": func(b *BackendConf) { v := false; b.Spread = &v },
		"shared": func(b *BackendConf) { b.Shared = []string{"/x"} },
		"resources": func(b *BackendConf) {
			b.Pod = map[string]any{"resources": map[string]any{"limits": map[string]any{"cpu": "2"}}}
		},
	} {
		b := e.B
		mod(&b)
		if err := (Engine{b}).ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
			t.Fatalf("%s : %v", name, err)
		}
	}
	if n := len(ccRuns(t, d)); n != 1 {
		t.Errorf("spread, shared et ressources hors placement ne recréent pas : %d création(s) au total, 1 attendue", n)
	}
	if n := len(ccVerb(t, d, "rm")); n != 0 {
		t.Errorf("aucune suppression : %d", n)
	}
}

// ── remise à zéro de l'attente après modification ─────────────────────────

func TestCompanion405ModificationRemetLAttenteAZero(t *testing.T) {
	e := ccEngine(t)
	if err := e.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
		t.Fatal(err)
	}
	c := e.supervisor()
	c.mu.Lock()
	c.retryStep, c.nextRetry = 4, time.Now().Add(time.Hour) // attente croissante en cours
	c.mu.Unlock()
	p := withPod405(e, map[string]any{"nodeSelector": map[string]any{"disk": "ssd"}})
	if err := p.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	step, next := c.retryStep, c.nextRetry
	c.mu.Unlock()
	if step != 0 || !next.IsZero() {
		t.Errorf("une modification du backend remet l'attente à zéro (nouvel essai immédiat) : retryStep=%d nextRetry=%v", step, next)
	}
}

// Compagnon en erreur (backend injoignable) puis correction : la passe suivante recrée sans attendre ni « Recréer ».
func TestCompanion405ErreurPuisCorrectionReessayeImmediatement(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	if err := os.WriteFile(filepath.Join(d, "down"), []byte(ccHost(e)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.ReconcileCompanion(ccCtx(t), false, false, false); err == nil {
		t.Fatal("backend injoignable : erreur attendue (l'état error est visible, l'ajout n'est jamais bloqué)")
	}
	if st := e.CompanionStatus(); st.Kind != "error" || st.ErrKind != "unreachable" {
		t.Fatalf("état error/unreachable attendu : %+v", st)
	}
	if err := os.Remove(filepath.Join(d, "down")); err != nil { // la cause est corrigée
		t.Fatal(err)
	}
	if err := e.ReconcileCompanion(ccCtx(t), false, false, false); err != nil {
		t.Fatalf("après correction, la passe suivante recrée sans attendre : %v", err)
	}
	if st := e.CompanionStatus(); st.Kind != "running" && st.Kind != "starting" {
		t.Errorf("compagnon à jour attendu après correction : %+v", st)
	}
}

// ── audit : cause, sans secret ─────────────────────────────────────────────

type auditEv405 struct {
	event, backend string
	fields         map[string]string
}

func captureAudit405(t *testing.T) func() []auditEv405 {
	t.Helper()
	var mu sync.Mutex
	var evs []auditEv405
	old := CompanionAuditHook
	CompanionAuditHook = func(uid, event, backend string, fields map[string]string) {
		mu.Lock()
		defer mu.Unlock()
		cp := map[string]string{}
		for k, v := range fields {
			cp[k] = v
		}
		evs = append(evs, auditEv405{event, backend, cp})
	}
	t.Cleanup(func() { CompanionAuditHook = old })
	return func() []auditEv405 { mu.Lock(); defer mu.Unlock(); return append([]auditEv405(nil), evs...) }
}

func TestCompanion405AuditCauseSansSecret(t *testing.T) {
	events := captureAudit405(t)
	e := ccEngine(t)
	if err := e.ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
		t.Fatal(err)
	}
	// modification du placement : recréation automatique, cause nommée
	if err := withPod405(e, map[string]any{"nodeSelector": map[string]any{"disk": "ssd"}}).ReconcileCompanion(ccCtx(t), true, false, false); err != nil {
		t.Fatal(err)
	}
	var rec []auditEv405
	for _, ev := range events() {
		if ev.event == "backend.companion.recreate" {
			rec = append(rec, ev)
		}
	}
	if len(rec) == 0 {
		t.Fatal("la recréation automatique est auditée (backend.companion.recreate)")
	}
	for _, ev := range rec {
		switch ev.fields["cause"] {
		case "config", "site", "obsolete":
		default:
			t.Errorf("cause ∈ {config, site, obsolete} attendue : %v", ev.fields)
		}
		for k, v := range ev.fields {
			low := strings.ToLower(k + "=" + v)
			for _, bad := range []string{"password", "token", "secret", "begin ", "kubeconfig", "vault"} {
				if strings.Contains(low, bad) {
					t.Errorf("audit sans secret : champ %q contient %q", k+"="+v, bad)
				}
			}
		}
	}
	if got := rec[len(rec)-1].fields["cause"]; got != "config" && got != "obsolete" {
		t.Errorf("modification de définition sur le même site : cause config ou obsolete, vu %q", got)
	}
}

// ── une passe à la fois sur un même compagnon (-race) ─────────────────────

// Plusieurs réconciliations simultanées (minute + déclenchées) : jamais deux créations, jamais d'accès concurrent à l'état.
func TestCompanion405ReconciliationsConcurrentesUneSeuleCreation(t *testing.T) {
	e := ccEngine(t)
	d := os.Getenv("FAKE_CC")
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(has bool) {
			defer wg.Done()
			if err := e.ReconcileCompanion(ccCtx(t), has, false, false); err != nil {
				errs <- fmt.Errorf("%v", err)
			}
		}(i%2 == 0)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("passe concurrente : %v", err)
	}
	if n := len(ccRuns(t, d)); n != 1 {
		t.Errorf("une seule création malgré 8 passes simultanées : %d", n)
	}
}

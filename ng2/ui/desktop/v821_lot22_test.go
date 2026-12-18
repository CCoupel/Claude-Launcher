package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// v8.2.1 LOT-2.2 (#419) — parité de la carte utilisateur et changement d'image. Noms attendus : _work/handoff/test-writer-lot2-2-api.md

func fixture419(t *testing.T, dir string) {
	t.Helper()
	w := func(rel, body string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w(".claude/project-config.json", `{"agents":{"registry":[{"name":"dev-backend","tag":"v5.24.1"},{"name":"qa","tag":"v5.24.1"}]}}`)
	w(".claude/agents/dev-backend.template.md", "---\nmodel: opus\n---\n")
	w(".claude/agents/qa.template.md", "---\nmodel: sonnet\n---\n")
	w(".claude/.template-source.json", `{"tag":"v5.24.1"}`)
}

func card419(t *testing.T, u *ut4) map[string]any {
	t.Helper()
	r := u.do(t, "alice", "cardsFor", map[string]any{"path": p4})
	if c, ok := r["cards"].(map[string]any); ok {
		return c
	}
	return r
}

func teamNames419(c map[string]any) []string {
	var out []string
	rows, _ := c["team"].([]any)
	for _, r := range rows {
		if m, ok := r.(map[string]any); ok {
			out = append(out, fmt.Sprint(m["name"]))
		}
	}
	return out
}

func tpl419(c map[string]any) string {
	h, _ := c["teamHead"].(map[string]any)
	s, _ := h["tpl"].(string)
	return s
}

// #419 : projet en marche NON OUVERT — tous les agents du registre et la version du template sont affichés (comme sur un projet ouvert).
func TestV821CarteNonOuvertRegistreEtVersion419(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	fixture419(t, u.files)
	openReady328(t, u)
	u.do(t, "alice", "detach", map[string]any{"path": p4}) // le conteneur continue, plus d'onglet
	c := card419(t, u)
	names := strings.Join(teamNames419(c), ",")
	if !strings.Contains(names, "dev-backend") || !strings.Contains(names, "qa") {
		t.Errorf("agents du registre absents de la carte d'un projet en marche non ouvert : %q (carte %v)", names, c)
	}
	if tpl419(c) != "v5.24.1" {
		t.Errorf("version du template : %q (v5.24.1 attendu)", tpl419(c))
	}
}

// #419 : projet OUVERT — mêmes lignes d'agents et même version que le projet non ouvert (une seule fusion).
func TestV821CarteOuvertMemesLignesQueNonOuvert419(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	fixture419(t, u.files)
	openReady328(t, u)
	open := card419(t, u)
	u.do(t, "alice", "detach", map[string]any{"path": p4})
	closed := card419(t, u)
	if a, b := strings.Join(teamNames419(open), ","), strings.Join(teamNames419(closed), ","); a != b || !strings.Contains(a, "dev-backend") {
		t.Errorf("lignes : ouvert %q, non ouvert %q", a, b)
	}
	if tpl419(open) != tpl419(closed) || tpl419(open) == "" {
		t.Errorf("version : ouvert %q, non ouvert %q", tpl419(open), tpl419(closed))
	}
}

// ── T11/T12 : image ─────────────────────────────────────────────────────────────────

func allowImages419(t *testing.T, imgs ...string) {
	t.Helper()
	sp, err := core.NewIdentity("github-1111")
	if err != nil {
		t.Fatal(err)
	}
	p := sp.BackendsPath()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Skipf("backends.yaml de l'utilisateur introuvable : %v", err)
	}
	extra := "\nimages:\n"
	for _, im := range imgs {
		extra += "  - " + im + "\n"
	}
	if err := os.WriteFile(p, append(b, []byte(extra)...), 0o600); err != nil {
		t.Fatal(err)
	}
}

func envImage419(t *testing.T, u *ut4) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(u.files, "env.json"))
	if err != nil {
		return ""
	}
	var m struct{ Image string }
	_ = json.Unmarshal(b, &m)
	return m.Image
}

const (
	imgOld419 = "docker.io/library/debian:12"
	imgNew419 = "docker.io/library/ubuntu:24.04"
)

// #419 : session vivante + nouvelle image autorisée → AUCUNE écriture avant confirmation ; réponse recreate{token} ; au rappel confirmé : écrit puis recréé.
func TestV821ImageSessionVivanteDemandeConfirmation419(t *testing.T) {
	u := ut4Start(t)
	allowImages419(t, imgOld419, imgNew419)
	u.create(t)
	openReady328(t, u)
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "image": imgNew419})
	rc, _ := r["recreate"].(map[string]any)
	if rc == nil || rc["token"] == nil || rc["token"] == "" {
		t.Fatalf("réponse sans recreate{token} : %v", r)
	}
	if got := envImage419(t, u); got == imgNew419 {
		t.Fatalf("image écrite avant la confirmation : %q", got)
	}
	r = u.do(t, "alice", "projectApply", map[string]any{"path": p4, "image": imgNew419, "confirm": rc["token"]})
	if r["ok"] != true || r["applied"] != "recreated" {
		t.Fatalf("confirmation : %v", r)
	}
	if got := envImage419(t, u); got != imgNew419 {
		t.Errorf("env.json après confirmation : %q", got)
	}
	if !strings.Contains(u.calls(), "create") || !strings.Contains(u.calls(), "--label=cl.image="+imgNew419) {
		t.Errorf("conteneur non recréé avec la nouvelle image :\n%s", u.calls())
	}
}

// #419 : image hors liste autorisée → refus AVANT toute écriture, aucune recréation.
func TestV821ImageHorsListeRefuseSansEcriture419(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	openReady328(t, u)
	before := envImage419(t, u)
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "image": "docker.io/library/inconnue:1"})
	if r["ok"] == true || r["recreate"] != nil {
		t.Fatalf("image non autorisée acceptée : %v", r)
	}
	if got := envImage419(t, u); got != before {
		t.Errorf("env.json modifié par un refus : %q -> %q", before, got)
	}
}

// #419 : hors Réglages image (couleur), aucune recréation ni demande de confirmation.
func TestV821HorsImageAucuneRecreation419(t *testing.T) {
	u := ut4Start(t)
	u.create(t)
	openReady328(t, u)
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "color": "17"})
	if r["recreate"] != nil {
		t.Fatalf("recréation demandée pour un réglage sans image : %v", r)
	}
}

// #419 : ancien env.json NON approuvé → la nouvelle image est écrite sans sceau, sans refus (P2).
func TestV821ImageEnvNonApprouveEcritSansSceau419(t *testing.T) {
	u := ut4Start(t)
	allowImages419(t, imgOld419, imgNew419)
	u.create(t)
	if err := os.WriteFile(filepath.Join(u.files, "env.json"), []byte(`{"image":"`+imgOld419+`"}`), 0o644); err != nil { // posé à la main : jamais approuvé
		t.Fatal(err)
	}
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "image": imgNew419}) // projet fermé : pas de session à perdre
	if rc, _ := r["recreate"].(map[string]any); rc != nil && r["ok"] != true {
		r = u.do(t, "alice", "projectApply", map[string]any{"path": p4, "image": imgNew419, "confirm": rc["token"]})
	}
	if r["ok"] != true {
		t.Fatalf("refus pour un env non approuvé (pas de refus attendu) : %v", r)
	}
	if got := envImage419(t, u); got != imgNew419 {
		t.Errorf("image non écrite : %q", got)
	}
	if env, _ := r["env"].(map[string]any); r["sealed"] == true || (env != nil && env["sealed"] == true) {
		t.Errorf("sceau posé sur un contenu jamais approuvé : %v", r)
	}
}

// #419 — RETOUR ARRIÈRE docker : le tirage de la nouvelle image échoue à la création. Attendu : réponse « image-rolled-back », ancienne image dans env.json, sceau d'approbation conservé,
// UNE seule tentative de création, aucun autre effet (le contenu d'env.json hors image est inchangé).
func TestV821ImageRetourArriereDocker419(t *testing.T) {
	u := ut4Start(t)
	allowImages419(t, imgOld419, imgNew419)
	u.create(t)
	orig := `{"image": "` + imgOld419 + `", "packages": ["vim"]}` + "\n"
	if err := os.WriteFile(filepath.Join(u.files, "env.json"), []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	alice, ca := u.stream(t, "alice")
	defer ca()
	u.do(t, "alice", "open", map[string]any{"path": p4})
	evs := alice.wait("envTrust", 20*time.Second)
	if len(evs) == 0 {
		t.Fatalf("aucune question d'approbation :\n%s", u.calls())
	}
	data, _ := evs[0]["data"].(map[string]any)
	sha, _ := data["sha"].(string)
	if r := u.do(t, "alice", "envTrustAnswer", map[string]any{"path": p4, "choice": "accept", "sha": sha}); r["error"] != nil {
		t.Fatalf("accept : %v", r)
	}
	if s := u.waitTab(t, "alice", p4, "ready", 40*time.Second); s != "ready" {
		t.Fatalf("onglet %q", s)
	}
	if st := trustState328(u.do(t, "alice", "projectSettings", map[string]any{"path": p4})); st != "accepted" {
		t.Fatalf("approbation avant : %q", st)
	}
	if err := os.WriteFile(filepath.Join(u.files, "pullfail"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "image": imgNew419})
	rc, _ := r["recreate"].(map[string]any)
	if rc == nil {
		t.Fatalf("pas de demande de confirmation : %v", r)
	}
	before := strings.Count(u.calls(), "create ")
	r = u.do(t, "alice", "projectApply", map[string]any{"path": p4, "image": imgNew419, "confirm": rc["token"]})
	if r["ok"] == true || r["applied"] != "image-rolled-back" {
		t.Fatalf("réponse du retour arrière : %v", r)
	}
	if n := strings.Count(u.calls(), "create ") - before; n != 1 {
		t.Errorf("%d tentatives de création (1 attendue) :\n%s", n, u.calls())
	}
	if got := envImage419(t, u); got != imgOld419 {
		t.Errorf("env.json : image %q (ancienne attendue)", got)
	}
	var m struct {
		Image    string
		Packages []string
	}
	b, _ := os.ReadFile(filepath.Join(u.files, "env.json"))
	if json.Unmarshal(b, &m) != nil || len(m.Packages) != 1 || m.Packages[0] != "vim" {
		t.Errorf("env.json modifié hors image : %s", b)
	}
	if st := trustState328(u.do(t, "alice", "projectSettings", map[string]any{"path": p4})); st != "accepted" {
		t.Errorf("sceau non restauré : approbation %q", st)
	}
	if r["restoreFailed"] == true {
		t.Errorf("restauration signalée en échec : %v", r)
	}
}

// #419 — projet docker ARRÊTÉ : l'image est changée sans session ; le nouveau conteneur est re-arrêté. Si l'arrêt échoue, l'écart est dit (warn), jamais un projet « arrêté » silencieusement en marche.
func TestV821ImageProjetArreteStopEnEchec419(t *testing.T) {
	u := ut4Start(t)
	allowImages419(t, imgOld419, imgNew419)
	u.create(t)
	if err := os.WriteFile(filepath.Join(u.files, "env.json"), []byte(`{"image":"`+imgOld419+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	stopped328(t, u)
	if err := os.WriteFile(filepath.Join(u.files, "stopfail"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "image": imgNew419})
	if rc, _ := r["recreate"].(map[string]any); rc != nil {
		r = u.do(t, "alice", "projectApply", map[string]any{"path": p4, "image": imgNew419, "confirm": rc["token"]})
	}
	if r["ok"] != true || r["applied"] != "recreated" || r["warn"] == nil || r["warn"] == "" {
		t.Fatalf("image changée mais arrêt en échec : écart attendu : %v\n%s", r, u.calls())
	}
	if got := envImage419(t, u); got != imgNew419 {
		t.Errorf("env.json : %q", got)
	}
}

// #419 — projet fermé à l'évaluation, session ouverte avant l'écriture : aucune écriture, nouvelle demande de confirmation.
func TestV821ImageSessionOuverteEntreTemps419(t *testing.T) {
	u := ut4Start(t)
	allowImages419(t, imgOld419, imgNew419)
	u.create(t)
	if err := os.WriteFile(filepath.Join(u.files, "env.json"), []byte(`{"image":"`+imgOld419+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	stopped328(t, u)
	imageRecheckHook = func() { // le conteneur démarre (session) entre l'évaluation et l'écriture
		imageRecheckHook = nil
		if out, err := exec.Command("sed", "-i", "s/|exited|/|running|/", u.state).CombinedOutput(); err != nil {
			t.Errorf("sed : %v %s", err, out)
		}
	}
	defer func() { imageRecheckHook = nil }()
	r := u.do(t, "alice", "projectApply", map[string]any{"path": p4, "image": imgNew419})
	rc, _ := r["recreate"].(map[string]any)
	if rc == nil || rc["token"] == "" {
		t.Fatalf("nouvelle confirmation attendue : %v", r)
	}
	if got := envImage419(t, u); got != imgOld419 {
		t.Errorf("env.json écrit malgré la session ouverte : %q", got)
	}
}

func hookCase419(t *testing.T, hookErr error) (u *ut4, r map[string]any) {
	t.Helper()
	u = ut4Start(t)
	allowImages419(t, imgOld419, imgNew419)
	u.create(t)
	orig := `{"image": "` + imgOld419 + `", "packages": ["vim"]}` + "\n"
	if err := os.WriteFile(filepath.Join(u.files, "env.json"), []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	imageApplyHook = func(prepare func() error) error {
		if err := prepare(); err != nil { // l'écriture d'env.json a bien lieu avant l'échec de la recréation
			return err
		}
		return hookErr
	}
	t.Cleanup(func() { imageApplyHook = nil })
	r = u.do(t, "alice", "projectApply", map[string]any{"path": p4, "image": imgNew419}) // projet fermé : pas de jeton de confirmation
	if rc, _ := r["recreate"].(map[string]any); rc != nil {
		r = u.do(t, "alice", "projectApply", map[string]any{"path": p4, "image": imgNew419, "confirm": rc["token"]})
	}
	return u, r
}

// #419 — double échec (nouvelle image refusée ET ancienne non rétablie, k8s) : réponse « image-restore-failed », env.json restauré, message sans jeton.
func TestV821ImageRestoreFailedMapping419(t *testing.T) {
	u, r := hookCase419(t, fmt.Errorf("%w (ghp_CANARYTOKEN0123456789 re-patch refusé)", core.ErrImageNotRestored))
	if r["ok"] == true || r["applied"] != "image-restore-failed" || r["restoreFailed"] != true {
		t.Fatalf("réponse : %v", r)
	}
	msg, _ := r["msg"].(string)
	if msg == "" || strings.Contains(msg, "ghp_CANARYTOKEN") {
		t.Errorf("message vide ou portant un jeton : %q", msg)
	}
	if got := envImage419(t, u); got != imgOld419 {
		t.Errorf("env.json non restauré : image %q", got)
	}
	b, _ := os.ReadFile(filepath.Join(u.files, "env.json"))
	if !strings.Contains(string(b), "vim") {
		t.Errorf("env.json modifié hors image : %s", b)
	}
}

// #419 — retour arrière réussi : « image-rolled-back », sans restoreFailed, env.json restauré (inchangé par le nouveau mapping).
func TestV821ImageRolledBackMappingInchange419(t *testing.T) {
	u, r := hookCase419(t, fmt.Errorf("%w (tirage refusé)", core.ErrImageRolledBack))
	if r["ok"] == true || r["applied"] != "image-rolled-back" || r["restoreFailed"] == true {
		t.Fatalf("réponse : %v", r)
	}
	if got := envImage419(t, u); got != imgOld419 {
		t.Errorf("env.json non restauré : image %q", got)
	}
}

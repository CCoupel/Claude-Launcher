package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// v8.2.1 LOT-2.1 (#398) — instantané compagnon regroupé. API ATTENDUE (à ajuster ICI seulement, adaptateur snap821) : voir _work/handoff/test-writer-lot2-1-api.md
//
//	ProjectFiles.Snapshot(ctx, cat, proj) (ProjectSnapshot, error)
//	type ProjectSnapshot struct { Card UserCard; Teammates []Teammate; Config, TemplateSource, EnvJSON []byte }
//
// Un SEUL exec compagnon (ou lecture locale) rend project-config.json, les agents du registre, .template-source.json, env.json et la carte git ; mêmes gardes que CompanionReadFile.

type snap821 struct {
	Card                            UserCard
	Teammates                       []Teammate
	Config, TemplateSource, EnvJSON []byte
}

func snapOf821(ctx context.Context, pf ProjectFiles, cat, proj string) (snap821, error) {
	s, err := pf.Snapshot(ctx, cat, proj)
	return snap821{s.Card, s.Teammates, s.Config, s.TemplateSource, s.EnvJSON}, err
}

func fixture821(t *testing.T, dir string) {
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
	w(".claude/project-config.json", `{"agents":{"registry":[{"name":"dev-backend","tag":"v1"},{"name":"qa","tag":"v1"}]}}`)
	w(".claude/agents/dev-backend.template.md", "---\nmodel: opus\n---\n")
	w(".claude/agents/qa.template.md", "---\nmodel: sonnet\n---\n")
	w(".claude/.template-source.json", `{"version":"5.24.1"}`)
	w(".claude-launcher/env.json", `{"image":"img:821"}`)
}

// env821 : compagnon prêt (faux docker, sous-chemins) et dossier réel d'un projet de l'identité de test.
func env821(t *testing.T) (e Engine, d string, projDir func(cat, proj string) string) {
	t.Helper()
	f := cf13Start(t)
	return f.e, f.d, func(cat, proj string) string {
		p := filepath.Join(f.d, "space", ccUID, "PROJETS", cat, proj)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
}

func execCount821(t *testing.T, d string) int {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(d, "exec.log"))
	return strings.Count(string(b), "EXEC ")
}

func TestV821SnapshotUnSeulExec398(t *testing.T) {
	e, d, pd := env821(t)
	fixture821(t, pd("perso", "p"))
	pf := e.Files()
	if err := pf.Ready(ccCtx(t)); err != nil {
		t.Fatal(err)
	}
	before := execCount821(t, d)
	s, err := snapOf821(ccCtx(t), pf, "perso", "p")
	if err != nil {
		t.Fatal(err)
	}
	if n := execCount821(t, d) - before; n != 1 {
		t.Errorf("%d exec compagnon pour un instantané (1 attendu)", n)
	}
	names := map[string]bool{}
	for _, tm := range s.Teammates {
		names[tm.Name] = true
	}
	if !names["dev-backend"] || !names["qa"] {
		t.Errorf("agents du registre : %v", names)
	}
	if !strings.Contains(string(s.Config), "registry") || !strings.Contains(string(s.TemplateSource), "5.24.1") || !strings.Contains(string(s.EnvJSON), "img:821") {
		t.Errorf("fichiers : config=%q source=%q env=%q", s.Config, s.TemplateSource, s.EnvJSON)
	}
}

func TestV821SnapshotGardes398(t *testing.T) {
	e, d, pd := env821(t)
	dir := pd("perso", "g")
	fixture821(t, dir)
	pf := e.Files()
	// lien : jamais suivi
	outside := filepath.Join(t.TempDir(), "secret.json")
	if err := os.WriteFile(outside, []byte(`{"image":"CANARY-HORS-PROJET"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	env := filepath.Join(dir, ".claude-launcher", "env.json")
	_ = os.Remove(env)
	if err := os.Symlink(outside, env); err != nil {
		t.Fatal(err)
	}
	s, err := snapOf821(ccCtx(t), pf, "perso", "g")
	if err == nil && strings.Contains(string(s.EnvJSON), "CANARY-HORS-PROJET") {
		t.Fatal("env.json lien suivi hors du projet")
	}
	// taille : au-delà de 64 Kio, refusé ou omis, jamais tronqué en silence
	_ = os.Remove(env)
	if err := os.WriteFile(env, []byte(`{"image":"`+strings.Repeat("a", 70<<10)+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s, err = snapOf821(ccCtx(t), pf, "perso", "g"); err == nil && len(s.EnvJSON) > 64<<10 {
		t.Errorf("env.json de %d octets renvoyé", len(s.EnvJSON))
	}
	// segments invalides : refus avant tout exec
	before := execCount821(t, d)
	for _, c := range [][2]string{{"..", "p"}, {"perso", "a/b"}, {"", "p"}, {"perso", ".."}} {
		if _, err := snapOf821(ccCtx(t), pf, c[0], c[1]); err == nil {
			t.Errorf("%q/%q accepté", c[0], c[1])
		}
	}
	if execCount821(t, d) != before {
		t.Error("un exec a été lancé pour un chemin invalide")
	}
	// sortie corrompue du compagnon : erreur (jamais un instantané inventé)
	if err := os.WriteFile(filepath.Join(d, "exec-exit"), []byte("0:%%garbage%%"), 0o644); err != nil {
		t.Fatal(err)
	}
	if s, err = snapOf821(ccCtx(t), pf, "perso", "g"); err == nil && (len(s.Teammates) > 0 || len(s.Config) > 0) {
		t.Errorf("sortie corrompue acceptée : %+v", s)
	}
}

// Le contrôle de configuration git exécutable de userCardScript reste respecté par l'instantané.
func TestV821SnapshotGitHostile398(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	e, _, pd := env821(t)
	dir := pd("perso", "h")
	fixture821(t, dir)
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git init : %v %s", err, out)
	}
	pwn := filepath.Join(t.TempDir(), "PWN")
	f, err := os.OpenFile(filepath.Join(dir, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("[core]\n\tfsmonitor = touch " + pwn + "\n")
	f.Close()
	s, err := snapOf821(ccCtx(t), e.Files(), "perso", "h")
	if _, serr := os.Stat(pwn); serr == nil {
		t.Fatal("configuration git exécutable : commande lancée")
	}
	if err == nil && s.Card.Branch != "" {
		t.Errorf("git exécuté malgré une config piégée : branche %q", s.Card.Branch)
	}
}

// Équivalent local (backend host / mode poste) : mêmes données, aucun exec.
func TestV821SnapshotLocal398(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "PROJETS", "perso", "l")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	fixture821(t, dir)
	s, err := snapOf821(context.Background(), NewLocalFiles(root), "perso", "l")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Teammates) < 2 || !strings.Contains(string(s.EnvJSON), "img:821") || !strings.Contains(string(s.TemplateSource), "5.24.1") {
		t.Errorf("instantané local : %+v", s)
	}
}

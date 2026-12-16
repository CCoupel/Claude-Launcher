package core

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// GATE LOT-4 (#338, #340) — moteur : migration de l'env.yaml de la racine, démarrage « fichiers seulement » (docker/podman), ouverture d'un conteneur en
// mode fichiers (démarrage complet SANS question). Faux docker fidèle au chemin (fsDock338).

func (f fsDock338) events() string {
	b, _ := os.ReadFile(filepath.Join(f.dir, "events.log"))
	return string(b)
}

func (f fsDock338) calls() string {
	b, _ := os.ReadFile(filepath.Join(f.dir, "calls.log"))
	return string(b)
}

// #338 : un env.yaml présent seulement à la racine est déplacé dans .claude-launcher/ (contenu inchangé, donc approbation valable), ligne signalée.
func TestMigrateRootEnvMoved338(t *testing.T) {
	f := newFsDock338(t)
	f.put(t, "env.yaml", "packages: [vim]\n")
	var out bytes.Buffer
	f.e.migrateUserEnv("cat", "p", &out)
	if b, ok := f.read(".claude-launcher/env.yaml"); !ok || b != "packages: [vim]\n" {
		t.Errorf(".claude-launcher/env.yaml = %q (présent %v)", b, ok)
	}
	if _, ok := f.read("env.yaml"); ok {
		t.Error("env.yaml toujours à la racine")
	}
	if !strings.Contains(out.String(), "déplacé") {
		t.Errorf("déplacement non signalé : %q", out.String())
	}
	// idempotent : rien à déplacer, rien à dire
	out.Reset()
	f.e.migrateUserEnv("cat", "p", &out)
	if out.Len() != 0 {
		t.Errorf("second passage bavard : %q", out.String())
	}
}

// #338 : les deux existent → .claude-launcher/ fait foi, la racine est signalée et laissée intacte (aucun écrasement).
func TestMigrateBothExistDotDirWins338(t *testing.T) {
	f := newFsDock338(t)
	f.put(t, "env.yaml", "packages: [racine]\n")
	f.put(t, ".claude-launcher/env.yaml", "packages: [officiel]\n")
	var out bytes.Buffer
	f.e.migrateUserEnv("cat", "p", &out)
	if b, _ := f.read(".claude-launcher/env.yaml"); b != "packages: [officiel]\n" {
		t.Errorf("fichier officiel modifié : %q", b)
	}
	if b, _ := f.read("env.yaml"); b != "packages: [racine]\n" {
		t.Errorf("racine modifiée : %q", b)
	}
	if !strings.Contains(out.String(), "à la racine ignoré") || !strings.Contains(out.String(), ".claude-launcher/env.yaml fait foi") {
		t.Errorf("ligne « env.yaml à la racine ignoré : .claude-launcher/env.yaml fait foi » absente : %q", out.String())
	}
}

// #338 : env-template.yaml appartient au template : jamais déplacé.
func TestMigrateNeverMovesTemplate338(t *testing.T) {
	f := newFsDock338(t)
	f.put(t, "env-template.yaml", "setup: [x]\n")
	f.put(t, "env.yaml", "packages: [vim]\n")
	f.e.migrateUserEnv("cat", "p", io.Discard)
	if _, ok := f.read("env-template.yaml"); !ok {
		t.Error("env-template.yaml déplacé de la racine")
	}
	if _, ok := f.read(".claude-launcher/env-template.yaml"); ok {
		t.Error("env-template.yaml créé dans .claude-launcher/")
	}
}

// ── F6-F8, écriture après migration ──

// filesOpen340 : conteneur « fichiers seulement » (phase files) ; hsfail : le contrôle de session (has-session) échoue (125) au lieu de répondre « absente ».
func filesOpen340(t *testing.T, hsfail bool) upg327 {
	t.Helper()
	u := upgDocker(t, userBootVersion, false)
	b, err := os.ReadFile(filepath.Join(u.dir, "docker"))
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), "    case \"$*\" in\n      *\"head -c\"*)", "    case \"$*\" in\n      *\"/phase\"*) echo files ;;\n      *\"echo PRESENT\"*) [ -f \"$D/hsfail\" ] && exit 125; if [ -f \"$D/session\" ]; then echo PRESENT; else echo ABSENT; fi ;;\n      *\"head -c\"*)", 1)
	s = strings.Replace(s, `*has-session*) [ -f "$D/session" ] || exit 1 ;;`, `*has-session*) [ -f "$D/hsfail" ] && exit 125; [ -f "$D/session" ] || exit 1 ;;`, 1)
	if s == string(b) {
		t.Fatal("faux docker : branches introuvables")
	}
	_ = os.WriteFile(filepath.Join(u.dir, "docker"), []byte(s), 0o755)
	if hsfail {
		_ = os.WriteFile(filepath.Join(u.dir, "hsfail"), nil, 0o644)
	}
	return u
}

// #338 (revue) : écrire l'env.yaml migre d'abord celui de la racine ; la racine est ABSENTE après l'écriture, le contenu est dans .claude-launcher/.
func TestWriteUserEnvMigratesRootFirst338(t *testing.T) {
	f := newFsDock338(t)
	f.put(t, "env.yaml", "packages: [ancien]\n")
	if err := f.e.WriteUserEnv("cat", "p", []byte("packages: [neuf]\n")); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.read("env.yaml"); ok {
		t.Error("env.yaml toujours à la racine après l'écriture")
	}
	if b, _ := f.read(".claude-launcher/env.json"); !strings.Contains(b, `"neuf"`) { // #408 : JSON
		t.Errorf(".claude-launcher/env.json = %q", b)
	}
}

// ── #337 : WaitUserExec (le conteneur démarré est attendu avant de relire l'état) ──

// Un conteneur lent (les exec échouent d'abord) est attendu : succès dès qu'un exec aboutit.
func TestWaitUserExecWaitsForSlowContainer337(t *testing.T) {
	f := newFsDock338(t)
	b, _ := os.ReadFile(filepath.Join(f.dir, "docker"))
	s := strings.Replace(string(b), "      *) exit 0 ;;", "      true) [ -f \"$D/execok\" ] || exit 1 ;;\n      *) exit 0 ;;", 1)
	if s == string(b) {
		t.Fatal("faux docker : branche exec introuvable")
	}
	_ = os.WriteFile(filepath.Join(f.dir, "docker"), []byte(s), 0o755)
	old := userExecReadyWait
	userExecReadyWait = 10 * time.Second
	t.Cleanup(func() { userExecReadyWait = old })
	go func() {
		time.Sleep(1500 * time.Millisecond)
		_ = os.WriteFile(filepath.Join(f.dir, "execok"), nil, 0o644)
	}()
	start := time.Now()
	if err := f.e.WaitUserExec("cat", "p"); err != nil {
		t.Fatalf("WaitUserExec : %v", err)
	}
	if d := time.Since(start); d < time.Second {
		t.Errorf("rendu après %s : le conteneur lent n'a pas été attendu", d)
	}
}

// Délai dépassé : erreur nommée (le conteneur ne répond pas), sans le texte du moteur.
func TestWaitUserExecTimeoutNamedError337(t *testing.T) {
	f := newFsDock338(t)
	b, _ := os.ReadFile(filepath.Join(f.dir, "docker"))
	s := strings.Replace(string(b), "      *) exit 0 ;;", "      true) echo CANARY-ENGINE >&2; exit 1 ;;\n      *) exit 0 ;;", 1)
	_ = os.WriteFile(filepath.Join(f.dir, "docker"), []byte(s), 0o755)
	old := userExecReadyWait
	userExecReadyWait = 1500 * time.Millisecond
	t.Cleanup(func() { userExecReadyWait = old })
	start := time.Now()
	err := f.e.WaitUserExec("cat", "p")
	if err == nil || !strings.Contains(err.Error(), "ne répond pas") || strings.Contains(err.Error(), "CANARY") {
		t.Errorf("erreur nommée sans texte du moteur attendue : %v", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("délai non tenu : %s", d)
	}
}

// F8 : l'échec du `start` du moteur ne rend jamais son texte.
func TestStartRawFailureFixedMessage340F8(t *testing.T) {
	f := newFsDock338(t)
	b, _ := os.ReadFile(filepath.Join(f.dir, "docker"))
	s := strings.Replace(string(b), `  start) echo start >> "$D/events.log" ;;`, `  start) echo "CANARY-START-TEXT tcp://10.9.9.9:2376" >&2; exit 1 ;;`, 1)
	if s == string(b) {
		t.Fatal("faux docker : branche start introuvable")
	}
	_ = os.WriteFile(filepath.Join(f.dir, "docker"), []byte(s), 0o755)
	err := f.e.StartUserProject("cat", "p")
	if err == nil {
		t.Fatal("échec du start sans erreur")
	}
	if strings.Contains(err.Error(), "CANARY") || strings.Contains(err.Error(), "10.9.9.9") {
		t.Errorf("texte du moteur dans le message : %v", err)
	}
}

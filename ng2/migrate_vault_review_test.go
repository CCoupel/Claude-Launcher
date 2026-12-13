package main

import (
	"bytes"
	"claude-launcher-ng2/core"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// #279 revue LOT-3 : marqueur « coffre chiffré » posé/retiré par la migration ; --decrypt refusé tant qu'une preuve de vie récente existe.
func TestMigrateVaultMarkerLifecycle(t *testing.T) {
	m := newMV(t)
	marker := filepath.Join(m.vault("github-1"), ".encrypted")
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("marqueur présent avant tout chiffrement")
	}
	if code, _, e := run(t, "vault", "--encrypt"); code != 0 {
		t.Fatal(code, e)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Errorf("marqueur absent après chiffrement complet : %v", err)
	}
	if code, _, e := run(t, "vault", "--decrypt"); code != 0 {
		t.Fatal(code, e)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("marqueur resté après --decrypt")
	}
}

func TestMigrateVaultDecryptRefusedWhileAlive(t *testing.T) {
	m := newMV(t)
	if code, _, e := run(t, "vault", "--encrypt"); code != 0 {
		t.Fatal(code, e)
	}
	enc := m.snapshot("github-1")
	alive := filepath.Join(m.config, "instance.alive")
	if err := os.WriteFile(alive, []byte("hub 2026-12-13T00:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errw := run(t, "vault", "--decrypt")
	if code != 2 || errw == "" {
		t.Errorf("launcher vivant : code %d stderr %q (2 attendu)", code, errw)
	}
	for rel, b := range enc {
		if !bytes.Equal(b, m.get("github-1", rel)) {
			t.Errorf("%s modifié malgré le refus", rel)
		}
	}
	old := time.Now().Add(-10 * time.Minute) // preuve périmée : le launcher est parti
	if err := os.Chtimes(alive, old, old); err != nil {
		t.Fatal(err)
	}
	if code, _, e := run(t, "vault", "--decrypt"); code != 0 {
		t.Errorf("preuve périmée : code %d %q", code, e)
	}
}

// Réparation (test-writer, #279) : coffre marqué .encrypted + un fichier de la liste fermée remis en CLAIR (ex. réécrit par une 8.0.0) → lecture refusée
// (erreur nommée, le clair n'est jamais rendu), puis `migrate vault --encrypt` le rechiffre SANS perdre le jeton, et la lecture redevient possible.
func TestMigrateVault279RepairPlaintextInMarkedVault(t *testing.T) {
	m := newMV(t)
	id, err := core.NewIdentity("github-1")
	if err != nil {
		t.Fatal(err)
	}
	if code, _, e := run(t, "vault", "--encrypt"); code != 0 {
		t.Fatal(code, e)
	}
	if _, err := os.Stat(filepath.Join(m.vault("github-1"), ".encrypted")); err != nil {
		t.Fatalf("marqueur absent : %v", err)
	}
	want := strings.TrimSpace(mvClosed["_claude/token"])
	// 1. clair injecté DIFFÉRENT : refusé, jamais utilisé, jamais cité
	const injected = "sk-ant-oat01-INJECTEDPLAINTEXT-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	m.put("github-1", "_claude/token", injected+"\n")
	got, err := id.ReadClaudeToken()
	if err == nil || got != "" || !strings.Contains(err.Error(), "en clair dans un coffre chiffré") {
		t.Fatalf("clair injecté : %q %v (refus nommé attendu)", got, err)
	}
	if strings.Contains(err.Error(), "INJECTED") {
		t.Error("le message d'erreur cite le clair injecté")
	}
	// 2. le jeton d'origine remis en clair (cas réel d'une réécriture) : refusé aussi, puis réparé par --encrypt
	m.put("github-1", "_claude/token", mvClosed["_claude/token"])
	if got, err := id.ReadClaudeToken(); err == nil || got != "" {
		t.Fatalf("clair dans un coffre marqué : %q %v", got, err)
	}
	if code, out, e := run(t, "vault", "--encrypt"); code != 0 {
		t.Fatalf("--encrypt de réparation : code %d %q %q", code, out, e)
	}
	if b := m.get("github-1", "_claude/token"); !bytes.HasPrefix(b, []byte("CLV1")) || bytes.Contains(b, []byte("CANARYMIG")) {
		t.Errorf("fichier non rechiffré : début %q", b[:min(8, len(b))])
	}
	if got, err := id.ReadClaudeToken(); err != nil || got != want {
		t.Errorf("après réparation : %q %v (jeton d'origine attendu)", got, err)
	}
	if _, err := os.Stat(filepath.Join(m.vault("github-1"), ".encrypted")); err != nil {
		t.Errorf("marqueur perdu après réparation : %v", err)
	}
}

// Clair remis dans un coffre déjà chiffré : --encrypt explicite le chiffre MAIS avertit (stderr) ; la migration du démarrage, elle, le refuse.
func TestMigrateVaultEncryptWarnsOnPlainInMarkedVault(t *testing.T) {
	m := newMV(t)
	if code, _, e := run(t, "vault", "--encrypt"); code != 0 {
		t.Fatal(code, e)
	}
	m.put("github-1", "_github/token", mvClosed["_github/token"])
	code, _, errw := run(t, "vault", "--encrypt")
	if code != 0 || !strings.Contains(errw, "avertissement") || strings.Contains(errw, "CANARY") {
		t.Errorf("code %d stderr %q (avertissement sans valeur attendu)", code, errw)
	}
	m.assertEncrypted("github-1")
}

// Ancien chemin v7 admins/<compte>/vault : jamais chiffré en place, mais `migrate --check` le relève (plus de faux « 0 en clair ») et --encrypt avertit.
func TestMigrateVaultCheckReportsLegacyAdminsClear(t *testing.T) {
	m := newMV(t)
	p := filepath.Join(m.config, "admins", "local-admin", "vault", "_claude", "token")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("sk-ant-oat01-CANARYLEGACY-aaaaaaaaaaaaaaaaaaaaaaaa\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, _ := run(t, "--check", "--json", "--root", migRoot(t), "--config", m.config)
	if code == 0 || !strings.Contains(out, "local-admin/_claude/token") || strings.Contains(out, "CANARYLEGACY") {
		t.Errorf("code %d : l'ancien chemin en clair n'est pas relevé (ou la valeur fuit) : %.300s", code, out)
	}
	_, _, errw := run(t, "vault", "--encrypt")
	if !strings.Contains(errw, "ancien chemin admins/") || strings.Contains(errw, "CANARYLEGACY") {
		t.Errorf("--encrypt sans avertissement : %q", errw)
	}
	if b, _ := os.ReadFile(p); !strings.HasPrefix(string(b), "sk-ant") {
		t.Error("fichier de l'ancien chemin modifié")
	}
}

// Ancien chemin v7 (test-writer, #279) : un jeton en clair sous <config>/admins/<x>/vault n'est PAS chiffré par `migrate vault --encrypt` (la clé dépend
// de l'identité : un fichier déplacé ensuite vers users/<id> serait illisible) ; il reste intact, la commande l'avertit sur stderr sans valeur, et le
// reste du coffre users/ est chiffré normalement (code 0).
func TestMigrateVault279LegacyAdminsPathUntouchedAndWarned(t *testing.T) {
	m := newMV(t)
	legacy := filepath.Join(m.config, "admins", "local-admin", "vault", "_claude", "token")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	const v7 = "sk-ant-oat01-LEGACYV7-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n"
	if err := os.WriteFile(legacy, []byte(v7), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errw := run(t, "vault", "--encrypt")
	if code != 0 {
		t.Fatalf("code %d %q %q", code, out, errw)
	}
	if b, _ := os.ReadFile(legacy); string(b) != v7 {
		t.Error("le fichier de l'ancien chemin admins/ a été modifié")
	}
	if !strings.Contains(errw, "admins/") || !strings.Contains(errw, "en clair") {
		t.Errorf("pas d'avertissement sur l'ancien chemin : stderr %q", errw)
	}
	if strings.Contains(out+errw, "LEGACYV7") {
		t.Error("la valeur du jeton apparaît dans la sortie")
	}
	m.assertEncrypted("github-1")
}

// Clé INTROUVABLE (≠ changée) sur un coffre chiffré : message nommé « clé du coffre introuvable » sans chemin ; clé changée : « illisible » inchangé.
func TestMigrateVaultMissingKeyMessageNamed(t *testing.T) {
	m := newMV(t)
	if code, _, e := run(t, "vault", "--encrypt"); code != 0 {
		t.Fatal(code, e)
	}
	enc := m.snapshot("github-1")
	absent := filepath.Join(t.TempDir(), "cle-absente-secrete")
	t.Setenv("CL_VAULT_KEY_FILE", absent)
	for _, op := range []string{"--encrypt", "--decrypt"} {
		code, _, errw := run(t, "vault", op)
		if code == 0 || !strings.Contains(errw, "clé du coffre introuvable") || strings.Contains(errw, "cle-absente-secrete") {
			t.Errorf("%s : code %d stderr %q", op, code, errw)
		}
	}
	m.mustEqual("clé absente", enc, m.snapshot("github-1"))
	if _, err := os.Stat(absent); err == nil {
		t.Error("clé créée")
	}
	t.Setenv("CL_VAULT_KEY_FILE", m.keyf) // clé changée (présente, autre contenu) : message « illisible »
	m.setKey(mvKey2)
	if code, _, errw := run(t, "vault", "--decrypt"); code == 0 || !strings.Contains(errw, "illisible") || strings.Contains(errw, "introuvable") {
		t.Errorf("clé changée : code %d stderr %q", code, errw)
	}
}

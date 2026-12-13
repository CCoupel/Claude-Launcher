package main

import (
	"bytes"
	"claude-launcher-ng2/core"
	"claude-launcher-ng2/platform"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #279 (v8.1.0, test-writer) — `claude-launcher-ng2 migrate vault --encrypt | --decrypt [--identity <id>]` et `migrate --check` (contracts/launcher-env.md
// « Sous-commande migrate vault », user-backends.md §7 « Migration », « Retour arrière »). Arbres factices (t.TempDir). Écrits avant le code.

const (
	mvKey1 = "Aa0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUV"
	mvKey2 = "Zz9876543210ZYXWVUTSRQPONMLKJIHGFEDCBAzyxwvutsrqponmlkjihgfedcba"
)

// liste fermée (user-backends.md §7) puis fichiers qui doivent rester en clair
var mvClosed = map[string]string{
	"_claude/token":                   "sk-ant-oat01-CANARYMIG-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n",
	"_claude/meta.json":               `{"since":"2026-12-01T00:00:00Z","sha256":"abc"}` + "\n",
	"_claude/projects/pid1/token":     "sk-ant-oat01-CANARYMIGPROJ-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n",
	"_claude/projects/pid1/meta.json": `{"since":"2026-12-02T00:00:00Z"}` + "\n",
	"_github/token":                   "ghp_CANARYMIGGITHUB000000000000000000000\n",
	"_github/meta.json":               `{"login":"alice"}` + "\n",
	"approval.key":                    "CANARYAPPROVALKEY0123456789abcdef\n",
}
var mvPlain = map[string]string{
	"be/kubeconfig": "apiVersion: v1\nkind: Config\n# CANARYKUBE\n",
	"be/ca.pem":     "-----BEGIN CERTIFICATE-----\nCANARYCA\n-----END CERTIFICATE-----\n",
	"be/cert.pem":   "-----BEGIN CERTIFICATE-----\nCANARYCERT\n-----END CERTIFICATE-----\n",
	"be/key.pem":    "-----BEGIN PRIVATE KEY-----\nCANARYKEY\n-----END PRIVATE KEY-----\n",
	"notes.txt":     "autre fichier du coffre\n",
}

type mv struct {
	t      *testing.T
	config string
	keyf   string
}

func newMV(t *testing.T, ids ...string) *mv {
	t.Helper()
	if len(ids) == 0 {
		ids = []string{"github-1"}
	}
	m := &mv{t: t, config: migRoot(t), keyf: filepath.Join(migRoot(t), "vault-key")}
	if err := os.WriteFile(m.keyf, []byte(mvKey1+"\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CL_CONFIG_DIR", m.config)
	t.Setenv("CL_VAULT_KEY_FILE", m.keyf)
	t.Setenv("CL_ROOT_BASE", "")
	for _, id := range ids {
		for rel, c := range mvClosed {
			m.put(id, rel, c)
		}
		for rel, c := range mvPlain {
			m.put(id, rel, c)
		}
	}
	return m
}

func (m *mv) vault(id string) string { return filepath.Join(m.config, "users", id, "vault") }

func (m *mv) put(id, rel, content string) {
	m.t.Helper()
	p := filepath.Join(m.vault(id), filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		m.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		m.t.Fatal(err)
	}
}

func (m *mv) get(id, rel string) []byte {
	m.t.Helper()
	b, err := os.ReadFile(filepath.Join(m.vault(id), filepath.FromSlash(rel)))
	if err != nil {
		m.t.Fatalf("%s/%s : %v", id, rel, err)
	}
	return b
}

func (m *mv) setKey(k string) {
	m.t.Helper()
	_ = os.Remove(m.keyf)
	if err := os.WriteFile(m.keyf, []byte(k+"\n"), 0o444); err != nil {
		m.t.Fatal(err)
	}
}

func (m *mv) snapshot(id string) map[string][]byte {
	m.t.Helper()
	out := map[string][]byte{}
	for rel := range mvClosed {
		out[rel] = m.get(id, rel)
	}
	for rel := range mvPlain {
		out[rel] = m.get(id, rel)
	}
	return out
}

func (m *mv) mustEqual(label string, a, b map[string][]byte) {
	m.t.Helper()
	for rel := range a {
		if !bytes.Equal(a[rel], b[rel]) {
			m.t.Errorf("%s : %s modifié", label, rel)
		}
	}
}

func (m *mv) assertEncrypted(id string) {
	m.t.Helper()
	for rel, clair := range mvClosed {
		b := m.get(id, rel)
		if !bytes.HasPrefix(b, []byte("CLV1")) {
			m.t.Errorf("%s/%s : pas chiffré (début %q)", id, rel, b[:min(8, len(b))])
		}
		if bytes.Contains(b, []byte("CANARY")) {
			m.t.Errorf("%s/%s : jeton en clair dans le chiffré", id, rel)
		}
		_ = clair
		if st, err := os.Stat(filepath.Join(m.vault(id), filepath.FromSlash(rel))); err != nil || st.Mode().Perm() != 0o600 {
			m.t.Errorf("%s/%s : droits %v (0600 attendu)", id, rel, st.Mode().Perm())
		}
	}
	for rel, clair := range mvPlain { // P6 : kubeconfig, TLS et le reste restent en clair, inchangés
		if got := string(m.get(id, rel)); got != clair {
			m.t.Errorf("%s/%s : modifié (%q), doit rester en clair", id, rel, got)
		}
	}
}

func (m *mv) assertPlain(id string) {
	m.t.Helper()
	for rel, clair := range mvClosed {
		if got := string(m.get(id, rel)); got != clair {
			m.t.Errorf("%s/%s : %q, clair d'origine attendu", id, rel, got)
		}
	}
}

// Chiffrement de la liste fermée seulement, droits 0600, aucun fichier hors liste touché.
func TestMigrateVault279EncryptClosedListOnly(t *testing.T) {
	m := newMV(t)
	code, out, errw := run(t, "vault", "--encrypt")
	if code != 0 {
		t.Fatalf("code %d, stdout %q stderr %q", code, out, errw)
	}
	m.assertEncrypted("github-1")
	for _, s := range []string{out, errw} {
		if strings.Contains(s, mvKey1) || strings.Contains(s, "CANARY") {
			t.Errorf("sortie de la commande : valeur secrète affichée : %q", s)
		}
	}
}

// Idempotent : un deuxième passage ne réécrit rien (octets identiques, nonces identiques).
func TestMigrateVault279EncryptIdempotent(t *testing.T) {
	m := newMV(t)
	if code, _, e := run(t, "vault", "--encrypt"); code != 0 {
		t.Fatal(code, e)
	}
	a := m.snapshot("github-1")
	if code, _, e := run(t, "vault", "--encrypt"); code != 0 {
		t.Fatal(code, e)
	}
	m.mustEqual("2e --encrypt", a, m.snapshot("github-1"))
}

// Reprise après interruption : une partie des fichiers déjà chiffrée, le reste en clair → tout est chiffré, sans double chiffrement.
func TestMigrateVault279EncryptResumesAfterPartial(t *testing.T) {
	m := newMV(t)
	if code, _, e := run(t, "vault", "--encrypt", "--identity", "github-1"); code != 0 {
		t.Fatal(code, e)
	}
	done := m.snapshot("github-1")
	m.put("github-1", "_github/token", mvClosed["_github/token"]) // un fichier redevenu clair
	m.put("github-1", "approval.key", mvClosed["approval.key"])
	if code, _, e := run(t, "vault", "--encrypt"); code != 0 {
		t.Fatal(code, e)
	}
	m.assertEncrypted("github-1")
	for _, rel := range []string{"_claude/token", "_claude/meta.json", "_claude/projects/pid1/token"} {
		if !bytes.Equal(done[rel], m.get("github-1", rel)) {
			t.Errorf("%s : un fichier déjà chiffré a été réécrit", rel)
		}
	}
}

// Retour arrière : --decrypt rend EXACTEMENT les octets d'origine (une 8.0.0 relit), puis idempotent.
func TestMigrateVault279DecryptRestoresOriginal(t *testing.T) {
	m := newMV(t)
	before := m.snapshot("github-1")
	if code, _, e := run(t, "vault", "--encrypt"); code != 0 {
		t.Fatal(code, e)
	}
	if code, out, e := run(t, "vault", "--decrypt"); code != 0 {
		t.Fatalf("--decrypt : code %d %q %q", code, out, e)
	}
	m.mustEqual("après --decrypt", before, m.snapshot("github-1"))
	m.assertPlain("github-1")
	if code, _, e := run(t, "vault", "--decrypt"); code != 0 {
		t.Fatalf("2e --decrypt : %d %q", code, e)
	}
	m.mustEqual("2e --decrypt", before, m.snapshot("github-1"))
}

// --identity : une seule identité est traitée ; les autres restent intactes.
func TestMigrateVault279IdentityFilter(t *testing.T) {
	m := newMV(t, "github-1", "github-2")
	other := m.snapshot("github-2")
	if code, _, e := run(t, "vault", "--encrypt", "--identity", "github-1"); code != 0 {
		t.Fatal(code, e)
	}
	m.assertEncrypted("github-1")
	m.mustEqual("identité non visée", other, m.snapshot("github-2"))
	// et sans filtre, toutes les identités
	if code, _, e := run(t, "vault", "--encrypt"); code != 0 {
		t.Fatal(code, e)
	}
	m.assertEncrypted("github-2")
}

// Clé changée : ni --encrypt ni --decrypt n'écrasent un chiffré qu'ils ne savent pas lire (exit non nul, fichiers intacts, aucune fuite).
func TestMigrateVault279WrongKeyNeverOverwrites(t *testing.T) {
	m := newMV(t)
	if code, _, e := run(t, "vault", "--encrypt"); code != 0 {
		t.Fatal(code, e)
	}
	enc := m.snapshot("github-1")
	m.setKey(mvKey2)
	for _, op := range []string{"--decrypt", "--encrypt"} {
		code, out, errw := run(t, "vault", op)
		if code == 0 {
			t.Errorf("%s avec une autre clé : code 0", op)
		}
		m.mustEqual(op+" avec une autre clé", enc, m.snapshot("github-1"))
		for _, s := range []string{out, errw} {
			if strings.Contains(s, mvKey1) || strings.Contains(s, mvKey2) || strings.Contains(s, "CANARY") {
				t.Errorf("%s : valeur secrète affichée : %q", op, s)
			}
		}
	}
}

// Clé introuvable (CL_VAULT_KEY_FILE vers un fichier absent) : refus nommé, rien n'est écrit, la clé n'est jamais créée.
func TestMigrateVault279MissingKeyFileRefused(t *testing.T) {
	m := newMV(t)
	before := m.snapshot("github-1")
	absent := filepath.Join(t.TempDir(), "absente")
	t.Setenv("CL_VAULT_KEY_FILE", absent)
	code, _, errw := run(t, "vault", "--encrypt")
	if code == 0 || !strings.Contains(errw, "clé du coffre introuvable") {
		t.Errorf("code %d, stderr %q", code, errw)
	}
	m.mustEqual("clé introuvable", before, m.snapshot("github-1"))
	if _, err := os.Stat(absent); err == nil {
		t.Error("clé créée à l'emplacement de CL_VAULT_KEY_FILE")
	}
}

// Usage : `migrate vault` sans action, deux actions, option inconnue → 64 sur stderr, rien d'écrit.
func TestMigrateVault279Usage64(t *testing.T) {
	m := newMV(t)
	before := m.snapshot("github-1")
	for name, args := range map[string][]string{
		"sans action":      {"vault"},
		"deux actions":     {"vault", "--encrypt", "--decrypt"},
		"option inconnue":  {"vault", "--encrypt", "--force"},
		"identity sans id": {"vault", "--encrypt", "--identity"},
	} {
		if code, out, errw := run(t, args...); code != 64 || out != "" || errw == "" {
			t.Errorf("%s : code %d stdout %q stderr %q", name, code, out, errw)
		}
	}
	m.mustEqual("usage", before, m.snapshot("github-1"))
}

// Lien symbolique ou droits trop larges dans le coffre : le fichier est refusé et laissé tel quel (jamais suivi, jamais réécrit).
func TestMigrateVault279SkipsSymlinkAndWidePerms(t *testing.T) {
	m := newMV(t)
	outside := filepath.Join(t.TempDir(), "cible")
	if err := os.WriteFile(outside, []byte("CANARYOUT\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lp := filepath.Join(m.vault("github-1"), "_github", "token")
	_ = os.Remove(lp)
	if err := os.Symlink(outside, lp); err != nil {
		t.Fatal(err)
	}
	wide := filepath.Join(m.vault("github-1"), "approval.key")
	if err := os.Chmod(wide, 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, "vault", "--encrypt") // code libre : un échec par fichier est journalisé, pas fatal
	if b, _ := os.ReadFile(outside); string(b) != "CANARYOUT\n" {
		t.Error("le lien symbolique a été suivi et sa cible réécrite")
	}
	if st, _ := os.Lstat(lp); st.Mode()&os.ModeSymlink == 0 {
		t.Error("le lien symbolique a été remplacé")
	}
	if b := m.get("github-1", "approval.key"); !bytes.Equal(b, []byte(mvClosed["approval.key"])) {
		t.Error("fichier aux droits trop larges chiffré malgré le refus")
	}
	// les autres fichiers de la liste sont, eux, chiffrés (un échec n'arrête pas le reste)
	if b := m.get("github-1", "_claude/token"); !bytes.HasPrefix(b, []byte("CLV1")) {
		t.Error("un échec sur un fichier a arrêté la migration des autres")
	}
}

// migrate --check relève l'état du coffre : nombres de jetons en clair puis chiffrés, source de la clé, jamais sa valeur ; lecture seule.
func TestMigrateVault279CheckReportsVaultState(t *testing.T) {
	m := newMV(t)
	root := migRoot(t)
	before := m.snapshot("github-1")
	_, plainOut, _ := run(t, "--check", "--json", "--root", root, "--config", m.config)
	if !strings.Contains(strings.ToLower(plainOut), "vault") && !strings.Contains(strings.ToLower(plainOut), "coffre") {
		t.Errorf("le relevé ne mentionne pas le coffre : %.400s", plainOut)
	}
	m.mustEqual("--check", before, m.snapshot("github-1"))
	if code, _, e := run(t, "vault", "--encrypt"); code != 0 {
		t.Fatal(code, e)
	}
	_, encOut, _ := run(t, "--check", "--json", "--root", root, "--config", m.config)
	if encOut == plainOut {
		t.Error("le relevé est identique avant et après chiffrement : l'état du coffre n'est pas relevé")
	}
	if strings.Contains(encOut, mvKey1) || strings.Contains(plainOut, mvKey1) {
		t.Error("le relevé affiche la valeur de la clé")
	}
	h := sha256.Sum256([]byte(mvKey1))
	_ = h
	// clé changée : les jetons sont relevés « illisibles », exit non nul n'est pas exigé mais l'état change
	m.setKey(mvKey2)
	_, badOut, _ := run(t, "--check", "--json", "--root", root, "--config", m.config)
	if badOut == encOut {
		t.Error("le relevé ne distingue pas des jetons illisibles (kid différent)")
	}
}

// Codes de sortie : 1 = au moins un fichier en échec (clé changée) ; 2 = --decrypt refusé launcher en marche (verrou d'instance tenu), rien d'écrit.
func TestMigrateVault279ExitCodes(t *testing.T) {
	m := newMV(t)
	if code, _, e := run(t, "vault", "--encrypt"); code != 0 {
		t.Fatal(code, e)
	}
	enc := m.snapshot("github-1")
	rel, held, err := platform.TryLockInstance(core.InstanceLockPath()) // un launcher « en marche »
	if err != nil || !held {
		t.Fatalf("verrou d'instance : %v tenu=%v", err, held)
	}
	code, _, errw := run(t, "vault", "--decrypt")
	rel()
	if code != 2 || errw == "" {
		t.Errorf("--decrypt launcher en marche : code %d stderr %q (2 attendu)", code, errw)
	}
	m.mustEqual("--decrypt refusé", enc, m.snapshot("github-1"))
	m.setKey(mvKey2)
	if code, _, _ := run(t, "vault", "--decrypt"); code != 1 {
		t.Errorf("--decrypt avec une autre clé : code %d (1 attendu)", code)
	}
}

// migrate --check : section « coffre » (jetons en clair / chiffrés / illisibles, clé trouvée ou introuvable) ; action tant qu'il reste du clair.
func TestMigrateVault279CheckItems(t *testing.T) {
	m := newMV(t)
	root := migRoot(t)
	chk := func() string {
		_, out, _ := run(t, "--check", "--root", root, "--config", m.config)
		return out
	}
	o := chk()
	for _, w := range []string{"7 en clair", "0 chiffré", "migrate vault --encrypt"} {
		if !strings.Contains(o, w) {
			t.Errorf("avant migration : %q absent de\n%s", w, o)
		}
	}
	run(t, "vault", "--encrypt")
	o = chk()
	if !strings.Contains(o, "0 en clair") || !strings.Contains(o, "7 chiffré") || strings.Contains(o, "migrate vault --encrypt") {
		t.Errorf("après migration :\n%s", o)
	}
	m.setKey(mvKey2)
	if o = chk(); !strings.Contains(o, "7 illisible") {
		t.Errorf("clé changée :\n%s", o)
	}
	t.Setenv("CL_VAULT_KEY_FILE", filepath.Join(t.TempDir(), "absente"))
	if o = chk(); !strings.Contains(o, "clé du coffre : introuvable") {
		t.Errorf("clé absente :\n%s", o)
	}
	if strings.Contains(o, mvKey1) || strings.Contains(o, mvKey2) {
		t.Error("le relevé affiche une clé")
	}
}

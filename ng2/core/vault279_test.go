package core

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// #279 (v8.1.0, test-writer) — chiffrement au repos des jetons du coffre (contracts/user-backends.md §7 « Chiffrement au repos », launcher-env.md
// « Clé maîtresse du coffre »). Boîte noire sur l'API existante (ClaudeTokenSet / ReadClaudeToken) : le format est vérifié par un déchiffrement
// INDÉPENDANT écrit ici d'après le contrat (en-tête CLV1, kid, nonce, AES-256-GCM, AAD, HKDF-SHA256). Écrits avant le code : rouges jusque-là.

const (
	keyA279 = "Aa0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUV" // 60 caractères imprimables
	keyB279 = "Zz9876543210ZYXWVUTSRQPONMLKJIHGFEDCBAzyxwvutsrqponmlkjihgfedcba"
)

type v279 struct {
	t   *testing.T
	sp  Identity
	key string // fichier de clé (hors de la racine des données)
}

func newV279(t *testing.T, key string) *v279 {
	t.Helper()
	f := &fakeClaudeUsage286{status: 200}
	f.serve(t)
	sp := claudeSpace286(t)
	kd := t.TempDir()
	t.Setenv("CL_ROOT_BASE", "")
	v := &v279{t: t, sp: sp, key: filepath.Join(kd, "vault-key")}
	v.setKey(key)
	t.Setenv("CL_VAULT_KEY_FILE", v.key)
	return v
}

func (v *v279) setKey(k string) {
	v.t.Helper()
	if err := os.WriteFile(v.key, []byte(k+"\n"), 0o444); err != nil {
		if err2 := os.Remove(v.key); err2 == nil {
			err = os.WriteFile(v.key, []byte(k+"\n"), 0o444)
		}
		if err != nil {
			v.t.Fatal(err)
		}
	}
}

func (v *v279) path(rel string) string {
	return filepath.Join(v.sp.VaultDir(), filepath.FromSlash(rel))
}

func (v *v279) read(rel string) []byte {
	v.t.Helper()
	b, err := os.ReadFile(v.path(rel))
	if err != nil {
		v.t.Fatalf("%s : %v", rel, err)
	}
	return b
}

func (v *v279) set() {
	v.t.Helper()
	if _, err := v.sp.ClaudeTokenSet(context.Background(), claudeTok286, SecretWrite{Source: "test"}); err != nil {
		v.t.Fatalf("ClaudeTokenSet : %v", err)
	}
}

// open : déchiffrement indépendant d'un fichier CLV1 d'après le contrat. identity = nom de l'identité du coffre (« github-286 »).
func open279(t *testing.T, key, identity, rel string, file []byte) (plain []byte, kid []byte, err error) {
	t.Helper()
	if len(file) < 24+16 || string(file[:4]) != "CLV1" {
		t.Fatalf("%s : pas un fichier CLV1 (%d octets, début %q)", rel, len(file), file[:min(len(file), 8)])
	}
	kid, nonce, ct := file[4:12], file[12:24], file[24:]
	k, e := hkdf.Key(sha256.New, []byte(key), []byte("claude-launcher-ng2 vault v1"), "identity:"+identity, 32)
	if e != nil {
		t.Fatal(e)
	}
	blk, _ := aes.NewCipher(k)
	g, _ := cipher.NewGCM(blk)
	aad := append(append([]byte("CLV1"), kid...), []byte(rel)...)
	plain, err = g.Open(nil, nonce, ct, aad)
	return
}

func kid279(key string) []byte {
	h := sha256.Sum256(append([]byte("claude-launcher-ng2 vault kid v1"), []byte(key)...))
	return h[:8]
}

// Aller-retour, format exact, rien en clair sur le disque, 0600, meta.json de la liste fermée chiffré aussi.
func TestVault279RoundTripAndFormat(t *testing.T) {
	v := newV279(t, keyA279)
	v.set()
	for _, rel := range []string{"_claude/token", "_claude/meta.json"} {
		f := v.read(rel)
		if bytes.Contains(f, []byte("CANARYCLAUDE286")) || bytes.Contains(f, []byte("sk-ant")) {
			t.Errorf("%s : jeton en clair dans le fichier", rel)
		}
		plain, kid, err := open279(t, keyA279, "github-286", rel, f)
		if err != nil {
			t.Fatalf("%s : déchiffrement indépendant impossible (format du contrat non respecté) : %v", rel, err)
		}
		if !bytes.Equal(kid, kid279(keyA279)) {
			t.Errorf("%s : kid %x, attendu %x (SHA-256 de « claude-launcher-ng2 vault kid v1 » ‖ clé, 8 octets)", rel, kid, kid279(keyA279))
		}
		if rel == "_claude/token" && strings.TrimSpace(string(plain)) != claudeTok286 {
			t.Errorf("clair du jeton : %q", plain)
		}
		if st, _ := os.Stat(v.path(rel)); st.Mode().Perm() != 0o600 {
			t.Errorf("%s : droits %v, 0600 attendu", rel, st.Mode().Perm())
		}
	}
	got, err := v.sp.ReadClaudeToken()
	if err != nil || got != claudeTok286 {
		t.Errorf("relecture : %q %v", got, err)
	}
}

// Un nonce neuf à CHAQUE écriture : mêmes données, deux fichiers différents.
func TestVault279NonceDistinctPerWrite(t *testing.T) {
	v := newV279(t, keyA279)
	v.set()
	a := v.read("_claude/token")
	v.set()
	b := v.read("_claude/token")
	if bytes.Equal(a[12:24], b[12:24]) {
		t.Error("nonce réutilisé entre deux écritures")
	}
	if bytes.Equal(a[24:], b[24:]) {
		t.Error("deux écritures du même jeton donnent le même chiffré")
	}
}

// AAD = chemin relatif : un fichier déplacé dans le coffre ne se déchiffre pas, et le clair n'est jamais rendu (pas de repli brut).
func TestVault279MovedFileRefused(t *testing.T) {
	v := newV279(t, keyA279)
	v.set()
	tok, meta := v.read("_claude/token"), v.read("_claude/meta.json")
	// permutation : le chiffré du jeton à la place de la fiche et réciproquement
	if err := os.WriteFile(v.path("_claude/token"), meta, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(v.path("_claude/meta.json"), tok, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := v.sp.ReadClaudeToken()
	if err == nil || got != "" || !strings.Contains(err.Error(), "illisible") {
		t.Errorf("fichier permuté : %q %v (refus « illisible » attendu)", got, err)
	}
	if strings.Contains(err.Error(), "CANARY") {
		t.Error("le message d'erreur contient le jeton")
	}
}

// Clé par identité : un fichier copié dans le coffre d'une autre identité ne se déchiffre pas.
func TestVault279OtherIdentityRefused(t *testing.T) {
	v := newV279(t, keyA279)
	v.set()
	other, err := NewIdentity("github-287")
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Ensure(); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(other.VaultDir(), "_claude")
	if err := os.MkdirAll(dst, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"token", "meta.json"} {
		if err := os.WriteFile(filepath.Join(dst, n), v.read("_claude/"+n), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := other.ReadClaudeToken(); err == nil || got != "" {
		t.Errorf("fichier d'une autre identité déchiffré : %q %v", got, err)
	}
	// la clé dérivée dépend bien de l'identité : le déchiffrement indépendant avec la mauvaise identité échoue
	if _, _, err := open279(t, keyA279, "github-287", "_claude/token", v.read("_claude/token")); err == nil {
		t.Error("le chiffré s'ouvre avec la clé d'une autre identité")
	}
}

// Altération (étiquette GCM) : refus nommé, jamais de repli sur le contenu brut.
func TestVault279TamperedRefused(t *testing.T) {
	v := newV279(t, keyA279)
	v.set()
	f := v.read("_claude/token")
	f[len(f)-1] ^= 0xff
	if err := os.WriteFile(v.path("_claude/token"), f, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := v.sp.ReadClaudeToken()
	if err == nil || got != "" || !strings.Contains(err.Error(), "illisible") {
		t.Errorf("fichier altéré : %q %v", got, err)
	}
}

// Clair toléré pendant la migration (coffre NON marqué chiffré) : un jeton écrit par une 8.0.0 se lit toujours.
func TestVault279PlaintextToleratedForMigration(t *testing.T) {
	v := newV279(t, keyA279)
	v.set()
	for _, f := range []string{".encrypted", "_claude/meta.json"} { // coffre 8.0.0 : ni marqueur ni autre fichier chiffré
		if err := os.Remove(v.path(f)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(v.path("_claude/token"), []byte(claudeTok286+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := v.sp.ReadClaudeToken(); err != nil || got != claudeTok286 {
		t.Errorf("jeton en clair : %q %v", got, err)
	}
}

// Clé changée : le jeton chiffré est signalé illisible (kid différent), JAMAIS écrasé par la lecture ; seule une ressaisie explicite le remplace.
func TestVault279KeyChangedRefusesAndExplicitSetReplaces(t *testing.T) {
	v := newV279(t, keyA279)
	v.set()
	before := v.read("_claude/token")
	v.setKey(keyB279)
	got, err := v.sp.ReadClaudeToken()
	if err == nil || got != "" || !strings.Contains(err.Error(), "illisible") {
		t.Fatalf("clé changée : %q %v", got, err)
	}
	if _, err := v.sp.ClaudeTokenStatus(); err != nil && strings.Contains(err.Error(), "CANARY") {
		t.Error("l'état fuit le jeton")
	}
	if !bytes.Equal(before, v.read("_claude/token")) {
		t.Fatal("la lecture avec une autre clé a modifié le fichier")
	}
	v.set() // ressaisie explicite
	f := v.read("_claude/token")
	if _, kid, err := open279(t, keyB279, "github-286", "_claude/token", f); err != nil || !bytes.Equal(kid, kid279(keyB279)) {
		t.Errorf("après ressaisie : %v kid %x", err, kid)
	}
	if got, err := v.sp.ReadClaudeToken(); err != nil || got != claudeTok286 {
		t.Errorf("relecture après ressaisie : %q %v", got, err)
	}
}

// CL_VAULT_KEY_FILE : introuvable → refus nommé (jamais créée) ; hors format → refus nommé sans la valeur ; fins de ligne retirées.
func TestVault279KeyFileValidation(t *testing.T) {
	v := newV279(t, keyA279)
	t.Setenv("CL_VAULT_KEY_FILE", filepath.Join(t.TempDir(), "absente"))
	if _, err := v.sp.ClaudeTokenSet(context.Background(), claudeTok286, SecretWrite{Source: "test"}); err == nil || !strings.Contains(err.Error(), "clé du coffre introuvable") {
		t.Errorf("clé introuvable : %v", err)
	}
	if _, err := os.Stat(os.Getenv("CL_VAULT_KEY_FILE")); err == nil {
		t.Error("CL_VAULT_KEY_FILE créée par le launcher")
	}
	for name, content := range map[string]string{
		"trop courte (31)": strings.Repeat("k", 31),
		"espace interne":   "abcdefghij klmnopqrstuvwxyz0123456789",
		"accent":           "abcdefghijklmnopqrstuvwxyz0123456é89",
		"trop longue":      strings.Repeat("k", 1025),
		"vide":             "",
	} {
		p := filepath.Join(t.TempDir(), "k")
		if err := os.WriteFile(p, []byte(content+"\n"), 0o444); err != nil {
			t.Fatal(err)
		}
		t.Setenv("CL_VAULT_KEY_FILE", p)
		_, err := v.sp.ClaudeTokenSet(context.Background(), claudeTok286, SecretWrite{Source: "test"})
		if err == nil || !strings.Contains(strings.ToLower(err.Error()), "clé du coffre") {
			t.Errorf("%s : %v (refus nommé « clé du coffre » attendu)", name, err)
		} else if content != "" && strings.Contains(err.Error(), content[:min(20, len(content))]) {
			t.Errorf("%s : le message montre la valeur de la clé", name)
		}
	}
	// espaces et fins de ligne finaux retirés : même kid que la clé nue ; 32 octets pile admis
	p := filepath.Join(t.TempDir(), "k")
	nu := strings.Repeat("Q", 32)
	if err := os.WriteFile(p, []byte(nu+" \r\n\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CL_VAULT_KEY_FILE", p)
	v.set()
	if _, kid, err := open279(t, nu, "github-286", "_claude/token", v.read("_claude/token")); err != nil || !bytes.Equal(kid, kid279(nu)) {
		t.Errorf("clé de 32 octets avec fins de ligne : %v", err)
	}
}

// Sans CL_VAULT_KEY_FILE (hub Linux, mode poste) : clé créée au premier besoin sous $XDG_CONFIG_HOME/claude-launcher-ng2-key/vault.key,
// HORS de la racine des données, dossier 0700 et fichier 0600, 64 caractères [A-Za-z0-9] + « \n », puis réutilisée telle quelle.
func TestVault279HubKeyCreatedOnceOutsideDataRoot(t *testing.T) {
	v := newV279(t, keyA279)
	xdg := t.TempDir()
	t.Setenv("CL_VAULT_KEY_FILE", "")
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("HOME", t.TempDir())
	v.set()
	kp := filepath.Join(xdg, "claude-launcher-ng2-key", "vault.key")
	b, err := os.ReadFile(kp)
	if err != nil {
		t.Fatalf("clé non créée à %s : %v", kp, err)
	}
	if !regexp.MustCompile(`^[A-Za-z0-9]{64}\n$`).Match(b) {
		t.Errorf("format de la clé créée : %d octets", len(b))
	}
	if st, _ := os.Stat(kp); st.Mode().Perm() != 0o600 {
		t.Errorf("droits du fichier de clé : %v", st.Mode().Perm())
	}
	if st, _ := os.Stat(filepath.Dir(kp)); st.Mode().Perm() != 0o700 {
		t.Errorf("droits du dossier de clé : %v", st.Mode().Perm())
	}
	if strings.HasPrefix(kp, os.Getenv("CL_CONFIG_DIR")) {
		t.Error("clé sous la racine des données")
	}
	k1 := strings.TrimSpace(string(b))
	if _, kid, err := open279(t, k1, "github-286", "_claude/token", v.read("_claude/token")); err != nil || !bytes.Equal(kid, kid279(k1)) {
		t.Errorf("le jeton n'est pas chiffré avec la clé créée : %v", err)
	}
	v.set()
	if b2, _ := os.ReadFile(kp); !bytes.Equal(b, b2) {
		t.Error("clé régénérée à la deuxième écriture")
	}
}

// La clé créée n'est jamais régénérée par-dessus des jetons chiffrés qu'elle ne déchiffre plus : clé hub supprimée + CLV1 présents →
// lecture refusée, aucune nouvelle clé tant qu'aucune ressaisie explicite.
func TestVault279HubKeyNotRecreatedOverEncryptedTokens(t *testing.T) {
	v := newV279(t, keyA279)
	xdg := t.TempDir()
	t.Setenv("CL_VAULT_KEY_FILE", "")
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("HOME", t.TempDir())
	v.set()
	kp := filepath.Join(xdg, "claude-launcher-ng2-key", "vault.key")
	if err := os.Remove(kp); err != nil {
		t.Fatal(err)
	}
	before := v.read("_claude/token")
	if got, err := v.sp.ReadClaudeToken(); err == nil || got != "" {
		t.Errorf("clé perdue : %q %v", got, err)
	}
	if _, err := os.Stat(kp); err == nil {
		t.Error("une clé a été recréée par une simple lecture")
	}
	if !bytes.Equal(before, v.read("_claude/token")) {
		t.Error("le jeton chiffré a été modifié")
	}
}

// CL_VAULT_KEY_FILE prime sur la clé du hub.
func TestVault279EnvKeyFilePrimes(t *testing.T) {
	v := newV279(t, keyA279)
	xdg := t.TempDir()
	hub := filepath.Join(xdg, "claude-launcher-ng2-key")
	if err := os.MkdirAll(hub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hub, "vault.key"), []byte(keyB279+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", xdg)
	v.set()
	if _, kid, err := open279(t, keyA279, "github-286", "_claude/token", v.read("_claude/token")); err != nil || !bytes.Equal(kid, kid279(keyA279)) {
		t.Errorf("la clé de CL_VAULT_KEY_FILE n'a pas primé : %v", err)
	}
}

// Hors de la racine des données : une clé sous CL_ROOT_BASE (stockage partagé) est refusée, liens suivis.
func TestVault279KeyUnderSharedRootRefused(t *testing.T) {
	v := newV279(t, keyA279)
	root := t.TempDir()
	t.Setenv("CL_ROOT_BASE", root)
	p := filepath.Join(root, "vault-key")
	if err := os.WriteFile(p, []byte(keyA279+"\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	ln := filepath.Join(t.TempDir(), "lien")
	if err := os.Symlink(p, ln); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{"direct": p, "par lien": ln} {
		t.Setenv("CL_VAULT_KEY_FILE", path)
		if _, err := v.sp.ClaudeTokenSet(context.Background(), claudeTok286, SecretWrite{Source: "test"}); err == nil || !strings.Contains(err.Error(), "stockage partagé") {
			t.Errorf("clé sous la racine (%s) : %v", name, err)
		}
	}
}

// CL_VAULT_KEY_FILE : lien suivi (Secret Kubernetes = lien vers ..data/) et 0444 admis.
func TestVault279KeyFileThroughSymlinkAndReadOnly(t *testing.T) {
	v := newV279(t, keyA279)
	d := t.TempDir()
	if err := os.MkdirAll(filepath.Join(d, "..data"), 0o755); err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(d, "..data", "vault-key")
	if err := os.WriteFile(real, []byte(keyB279), 0o444); err != nil {
		t.Fatal(err)
	}
	ln := filepath.Join(d, "vault-key")
	if err := os.Symlink(filepath.Join("..data", "vault-key"), ln); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CL_VAULT_KEY_FILE", ln)
	v.set()
	if _, _, err := open279(t, keyB279, "github-286", "_claude/token", v.read("_claude/token")); err != nil {
		t.Errorf("clé montée par lien : %v", err)
	}
}

// La clé n'est jamais journalisée ni écrite ailleurs que dans son fichier : aucun fichier de la config ne la contient.
func TestVault279KeyNeverWrittenElsewhere(t *testing.T) {
	v := newV279(t, keyA279)
	v.set()
	_ = filepath.Walk(os.Getenv("CL_CONFIG_DIR"), func(p string, st os.FileInfo, err error) error {
		if err != nil || st.IsDir() {
			return nil
		}
		if b, _ := os.ReadFile(p); bytes.Contains(b, []byte(keyA279)) {
			t.Errorf("la clé maîtresse apparaît dans %s", p)
		}
		return nil
	})
}

// Marqueur « coffre chiffré » : posé quand tout est chiffré ; ensuite un jeton ou approval.key en CLAIR est refusé (intégrité GCM), jamais lu.
func TestVault279PlaintextRefusedOnceMarked(t *testing.T) {
	v := newV279(t, keyA279)
	v.set()
	if _, err := os.Stat(v.path(".encrypted")); err != nil {
		t.Fatalf("marqueur absent après chiffrement complet : %v", err)
	}
	if err := os.WriteFile(v.path("_claude/token"), []byte(claudeTok286+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := v.sp.ReadClaudeToken(); err == nil || got != "" || !strings.Contains(err.Error(), "en clair dans un coffre chiffré") {
		t.Errorf("clair dans un coffre marqué : %q %v", got, err)
	}
}

// approval.key : clé maîtresse ABSENTE avec un chiffré présent → refus, aucune clé créée, aucun fichier réécrit ; clé présente mais changée → régénérée.
func TestVault279ApprovalKeyNeverRegeneratesWithoutMasterKey(t *testing.T) {
	v := newV279(t, keyA279)
	k1, err := v.sp.ApprovalKey()
	if err != nil || len(k1) != 32 {
		t.Fatalf("création initiale : %v", err)
	}
	before := v.read("approval.key")
	absent := filepath.Join(t.TempDir(), "absente")
	t.Setenv("CL_VAULT_KEY_FILE", absent)
	if _, err := v.sp.ApprovalKey(); err == nil || !strings.Contains(err.Error(), "clé du coffre introuvable") {
		t.Errorf("clé absente : %v", err)
	}
	if _, err := os.Stat(absent); err == nil {
		t.Error("clé maîtresse créée")
	}
	if got := v.read("approval.key"); string(got) != string(before) {
		t.Error("approval.key réécrit sans clé maîtresse")
	}
	t.Setenv("CL_VAULT_KEY_FILE", v.key)
	v.setKey(keyB279) // clé changée mais présente : nouvelle clé d'approbation (les approbations se redemandent)
	k2, err := v.sp.ApprovalKey()
	if err != nil || len(k2) != 32 || string(k2) == string(k1) {
		t.Errorf("clé changée : %v", err)
	}
}

// Création initiale de la clé (hub, poste) : refusée tant qu'un fichier chiffré existe (clé perdue), jamais silencieuse.
func TestVault279InitialKeyRefusedWhenCipherExists(t *testing.T) {
	v := newV279(t, keyA279)
	v.set() // un CLV1 existe
	t.Setenv("CL_VAULT_KEY_FILE", "")
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	other, err := NewIdentity("github-287")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.ApprovalKey(); err == nil {
		t.Error("clé maîtresse créée en silence alors que des chiffrés existent")
	}
	if _, err := os.Stat(filepath.Join(xdg, "claude-launcher-ng2-key", "vault.key")); err == nil {
		t.Error("vault.key créé")
	}
}

// Marqueur supprimé mais un autre fichier de la liste fermée reste chiffré : le coffre reste tenu pour chiffré, le clair est refusé.
func TestVault279MarkerRemovedStillRefusesPlain(t *testing.T) {
	v := newV279(t, keyA279)
	v.set() // token + meta.json chiffrés
	if err := os.Remove(v.path(".encrypted")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(v.path("_claude/token"), []byte(claudeTok286+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := v.sp.ReadClaudeToken(); err == nil || got != "" || !strings.Contains(err.Error(), "en clair dans un coffre chiffré") {
		t.Errorf("marqueur supprimé, meta.json chiffré : %q %v", got, err)
	}
}

// Clé absente sur un coffre déjà chiffré : message NOMMÉ « clé du coffre introuvable » (pas seulement « illisible »), sans le chemin ; rien d'écrit.
func TestVault279MissingKeyOnEncryptedVaultNamed(t *testing.T) {
	v := newV279(t, keyA279)
	v.set()
	before := v.read("_claude/token")
	absent := filepath.Join(t.TempDir(), "cle-absente-secrete")
	t.Setenv("CL_VAULT_KEY_FILE", absent)
	_, err := v.sp.ReadClaudeToken()
	if err == nil || !strings.Contains(err.Error(), "clé du coffre introuvable") || strings.Contains(err.Error(), "cle-absente-secrete") {
		t.Errorf("clé absente en lecture : %v", err)
	}
	if got := v.read("_claude/token"); string(got) != string(before) {
		t.Error("fichier modifié")
	}
}

package core

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"

	"claude-launcher-ng2/platform"
)

// Chiffrement au repos des jetons du coffre (#279, P5, P6 ; contracts/user-backends.md §7, launcher-env.md « Clé maîtresse du coffre ») :
// AES-256-GCM, fichier « CLV1 ‖ kid ‖ nonce ‖ texte chiffré ‖ étiquette », clé par identité dérivée par HKDF-SHA256 de la clé maîtresse,
// AAD = CLV1 ‖ kid ‖ chemin relatif au coffre. Liste fermée des fichiers chiffrés ; kubeconfig et certificats restent en clair.

const (
	vaultMagic       = "CLV1"
	vaultKidLen      = 8
	vaultNonceLen    = 12
	vaultHeaderLen   = len(vaultMagic) + vaultKidLen + vaultNonceLen
	vaultTagLen      = 16
	vaultOverhead    = vaultHeaderLen + vaultTagLen // octets ajoutés au texte clair
	maxVaultPlain    = 64 << 10
	vaultHKDFSalt    = "claude-launcher-ng2 vault v1"
	vaultKidSalt     = "claude-launcher-ng2 vault kid v1"
	vaultDPAPIEntrop = "claude-launcher-ng2 vault v1"
	// VaultKeyFileVar : fichier de la clé maîtresse ; prime sur toute autre source, jamais créé par le launcher.
	VaultKeyFileVar = "CL_VAULT_KEY_FILE"
)

var (
	// ErrVaultUnreadable : fichier chiffré illisible (clé changée, étiquette invalide, fichier déplacé ou altéré) : jamais de repli sur le contenu brut.
	ErrVaultUnreadable = errors.New("jeton illisible (clé du coffre changée ou fichier altéré) : ressaisis-le")
	// ErrVaultKeyMissing : aucune clé maîtresse utilisable.
	ErrVaultKeyMissing = errors.New("clé du coffre introuvable")
)

// vaultClosedRE : fichiers de la liste fermée, chemins relatifs au coffre (séparateur « / »).
var vaultClosedRE = regexp.MustCompile(`^(_claude/(token|meta\.json)|_claude/projects/[^/]+/(token|meta\.json)|_github/(token|meta\.json)|approval\.key)$`)

// VaultClosedFile : le chemin relatif au coffre désigne un fichier de la liste fermée.
func VaultClosedFile(rel string) bool { return vaultClosedRE.MatchString(rel) }

// VaultCipher : les octets sont un fichier chiffré du coffre.
func VaultCipher(b []byte) bool { return bytes.HasPrefix(b, []byte(vaultMagic)) }

// ── clé maîtresse ───────────────────────────────────────────────────────────────────────────────────

type vaultMaster struct {
	key  []byte
	kid  [vaultKidLen]byte
	path string
}

func kidOf(key []byte) (kid [vaultKidLen]byte) {
	h := sha256.New()
	h.Write([]byte(vaultKidSalt))
	h.Write(key)
	copy(kid[:], h.Sum(nil))
	return kid
}

var vaultKeyCache struct {
	sync.Mutex
	m *vaultMaster
	// signature de la source lue : chemin + taille + date (une clé remplacée est relue)
	sig string
}

// Audit des évènements du coffre (vault.key.created, vault.migrate) : tenus en attente tant que le journal n'est pas branché (le démarrage migre avant lui),
// puis rendus ; sans journal du tout (mode poste), une seule ligne du journal du processus.
var vaultAuditState struct {
	sync.Mutex
	fn      func(AuditEntry)
	pending []AuditEntry
}

// SetVaultAudit : branche le journal d'audit des évènements du coffre et rend ceux déjà survenus.
func SetVaultAudit(fn func(AuditEntry)) {
	vaultAuditState.Lock()
	vaultAuditState.fn = fn
	pend := vaultAuditState.pending
	vaultAuditState.pending = nil
	vaultAuditState.Unlock()
	if fn != nil {
		for _, e := range pend {
			fn(e)
		}
	}
}

func vaultAudit(e AuditEntry) {
	e.OK = true
	vaultAuditState.Lock()
	fn := vaultAuditState.fn
	if fn == nil && len(vaultAuditState.pending) < 64 {
		vaultAuditState.pending = append(vaultAuditState.pending, e)
	}
	vaultAuditState.Unlock()
	if fn != nil {
		fn(e)
	} else if e.Method == "vault.key.created" {
		log.Printf("coffre : clé maîtresse créée (%s)", e.Reason)
	}
}

// vaultKeyErr : erreur de clé maîtresse, à rendre telle quelle à l'utilisateur (jamais la valeur de la clé).
type vaultKeyErr struct{ err error }

func (e vaultKeyErr) Error() string { return e.err.Error() }
func (e vaultKeyErr) Unwrap() error { return e.err }

// vaultWriteErr : l'erreur d'écriture à montrer : celle de la clé du coffre si c'en est une, sinon le message générique.
func vaultWriteErr(err error, generic string) error {
	var k vaultKeyErr
	if errors.As(err, &k) || errors.Is(err, ErrVaultKeyMissing) {
		return err
	}
	return errors.New(generic)
}

// vaultKeyPath : (chemin, créable). CL_VAULT_KEY_FILE prime ; sinon DPAPI sous Windows, fichier hors de la racine ailleurs.
func vaultKeyPath() (path string, creatable, dpapi bool, err error) {
	if p := strings.TrimSpace(os.Getenv(VaultKeyFileVar)); p != "" {
		if !filepath.IsAbs(p) {
			return "", false, false, fmt.Errorf("%s : chemin absolu attendu", VaultKeyFileVar)
		}
		return p, false, false, nil
	}
	if runtime.GOOS == "windows" {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			return "", false, false, errors.New("clé du coffre : %LOCALAPPDATA% absent")
		}
		return filepath.Join(base, "claude-launcher-ng2-key", "vault.key.dpapi"), true, true, nil
	}
	cfg := os.Getenv("XDG_CONFIG_HOME")
	if cfg == "" {
		home, herr := os.UserHomeDir()
		if herr != nil || home == "" {
			return "", false, false, errors.New("clé du coffre : dossier personnel introuvable")
		}
		cfg = filepath.Join(home, ".config")
	}
	p := filepath.Join(cfg, "claude-launcher-ng2-key", "vault.key")
	if isolationOn() && !underTemp(p) { // sous test : jamais le dossier réel de la personne
		p = filepath.Join(os.TempDir(), "cl-test-vault-key-"+fmt.Sprintf("%x", sha256.Sum256([]byte(cfg)))[:12], "vault.key")
	}
	return p, true, false, nil
}

// vaultKeyUnderData : la clé ne doit jamais être sur le stockage partagé (racine de base, dossier de configuration, %APPDATA% du launcher).
func vaultKeyUnderData(p string) bool {
	zones := []string{Ng2ConfigDir()}
	if rb, _ := RootBase(); rb != "" {
		zones = append(zones, rb)
	}
	if runtime.GOOS == "windows" {
		if a := os.Getenv("APPDATA"); a != "" {
			zones = append(zones, filepath.Join(a, "claude-launcher-ng2"))
		}
	}
	for _, z := range zones {
		if z != "" && pathWithin(p, z) {
			return true
		}
	}
	return false
}

// parseVaultKey : texte ASCII imprimable 0x21–0x7E, 32 à 1024 octets après retrait des espaces et fins de ligne finaux. Le message ne montre jamais la valeur.
func parseVaultKey(b []byte) ([]byte, error) {
	b = bytes.TrimRight(b, " \t\r\n")
	if len(b) < 32 || len(b) > 1024 {
		return nil, errors.New("clé du coffre : 32 à 1024 caractères attendus")
	}
	for _, c := range b {
		if c < 0x21 || c > 0x7e {
			return nil, errors.New("clé du coffre : caractères ASCII imprimables sans espace attendus")
		}
	}
	return append([]byte(nil), b...), nil
}

func randomKeyText() ([]byte, error) {
	const alpha = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, 64)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	for i := range b {
		b[i] = alpha[int(b[i])%len(alpha)] // 256 mod 62 : biais négligeable pour une clé de 64 caractères (≥ 380 bits)
	}
	return append(b, '\n'), nil
}

// vaultMasterKey : la clé maîtresse. create : créée au premier besoin (hub, poste), jamais par-dessus une clé existante ni en mode CL_VAULT_KEY_FILE.
func vaultMasterKey(create bool) (*vaultMaster, error) {
	m, err := vaultMasterKeyRaw(create)
	if err != nil && !errors.As(err, new(vaultKeyErr)) {
		err = vaultKeyErr{err}
	}
	return m, err
}

func vaultMasterKeyRaw(create bool) (*vaultMaster, error) {
	path, creatable, dp, err := vaultKeyPath()
	if err != nil {
		return nil, err
	}
	if vaultKeyUnderData(path) {
		return nil, errors.New("la clé du coffre ne doit pas être sur le stockage partagé")
	}
	vaultKeyCache.Lock()
	defer vaultKeyCache.Unlock()
	st, serr := os.Stat(path)
	if serr == nil {
		sig := fmt.Sprintf("%s|%d|%d", path, st.Size(), st.ModTime().UnixNano())
		if vaultKeyCache.m != nil && vaultKeyCache.sig == sig {
			return vaultKeyCache.m, nil
		}
		m, rerr := readVaultKeyFile(path, creatable, dp)
		if rerr != nil {
			return nil, rerr
		}
		vaultKeyCache.m, vaultKeyCache.sig = m, sig
		return m, nil
	}
	if !errors.Is(serr, os.ErrNotExist) {
		return nil, fmt.Errorf("%w : %s", ErrVaultKeyMissing, filepath.Base(path))
	}
	if !creatable || !create {
		return nil, fmt.Errorf("%w : %s", ErrVaultKeyMissing, path)
	}
	if err := guardWrite(path); err != nil {
		return nil, err
	}
	m, cerr := createVaultKeyFile(path, dp)
	if cerr != nil {
		return nil, cerr
	}
	if st2, e2 := os.Stat(path); e2 == nil {
		vaultKeyCache.m, vaultKeyCache.sig = m, fmt.Sprintf("%s|%d|%d", path, st2.Size(), st2.ModTime().UnixNano())
	}
	vaultAudit(AuditEntry{Method: "vault.key.created", Reason: "source=" + vaultKeySource(dp)})
	return m, nil
}

func vaultKeySource(dp bool) string {
	if dp {
		return "dpapi"
	}
	return "file"
}

func readVaultKeyFile(path string, ours, dp bool) (*vaultMaster, error) {
	if ours { // fichier créé par le launcher : lien, droits plus larges que 0600 et autre propriétaire refusés
		lst, err := os.Lstat(path)
		if err != nil {
			return nil, fmt.Errorf("%w : %s", ErrVaultKeyMissing, filepath.Base(path))
		}
		if lst.Mode()&os.ModeSymlink != 0 || !lst.Mode().IsRegular() {
			return nil, errors.New("clé du coffre refusée : lien symbolique ou fichier non ordinaire")
		}
		if !dp && runtime.GOOS != "windows" && lst.Mode().Perm()&0o077 != 0 {
			return nil, errors.New("clé du coffre refusée : droits plus larges que 0600")
		}
		if !dp && !ownedByUs(lst) {
			return nil, errors.New("clé du coffre refusée : autre propriétaire")
		}
	} else if st, err := os.Stat(path); err != nil || !st.Mode().IsRegular() { // CL_VAULT_KEY_FILE : liens suivis (Secret Kubernetes), cible ordinaire
		return nil, fmt.Errorf("%w : %s", ErrVaultKeyMissing, path)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%w : %s", ErrVaultKeyMissing, path)
	}
	if dp {
		if b, err = platform.DPAPIUnprotect(b, []byte(vaultDPAPIEntrop)); err != nil {
			return nil, errors.New("clé du coffre illisible (profil Windows réinitialisé ou autre compte) : ressaisis les jetons")
		}
	}
	key, err := parseVaultKey(b)
	for i := range b {
		b[i] = 0
	}
	if err != nil {
		return nil, err
	}
	return &vaultMaster{key: key, kid: kidOf(key), path: path}, nil
}

func createVaultKeyFile(path string, dp bool) (*vaultMaster, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("clé du coffre : %w", err)
	}
	_ = os.Chmod(dir, 0o700)
	text, err := randomKeyText()
	if err != nil {
		return nil, err
	}
	out := text
	if dp {
		if out, err = platform.DPAPIProtect(text, []byte(vaultDPAPIEntrop)); err != nil {
			return nil, fmt.Errorf("clé du coffre : protection DPAPI impossible : %w", err)
		}
	}
	tmp, err := os.OpenFile(filepath.Join(dir, fmt.Sprintf(".key-%d.tmp", os.Getpid())), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, fmt.Errorf("clé du coffre : %w", err)
	}
	tn := tmp.Name()
	_, werr := tmp.Write(out)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = os.Remove(tn)
		return nil, fmt.Errorf("clé du coffre : %w", werr)
	}
	if err := os.Link(tn, path); err != nil { // jamais par-dessus une clé créée entre-temps par un autre processus
		_ = os.Remove(tn)
		if errors.Is(err, os.ErrExist) {
			return readVaultKeyFile(path, true, dp)
		}
		return nil, fmt.Errorf("clé du coffre : %w", err)
	}
	_ = os.Remove(tn)
	return readVaultKeyFile(path, true, dp)
}

// VaultKeyStatus : état de la clé pour migrate --check, sans jamais en rien créer : trouvée ou non.
func VaultKeyStatus() (found bool, detail string) {
	if _, err := vaultMasterKey(false); err != nil {
		return false, err.Error()
	}
	return true, ""
}

// ValidateVaultKey : au démarrage, CL_VAULT_KEY_FILE posé : la clé doit être lisible (refus de démarrer sinon). Sans variable : rien à vérifier (créée au premier besoin).
func ValidateVaultKey() error {
	if strings.TrimSpace(os.Getenv(VaultKeyFileVar)) == "" {
		return nil
	}
	_, err := vaultMasterKey(false)
	return err
}

// ── chiffrement ─────────────────────────────────────────────────────────────────────────────────────

func identityKey(m *vaultMaster, identity string) ([]byte, error) {
	return hkdf.Key(sha256.New, m.key, []byte(vaultHKDFSalt), "identity:"+identity, 32)
}

func vaultAAD(kid [vaultKidLen]byte, rel string) []byte {
	aad := append([]byte(vaultMagic), kid[:]...)
	return append(aad, rel...)
}

func zero(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// VaultEncrypt : fichier chiffré CLV1 de plain pour le chemin rel (relatif au coffre de l'identité). create : la clé est créée au premier besoin.
func VaultEncrypt(identity, rel string, plain []byte, create bool) ([]byte, error) {
	if len(plain) > maxVaultPlain {
		return nil, errors.New("coffre : contenu trop grand")
	}
	m, err := vaultMasterKey(create)
	if err != nil {
		return nil, err
	}
	k, err := identityKey(m, identity)
	if err != nil {
		return nil, err
	}
	defer zero(k)
	blk, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, vaultHeaderLen+len(plain)+vaultTagLen)
	out = append(out, vaultMagic...)
	out = append(out, m.kid[:]...)
	nonce := make([]byte, vaultNonceLen)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out = append(out, nonce...)
	return gcm.Seal(out, nonce, plain, vaultAAD(m.kid, rel)), nil
}

// VaultDecrypt : le clair d'un fichier chiffré CLV1 ; toute erreur est ErrVaultUnreadable (clé absente comprise) : jamais de repli sur le brut.
func VaultDecrypt(identity, rel string, data []byte) ([]byte, error) {
	if len(data) < vaultOverhead || !VaultCipher(data) {
		return nil, ErrVaultUnreadable
	}
	m, err := vaultMasterKey(false)
	if err != nil {
		return nil, ErrVaultUnreadable
	}
	var kid [vaultKidLen]byte
	copy(kid[:], data[len(vaultMagic):])
	if kid != m.kid {
		return nil, ErrVaultUnreadable
	}
	k, err := identityKey(m, identity)
	if err != nil {
		return nil, ErrVaultUnreadable
	}
	defer zero(k)
	blk, err := aes.NewCipher(k)
	if err != nil {
		return nil, ErrVaultUnreadable
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, ErrVaultUnreadable
	}
	nonce := data[len(vaultMagic)+vaultKidLen : vaultHeaderLen]
	plain, err := gcm.Open(nil, nonce, data[vaultHeaderLen:], vaultAAD(kid, rel))
	if err != nil {
		return nil, ErrVaultUnreadable
	}
	return plain, nil
}

// ── lecture et écriture des fichiers du coffre ──────────────────────────────────────────────────────

// vaultRel : (identité, chemin relatif) d'un fichier sous <config>/users/<identité>/vault/ ; ok faux hors d'un coffre.
func vaultRel(vaultDir, p string) (identity, rel string, ok bool) {
	r, err := filepath.Rel(vaultDir, p)
	if err != nil || r == "." || strings.HasPrefix(r, "..") {
		return "", "", false
	}
	return filepath.Base(filepath.Dir(vaultDir)), filepath.ToSlash(r), true
}

// vaultReadFile : octets du fichier p du coffre vaultDir ; un fichier de la liste fermée chiffré (CLV1) est déchiffré, un fichier en clair est rendu tel quel
// (toléré pour la migration). Les contrôles (lien, droits, taille) sont ceux de l'appelant, avant.
func vaultReadFile(vaultDir, p string) ([]byte, error) {
	b, err := os.ReadFile(p)
	if err != nil || !VaultCipher(b) {
		return b, err
	}
	id, rel, ok := vaultRel(vaultDir, p)
	if !ok || !VaultClosedFile(rel) {
		return nil, ErrVaultUnreadable
	}
	return VaultDecrypt(id, rel, b)
}

// vaultWriteFile : écriture atomique 0600 de p ; un fichier de la liste fermée est chiffré. La clé est créée au premier besoin (hub, poste) ; absente en mode
// serveur : refus nommé, jamais d'écriture en clair d'un jeton.
func vaultWriteFile(vaultDir, p string, data []byte) error {
	id, rel, ok := vaultRel(vaultDir, p)
	if !ok || !VaultClosedFile(rel) {
		return writeSecretFile(p, data)
	}
	enc, err := VaultEncrypt(id, rel, data, true)
	if err != nil {
		return err
	}
	return writeSecretFile(p, enc)
}

// vaultMaxFile : taille maximale d'un fichier du coffre de contenu clair plain (chiffré compris).
func vaultMaxFile(plain int64) int64 { return plain + int64(vaultOverhead) }

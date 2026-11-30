package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
)

// Jeton claude de l'utilisateur (contracts/user-backends.md §4, §8, #286) : le jeton de « claude setup-token », collé une fois, gardé dans SON coffre
// (users/<uid>/vault/_claude/token, 0600) — même mécanique que le PAT GitHub. Fourni à toutes ses sessions de projet (stdin, jamais argv) et utilisé
// par le launcher pour lire SA consommation. Jamais réaffiché, jamais dans un journal ni dans l'audit (empreinte seulement).

const (
	claudeVaultDir  = "_claude"
	claudeTokenFile = "token"
	claudeMetaFile  = "meta.json"
	maxClaudeToken  = 512
	// ClaudeTokenOld : âge à partir duquel le jeton est dit « à renouveler » (valable environ 1 an).
	ClaudeTokenOld = 11 * 30 * 24 * time.Hour
)

// claudeTokenInTextRE : un jeton claude dans un texte (sk-ant-…, dont sk-ant-oat01-… de « claude setup-token ») : masqué par ScrubMessage.
var claudeTokenInTextRE = regexp.MustCompile(`sk-ant-[A-Za-z0-9_-]{4,}`)

var claudeTokenRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,512}$`)

// ValidClaudeToken : le jeton a la forme attendue (1 à 512 caractères [A-Za-z0-9_-]).
func ValidClaudeToken(t string) bool { return claudeTokenRE.MatchString(t) }

// claudeUsageBase : point de consommation (remplacé par un faux serveur dans les tests : SetClaudeUsageURLForTest).
var claudeUsageBase atomic.Pointer[string]

func claudeUsageURL() string {
	if p := claudeUsageBase.Load(); p != nil {
		return *p
	}
	return userUsageURL
}

// SetClaudeUsageURLForTest : remplace le point de consommation (tests d'autres paquets) ; rend la restauration.
func SetClaudeUsageURLForTest(u string) (restore func()) {
	old := claudeUsageBase.Swap(&u)
	return func() { claudeUsageBase.Store(old) }
}

// claudeVerifyTimeout : délai de la vérification d'un jeton.
var claudeVerifyTimeout = 5 * time.Second

// claudeUsageCall : GET du point de consommation avec le jeton (en-tête Authorization seulement), aucune redirection suivie. Rend le statut, le corps (≤ 1 Mio)
// et Retry-After ; l'erreur ne dit rien du jeton.
func claudeUsageCall(ctx context.Context, token string) (code int, body []byte, retryAfter string, err error) {
	ctx, cancel := context.WithTimeout(ctx, claudeVerifyTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, claudeUsageURL(), nil)
	if err != nil {
		return 0, nil, "", errors.New("point de consommation injoignable")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("anthropic-beta", "oauth-2025-04-20")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "claude-launcher-ng2")
	cl := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := cl.Do(req)
	if err != nil {
		return 0, nil, "", errors.New("point de consommation injoignable")
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, b, resp.Header.Get("Retry-After"), nil
}

// ClaudeTokenInfo : état du jeton (jamais la valeur).
type ClaudeTokenInfo struct {
	Set    bool      `json:"set"`
	SHA256 string    `json:"sha256,omitempty"`
	Since  time.Time `json:"since,omitempty"`
	// UsageUnreadable : le point de consommation a refusé ce jeton (401/403) à l'enregistrement — typiquement un jeton « setup-token » (inférence seulement,
	// sans la portée de lecture du profil) : enregistré et injecté, mais sa consommation n'est pas lisible par le launcher.
	UsageUnreadable bool `json:"usageUnreadable,omitempty"`
}

type claudeMeta struct {
	Since  string `json:"since"`
	SHA256 string `json:"sha256"`
	Usage  string `json:"usage,omitempty"` // "unreadable" : consommation refusée (401/403) à l'enregistrement
}

// ClaudeStore : le coffre du jeton claude d'UN compte — un utilisateur (users/<uid>/vault) ou un compte admin (admins/<compte>/vault, PA1 : « admin = utilisateur avec
// plus de droits », chacun son jeton). Mêmes fichiers et mêmes règles dans les deux cas.
type ClaudeStore struct {
	vaultDir string
	ensure   func() error
	err      error // coffre indisponible pour ce compte (espace commun de l'admin)
}

// ClaudeStore : le coffre du jeton claude de l'utilisateur de cet espace ; refusé pour l'espace commun de l'admin (utiliser AdminClaudeStore).
func (s Space) ClaudeStore() ClaudeStore {
	if s.Admin {
		return ClaudeStore{err: errors.New("jeton claude : coffre d'un compte (AdminClaudeStore) pour l'admin")}
	}
	return ClaudeStore{vaultDir: s.VaultDir(), ensure: s.Ensure}
}

var adminAccountRE = regexp.MustCompile(`^(github-[1-9][0-9]{0,18}|local-admin)$`)

// AdminAccountOf : le compte admin d'une identité — « github-<id> » (login de auth.admins) ou « local-admin » (admin@local).
func AdminAccountOf(id Identity) (string, error) {
	if id.Role != RoleAdmin {
		return "", errors.New("compte admin attendu")
	}
	if id.Local() {
		return "local-admin", nil
	}
	return ResolveUID(id.Login)
}

// AdminClaudeStore : le coffre du jeton claude d'un compte admin (<config>/admins/<compte>/vault/_claude/) ; les autres réglages de l'espace admin restent communs.
func AdminClaudeStore(account string) ClaudeStore {
	if !adminAccountRE.MatchString(account) {
		return ClaudeStore{err: errors.New("compte admin invalide")}
	}
	root := filepath.Join(Ng2ConfigDir(), "admins", account)
	vault := filepath.Join(root, "vault")
	return ClaudeStore{vaultDir: vault, ensure: func() error {
		for _, d := range []string{filepath.Join(Ng2ConfigDir(), "admins"), root, vault} {
			if err := guardWrite(d); err != nil {
				return err
			}
			if err := os.MkdirAll(d, 0o700); err != nil {
				return fmt.Errorf("compte %s : %w", account, err)
			}
			_ = os.Chmod(d, 0o700)
		}
		return nil
	}}
}

// claudeVault : dossier du jeton (0700), créé si create ; lien symbolique refusé.
func (s ClaudeStore) claudeVault(create bool) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	d := filepath.Join(s.vaultDir, claudeVaultDir)
	if create {
		if err := s.ensure(); err != nil {
			return "", err
		}
		if err := os.MkdirAll(d, 0o700); err != nil {
			return "", fmt.Errorf("coffre : %w", err)
		}
		_ = os.Chmod(d, 0o700)
	}
	if st, err := os.Lstat(d); err == nil && st.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("coffre refusé : lien symbolique")
	}
	return d, nil
}

// ReadClaudeToken : le jeton du coffre (""), ou erreur si le fichier est un lien, trop ouvert ou mal formé (« coffre non conforme »). Réservé au code qui
// l'injecte ou le présente au point de consommation.
func (s ClaudeStore) ReadClaudeToken() (string, error) {
	d, err := s.claudeVault(false)
	if err != nil {
		return "", err
	}
	f := filepath.Join(d, claudeTokenFile)
	st, err := os.Lstat(f)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", errors.New("coffre non conforme : jeton claude illisible")
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() || st.Mode().Perm()&0o077 != 0 || st.Size() > maxClaudeToken+2 {
		return "", errors.New("coffre non conforme : jeton claude refusé (lien, droits trop larges ou taille)")
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return "", errors.New("coffre non conforme : jeton claude illisible")
	}
	t := strings.TrimSpace(string(b))
	if !ValidClaudeToken(t) {
		return "", errors.New("coffre non conforme : forme du jeton claude")
	}
	return t, nil
}

// ClaudeTokenStatus : {set, sha256, since}, jamais la valeur. Un coffre non conforme est dit par l'erreur.
func (s ClaudeStore) ClaudeTokenStatus() (ClaudeTokenInfo, error) {
	t, err := s.ReadClaudeToken()
	if err != nil || t == "" {
		return ClaudeTokenInfo{}, err
	}
	info := ClaudeTokenInfo{Set: true, SHA256: shortSHA(t)}
	if d, derr := s.claudeVault(false); derr == nil {
		mf := filepath.Join(d, claudeMetaFile)
		if st, lerr := os.Lstat(mf); lerr == nil && st.Mode().IsRegular() && st.Mode().Perm()&0o077 == 0 && st.Size() < 4096 { // jamais un lien ni un fichier ouvert
			var m claudeMeta
			if b, rerr := os.ReadFile(mf); rerr == nil && json.Unmarshal(b, &m) == nil {
				if at, perr := time.Parse(time.RFC3339, m.Since); perr == nil {
					info.Since = at
				}
				info.UsageUnreadable = m.Usage == "unreadable"
			}
		}
	}
	return info, nil
}

// ClaudeTokenSet : sonde le jeton auprès du point de consommation PUIS l'écrit dans le coffre (0600, atomique, sous le verrou du coffre). 200 : enregistré ;
// 401/403 : enregistré aussi, marqué « consommation non lisible » (un jeton setup-token est valide pour l'inférence mais refusé par ce point : ne pas le refuser à
// tort) ; autre ou injoignable : « non vérifié », rien d'écrit. Les formes invalides sont refusées.
func (s ClaudeStore) ClaudeTokenSet(ctx context.Context, token string, w SecretWrite) (since time.Time, err error) {
	if !ValidClaudeToken(token) {
		return time.Time{}, errors.New("jeton claude invalide : 1 à 512 caractères parmi lettres, chiffres, « - » et « _ » — rien n'a été enregistré")
	}
	code, _, _, cerr := claudeUsageCall(ctx, token)
	unreadable := false
	switch {
	case cerr != nil || code == 0:
		return time.Time{}, errors.New("point de consommation injoignable : jeton non vérifié, rien n'a été enregistré")
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		unreadable = true
	case code != http.StatusOK:
		return time.Time{}, errors.New("jeton claude non vérifié (point de consommation indisponible), rien n'a été enregistré")
	}
	d, err := s.claudeVault(true)
	if err != nil {
		return time.Time{}, err
	}
	if err := journalSecret("_claude", "token", "set", shortSHA(token), w.Source, w.User); err != nil {
		return time.Time{}, err
	}
	since = time.Now().UTC().Truncate(time.Second)
	meta, _ := json.Marshal(claudeMeta{Since: since.Format(time.RFC3339), SHA256: shortSHA(token), Usage: map[bool]string{true: "unreadable"}[unreadable]})
	err = WithFileLock(filepath.Join(s.vaultDir, vaultLockName), func() error {
		if err := writeSecretFile(filepath.Join(d, claudeTokenFile), []byte(token+"\n")); err != nil {
			return err
		}
		return writeSecretFile(filepath.Join(d, claudeMetaFile), meta)
	})
	if err != nil {
		return time.Time{}, errors.New("écriture du jeton claude impossible")
	}
	return since, nil
}

// ClaudeTokenDelete : supprime le jeton et sa fiche.
func (s ClaudeStore) ClaudeTokenDelete(w SecretWrite) error {
	d, err := s.claudeVault(false)
	if err != nil {
		return err
	}
	if err := journalSecret("_claude", "token", "delete", "", w.Source, w.User); err != nil {
		return err
	}
	for _, n := range []string{claudeTokenFile, claudeMetaFile} {
		if err := os.Remove(filepath.Join(d, n)); err != nil && !os.IsNotExist(err) {
			return errors.New("suppression impossible")
		}
	}
	_ = os.Remove(d)
	return nil
}

// Raccourcis de l'espace d'un utilisateur (la plupart des appelants).
func (s Space) ReadClaudeToken() (string, error) { return s.ClaudeStore().ReadClaudeToken() }
func (s Space) ClaudeTokenStatus() (ClaudeTokenInfo, error) {
	return s.ClaudeStore().ClaudeTokenStatus()
}
func (s Space) ClaudeTokenSet(ctx context.Context, token string, w SecretWrite) (time.Time, error) {
	return s.ClaudeStore().ClaudeTokenSet(ctx, token, w)
}
func (s Space) ClaudeTokenDelete(w SecretWrite) error { return s.ClaudeStore().ClaudeTokenDelete(w) }

// HubClaudeLogin : les identifiants du hub (.credentials.json du .claude commun, obtenus par /login) existent — présence seulement, jamais leur contenu.
func HubClaudeLogin() bool {
	st, err := os.Stat(credentialsPath())
	return err == nil && st.Mode().IsRegular() && st.Size() > 0
}

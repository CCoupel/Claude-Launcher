package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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
	// claudeNoTokenFile : marqueur (projet seulement) « ne transmettre AUCUN jeton claude à ce projet » — claude y demande /login (hotfix v8.2.3).
	claudeNoTokenFile = "notoken"
	maxClaudeToken    = 512
	// ClaudeTokenOld : âge à partir duquel le jeton est dit « à renouveler » (valable environ 1 an).
	ClaudeTokenOld = 11 * 30 * 24 * time.Hour
)

// claudeTokenInTextRE : un jeton claude dans un texte (sk-ant-…, dont sk-ant-oat01-… de « claude setup-token ») : masqué par ScrubMessage.
var claudeTokenInTextRE = regexp.MustCompile(`sk-ant-[A-Za-z0-9_-]{4,}`)

var claudeTokenRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,512}$`)

// ValidClaudeToken : le jeton a la forme attendue (1 à 512 caractères [A-Za-z0-9_-]).
func ValidClaudeToken(t string) bool { return claudeTokenRE.MatchString(t) }

// claudeUsageBase : racine de l'API Anthropic (remplacée par un faux serveur dans les tests : SetClaudeUsageURLForTest).
var claudeUsageBase atomic.Pointer[string]

func claudeAPIBase() string {
	if p := claudeUsageBase.Load(); p != nil {
		return strings.TrimRight(*p, "/")
	}
	return "https://api.anthropic.com"
}

// SetClaudeUsageURLForTest : remplace la racine de l'API (tests d'autres paquets) ; rend la restauration.
func SetClaudeUsageURLForTest(u string) (restore func()) {
	old := claudeUsageBase.Swap(&u)
	return func() { claudeUsageBase.Store(old) }
}

// TokenFingerprint : clé du cache partagé de la consommation — l'empreinte du jeton (jamais la valeur) et le serveur d'API lu (deux serveurs ne partagent rien).
func TokenFingerprint(token string) string { return shortSHA(token) + "@" + claudeAPIBase() }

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
	// jeton d'un projet (#287) : à quel projet il appartient (le dossier ne porte que son identifiant opaque)
	Backend string `json:"backend,omitempty"`
	Project string `json:"project,omitempty"`
}

// ClaudeStore : le coffre du jeton claude d'UNE identité (users/<identité>/vault), admin comprise : mêmes fichiers et mêmes règles.
type ClaudeStore struct {
	vaultDir string
	ensure   func() error
	err      error // coffre indisponible pour ce compte (espace commun de l'admin)
	proj     *claudeProj
}

// claudeProj : le jeton est celui d'un projet (_claude/projects/<pid>/), pas celui du compte (#287).
type claudeProj struct{ pid, backend, project string }

// ProjectClaudeID : identifiant opaque d'un projet dans le coffre — 16 premiers caractères hexadécimaux de SHA-256(<backend> "\x00" <catégorie>/<projet>) : aucun nom de
// projet en clair dans le coffre.
func ProjectClaudeID(backend, cat, name string) string {
	sum := sha256.Sum256([]byte(backend + "\x00" + cat + "/" + name))
	return hex.EncodeToString(sum[:])[:16]
}

// ForProject : le coffre du jeton claude PROPRE au projet (backend, catégorie, nom) du même compte : mêmes fichiers, mêmes règles, mêmes vérifications.
func (s ClaudeStore) ForProject(backend, cat, name string) ClaudeStore {
	s.proj = &claudeProj{pid: ProjectClaudeID(backend, cat, name), backend: backend, project: cat + "/" + name}
	return s
}

// ClaudeProjectStore : le coffre du jeton claude du projet de l'identité.
func (s Identity) ClaudeProjectStore(backend, cat, name string) ClaudeStore {
	return s.ClaudeStore().ForProject(backend, cat, name)
}

// journalName : nom du secret dans le journal des écritures (jamais le nom du projet : son identifiant opaque).
func (s ClaudeStore) journalName() string {
	if s.proj != nil {
		return "project:" + s.proj.pid
	}
	return "token"
}

// ClaudeStore : le coffre du jeton claude de l'identité (<config>/users/<identité>/vault/_claude/).
func (s Identity) ClaudeStore() ClaudeStore {
	return ClaudeStore{vaultDir: s.VaultDir(), ensure: s.Ensure}
}

var adminAccountRE = regexp.MustCompile(`^(github-[1-9][0-9]{0,18}|local-admin)$`)

// AdminAccountOf : le compte admin d'une identité — « github-<id> » (login de auth.admins) ou « local-admin » (admin@local).
func AdminAccountOf(id Principal) (string, error) {
	if id.Role != RoleAdmin {
		return "", errors.New("compte admin attendu")
	}
	if id.Local() {
		return "local-admin", nil
	}
	return ResolveUID(id.Login)
}

// AdminClaudeStore : le coffre du jeton claude d'un compte admin — celui de son identité (<config>/users/<identité>/vault/_claude/), comme pour tout le monde
// (contrat v8 §2 : <config>/admins/<compte>/ n'existe plus).
func AdminClaudeStore(account string) ClaudeStore {
	if !adminAccountRE.MatchString(account) {
		return ClaudeStore{err: errors.New("compte admin invalide")}
	}
	id, err := NewIdentity(account)
	if err != nil {
		return ClaudeStore{err: err}
	}
	return id.ClaudeStore()
}

// claudeVault : dossier du jeton (0700), créé si create ; lien symbolique refusé.
func (s ClaudeStore) claudeVault(create bool) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	d := filepath.Join(s.vaultDir, claudeVaultDir)
	if s.proj != nil {
		d = filepath.Join(d, "projects", s.proj.pid)
	}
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
	if st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() || userVaultPermsChecked && st.Mode().Perm()&0o077 != 0 || st.Size() > vaultMaxFile(maxClaudeToken+2) {
		return "", errors.New("coffre non conforme : jeton claude refusé (lien, droits trop larges ou taille)")
	}
	b, err := vaultReadFile(s.vaultDir, f) // chiffré CLV1 (#279) ou, pendant la migration, en clair
	if errors.Is(err, ErrVaultUnreadable) {
		return "", err
	}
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
		if st, lerr := os.Lstat(mf); lerr == nil && st.Mode().IsRegular() && (!userVaultPermsChecked || st.Mode().Perm()&0o077 == 0) && st.Size() < 4096 { // jamais un lien ni un fichier ouvert
			var m claudeMeta
			if b, rerr := vaultReadFile(s.vaultDir, mf); rerr == nil && json.Unmarshal(b, &m) == nil {
				if at, perr := time.Parse(time.RFC3339, m.Since); perr == nil {
					info.Since = at
				}
				info.UsageUnreadable = m.Usage == "unreadable"
			}
		}
	}
	return info, nil
}

// ClaudeTokenForm : refus nommé de la FORME d'un jeton avant tout appel réseau : une clé API (sk-ant-api…) n'est pas un jeton « claude setup-token » ; tout autre préfixe que sk-ant-oat01- est
// inattendu. "" : forme acceptée.
func ClaudeTokenForm(token string) string {
	switch {
	case strings.HasPrefix(token, "sk-ant-api"):
		return "c'est une clé API, pas un jeton `claude setup-token` : sur ton poste, lance `claude setup-token` et colle le jeton sk-ant-oat01-… — rien n'a été enregistré"
	case !ValidClaudeToken(token) || !strings.HasPrefix(token, "sk-ant-oat01-"):
		return "forme inattendue : attendu sk-ant-oat01-… (jeton de `claude setup-token`, lettres, chiffres, - et _) — rien n'a été enregistré"
	}
	return ""
}

// ClaudeTokenSet : vérifie le jeton par UNE LECTURE de la consommation (requête minimale, en-têtes de limites, ReadClaudeLimits) PUIS l'écrit dans le coffre (0600, atomique, sous le verrou). 200 avec
// les en-têtes de limites : enregistré ; 200 sans eux : refus « ce jeton authentifie claude mais ne donne pas la consommation » ; 401/403 : refus « refusé ou révoqué » ; injoignable ou autre :
// « non vérifié ». Rien n'est écrit sur un refus.
func (s ClaudeStore) ClaudeTokenSet(ctx context.Context, token string, w SecretWrite) (since time.Time, err error) {
	if m := ClaudeTokenForm(token); m != "" {
		return time.Time{}, errors.New(m)
	}
	r := ReadClaudeLimits(ctx, token)
	switch {
	case r.Net:
		return time.Time{}, errors.New("point de consommation injoignable : jeton non vérifié, rien n'a été enregistré")
	case r.Code == http.StatusUnauthorized || r.Code == http.StatusForbidden:
		return time.Time{}, errors.New("jeton claude refusé ou révoqué : recrée-le avec `claude setup-token` — rien n'a été enregistré")
	case r.Code == http.StatusOK && !r.Have:
		return time.Time{}, errors.New("ce jeton authentifie claude mais ne donne pas la consommation — rien n'a été enregistré")
	case r.Code == http.StatusTooManyRequests && r.Have: // limite atteinte : le jeton est valide (la réponse porte ses en-têtes de limites)
	case r.Code != http.StatusOK:
		return time.Time{}, errors.New("jeton claude non vérifié (point de consommation indisponible), rien n'a été enregistré")
	}
	d, err := s.claudeVault(true)
	if err != nil {
		return time.Time{}, err
	}
	if err := journalSecret("_claude", s.journalName(), "set", shortSHA(token), w.Source, w.User); err != nil {
		return time.Time{}, err
	}
	since = time.Now().UTC().Truncate(time.Second)
	cm := claudeMeta{Since: since.Format(time.RFC3339), SHA256: shortSHA(token)}
	if s.proj != nil {
		cm.Backend, cm.Project = s.proj.backend, s.proj.project
	}
	meta, _ := json.Marshal(cm)
	err = WithFileLock(filepath.Join(s.vaultDir, vaultLockName), func() error {
		if err := vaultWriteFile(s.vaultDir, filepath.Join(d, claudeTokenFile), []byte(token+"\n"), true); err != nil {
			return err
		}
		if s.proj != nil { // exclusion mutuelle : un jeton propre au projet remplace « aucun jeton »
			if rerr := os.Remove(filepath.Join(d, claudeNoTokenFile)); rerr != nil && !os.IsNotExist(rerr) {
				return rerr
			}
		}
		return vaultWriteFile(s.vaultDir, filepath.Join(d, claudeMetaFile), meta, true)
	})
	if err != nil {
		return time.Time{}, vaultWriteErr(err, "écriture du jeton claude impossible")
	}
	return since, nil
}

// NoToken : le projet est réglé « aucun jeton claude » (marqueur présent, fichier ordinaire). Toujours faux hors coffre de projet ou en cas d'erreur de lecture.
func (s ClaudeStore) NoToken() bool {
	if s.proj == nil {
		return false
	}
	d, err := s.claudeVault(false)
	if err != nil {
		return false
	}
	st, err := os.Lstat(filepath.Join(d, claudeNoTokenFile))
	return err == nil && st.Mode().IsRegular()
}

// SetNoToken : pose (on) ou retire le réglage « aucun jeton claude » du projet. Poser le réglage supprime le jeton propre du projet (exclusion mutuelle) ;
// le jeton de l'utilisateur n'est plus transmis à ce projet. Idempotent. Refusé hors coffre de projet.
func (s ClaudeStore) SetNoToken(on bool, w SecretWrite) error {
	if s.proj == nil {
		return errors.New("réglage réservé à un projet")
	}
	d, err := s.claudeVault(on)
	if err != nil {
		return err
	}
	action := "notoken-unset"
	if on {
		action = "notoken-set"
	}
	if err := journalSecret("_claude", s.journalName(), action, "", w.Source, w.User); err != nil {
		return err
	}
	err = WithFileLock(filepath.Join(s.vaultDir, vaultLockName), func() error {
		if on {
			for _, n := range []string{claudeTokenFile, claudeMetaFile} {
				if rerr := os.Remove(filepath.Join(d, n)); rerr != nil && !os.IsNotExist(rerr) {
					return errors.New("suppression du jeton du projet impossible")
				}
			}
			return vaultWriteFile(s.vaultDir, filepath.Join(d, claudeNoTokenFile), []byte{}, true)
		}
		if rerr := os.Remove(filepath.Join(d, claudeNoTokenFile)); rerr != nil && !os.IsNotExist(rerr) {
			return rerr
		}
		if os.Remove(d) == nil { // vide : retiré, ainsi que « projects » s'il l'est aussi
			_ = os.Remove(filepath.Dir(d))
		}
		return nil
	})
	if err != nil {
		return vaultWriteErr(err, "écriture du réglage claude du projet impossible")
	}
	return nil
}

// ClaudeTokenDelete : supprime le jeton et sa fiche.
func (s ClaudeStore) ClaudeTokenDelete(w SecretWrite) error {
	d, err := s.claudeVault(false)
	if err != nil {
		return err
	}
	if err := journalSecret("_claude", s.journalName(), "delete", "", w.Source, w.User); err != nil {
		return err
	}
	for _, n := range []string{claudeTokenFile, claudeMetaFile} {
		if err := os.Remove(filepath.Join(d, n)); err != nil && !os.IsNotExist(err) {
			return errors.New("suppression impossible")
		}
	}
	_ = os.Remove(d)
	if s.proj != nil {
		_ = os.Remove(filepath.Dir(d)) // « projects » : retiré avec le dernier jeton de projet
	}
	return nil
}

// Raccourcis de l'espace d'un utilisateur (la plupart des appelants).
func (s Identity) ReadClaudeToken() (string, error) { return s.ClaudeStore().ReadClaudeToken() }
func (s Identity) ClaudeTokenStatus() (ClaudeTokenInfo, error) {
	return s.ClaudeStore().ClaudeTokenStatus()
}
func (s Identity) ClaudeTokenSet(ctx context.Context, token string, w SecretWrite) (time.Time, error) {
	return s.ClaudeStore().ClaudeTokenSet(ctx, token, w)
}
func (s Identity) ClaudeTokenDelete(w SecretWrite) error { return s.ClaudeStore().ClaudeTokenDelete(w) }

// HubClaudeLogin : les identifiants du hub (.credentials.json du .claude commun, obtenus par /login) existent — présence seulement, jamais leur contenu.
func HubClaudeLogin() bool {
	st, err := os.Stat(credentialsPath())
	return err == nil && st.Mode().IsRegular() && st.Size() > 0
}

// ClaudeProjectDelete : supprime le jeton claude du projet (suppression ou purge du projet) ; sans jeton : rien. Idempotent.
func (s Identity) ClaudeProjectDelete(backend, cat, name string, w SecretWrite) error {
	st := s.ClaudeProjectStore(backend, cat, name)
	d, err := st.claudeVault(false)
	if err != nil {
		return err
	}
	if _, serr := os.Lstat(d); serr != nil {
		return nil
	}
	if rerr := os.Remove(filepath.Join(d, claudeNoTokenFile)); rerr != nil && !os.IsNotExist(rerr) { // le réglage « aucun jeton » disparaît avec le projet
		return errors.New("suppression impossible")
	}
	return st.ClaudeTokenDelete(w)
}

// ClaudeProjectMove : le jeton suit le projet déplacé ou renommé — le dossier <pid> est renommé sous le verrou du coffre. Sans jeton : rien. Un dossier cible déjà
// présent n'est jamais écrasé (erreur nommée).
func (s Identity) ClaudeProjectMove(oldBackend, oldCat, oldName, newBackend, newCat, newName string) error {
	from := s.ClaudeProjectStore(oldBackend, oldCat, oldName)
	to := s.ClaudeProjectStore(newBackend, newCat, newName)
	if from.proj.pid == to.proj.pid {
		return nil
	}
	fd, err := from.claudeVault(false)
	if err != nil {
		return err
	}
	if st, serr := os.Lstat(fd); serr != nil || !st.IsDir() {
		return nil
	}
	return WithFileLock(filepath.Join(s.VaultDir(), vaultLockName), func() error {
		td, err := to.claudeVault(true)
		if err != nil {
			return err
		}
		for _, n := range []string{claudeTokenFile, claudeNoTokenFile} {
			if _, serr := os.Lstat(filepath.Join(td, n)); serr == nil {
				return errors.New("un jeton claude existe déjà pour le projet de destination")
			}
		}
		_ = os.Remove(td)
		if from.NoToken() { // le réglage « aucun jeton » suit le projet (il n'y a alors pas de jeton propre : exclusion mutuelle)
			td, err = to.claudeVault(true)
			if err != nil {
				return err
			}
			if err := vaultWriteFile(s.VaultDir(), filepath.Join(td, claudeNoTokenFile), []byte{}, true); err != nil {
				return err
			}
			_ = os.Remove(filepath.Join(fd, claudeNoTokenFile))
			_ = os.Remove(fd)
			return nil
		}
		// fichiers réécrits : l'AAD du chiffré porte le chemin relatif (donc l'identifiant), un simple renommage les rendrait illisibles
		tok, terr := from.ReadClaudeToken()
		if terr != nil || tok == "" {
			return nil // illisible ou absent : rien à suivre (l'ancien dossier est retiré, il ne sert plus)
		}
		info, _ := from.ClaudeTokenStatus()
		cm := claudeMeta{Since: info.Since.UTC().Format(time.RFC3339), SHA256: shortSHA(tok), Backend: newBackend, Project: newCat + "/" + newName}
		if info.Since.IsZero() {
			cm.Since = time.Now().UTC().Format(time.RFC3339)
		}
		if info.UsageUnreadable {
			cm.Usage = "unreadable"
		}
		meta, _ := json.Marshal(cm)
		td, err = to.claudeVault(true)
		if err != nil {
			return err
		}
		if err := vaultWriteFile(s.VaultDir(), filepath.Join(td, claudeTokenFile), []byte(tok+"\n"), true); err != nil {
			return err
		}
		if err := vaultWriteFile(s.VaultDir(), filepath.Join(td, claudeMetaFile), meta, true); err != nil {
			return err
		}
		for _, n := range []string{claudeTokenFile, claudeMetaFile} {
			_ = os.Remove(filepath.Join(fd, n))
		}
		_ = os.Remove(fd)
		return nil
	})
}

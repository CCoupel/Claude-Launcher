package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Jeton GitHub de l'utilisateur (contracts/user-backends.md §8, #281) : PAT du coffre (users/<uid>/vault/_github/token) ou jeton de la connexion
// (en-tête X-Forwarded-Access-Token, EN MÉMOIRE seulement). Même code pour toute identité, admin comprise (v8, #288) : le GITHUB_TOKEN de config.conf n'est plus écrit dans aucun settings.json.

const (
	githubVaultDir  = "_github" // « _ » : hors DNS-1123, aucun backend ne porte ce nom
	githubTokenFile = "token"
	githubMetaFile  = "meta.json"
	maxGithubToken  = 255
)

// githubTokenRE : forme d'un jeton GitHub accepté (PAT classique, fin-grained, jeton d'utilisateur de GitHub App) : 1 à 255 caractères [A-Za-z0-9_].
var githubTokenRE = regexp.MustCompile(`^[A-Za-z0-9_]{1,255}$`)

// ValidGithubToken : le jeton a la forme attendue.
func ValidGithubToken(t string) bool { return githubTokenRE.MatchString(t) }

// githubAPIBase : racine de l'API GitHub ; var : remplacée par un faux serveur dans les tests.
var githubAPIBase = "https://api.github.com"

// githubVerifyTimeout : délai de la vérification d'un PAT.
var githubVerifyTimeout = 5 * time.Second

// ── ScrubMessage : formes de jetons GitHub ──────────────────────────────────────────────────────────

var githubTokenInTextRE = regexp.MustCompile(`(?:gh[pousr]_[A-Za-z0-9_]{8,}|github_pat_[A-Za-z0-9_]{8,})`) // sans \b : « x_ghp_… » (le « _ » est un caractère de mot) est masqué aussi

// ── jeton en mémoire (connexion OAuth) ──────────────────────────────────────────────────────────────

// MemToken : le jeton de la connexion, gardé en mémoire seulement. Aucune méthode de mise en forme ne rend la valeur (journaux, %v, %+v, %#v).
type MemToken struct {
	mu      sync.Mutex
	val     string
	since   time.Time
	expired bool      // preuve d'expiration : GET /user a répondu 401 pour CETTE valeur (#418)
	expires time.Time // échéance annoncée par GitHub (en-tête github-authentication-token-expiration de GET /user), zéro si absente
	checked time.Time // dernier contrôle (au plus un par oauthCheckEvery et par valeur)
}

// oauthCheckEvery : intervalle minimal entre deux contrôles GET /user du jeton de la connexion.
const oauthCheckEvery = 30 * time.Minute

func (m *MemToken) String() string   { return "[jeton masqué]" }
func (m *MemToken) GoString() string { return "[jeton masqué]" }

// Offer : une valeur reçue ; seule la plus récente est gardée, « since » = première réception de CETTE valeur. Une forme invalide est refusée.
func (m *MemToken) Offer(v string, now time.Time) bool {
	if !ValidGithubToken(v) {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.val != v {
		m.val, m.since, m.expired, m.expires, m.checked = v, now, false, time.Time{}, time.Time{}
	}
	return true
}

// Get : la valeur (vide si aucune).
func (m *MemToken) Get() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.val
}

// Clear : efface la valeur (libération de l'instance).
func (m *MemToken) Clear() {
	m.mu.Lock()
	m.val, m.since, m.expired, m.expires, m.checked = "", time.Time{}, false, time.Time{}, time.Time{}
	m.mu.Unlock()
}

// OAuthState : présence, première réception et expiration prouvée ; jamais la valeur. Aucune échéance n'est déduite de l'âge (#418) : oauth2-proxy ne
// transmet pas l'en-tête d'expiration de GitHub, seul un 401 de GET /user prouve l'expiration.
type OAuthState struct {
	Present bool      `json:"present"`
	Since   time.Time `json:"since,omitempty"`
	Expires time.Time `json:"expires,omitempty"` // échéance annoncée par GitHub (zéro : inconnue)
	Expired bool      `json:"expired,omitempty"`
}

// State : état du jeton de la connexion.
func (m *MemToken) State() OAuthState {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.val == "" {
		return OAuthState{}
	}
	return OAuthState{Present: true, Since: m.since, Expires: m.expires, Expired: m.expired || !m.expires.IsZero() && !time.Now().Before(m.expires)}
}

// VerifyDue : un contrôle est dû (jeton présent, pas encore déclaré expiré, dernier contrôle de plus de oauthCheckEvery) ; si oui, le prend (réserve le créneau).
func (m *MemToken) VerifyDue(now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.val == "" || m.expired || now.Sub(m.checked) < oauthCheckEvery {
		return false
	}
	m.checked = now
	return true
}

// VerifyNow : contrôle (GET /user, 5 s) du jeton, après un VerifyDue vrai. 401 : expiré (preuve). Autre réponse ou GitHub injoignable : aucun changement
// (jamais d'expiration déduite d'une erreur).
func (m *MemToken) VerifyNow(ctx context.Context) {
	tok := m.Get()
	if tok == "" {
		return
	}
	status, exp := githubUserStatus(ctx, tok)
	m.mu.Lock()
	if m.val == tok {
		if status == http.StatusUnauthorized {
			m.expired = true
		}
		if t, err := time.Parse("2006-01-02 15:04:05 MST", exp); err == nil {
			m.expires = t
		}
	}
	m.mu.Unlock()
}

// MarkExpired : déclare expirée la valeur courante (preuve obtenue ailleurs).
func (m *MemToken) MarkExpired() {
	m.mu.Lock()
	m.expired = true
	m.mu.Unlock()
}

// githubUserStatus : code HTTP de GET /user pour le jeton (0 : injoignable) et l'en-tête d'expiration. Aucune redirection suivie ; le jeton ne figure que dans Authorization.
func githubUserStatus(ctx context.Context, token string) (int, string) {
	ctx, cancel := context.WithTimeout(ctx, githubVerifyTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, githubAPIBase+"/user", nil)
	if err != nil {
		return 0, ""
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "claude-launcher-ng2")
	resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if err != nil {
		return 0, ""
	}
	resp.Body.Close()
	return resp.StatusCode, strings.TrimSpace(resp.Header.Get("github-authentication-token-expiration"))
}

// AccessTokenFromHeader : valeur de X-Forwarded-Access-Token d'après ses valeurs brutes (auth.md §2). Aucune valeur : ("", "") sans audit ; plusieurs
// valeurs ou forme invalide : ("", raison) — la raison seule est journalisée, jamais la valeur.
func AccessTokenFromHeader(values []string) (token, reason string) {
	switch {
	case len(values) == 0:
		return "", ""
	case len(values) > 1:
		return "", "multiple"
	}
	v := strings.TrimSpace(values[0])
	if v == "" {
		return "", ""
	}
	if !ValidGithubToken(v) {
		return "", "format"
	}
	return v, ""
}

// ── PAT dans le coffre ──────────────────────────────────────────────────────────────────────────────

// PatInfo : état d'un PAT (jamais la valeur) : empreinte courte (8 premiers + 4 derniers caractères hexadécimaux), compte et expiration.
type PatInfo struct {
	Set     bool   `json:"set"`
	SHA256  string `json:"sha256,omitempty"`
	Login   string `json:"login,omitempty"`
	Expires string `json:"expires,omitempty"`
}

type patMeta struct {
	Login   string `json:"login"`
	Expires string `json:"expires,omitempty"`
}

func shortSHA(token string) string {
	sum := sha256.Sum256([]byte(token))
	h := hex.EncodeToString(sum[:])
	return h[:8] + "…" + h[len(h)-4:]
}

// githubVault : dossier du PAT (0700), créé si create ; lien symbolique refusé.
func (s Identity) githubVault(create bool) (string, error) {
	d := filepath.Join(s.VaultDir(), githubVaultDir)
	if create {
		if err := s.Ensure(); err != nil {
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

// readPat : le PAT du coffre (""), ou erreur si le fichier est un lien symbolique ou trop ouvert (« coffre non conforme »).
func (s Identity) readPat() (string, error) {
	d, err := s.githubVault(false)
	if err != nil {
		return "", err
	}
	return s.readPatIn(d)
}

// readPatIn : le PAT du dossier d du coffre (celui de l'identité, ou celui d'un projet — hotfix v8.2.3).
func (s Identity) readPatIn(d string) (string, error) {
	f := filepath.Join(d, githubTokenFile)
	st, err := os.Lstat(f)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", errors.New("coffre non conforme : jeton illisible")
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() || userVaultPermsChecked && st.Mode().Perm()&0o077 != 0 || st.Size() > vaultMaxFile(maxGithubToken+2) {
		return "", errors.New("coffre non conforme : jeton GitHub refusé (lien, droits trop larges ou taille)")
	}
	b, err := vaultReadFile(s.VaultDir(), f) // chiffré CLV1 (#279) ou, pendant la migration, en clair
	if errors.Is(err, ErrVaultUnreadable) {
		return "", err
	}
	if err != nil {
		return "", errors.New("coffre non conforme : jeton illisible")
	}
	t := strings.TrimSpace(string(b))
	if !ValidGithubToken(t) {
		return "", errors.New("coffre non conforme : forme du jeton GitHub")
	}
	return t, nil
}

// PatStatus : état du PAT (jamais la valeur). Un coffre non conforme est dit par l'erreur.
func (s Identity) PatStatus() (PatInfo, error) {
	d, err := s.githubVault(false)
	if err != nil {
		return PatInfo{}, err
	}
	return s.patStatusIn(d)
}

// patStatusIn : PatStatus du dossier d du coffre.
func (s Identity) patStatusIn(d string) (PatInfo, error) {
	t, err := s.readPatIn(d)
	if err != nil || t == "" {
		return PatInfo{}, err
	}
	info := PatInfo{Set: true, SHA256: shortSHA(t)}
	{
		var m patMeta
		mf := filepath.Join(d, githubMetaFile)
		if st, lerr := os.Lstat(mf); lerr == nil && st.Mode().IsRegular() && (!userVaultPermsChecked || st.Mode().Perm()&0o077 == 0) && st.Size() < 4096 { // jamais un lien ni un fichier ouvert
			if b, rerr := vaultReadFile(s.VaultDir(), mf); rerr == nil && json.Unmarshal(b, &m) == nil {
				info.Login, info.Expires = m.Login, m.Expires
			}
		}
	}
	return info, nil
}

// githubIdentity : GET /user — compte du jeton et expiration (en-tête github-authentication-token-expiration). Aucune redirection suivie, 5 s.
// Le jeton ne figure que dans l'en-tête Authorization de la requête.
func githubIdentity(ctx context.Context, token string) (login, expires string, err error) {
	ctx, cancel := context.WithTimeout(ctx, githubVerifyTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, githubAPIBase+"/user", nil)
	if err != nil {
		return "", "", errors.New("GitHub injoignable")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "claude-launcher-ng2")
	cl := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := cl.Do(req)
	if err != nil {
		return "", "", errGithubUnreachable
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return "", "", fmt.Errorf("PAT refusé par GitHub (%d) : jeton invalide ou expiré — rien n'a été enregistré", resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		return "", "", errGithubUnreachable
	}
	var u struct {
		Login string `json:"login"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&u) != nil || u.Login == "" {
		return "", "", errGithubUnreachable
	}
	return u.Login, strings.TrimSpace(resp.Header.Get("github-authentication-token-expiration")), nil
}

var errGithubUnreachable = errors.New("GitHub injoignable : PAT non vérifié, rien n'a été enregistré")

// PatSetResult : réponse de PatSet (jamais le jeton).
type PatSetResult struct {
	Login, Expires, Warning string
}

// PatSet : vérifie le PAT (GET /user) PUIS l'écrit dans le coffre (0600, atomique, sous le verrou du coffre). userLogin : le login de l'utilisateur (un PAT
// d'un autre compte est accepté avec un avertissement, P2). Rien n'est écrit si la vérification échoue.
func (s Identity) PatSet(ctx context.Context, token, userLogin string, w SecretWrite) (PatSetResult, error) {
	if !ValidGithubToken(token) {
		return PatSetResult{}, errors.New("PAT invalide : 1 à 255 caractères parmi lettres, chiffres et « _ » — rien n'a été enregistré")
	}
	login, expires, err := githubIdentity(ctx, token)
	if err != nil {
		return PatSetResult{}, err
	}
	d, err := s.githubVault(true)
	if err != nil {
		return PatSetResult{}, err
	}
	if err := journalSecret("_github", "pat", "set", shortSHA(token), w.Source, w.User); err != nil {
		return PatSetResult{}, err
	}
	meta, _ := json.Marshal(patMeta{Login: login, Expires: expires})
	err = WithFileLock(filepath.Join(s.VaultDir(), vaultLockName), func() error {
		if err := vaultWriteFile(s.VaultDir(), filepath.Join(d, githubTokenFile), []byte(token+"\n"), true); err != nil {
			return err
		}
		return vaultWriteFile(s.VaultDir(), filepath.Join(d, githubMetaFile), meta, true)
	})
	if err != nil {
		return PatSetResult{}, vaultWriteErr(err, "écriture du PAT impossible")
	}
	res := PatSetResult{Login: login, Expires: expires}
	if userLogin != "" && !strings.EqualFold(login, userLogin) {
		res.Warning = "ce PAT appartient au compte " + login + ", pas à " + userLogin + " : tes sessions agiront au nom de ce compte"
	}
	return res, nil
}

// PatDelete : supprime le PAT du coffre.
func (s Identity) PatDelete(w SecretWrite) error {
	d, err := s.githubVault(false)
	if err != nil {
		return err
	}
	if err := journalSecret("_github", "pat", "delete", "", w.Source, w.User); err != nil {
		return err
	}
	for _, n := range []string{githubTokenFile, githubMetaFile} {
		if err := os.Remove(filepath.Join(d, n)); err != nil && !os.IsNotExist(err) {
			return errors.New("suppression impossible")
		}
	}
	_ = os.Remove(d)
	return nil
}

// ── résolution ──────────────────────────────────────────────────────────────────────────────────────

// GithubTokenSource : d'où vient le jeton résolu.
type GithubTokenSource string

const (
	GithubSourceNone  GithubTokenSource = ""
	GithubSourcePAT   GithubTokenSource = "pat"
	GithubSourceOAuth GithubTokenSource = "oauth"
)

// ResolveGithubToken : le jeton à donner aux sessions de l'utilisateur d'après son choix (config.json « github_token », défaut pat). Mode oauth sans jeton :
// aucun jeton (P1), jamais de repli sur le PAT. Coffre non conforme : aucun jeton et l'erreur (« coffre non conforme »).
func (s Identity) ResolveGithubToken(oauth *MemToken) (token string, src GithubTokenSource, err error) {
	st, lerr := s.LoadSettings()
	mode := st.GithubToken
	if lerr != nil || mode == "" {
		mode = GithubTokenPAT
	}
	if mode == GithubTokenOAuth {
		if oauth != nil {
			if st := oauth.State(); st.Present && !st.Expired { // expiré (401 prouvé) : plus injecté
				return oauth.Get(), GithubSourceOAuth, nil
			}
		}
		return "", GithubSourceNone, nil
	}
	t, err := s.readPat()
	if err != nil || t == "" {
		return "", GithubSourceNone, err
	}
	return t, GithubSourcePAT, nil
}

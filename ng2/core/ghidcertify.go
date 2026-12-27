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
	"strings"
	"sync"
	"time"

	"claude-launcher-ng2/internal/tun"
)

// Identité certifiée par GitHub (audit sécurité LOT-1, constat moyen) : un login GitHub renommé puis repris par un autre compte ne doit
// jamais hériter de l'espace de l'ancien titulaire. Quand le jeton de connexion est transmis (X-Forwarded-Access-Token,
// CL_AUTH_PASS_ACCESS_TOKEN=1), l'identifiant numérique vient de GET /user avec CE jeton — identité authentifiée par GitHub, indépendante du
// nom — et il est confronté à l'identifiant mis en cache pour le login. Sans jeton, la résolution par le nom (TTL 24 h) reste en vigueur :
// risque documenté dans contracts/accounts.md §4.

// GithubUserURL : point d'accès de l'identité du porteur d'un jeton (variable : tests).
var GithubUserURL = "https://api.github.com/user"

var (
	// ErrTokenLoginMismatch : le jeton appartient à un autre login que celui annoncé par le proxy (refusé, 401).
	ErrTokenLoginMismatch = errors.New("le jeton de connexion ne correspond pas au login")
	// ErrTokenDenied : GitHub refuse le jeton (401 : autorisation révoquée, jeton expiré) — jamais de repli : refus 401 identité.
	ErrTokenDenied = errors.New("jeton de connexion refusé par GitHub")
	// ErrCertifyUnavailable : l'identité n'a pu être certifiée (API injoignable, limitée, jeton refusé) : repli sur la résolution par le nom.
	ErrCertifyUnavailable = errors.New("certification de l'identité GitHub indisponible")
)

// certifyTTL : durée pendant laquelle l'identité certifiée d'un jeton est gardée en mémoire (clé : empreinte du jeton, jamais le jeton).
var certifyTTL = tun.Of(10 * time.Minute)

const certifyMax = 512

type certEntry struct {
	uid, login string
	at         time.Time
}

var certCache = struct {
	sync.Mutex
	m map[string]certEntry
}{m: map[string]certEntry{}}

// ResetCertifyCacheForTest : vide la mémoire de certification (globale au processus) et la rend vide aussi à la fin du test ; sans elle,
// un test rejoué (-count, -shuffle) trouve le jeton déjà certifié par une exécution précédente et n'appelle plus GET /user (#452).
func ResetCertifyCacheForTest(t interface{ Cleanup(func()) }) {
	reset := func() {
		certCache.Lock()
		certCache.m = map[string]certEntry{}
		certCache.Unlock()
	}
	reset()
	t.Cleanup(reset)
}

// CertifiedUID : espace (« github-<id> ») du porteur du jeton, certifié par GitHub, après vérification que son login est celui annoncé.
func CertifiedUID(login, token string) (string, error) {
	login = strings.ToLower(strings.TrimSpace(login))
	sum := sha256.Sum256([]byte(token))
	key := hex.EncodeToString(sum[:])
	now := ghidNow.Get()()
	certCache.Lock()
	e, ok := certCache.m[key]
	certCache.Unlock()
	if !ok || now.Sub(e.at) >= certifyTTL.Get() {
		var err error
		if e, err = certifyFlight(key, token, now); err != nil {
			return "", err
		}
		certCache.Lock()
		if len(certCache.m) >= certifyMax {
			for k, v := range certCache.m {
				if now.Sub(v.at) >= certifyTTL.Get() {
					delete(certCache.m, k)
				}
			}
			if len(certCache.m) >= certifyMax { // toujours plein : la moitié part, jamais tout
				for k := range certCache.m {
					if len(certCache.m) <= certifyMax/2 {
						break
					}
					delete(certCache.m, k)
				}
			}
		}
		certCache.m[key] = e
		certCache.Unlock()
	}
	if e.login != login {
		return "", fmt.Errorf("%w (%s)", ErrTokenLoginMismatch, login)
	}
	return e.uid, nil
}

func fetchCertified(token string, now time.Time) (certEntry, error) {
	ctx, cancel := context.WithTimeout(context.Background(), ghidTimeout.Get())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, GithubUserURL, nil)
	if err != nil {
		return certEntry{}, fmt.Errorf("%w : %v", ErrCertifyUnavailable, err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "claude-launcher")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return certEntry{}, fmt.Errorf("%w : réseau", ErrCertifyUnavailable)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized { // l'attaquant peut le provoquer (autorisation révoquée) : jamais un repli
		return certEntry{}, ErrTokenDenied
	}
	if resp.StatusCode != http.StatusOK {
		return certEntry{}, fmt.Errorf("%w : %s", ErrCertifyUnavailable, resp.Status)
	}
	var u struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&u); err != nil || u.ID <= 0 || !loginRE.MatchString(u.Login) {
		return certEntry{}, fmt.Errorf("%w : réponse inattendue", ErrCertifyUnavailable)
	}
	return certEntry{uid: UserUID(u.ID), login: strings.ToLower(u.Login), at: now}, nil
}

// CheckCachedLogin : l'identité certifiée uid doit être celle que l'index des logins connaît pour ce login ; sinon le login a été repris
// par un autre compte (ErrLoginReused, refusé jusqu'à l'action de l'administrateur, comme le chemin par le nom).
func CheckCachedLogin(login, uid string) error {
	login = strings.ToLower(strings.TrimSpace(login))
	ghidMu.Lock()
	defer ghidMu.Unlock()
	if ghidBlock[gk(login)] {
		return fmt.Errorf("%w (%s)", ErrLoginReused, login)
	}
	if err := ghidLoad(); err != nil {
		return nil // index illisible : la résolution normale s'en plaindra
	}
	if cur, ok := ghidIdx[login]; ok && UserUID(cur.ID) != uid {
		ghidBlock[gk(login)] = true
		return fmt.Errorf("%w (%s : %s connu, %s certifié)", ErrLoginReused, login, UserUID(cur.ID), uid)
	}
	return nil
}

var certFlights = struct {
	sync.Mutex
	m map[string]*certCall
}{m: map[string]*certCall{}}

type certCall struct {
	done chan struct{}
	e    certEntry
	err  error
}

// certifyFlight : un seul GET /user en vol par jeton (quota de GitHub) ; les appels simultanés attendent son résultat.
func certifyFlight(key, token string, now time.Time) (certEntry, error) {
	certFlights.Lock()
	if c := certFlights.m[key]; c != nil {
		certFlights.Unlock()
		<-c.done
		return c.e, c.err
	}
	c := &certCall{done: make(chan struct{})}
	certFlights.m[key] = c
	certFlights.Unlock()
	c.e, c.err = fetchCertified(token, now)
	certFlights.Lock()
	delete(certFlights.m, key)
	certFlights.Unlock()
	close(c.done)
	return c.e, c.err
}

// LoginInIndex : l'index des logins connaît ce login (il y aurait un espace à hériter par la résolution par le nom).
func LoginInIndex(login string) bool {
	login = strings.ToLower(strings.TrimSpace(login))
	ghidMu.Lock()
	defer ghidMu.Unlock()
	if err := ghidLoad(); err != nil {
		return true // index illisible : dans le doute, refus fermé
	}
	_, ok := ghidIdx[login]
	return ok
}

package desktop

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"html/template"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"claude-launcher-ng2/core"
)

// Page /access-request (contracts/accounts.md §6, maquette M2 B) : servie seulement avec l'inscription ouverte, à une identité
// GitHub valide dont le compte n'est pas actif. Gabarit html/template frontend/access.html (échappement automatique : message
// et motif sont du texte) ; aucun script en ligne (CSP).

const accessCSP = "default-src 'self'; style-src 'self'; script-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"

var (
	accessTplOnce sync.Once
	accessTpl     *template.Template
)

func accessTemplate() *template.Template {
	accessTplOnce.Do(func() {
		assets, _ := fs.Sub(frontendFS, "frontend")
		b, err := fs.ReadFile(assets, "access.html")
		if err != nil {
			return
		}
		accessTpl, _ = template.New("access").Parse(string(b))
	})
	return accessTpl
}

// accessLimiter : plafonds des POST — 5 par heure et par login, 30 par minute en tout (accounts.md §6).
type accessLimiter struct {
	mu      sync.Mutex
	byLogin map[string][]time.Time
	global  []time.Time
}

func prune(ts []time.Time, now time.Time, d time.Duration) []time.Time {
	i := 0
	for i < len(ts) && now.Sub(ts[i]) >= d {
		i++
	}
	return ts[i:]
}

// allow : un POST de plus est-il admis ? global faux : le POST ne compte pas dans le plafond global (compte déjà connu, simple
// redirection) — il reste compté par login. Les entrées échues sont purgées ; table pleine de logins vivants : nouveau login refusé.
func (l *accessLimiter) allow(login string, now time.Time, global bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.byLogin == nil {
		l.byLogin = map[string][]time.Time{}
	}
	if len(l.byLogin) > 4096 {
		for k, ts := range l.byLogin {
			if ts = prune(ts, now, time.Hour); len(ts) == 0 {
				delete(l.byLogin, k)
			} else {
				l.byLogin[k] = ts
			}
		}
	}
	ts := prune(l.byLogin[login], now, time.Hour)
	if _, known := l.byLogin[login]; !known && len(l.byLogin) > 4096 {
		return false
	}
	l.global = prune(l.global, now, time.Minute)
	if len(ts) >= 5 || (global && len(l.global) >= 30) {
		l.byLogin[login] = ts
		return false
	}
	l.byLogin[login] = append(ts, now)
	if global {
		l.global = append(l.global, now)
	}
	return true
}

func isAccessRoute(p string) bool {
	return p == "/access-request" || strings.HasPrefix(p, "/access-request/")
}

// navigation : requête d'une page (le navigateur affiche la réponse), par opposition à un appel d'API.
func navigation(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	return r.Header.Get("Sec-Fetch-Mode") == "navigate" || strings.Contains(r.Header.Get("Accept"), "text/html")
}

type accessPage struct {
	Base, State, Login, Initials, Date, Message, Reason, Version, LogoutURL, CSRF string
}

func (w *webBridge) renderAccess(rw http.ResponseWriter, r *http.Request, code int, state, login string, e core.AccountEntry) {
	base := baseOf(r)
	p := accessPage{Base: base, State: state, Login: login, Version: core.Version(), Message: e.Message, Reason: e.Reason,
		LogoutURL: base + "/oauth2/sign_out?rd=" + url.QueryEscape(base+"/signed-out")}
	if rs := []rune(strings.ToUpper(login)); len(rs) >= 2 {
		p.Initials = string(rs[:2])
	} else {
		p.Initials = string(rs)
	}
	at := e.DecidedAt
	if state == "pending" {
		at = e.RequestedAt
	}
	if !at.IsZero() {
		p.Date = at.UTC().Format("02/01/2006 15:04 UTC")
	}
	if state == "unknown" { // formulaire : jeton CSRF (double envoi : cookie SameSite=Strict limité à la page, et champ caché)
		p.CSRF = newAccessCSRF()
		http.SetCookie(rw, &http.Cookie{Name: accessCSRFCookie, Value: p.CSRF, Path: base + "/access-request", HttpOnly: true,
			SameSite: http.SameSiteStrictMode, Secure: w.public != nil && w.public.HTTPS(), MaxAge: 3600})
	}
	h := rw.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", accessCSP)
	h.Set("Referrer-Policy", "same-origin") // le formulaire de la page envoie ainsi l'origine réelle (et non « null ») à son POST
	t := accessTemplate()
	if t == nil {
		http.Error(rw, "page indisponible", http.StatusInternalServerError)
		return
	}
	rw.WriteHeader(code)
	if r.Method != http.MethodHead {
		_ = t.Execute(rw, p)
	}
}

// accessState : état affiché pour un compte non actif.
func accessState(verdict string, pending int) string {
	if verdict == core.AccountUnknown && pending >= core.MaxPending() {
		return "closed"
	}
	return verdict
}

// serveAccessRoute : /access-request pour un compte sans accès (inscription ouverte) ; rend vrai si la réponse est écrite.
func (w *webBridge) serveAccessRoute(rw http.ResponseWriter, r *http.Request, login, uid string, verdict core.AccountVerdict) bool {
	path := r.URL.Path
	if !isAccessRoute(path) {
		return false
	}
	if path != "/access-request" { // fichiers statiques de la page (feuille de style, compteur de caractères)
		name := strings.TrimPrefix(path, "/access-request/")
		if (name != "access.css" && name != "access.js") || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			http.NotFound(rw, r)
			return true
		}
		assets, _ := fs.Sub(frontendFS, "frontend")
		rw.Header().Set("Cache-Control", "no-store")
		http.FileServer(http.FS(assets)).ServeHTTP(rw, r2path(r, "/"+name))
		return true
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		e, _, _ := w.accounts.Lookup(uid)
		state := accessState(verdict.State, w.accounts.PendingCount())
		w.renderAccess(rw, r, http.StatusOK, state, login, e)
	case http.MethodPost:
		w.postAccessRequest(rw, r, login, uid, verdict)
	default:
		rw.Header().Set("Allow", "GET, HEAD, POST")
		http.Error(rw, "méthode non admise", http.StatusMethodNotAllowed)
	}
	return true
}

func r2path(r *http.Request, p string) *http.Request {
	r2 := r.Clone(r.Context())
	u := *r.URL
	u.Path, u.RawPath = p, ""
	r2.URL = &u
	return r2
}

const accessCSRFCookie = "cl_access_csrf"

// accessPostOrigin : le POST du formulaire vient de la page elle-même. Un formulaire (navigation) dont la page porte « Referrer-Policy:
// no-referrer » envoie « Origin: null » ; la page de demande répond donc « same-origin » (Origin réelle), et pour ne dépendre ni d'un
// en-tête que l'ingress ou le proxy pourraient altérer ni de Sec-Fetch-Site, un « Origin: null » n'est admis qu'avec le jeton CSRF
// (cookie SameSite=Strict + champ caché, comparés). Sec-Fetch-Site, s'il arrive, doit être « same-origin ». Origin réelle : règle commune.
func (w *webBridge) accessPostOrigin(r *http.Request, formToken string) bool {
	if sf := r.Header.Get("Sec-Fetch-Site"); sf != "" && sf != "same-origin" {
		return false
	}
	if r.Header.Get("Origin") == "null" {
		c, err := r.Cookie(accessCSRFCookie)
		return err == nil && len(c.Value) >= 32 && formToken != "" && subtle.ConstantTimeCompare([]byte(c.Value), []byte(formToken)) == 1
	}
	return w.sameOrigin(r)
}

// newAccessCSRF : jeton aléatoire (crypto/rand) posé en cookie et dans le champ caché du formulaire.
func newAccessCSRF() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (w *webBridge) postAccessRequest(rw http.ResponseWriter, r *http.Request, login, uid string, verdict core.AccountVerdict) {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/x-www-form-urlencoded" {
		http.Error(rw, "Content-Type: application/x-www-form-urlencoded attendu", http.StatusUnsupportedMediaType)
		return
	}
	body, _ := io.ReadAll(http.MaxBytesReader(rw, r.Body, 8<<10))
	vals, _ := url.ParseQuery(string(body))
	if !w.accessPostOrigin(r, vals.Get("csrf")) {
		refuse(rw, "origin", "origine refusée")
		return
	}
	if !w.accessRate.allow(login, time.Now(), verdict.State == core.AccountUnknown) {
		w.renderAccess(rw, r, http.StatusTooManyRequests, "toomany", login, core.AccountEntry{})
		return
	}
	if verdict.State != core.AccountUnknown { // une demande par identité : rien ne change
		http.Redirect(rw, r, "/access-request", http.StatusSeeOther)
		return
	}
	user := &core.Principal{Login: login, Role: "none"}
	_, err := w.accounts.Request(uid, login, vals.Get("message"), core.MaxPending())
	switch {
	case core.AccountErrCode(err) == core.AcctErrClosed:
		w.acctAudit(r, user, "request", uid, "", "closed", false, "closed")
		w.renderAccess(rw, r, http.StatusOK, "closed", login, core.AccountEntry{})
	case err != nil:
		rw.Header().Set("Cache-Control", "no-store")
		http.Error(rw, "demande impossible pour le moment", http.StatusServiceUnavailable)
	default:
		w.acctAudit(r, user, "request", uid, "", "", true, "")
		http.Redirect(rw, r, "/access-request", http.StatusSeeOther)
	}
}

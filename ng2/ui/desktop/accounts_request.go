package desktop

import (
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

const accessCSP = "default-src 'self'; style-src 'self'; script-src 'self'; frame-ancestors 'none'"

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

func (l *accessLimiter) allow(login string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.byLogin == nil || len(l.byLogin) > 4096 {
		l.byLogin = map[string][]time.Time{}
	}
	l.global = prune(l.global, now, time.Minute)
	ts := prune(l.byLogin[login], now, time.Hour)
	if len(ts) >= 5 || len(l.global) >= 30 {
		l.byLogin[login] = ts
		return false
	}
	l.byLogin[login] = append(ts, now)
	l.global = append(l.global, now)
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
	Base, State, Login, Initials, Date, Message, Reason, Version, LogoutURL string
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
	h := rw.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", accessCSP)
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

func (w *webBridge) postAccessRequest(rw http.ResponseWriter, r *http.Request, login, uid string, verdict core.AccountVerdict) {
	if sf := r.Header.Get("Sec-Fetch-Site"); (sf != "" && sf != "same-origin") || !w.sameOrigin(r) {
		refuse(rw, "origin", "origine refusée")
		return
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/x-www-form-urlencoded" {
		http.Error(rw, "Content-Type: application/x-www-form-urlencoded attendu", http.StatusUnsupportedMediaType)
		return
	}
	if !w.accessRate.allow(login, time.Now()) {
		w.renderAccess(rw, r, http.StatusTooManyRequests, "toomany", login, core.AccountEntry{})
		return
	}
	body, _ := io.ReadAll(http.MaxBytesReader(rw, r.Body, 8<<10))
	vals, _ := url.ParseQuery(string(body))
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

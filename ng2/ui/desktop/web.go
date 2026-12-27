package desktop

import (
	"bytes"
	"claude-launcher-ng2/internal/tun"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"claude-launcher-ng2/core"
)

// ── Mode web : la même interface dans le navigateur ───────────────────────
//
// « claude-launcher-ng2 desktop --web » sert l'interface (mêmes fichiers que la
// fenêtre Wails) sur 127.0.0.1, protégée par un jeton aléatoire passé dans
// l'URL puis gardé en cookie. Les appels arrivent en POST /api/call, les
// événements partent en flux SSE (/api/events). Sert aux tests (navigateur
// sans tête, Linux sans WebKitGTK) et d'interface de repli sous Linux quand le
// binaire n'est pas compilé avec Wails.

type webBridge struct {
	app   *App
	token string
	// strictHost : l'écoute est sur la boucle locale — l'en-tête Host doit alors
	// désigner 127.0.0.1, localhost ou [::1] (parade au DNS rebinding) ; sinon
	// (adresse explicite hors boucle locale) tous les noms sont admis.
	strictHost bool
	port       string // port d'écoute, "" : inconnu (tests)
	// hosts : noms admis dans l'en-tête Host (serveur de la fenêtre native, #163) ; nil : règle
	// strictHost du mode --web
	hosts map[string]bool
	// public : adresse publique derrière un proxy inverse (#171) ; nil : aucune. Son nom d'hôte est admis dans
	// Host (sur son port), son origine exacte dans Origin, https y rend le cookie Secure. Aucun en-tête
	// X-Forwarded-*, Forwarded ni X-Real-IP n'est lu : le schéma et l'hôte publics ne viennent que de là.
	public *core.PublicURL
	// access : « none » — aucun jeton, aucune session, aucun cookie (LOT-4.4) ; « proxy » — idem, l'identité vient d'oauth2-proxy
	// (v7.0.0) ; "" ou « token » : jeton, session, cookie
	access string
	// mode proxy (v7.0.0, contracts/auth.md) : listes de logins, adresses publiques supplémentaires (CL_WEB_ALT_URLS), journal d'audit
	auth       core.AuthConf
	accessRate accessLimiter         // plafonds des POST /access-request
	accounts   *core.AccountRegistry // registre des comptes (mode proxy, accounts.md) ; nil : listes seules, comme avant la v8.1.0
	alts       []core.PublicURL
	audit      *core.Audit
	// healthSeparate : les sondes sont servies par un port dédié (CL_HEALTH_ADDR) ; l'écoute principale n'en sert plus
	healthSeparate bool

	mu        sync.Mutex           // jeton et sessions (authentification, appels)
	lastStamp time.Time            // dernière date attribuée à une session (strictement croissante : voir stamp)
	sessions  map[string]time.Time // identifiants de session en mémoire → dernier usage (le cookie porte l'un d'eux, jamais le jeton)

	subMu     sync.Mutex // abonnés SSE : jamais tenu en même temps que mu, jamais pendant une attente
	subs      map[chan []byte]bool
	subSess   map[chan []byte]string // session de chaque abonné : fermé avec elle (expiration, éviction, révocation)
	subAcct   map[chan []byte]string // compte admin de chaque abonné de l'App commune (personnalisation de l'état, J3)
	subUID    map[chan []byte]string // identité de chaque abonné (son instance) ; absent : aucun espace (App commune seulement)
	subShell  map[chan []byte]bool   // abonnés qui reçoivent AUSSI les évènements de la coque (App commune) : les admins (capacité server)
	clMu      sync.Mutex             // clients reconnus : valeur du cookie cl_client → identité qui l'a reçue (un cookie copié vers une autre identité est remplacé)
	clOwner   map[string]clientOwner // borné : les plus anciens sont élagués
	subClient map[chan []byte]string // client (navigateur) de chaque abonné : cards et team ne vont qu'aux flux de leur client (#260)
	spaces    spaceHub               // instances d'état d'interface des utilisateurs (spaces.go)
	active    atomic.Int32           // gestionnaires de flux vivants (jusqu'à leur vraie sortie, même retirés de subs)
}

const (
	maxSessions = 64 // au-delà, la plus ancienne est évincée
)

// sessionIdle : durée d'inactivité au-delà de laquelle une session expire (variable : tests).
var sessionIdle = tun.Of(8 * time.Hour)

// maxSubscribers : plafond de flux d'évènements ouverts (un navigateur en ouvre un) ; variable : tests.
var maxSubscribers = tun.Of(32)

// sseWriteTimeout : échéance de chaque envoi d'évènement ; au-delà (connexion figée) le flux est fermé.
var sseWriteTimeout = tun.Of(10 * time.Second)

// noToken : aucun jeton, aucune session ni cookie du launcher (modes « none » et « proxy »).
func (w *webBridge) noToken() bool {
	return w.access == core.AccessNone || w.access == core.AccessProxy
}

// matchesPublic : l'en-tête Host désigne l'adresse publique principale ou l'une des adresses supplémentaires.
func (w *webBridge) matchesPublic(host string) bool {
	if w.public != nil && w.public.MatchesHost(host) {
		return true
	}
	for _, a := range w.alts {
		if a.MatchesHost(host) {
			return true
		}
	}
	return false
}

// baseFor : sous-chemin public (base) de l'adresse publique dont l'hôte est celui de la requête ; "" : racine (hôte interne,
// loopback, hub). contracts/auth.md §9.
func (w *webBridge) baseFor(host string) string {
	if w.public != nil && w.public.MatchesHost(host) {
		return w.public.Base
	}
	for _, a := range w.alts {
		if a.MatchesHost(host) {
			return a.Base
		}
	}
	return ""
}

type baseKey struct{}

// baseOf : base de la requête (posée par secured ; "" si aucune).
func baseOf(r *http.Request) string {
	b, _ := r.Context().Value(baseKey{}).(string)
	return b
}

// baseWriter : remet la base dans tout « Location » absolu-chemin émis par le routeur ou un gestionnaire (redirections de
// http.Redirect, de ServeMux, du serveur de fichiers) : le launcher travaille sans la base, le navigateur la voit.
type baseWriter struct {
	http.ResponseWriter
	base string
}

func (b *baseWriter) WriteHeader(code int) {
	if loc := b.Header().Get("Location"); strings.HasPrefix(loc, "/") && !strings.HasPrefix(loc, "//") && !strings.HasPrefix(loc, b.base+"/") {
		b.Header().Set("Location", b.base+loc)
	}
	b.ResponseWriter.WriteHeader(code)
}

func (b *baseWriter) Flush() {
	if f, ok := b.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (b *baseWriter) Unwrap() http.ResponseWriter { return b.ResponseWriter }

var (
	reBaseTag = regexp.MustCompile(`(?i)<base\s[^>]*>`)
	reHeadTag = regexp.MustCompile(`(?i)<head[^>]*>`)
)

// injectBase : <base href="<base>/"> inséré dans la page HTML (après <head>, sinon en tête) ; un <base> existant est remplacé.
func injectBase(page []byte, base string) []byte {
	tag := []byte(`<base href="` + base + `/">`)
	if reBaseTag.Match(page) {
		return reBaseTag.ReplaceAll(page, tag)
	}
	if i := reHeadTag.FindIndex(page); i != nil {
		return append(append(append([]byte{}, page[:i[1]]...), tag...), page[i[1]:]...)
	}
	return append(append([]byte{}, tag...), page...)
}

// adminShellMethods : méthodes que l'admin garde sur la coque (App commune) : l'Administration (configuration de la plateforme, secrets et test des backends de la plateforme).
var adminShellMethods = map[string]bool{
	"configFiles": true, "configOpen": true, "configValidate": true, "configSave": true, "configModel": true, "configApply": true,
	"backendSecretSet": true, "backendSecretGet": true, "backendSecretDelete": true, "backendTest": true, "backendKnownHostsSet": true, "backendHostScan": true,
	"setTheme":          true,                                                                                // thème de la barre de titre de la fenêtre NATIVE : la règle d'origine par appel (DispatchFrom) le refuse à un client web ; jamais servi par l'instance à l'admin
	"claudeTokenStatus": true, "claudeTokenSet": true, "claudeTokenDelete": true, "claudeUsageRefresh": true, // jeton Claude du compte : repli sur les identifiants du hub (adminclaude.go), mutualisé plus tard
}

// instanceServes : la méthode est traitée par l'instance de l'identité. Sans la capacité server : toujours (les méthodes hors de userMethods y sont refusées).
// Avec elle : les méthodes de userMethods, sauf les écrans d'Administration ; les autres (méthodes server) vont à la coque.
func instanceServes(sp core.Identity, method string, args json.RawMessage) bool {
	if !sp.IsAdmin() {
		return true
	}
	if backendsScreen(sp, method, args) { // page « Backends » : le backends.yaml de l'IDENTITÉ, même code pour tous (v8) — jamais celui de la plateforme
		return true
	}
	return userMethods[method] && !adminShellMethods[method]
}

// shellForeignProject : les méthodes de la coque (adminShellMethods) résolvent un projet dans l'espace de l'identité du POSTE (App.configProject). Un autre compte à capacité
// admin n'a pas les projets `host/…` du poste (même règle que l'ouverture d'un projet `host` : identité du poste) : tout « path » de projet lui est refusé, nommément.
// Ses fichiers globaux (sans path) restent servis. Rend le motif du refus, "" si l'appel est permis.
func shellForeignProject(sp core.Identity, method string, args json.RawMessage) string {
	if sp.ID == core.StationIdentity().ID || !adminShellMethods[method] {
		return ""
	}
	var in struct{ Path string }
	if json.Unmarshal(args, &in) == nil && in.Path != "" {
		return "projet de l'hôte réservé à l'identité du poste"
	}
	return ""
}

// backendsScreen : l'appel vise la page « Backends » de l'IDENTITÉ : éditeur de SON backends.yaml, et secrets / test d'un backend qui n'est pas déclaré par la plateforme.
// Les secrets et le test d'un backend de la PLATEFORME (clés ssh, kubeconfig, known_hosts du hub) restent à la coque : l'admin garde ces capacités (le fichier de la
// plateforme, lui, ne s'édite plus dans l'interface).
func backendsScreen(sp core.Identity, method string, args json.RawMessage) bool {
	switch method {
	case "backendSecretSet", "backendSecretGet", "backendSecretDelete", "backendTest", "backendKnownHostsSet", "backendHostScan":
		var in struct {
			Backend json.RawMessage `json:"backend"`
		}
		if json.Unmarshal(args, &in) != nil {
			return false
		}
		name := ""
		if json.Unmarshal(in.Backend, &name) != nil { // backendTest : un objet {name, …}
			var o struct{ Name string }
			_ = json.Unmarshal(in.Backend, &o)
			name = o.Name
		}
		_, platform := sp.BackendScope(name)
		return !platform
	case "configOpen", "configValidate", "configSave", "configModel", "configApply", "secretReveal": // secretReveal : même routage — jamais la valeur masquée de la PLATEFORME pour un réglage de l'identité
		var in struct{ Kind, Space string }
		if json.Unmarshal(args, &in) != nil {
			return false
		}
		k := core.ConfigKind(in.Kind)
		// #450 : « Mes paramètres › Launcher » (space: "me") d'un compte admin = ses réglages d'IDENTITÉ (config.json › conf, env.yaml commun), comme pour un utilisateur — c'est ce que
		// lisent ses projets. Sans `space` (page « Plateforme ») : le config.conf de la plateforme, par la coque. Identité du poste : inchangé (ses projets natifs lisent le config.conf).
		me := in.Space == "me" && userKindServed(k) && sp.ID != core.StationIdentity().ID
		if method == "secretReveal" {
			return me
		}
		return k == core.ConfBackends || me
	}
	return false
}

type ctxKey struct{}
type spaceKey struct{}

// spaceOf : espace de la requête (mode proxy : celui de l'identité) ; l'espace de l'admin ailleurs.
func spaceOf(r *http.Request) core.Identity {
	if sp, ok := r.Context().Value(spaceKey{}).(core.Identity); ok {
		return sp
	}
	return core.StationIdentity()
}

// identityOf : identité posée par le contrôle du mode proxy (nil ailleurs).
func identityOf(r *http.Request) *core.Principal {
	id, _ := r.Context().Value(ctxKey{}).(*core.Principal)
	return id
}

// setToken : nouveau jeton ; sessions et flux ouverts révoqués.
func (w *webBridge) setToken(t string) {
	w.mu.Lock()
	w.token = t
	w.mu.Unlock()
	w.revokeAll()
}

func (w *webBridge) tokenNow() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.token
}

// revokeAll : sessions oubliées, flux d'évènements fermés (les navigateurs doivent se ré-amorcer).
func (w *webBridge) revokeAll() {
	w.mu.Lock()
	w.sessions = nil
	w.mu.Unlock()
	w.closeAll()
}

// cookieName : « cl_session_<port> » — un cookie ne distingue pas les ports d'un même hôte, le
// nom évite les collisions entre deux serveurs de l'interface de la machine.
func (w *webBridge) cookieName(r *http.Request) string {
	// adresse publique en https : préfixe __Host- (le navigateur exige Secure, Path=/ et aucun Domain : un
	// cookie posé par un sous-domaine voisin ne peut pas le remplacer)
	prefix := ""
	if w.public != nil && w.public.HTTPS() {
		prefix = "__Host-"
	}
	port := w.port
	if port == "" {
		if _, p, err := net.SplitHostPort(r.Host); err == nil {
			port = p
		}
	}
	if port == "" {
		return prefix + "cl_session"
	}
	return prefix + "cl_session_" + port
}

func (w *webBridge) newSession() string {
	id := newToken() + newToken()
	now := time.Now()
	var gone []string
	w.mu.Lock()
	if w.sessions == nil {
		w.sessions = map[string]time.Time{}
	}
	for k, at := range w.sessions { // expirées d'abord
		if now.Sub(at) > sessionIdle.Get() {
			delete(w.sessions, k)
			gone = append(gone, k)
		}
	}
	for len(w.sessions) >= maxSessions { // puis la plus ancienne
		oldest, oldAt := "", now
		for k, at := range w.sessions {
			if oldest == "" || at.Before(oldAt) {
				oldest, oldAt = k, at
			}
		}
		delete(w.sessions, oldest)
		gone = append(gone, oldest)
	}
	w.sessions[id] = w.stamp(now)
	w.mu.Unlock()
	w.dropSubs(gone...) // les flux des sessions perdues sont fermés (verrous pris l'un après l'autre)
	return id
}

// stamp : date d'usage d'une session, STRICTEMENT croissante (w.mu tenu). L'horloge de Windows a une résolution de
// l'ordre de la milliseconde (et plus) : des sessions amorcées dans le même pas portaient la même date, et l'éviction
// de « la plus ancienne » choisissait au hasard parmi elles — une session récente partait, l'ancienne restait, son
// flux d'évènements restait ouvert (#224).
func (w *webBridge) stamp(now time.Time) time.Time {
	if !now.After(w.lastStamp) {
		now = w.lastStamp.Add(time.Nanosecond)
	}
	w.lastStamp = now
	return now
}

// sessionAlive : la session existe et n'a pas expiré — sans la prolonger (un flux ouvert n'est pas une activité).
func (w *webBridge) sessionAlive(id string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	at, ok := w.sessions[id]
	return ok && time.Since(at) <= sessionIdle.Get()
}

// dropUID : ferme tous les flux de l'identité uid.
func (w *webBridge) dropUID(uid string) {
	w.subMu.Lock()
	defer w.subMu.Unlock()
	for ch, u := range w.subUID {
		if u == uid && w.subs[ch] {
			delete(w.subs, ch)
			delete(w.subSess, ch)
			delete(w.subUID, ch)
			delete(w.subShell, ch)
			delete(w.subClient, ch)
			close(ch)
		}
	}
}

// dropSubs : ferme les flux rattachés aux sessions ids.
func (w *webBridge) dropSubs(ids ...string) {
	if len(ids) == 0 {
		return
	}
	gone := map[string]bool{}
	for _, id := range ids {
		gone[id] = true
	}
	w.subMu.Lock()
	defer w.subMu.Unlock()
	for ch, id := range w.subSess {
		if gone[id] && w.subs[ch] {
			delete(w.subs, ch)
			delete(w.subSess, ch)
			delete(w.subUID, ch)
			delete(w.subShell, ch)
			delete(w.subClient, ch)
			close(ch)
		}
	}
}

// checkEvery : période de contrôle de la session d'un flux ouvert (courte si l'inactivité tolérée l'est).
func checkEvery() time.Duration {
	d := sessionIdle.Get() / 4
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	if d < 20*time.Millisecond {
		d = 20 * time.Millisecond
	}
	return d
}

// validSession : la session existe et n'a pas expiré ; chaque usage la prolonge.
func (w *webBridge) validSession(id string) bool {
	now := time.Now()
	w.mu.Lock()
	defer w.mu.Unlock()
	at, ok := w.sessions[id]
	if !ok {
		return false
	}
	if now.Sub(at) > sessionIdle.Get() {
		delete(w.sessions, id)
		return false
	}
	w.sessions[id] = w.stamp(now)
	return true
}

func newToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// attachAdminSub : résout le compte admin du flux (le premier appel peut interroger GitHub) puis l'inscrit ; le flux compte alors comme client actif de ce compte.
func (w *webBridge) attachAdminSub(ch chan []byte, id core.Principal) {
	w.app.changed() // l'état part DÈS l'ouverture du flux (commun) : la résolution du compte (API GitHub, lente ou en échec) ne retarde ni n'empêche son premier état (#360)
	acc, err := core.AdminAccountOf(id)
	if err != nil {
		return
	}
	proxy := w.app.adminAcct(acc)
	w.subMu.Lock()
	if !w.subs[ch] {
		w.subMu.Unlock()
		return
	}
	if w.subAcct == nil {
		w.subAcct = map[chan []byte]string{}
	}
	w.subAcct[ch] = acc
	w.subMu.Unlock()
	proxy.clients.Add(1)
	w.app.changed() // l'état suivant porte déjà SA consommation
	go func() {
		for { // le flux fini, le compte n'a plus ce client
			time.Sleep(time.Second)
			w.subMu.Lock()
			alive := w.subs[ch]
			if !alive {
				delete(w.subAcct, ch)
			}
			w.subMu.Unlock()
			if !alive {
				proxy.clients.Add(-1)
				return
			}
		}
	}()
}

// emit : évènement à chaque abonné, sans attente — un client dont le tampon est plein est abandonné
// (il se reconnecte) : ni l'émission, ni l'authentification, ni les autres abonnés n'attendent un client lent.
func (w *webBridge) emit(name string, data any) {
	b, err := json.Marshal(map[string]any{"name": name, "data": data})
	if err != nil {
		return
	}
	w.sendTo("", b)
}

// space : l'instance de l'identité sp — celle de l'App pour l'identité du poste (UNE instance : fenêtre native et navigateur partagent onglets, état et évènements), celle du serveur sinon.
func (w *webBridge) space(sp core.Identity, login string) *userSpace {
	if w.app != nil && sp.ID == core.StationIdentity().ID {
		return w.app.local.get(sp, login)
	}
	return w.spaces.get(sp, login)
}

// emitTo : évènement aux seuls flux de l'espace uid (instance d'un utilisateur) — jamais à l'App commune ni aux autres.
func (w *webBridge) emitTo(uid, name string, data any) {
	b, err := json.Marshal(map[string]any{"name": name, "data": data})
	if err != nil {
		return
	}
	w.sendTo(uid, b)
}

// sendTo : b aux abonnés de l'espace uid (« » : l'App commune, c'est-à-dire l'admin et les modes sans identité).
// Un `state` de la coque (uid « ») n'est jamais livré tel quel à l'abonné d'une AUTRE identité que celle du poste : il porte les lignes et les alertes du poste
// (#392) ; cet abonné reçoit le snapshot de SON espace complété des champs de la coque. Le calcul se fait hors du verrou des abonnés.
func (w *webBridge) sendTo(uid string, b []byte) {
	shellState := uid == "" && w.app != nil && isStateEvent(b)
	station := core.StationIdentity().ID
	var foreign map[string][]byte // uid d'un abonné d'une autre identité que le poste → son état (calculé hors verrou) ; alloué pour un `state` de la coque seulement
	if shellState {
		foreign = map[string][]byte{}
		var uids []string
		w.subMu.Lock()
		for ch := range w.subs {
			if u := w.subUID[ch]; u != "" && u != station && w.subShell[ch] {
				if _, seen := foreign[u]; !seen {
					foreign[u] = nil
					uids = append(uids, u)
				}
			}
		}
		w.subMu.Unlock()
		// en parallèle : les 500 ms bornées de chaque espace ne s'additionnent pas dans la goroutine d'émission (une identité lente ne retarde que son propre état)
		var wg sync.WaitGroup
		var mu sync.Mutex
		for _, u := range uids {
			wg.Add(1)
			go func() {
				defer wg.Done()
				st := w.foreignShellState(u, b)
				mu.Lock()
				foreign[u] = st
				mu.Unlock()
			}()
		}
		wg.Wait()
	}
	// #417 : le `state` PROPRE d'une identité autre que celle du poste (émis par son espace) porte « — » comme `tpl` ; l'abonné de la coque (admin) le reçoit complété des champs de
	// la coque, comme foreignShellState — sinon le `tpl` alterne entre les deux flux. Calculé hors du verrou des abonnés, seulement s'il existe un abonné de la coque pour cette identité.
	var ownShell []byte
	if uid != "" && uid != station && w.app != nil && isStateEvent(b) {
		w.subMu.Lock()
		has := false
		for ch := range w.subs {
			if w.subUID[ch] == uid && w.subShell[ch] {
				has = true
				break
			}
		}
		w.subMu.Unlock()
		if has {
			ownShell = w.overlayOwnState(b)
		}
	}
	w.subMu.Lock()
	defer w.subMu.Unlock()
	per := map[string][]byte{} // état personnalisé par compte admin (J3), calculé une fois par compte
	for ch := range w.subs {
		if w.subUID[ch] != uid && !(uid == "" && w.subShell[ch]) {
			continue
		}
		base := b
		if ownShell != nil && w.subShell[ch] {
			base = ownShell
		}
		if shellState && w.subUID[ch] != "" && w.subUID[ch] != station {
			// jamais l'état du POSTE à une autre identité : état propre introuvable (espace absent, sérialisation, abonné inscrit entre-temps) → rien
			f := foreign[w.subUID[ch]]
			if f == nil {
				continue
			}
			base = f
		}
		out := base
		if uid == "" && w.app != nil {
			if acc := w.subAcct[ch]; acc != "" {
				key := acc + "\x00" + w.subUID[ch]
				p, ok := per[key]
				if !ok {
					p = w.app.personalizeState(base, acc)
					per[key] = p
				}
				out = p
			}
		}
		select {
		case ch <- out:
		default:
			delete(w.subs, ch)
			delete(w.subSess, ch)
			delete(w.subUID, ch)
			delete(w.subShell, ch)
			delete(w.subClient, ch)
			close(ch)
		}
	}
}

// isStateEvent : l'évènement sérialisé est un `state` (json.Marshal d'une map trie les clés : « name » est en tête ou en queue selon les autres clés).
func isStateEvent(b []byte) bool {
	return bytes.HasPrefix(b, []byte(`{"name":"state"`)) || bytes.HasSuffix(b, []byte(`,"name":"state"}`))
}

// overlayOwnState : le `state` propre d'une identité (b) complété des champs de la coque (shellOverlay) ; nil : illisible, l'état est livré tel quel.
func (w *webBridge) overlayOwnState(b []byte) []byte {
	var ev struct {
		Name string       `json:"name"`
		Data userSnapshot `json:"data"`
	}
	if json.Unmarshal(b, &ev) != nil {
		return nil
	}
	w.app.shellOverlay(&ev.Data)
	out, err := json.Marshal(map[string]any{"name": "state", "data": ev.Data})
	if err != nil {
		return nil
	}
	return out
}

// foreignShellState : le `state` de la coque (b) pour l'identité uid, autre que celle du poste : le snapshot de son espace + les champs propres à la coque. nil : repli sur b
// (espace absent ; jamais un état vide).
func (w *webBridge) foreignShellState(uid string, b []byte) []byte {
	u := w.spaces.peek(uid)
	if u == nil || w.app == nil {
		return nil
	}
	s := u.snapshotBounded(emitRowsWait)
	w.app.shellOverlay(&s)
	out, err := json.Marshal(map[string]any{"name": "state", "data": s})
	if err != nil {
		return nil
	}
	return out
}

// authorized : cookie, ou — pour la page d'amorçage seulement (allowQuery) —
// jeton de l'URL. Les appels (/api/call, /api/events) n'acceptent que le cookie :
// le jeton d'une URL traîne dans l'historique, les journaux et l'en-tête Referer.
func (w *webBridge) authorized(r *http.Request, allowQuery bool) bool {
	if w.noToken() { // aucun jeton : l'accès repose sur l'écoute, l'Ingress et les contrôles Host / origine / JSON
		return true
	}
	if c, err := r.Cookie(w.cookieName(r)); err == nil && c.Value != "" && w.validSession(c.Value) {
		return true
	}
	return allowQuery && subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("t")), []byte(w.tokenNow())) == 1
}

// sameOrigin : refuse un appel dont l'en-tête Origin, s'il est présent, n'est pas
// celui du serveur (même schéma, hôte et port). Une page d'un autre port de la
// machine — serveur de maquettes, serveur de développement d'un projet — est du
// même « site » : SameSite=Strict ne la retient pas.
func (w *webBridge) sameOrigin(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "cross-site": // le navigateur déclare une requête d'un autre site : refusée (les deux modes)
		return false
	case "same-site": // un autre sous-domaine du même site : refusé en mode « none » (aucun jeton ne le distingue)
		if w.noToken() {
			return false
		}
	} // same-origin, none (navigation de l'utilisateur) ou absent : règles habituelles (Origin, corps JSON)
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	if w.public != nil && w.public.MatchesHost(r.Host) { // hôte public : l'origine de l'adresse publique, exactement
		return strings.EqualFold(o, w.public.Origin)
	}
	for _, a := range w.alts { // autre adresse publique (CL_WEB_ALT_URLS) : son origine exacte
		if a.MatchesHost(r.Host) {
			return strings.EqualFold(o, a.Origin)
		}
	}
	return strings.EqualFold(o, "http://"+r.Host)
}

// jsonRequest : le corps est annoncé en JSON. Une requête « simple » (text/plain,
// formulaire) n'a pas de pré-requête CORS : elle part sans contrôle du navigateur.
func jsonRequest(r *http.Request) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mt == "application/json"
}

// hostOK : l'en-tête Host désigne bien la boucle locale (et le port d'écoute).
func (w *webBridge) hostOK(r *http.Request) bool {
	if w.matchesPublic(r.Host) { // nom d'une adresse publique, sur son port
		return true
	}
	if w.hosts != nil {
		return w.hostAllowed(r)
	}
	if !w.strictHost {
		return true
	}
	h, port, err := net.SplitHostPort(r.Host)
	if err != nil { // sans port : « localhost »
		h, port = strings.Trim(r.Host, "[]"), ""
	}
	switch strings.ToLower(h) {
	case "127.0.0.1", "localhost", "::1":
	default:
		return false
	}
	return port == "" || w.port == "" || port == w.port
}

// secured : contrôle de l'en-tête Host et en-têtes de sécurité de toutes les réponses.
func (w *webBridge) secured(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		// sondes du cluster : sans session, SANS contrôle de Host (elles appellent l'adresse du pod), et sans aucune
		// information (ni version, ni nom, ni état des projets)
		if !w.healthSeparate && w.isHealth(r) {
			w.serveHealth(rw, r)
			return
		}
		if !w.hostOK(r) {
			refuse(rw, "host", "hôte refusé")
			return
		}
		// sous-chemin public (contracts/auth.md §9) : la base de l'hôte de la requête est retirée avant le routeur (le proxy ne la
		// retire jamais), les « Location » la retrouvent ; hors de la base : 404 ; la base seule : 308 vers « <base>/ »
		if base := w.baseFor(r.Host); base != "" {
			p := r.URL.Path
			switch {
			case p == base:
				loc := base + "/"
				if r.URL.RawQuery != "" {
					loc += "?" + r.URL.RawQuery
				}
				http.Redirect(rw, r, loc, http.StatusPermanentRedirect)
				return
			case strings.HasPrefix(p, base+"/"):
				u := *r.URL
				u.Path = p[len(base):]
				if u.RawPath != "" {
					if strings.HasPrefix(u.RawPath, base+"/") {
						u.RawPath = u.RawPath[len(base):]
					} else {
						u.RawPath = ""
					}
				}
				r2 := r.WithContext(context.WithValue(r.Context(), baseKey{}, base))
				r2.URL = &u
				r = r2
				rw = &baseWriter{ResponseWriter: rw, base: base}
			default:
				http.NotFound(rw, r)
				return
			}
		}
		h := rw.Header()
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		accessTokens := r.Header.Values("X-Forwarded-Access-Token") // jeton de la connexion (#281) : lu une fois, jamais gardé dans la requête
		r.Header.Del("X-Forwarded-Access-Token")
		if w.access == core.AccessProxy && !publicStatic(r) { // identité exigée partout sauf santé, /signed-out et /too-many
			// seul le sidecar (même espace réseau que le pod) est un client : toute autre source est refusée à CHAQUE requête
			if !loopbackSource(r.RemoteAddr) {
				w.auditDeny(r, "", http.StatusForbidden)
				rw.Header().Set("X-Launcher-Refusal", "source")
				http.Error(rw, "source refusée", http.StatusForbidden)
				return
			}
			id, why := w.auth.Identify(r.Header.Values("X-Forwarded-User"), r.Host)
			if why == core.RefusalUser && w.accounts != nil { // login non listé : le registre décide (accounts.md §4)
				if login, ok := w.auth.AccountCandidate(r.Header.Values("X-Forwarded-User")); ok {
					p, refused := w.registryDecision(rw, r, login, accessTokens)
					if refused {
						return
					}
					id, why = p, ""
				}
			}
			if why != "" {
				code := http.StatusUnauthorized
				if why == core.RefusalUser {
					code = http.StatusForbidden
				}
				w.auditDeny(r, strings.TrimSpace(r.Header.Get("X-Forwarded-User")), code)
				refuseIdentity(rw, why)
				return
			}
			if core.RegistrationOpen() && r.URL.Path == "/access-request" { // compte actif, listé ou local : rien à demander
				http.Redirect(rw, r, "/", http.StatusSeeOther)
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, &id))
			// espace de l'identité : l'identifiant numérique GitHub d'un utilisateur est résolu (puis mis en cache) ; un login
			// repris par un autre compte est refusé (401 + audit) jusqu'à l'action de l'admin
			sp, err := core.IdentityOf(id)
			switch {
			case errors.Is(err, core.ErrLoginReused):
				w.auditDeny(r, id.Login, http.StatusUnauthorized)
				refuseIdentity(rw, core.RefusalIdentity)
				return
			case err != nil:
				w.auditDeny(r, id.Login, http.StatusServiceUnavailable)
				rw.Header().Set("Cache-Control", "no-store")
				http.Error(rw, "espace indisponible : identifiant GitHub introuvable", http.StatusServiceUnavailable)
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), spaceKey{}, sp))
			w.captureAccessToken(r, id, sp, accessTokens)
		}
		next.ServeHTTP(rw, r)
	})
}

// registryDecision : décision du registre pour un login non listé. refused vrai : la réponse (page de demande, redirection, 401, 403 ou
// 503) est écrite. Le login n'est jamais écrit dans users/index.json tant que le compte n'est pas actif (ResolveUIDTransient).
var errCertifyDown = errors.New("identité GitHub non certifiable")

func (w *webBridge) registryDecision(rw http.ResponseWriter, r *http.Request, login string, accessTokens []string) (core.Principal, bool) {
	tok := ""
	if githubPassAccessToken() {
		tok, _ = core.AccessTokenFromHeader(accessTokens)
	}
	uid, err := "", error(nil)
	if tok != "" { // identité certifiée par GitHub (GET /user avec le jeton) : indépendante du nom, un login recyclé n'hérite de rien
		if uid, err = core.CertifiedUID(login, tok); err == nil {
			err = core.CheckCachedLogin(login, uid)
		} else if errors.Is(err, core.ErrTokenLoginMismatch) || errors.Is(err, core.ErrTokenDenied) {
			err = core.ErrLoginReused // jeton refusé (l'attaquant peut le provoquer) ou d'un autre login : refus 401, jamais de repli
		} else if core.LoginInIndex(login) { // panne de l'API (réseau, 5xx, quota) : le login a un espace connu à hériter par le nom → refus fermé
			err = errCertifyDown
		} else { // panne, login inconnu de l'index : rien à hériter, résolution par le nom (accounts.md §4)
			uid, err = "", nil
		}
	}
	if uid == "" && err == nil {
		uid, err = core.ResolveUIDTransient(login, tok)
	}
	switch {
	case errors.Is(err, core.ErrLoginReused):
		w.auditDeny(r, login, http.StatusUnauthorized)
		refuseIdentity(rw, core.RefusalIdentity)
		return core.Principal{}, true
	case err != nil:
		w.auditDeny(r, login, http.StatusServiceUnavailable)
		rw.Header().Set("Cache-Control", "no-store")
		http.Error(rw, "espace indisponible : identifiant GitHub introuvable", http.StatusServiceUnavailable)
		return core.Principal{}, true
	}
	v, err := w.accounts.Decide(uid, login)
	if err != nil { // refus fermé : un registre illisible ne laisse passer aucun compte non listé
		w.auditDeny(r, login, http.StatusServiceUnavailable)
		rw.Header().Set("X-Launcher-Refusal", core.RefusalRegistry)
		rw.Header().Set("Cache-Control", "no-store")
		http.Error(rw, core.MsgRegistry, http.StatusServiceUnavailable)
		return core.Principal{}, true
	}
	if v.Role != "" {
		return core.Principal{Login: login, Role: v.Role}, false
	}
	if !core.RegistrationOpen() { // inscription fermée : la page n'existe pas
		if isAccessRoute(r.URL.Path) {
			http.NotFound(rw, r)
			return core.Principal{}, true
		}
	} else {
		if w.serveAccessRoute(rw, r, login, uid, v) {
			return core.Principal{}, true
		}
		if navigation(r) { // une page : la demande d'accès ; un appel d'API : 403
			rw.Header().Set("Cache-Control", "no-store")
			http.Redirect(rw, r, "/access-request", http.StatusSeeOther)
			return core.Principal{}, true
		}
	}
	w.auditDeny(r, login, http.StatusForbidden)
	rw.Header().Set("X-Launcher-Refusal", core.RefusalAccountPrefix+v.State)
	rw.Header().Set("Cache-Control", "no-store")
	http.Error(rw, "compte non autorisé ("+v.State+")", http.StatusForbidden)
	return core.Principal{}, true
}

// captureAccessToken : jeton de la connexion (X-Forwarded-Access-Token, auth.md §2) — lu SEULEMENT si le drapeau du chart est posé (le sidecar est
// alors garanti de retirer celui du client) ET que l'identité est une identité GitHub (jamais admin@local : aucun jeton de connexion). Exactement une valeur de forme
// valide ; sinon ignoré, avec l'audit auth.token.ignored (raison seulement, jamais la valeur). Gardé en mémoire dans l'instance de l'identité (admin comprise).
func (w *webBridge) captureAccessToken(r *http.Request, id core.Principal, sp core.Identity, values []string) {
	if len(values) == 0 || !githubPassAccessToken() || id.Local() {
		return
	}
	tok, why := core.AccessTokenFromHeader(values)
	if why != "" {
		if w.audit != nil {
			_ = w.audit.Record(core.AuditEntry{User: id.Login, Role: id.Role, Src: requestSource(r), Method: "auth.token.ignored", Reason: why})
		}
		return
	}
	if tok != "" {
		u := w.space(sp, id.Login)
		u.ghOAuth.Offer(tok, time.Now())
		if u.ghOAuth.VerifyDue(time.Now()) { // contrôle GET /user borné, hors de la requête (#418) : seul un 401 déclare le jeton expiré
			go u.ghOAuth.VerifyNow(context.Background())
		}
	}
}

// isHealth : sonde du cluster (GET ou HEAD /healthz, /readyz).
func (w *webBridge) isHealth(r *http.Request) bool {
	return (r.URL.Path == "/healthz" || r.URL.Path == "/readyz") && (r.Method == http.MethodGet || r.Method == http.MethodHead)
}

// serveHealth : réponse des sondes, sans session, SANS contrôle de Host (elles appellent l'adresse du pod), et sans aucune
// information (ni version, ni nom, ni état des projets).
func (w *webBridge) serveHealth(rw http.ResponseWriter, r *http.Request) {
	rw.Header().Set("Cache-Control", "no-store")
	rw.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if r.URL.Path == "/readyz" && w.app != nil && !w.app.ready.Load() {
		rw.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(rw, "starting\n")
		return
	}
	_, _ = io.WriteString(rw, "ok\n")
}

// healthHandler : port de santé dédié (CL_HEALTH_ADDR) — /healthz et /readyz seulement, toute autre route : 404 vide.
func (w *webBridge) healthHandler() http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if w.isHealth(r) {
			w.serveHealth(rw, r)
			return
		}
		rw.WriteHeader(http.StatusNotFound)
	})
}

// publicStatic : pages statiques servies sans identité (mode proxy) : /signed-out et /too-many.
func publicStatic(r *http.Request) bool { return signedOutRoute(r) || tooManyRoute(r) }

func tooManyRoute(r *http.Request) bool {
	return r.URL.Path == "/too-many" && (r.Method == http.MethodGet || r.Method == http.MethodHead)
}

// loopbackSource : la connexion vient de la boucle locale (sidecar du pod).
func loopbackSource(remote string) bool {
	h, _, err := net.SplitHostPort(remote)
	if err != nil {
		h = remote
	}
	ip := net.ParseIP(strings.Trim(h, "[]"))
	return ip != nil && ip.IsLoopback()
}

// auditDeny : refus d'identité (401, 403) du launcher, agrégé par minute dans le journal d'audit.
func (w *webBridge) auditDeny(r *http.Request, login string, code int) {
	if w.audit != nil {
		_ = w.audit.Deny(login, code)
	}
}

// signedOutRoute : page /signed-out (statique, sans identité, exemptée par le proxy).
func signedOutRoute(r *http.Request) bool {
	return r.URL.Path == "/signed-out" && (r.Method == http.MethodGet || r.Method == http.MethodHead)
}

// refuseIdentity : 401 (identité absente ou invalide) ou 403 (login non autorisé), cause dans X-Launcher-Refusal.
func refuseIdentity(rw http.ResponseWriter, why string) {
	rw.Header().Set("X-Launcher-Refusal", why)
	rw.Header().Set("Cache-Control", "no-store")
	if why == core.RefusalIdentity {
		http.Error(rw, core.MsgNoIdentity, http.StatusUnauthorized)
		return
	}
	http.Error(rw, core.MsgUserDenied, http.StatusForbidden)
}

// refuse : 403 dont la cause se lit dans l'en-tête X-Launcher-Refusal (host, origin, session, method) et dans le
// corps : l'interface distingue une session perdue d'un refus d'hôte ou d'origine (#171).
func refuse(rw http.ResponseWriter, kind, msg string) {
	rw.Header().Set("X-Launcher-Refusal", kind)
	http.Error(rw, msg, http.StatusForbidden)
}

func (w *webBridge) handler() http.Handler {
	mux := http.NewServeMux()
	assets, _ := fs.Sub(frontendFS, "frontend")
	files := http.FileServer(http.FS(assets))
	mux.HandleFunc("/", func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			_, hasToken := r.URL.Query()["t"]
			if w.noToken() { // aucun jeton : « /?t=… » (ancien lien) aboutit sur l'interface, sans cookie
				if hasToken {
					rw.Header().Set("Cache-Control", "no-store")
					http.Redirect(rw, r, "/", http.StatusSeeOther)
					return
				}
			} else if !w.authorized(r, true) {
				refuse(rw, "session", "jeton manquant ou invalide : ouvrir l'URL affichée au lancement")
				return
			}
			if hasToken && !w.noToken() {
				// le jeton de l'URL est échangé contre un identifiant de session aléatoire, en mémoire, révoqué à
				// l'arrêt du serveur ou à la régénération du jeton : le cookie ne porte jamais le jeton. Aucune page
				// n'est servie sur une URL qui porte le jeton (historique, journaux, Referer) : 303 vers « / ».
				if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("t")), []byte(w.tokenNow())) == 1 {
					http.SetCookie(rw, &http.Cookie{Name: w.cookieName(r), Value: w.newSession(), Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode,
						Secure: w.public != nil && w.public.HTTPS()}) // https public : le navigateur ne renvoie le cookie qu'en HTTPS
				}
				rw.Header().Set("Cache-Control", "no-store")
				http.Redirect(rw, r, "/", http.StatusSeeOther)
				return
			}
		}
		rw.Header().Set("Cache-Control", "no-store")
		if r.URL.Path == "/" || r.URL.Path == "/index.html" { // <base href> : le client n'emploie que des chemins relatifs
			if b, err := fs.ReadFile(assets, "index.html"); err == nil {
				rw.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = rw.Write(injectBase(b, baseOf(r)))
				return
			}
		}
		files.ServeHTTP(rw, r)
	})
	// fichiers des projets (#174) : même serveur que celui des maquettes, sous /files ; sans session en mode « none » (la
	// protection est l'ingress interne), session exigée en mode jeton ; l'appariement du navigateur a son propre jeton
	filesH := core.NewFilesHandler(func() []core.FilesEntry { return nil }) // réservé « __ » seulement (appariement) : aucun projet n'est servi ici (P4)
	filesRoute := func(rw http.ResponseWriter, r *http.Request) {
		// Sec-Fetch-Site comme pour l'interface (contrat « Contrôles ») : une page ou un document venu d'un autre site
		// est refusé (même site : refusé aussi en mode « none », aucun jeton ne le distingue) ; navigation de
		// l'utilisateur (none) et même origine passent. Exception : les SOUS-RESSOURCES d'une maquette (feuille de
		// style, script, image, police, média) — une maquette est servie en origine opaque (CSP sandbox), ses
		// ressources relatives partent donc « cross-site ». Sans danger : nosniff (un script ou une feuille de style ne
		// se charge qu'avec un type MIME qui convient), aucune lecture possible sans CORS (jamais d'en-tête
		// Access-Control-*), et les éléments sensibles ne sont jamais servis.
		if site := r.Header.Get("Sec-Fetch-Site"); (site == "cross-site" || site == "same-site" && w.noToken()) &&
			!filesSubresource(r.Header.Get("Sec-Fetch-Dest")) && !filesNavigation(r.Header.Get("Sec-Fetch-Dest"), r.Header.Get("Sec-Fetch-Mode")) {
			refuse(rw, "origin", "origine refusée")
			return
		}
		if !w.noToken() && !strings.HasPrefix(r.URL.Path, core.FilesPrefix+"/__claude-launcher__") && !w.authorized(r, false) {
			refuse(rw, "session", "session absente ou expirée : rouvrir le lien d'accès")
			return
		}
		w.auditRecord(r, identityOf(r), "files", filesProject(r.URL.Path), true, "")
		if strings.HasPrefix(strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, core.FilesPrefix), "/"), "__") { // réservé au launcher (appariement du navigateur) : le seul traitement hors des projets
			filesH.ServeHTTP(rw, r)
			return
		}
		// v8 : une seule forme /files/<identité>/<catégorie>/<projet>/…, la même pour toute identité (l'admin aussi) : lecture par le compagnon
		login := "admin@local" // mode sans identité (jeton, aucun) : l'identité locale de l'administrateur
		if id := identityOf(r); id != nil {
			login = id.Login
		}
		w.space(spaceOf(r), login).serveFiles(rw, r)
	}
	// page de déconnexion (mode proxy, contracts/auth.md §2) : statique, sans identité ni appel /api
	mux.HandleFunc("/signed-out", func(rw http.ResponseWriter, r *http.Request) {
		if w.access != core.AccessProxy || r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(rw, r)
			return
		}
		rw.Header().Set("Cache-Control", "no-store")
		if b, err := fs.ReadFile(assets, "signed-out.html"); err == nil {
			rw.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = rw.Write(injectBase(b, baseOf(r)))
			return
		}
		rw.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(rw, strings.ReplaceAll(signedOutFallback, `href="/"`, `href="`+baseOf(r)+`/"`))
	})
	// page du 429 de Traefik (essais de connexion limités) : statique, sans identité (exemptée par oauth2-proxy)
	mux.HandleFunc("/too-many", func(rw http.ResponseWriter, r *http.Request) {
		if w.access != core.AccessProxy || r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(rw, r)
			return
		}
		rw.Header().Set("Cache-Control", "no-store")
		rw.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(rw, strings.ReplaceAll(tooManyPage, `href="/"`, `href="`+baseOf(r)+`/"`))
	})
	mux.HandleFunc("/api/call", func(rw http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method != http.MethodPost:
			refuse(rw, "method", "méthode refusée")
			return
		case !w.authorized(r, false):
			refuse(rw, "session", "session absente ou expirée : rouvrir le lien d'accès")
			return
		case !w.sameOrigin(r):
			refuse(rw, "origin", "origine refusée")
			return
		}
		if !jsonRequest(r) {
			http.Error(rw, "Content-Type: application/json attendu", http.StatusUnsupportedMediaType)
			return
		}
		var req struct {
			Method string          `json:"method"`
			Args   json.RawMessage `json:"args"`
		}
		body, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
		if err := json.Unmarshal(body, &req); err != nil {
			http.Error(rw, err.Error(), http.StatusBadRequest)
			return
		}
		rw.Header().Set("Cache-Control", "no-store") // jamais mis en cache (secretReveal : valeur révélée)
		client, fresh := w.clientOf(rw, r)           // le navigateur de l'appel (cookie cl_client posé à la première requête authentifiée, #260)
		id := identityOf(r)
		if serr := core.StrictJSONArgs(req.Args); serr != nil { // clés en double (casse comprise) : jamais deux lectures possibles
			http.Error(rw, serr.Error(), http.StatusBadRequest)
			return
		}
		if accountMethods[req.Method] { // méthodes account* (R1) : registre du serveur, jamais l'instance de l'identité
			w.serveAccountCall(rw, r, id, req.Method, req.Args)
			return
		}
		if containerSecurityMethods[req.Method] { // droits des conteneurs (#436, R1) : fichier de la plateforme, jamais l'instance de l'identité
			w.serveContainerSecurityCall(rw, r, id, req.Method, req.Args)
			return
		}
		if sp := spaceOf(r); instanceServes(sp, req.Method, req.Args) { // instance de l'identité : une seule implémentation des méthodes de projet, admin comprise
			login := ""
			if id != nil {
				login = id.Login
			}
			u := w.space(sp, login)
			note := func(cat string) {
				op := req.Method
				if w.audit != nil && cat != "" {
					_ = w.audit.Record(core.AuditEntry{User: id.Login, Role: id.Role, Src: requestSource(r), Method: "backend.refused", Target: op, Reason: cat, OK: false, Err: "refused"})
				}
			}
			if cls, _ := core.ClassOf(req.Method); cls == core.ClassR1 && sp.IsAdmin() && w.audit != nil && core.R1Allowed(w.access, id) {
				// écriture R1 d'une identité admin (page Backends) : l'INTENTION est journalisée avant l'exécution, aussi sans identité de proxy (mode jeton : propriétaire du poste) ;
				// journal inaccessible : refusée (échec fermé)
				user, role := "", core.RoleAdmin
				if id != nil {
					user, role = id.Login, id.Role
				}
				if aerr := w.audit.Record(core.AuditEntry{User: user, Role: role, Src: requestSource(r), Method: auditClientMethod(req.Method), Target: userTarget(req.Method, req.Args), OK: true, Phase: "intent"}); aerr != nil {
					rw.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(rw).Encode(map[string]any{"result": map[string]any{"ok": false, "msg": aerr.Error()}})
					return
				}
			}
			res, err := u.dispatch(webCall{Src: requestSource(r), Remote: w.remoteAccess(r), Sid: w.sessionID(r), Access: w.access, User: id, Base: baseOf(r), Note: note, Client: client, ClientFresh: fresh}, req.Method, req.Args)
			refused := false
			if m, ok := res.(map[string]any); ok && m["forbidden"] != nil { // refus R1 : cible journalisée, comme pour l'App commune
				refused = true
			}
			w.auditCall(r, id, req.Method, req.Args, res, err, userTarget(req.Method, req.Args), refused)
			w.auditBackendCall(r, id, req.Method, req.Args, res, err)
			w.auditRecreate(r, id, req.Method, req.Args, res)
			w.auditDelete(r, id, req.Method, req.Args, res)
			w.auditEnvSeal(r, id, req.Method, req.Args, res)
			out := map[string]any{"result": res}
			if err != nil {
				out["error"] = err.Error()
			}
			rw.Header().Set("Content-Type", "application/json")
			if m, ok := res.(map[string]any); ok && m["status"] == 429 && m["code"] == "rate" { // débit des dépôts dépassé : HTTP 429, même corps
				rw.WriteHeader(http.StatusTooManyRequests)
			}
			_ = json.NewEncoder(rw).Encode(out)
			return
		}
		if why := shellForeignProject(spaceOf(r), req.Method, req.Args); why != "" { // coque = identité du POSTE : un autre compte admin n'y édite pas les projets du poste
			rw.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(rw).Encode(map[string]any{"result": refusal("path", "forbidden", why)})
			return
		}
		target, r1 := w.app.r1Info(req.Method, req.Args)
		// action R1 : l'INTENTION est journalisée avant l'exécution ; journal inaccessible : l'écriture sensible est refusée
		if w.audit != nil && id != nil && r1 && core.R1Allowed(w.access, id) {
			if aerr := w.audit.Record(core.AuditEntry{User: id.Login, Role: id.Role, Src: requestSource(r), Method: auditClientMethod(req.Method), Target: target, OK: true, Phase: "intent"}); aerr != nil {
				rw.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(rw).Encode(map[string]any{"result": map[string]any{"ok": false, "msg": aerr.Error()}})
				return
			}
		}
		res, err := w.app.DispatchWebAs(webCall{Src: requestSource(r), Remote: w.remoteAccess(r), Sid: w.sessionID(r), Access: w.access, User: id, Base: baseOf(r), Client: client, ClientFresh: fresh}, req.Method, req.Args)
		w.auditCall(r, id, req.Method, req.Args, res, err, target, r1)
		w.auditDelete(r, id, req.Method, req.Args, res)
		out := map[string]any{"result": res}
		if err != nil {
			out["error"] = err.Error()
		}
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(out)
	})
	mux.HandleFunc("/api/events", func(rw http.ResponseWriter, r *http.Request) {
		switch {
		case !w.authorized(r, false):
			refuse(rw, "session", "session absente ou expirée : rouvrir le lien d'accès")
			return
		case !w.sameOrigin(r):
			refuse(rw, "origin", "origine refusée")
			return
		}
		w.auditRecord(r, identityOf(r), "events", "", true, "")
		client, _ := w.clientOf(rw, r) // avant tout envoi : le cookie part dans les en-têtes du flux
		rc := http.NewResponseController(rw)
		if _, ok := rw.(http.Flusher); !ok {
			http.Error(rw, "flux impossible", http.StatusInternalServerError)
			return
		}
		// plafond : un gestionnaire compte jusqu'à sa vraie sortie, même si emit l'a retiré des abonnés
		if int(w.active.Add(1)) > maxSubscribers.Get() {
			w.active.Add(-1)
			http.Error(rw, "trop de flux d'évènements ouverts", http.StatusServiceUnavailable)
			return
		}
		defer w.active.Add(-1)
		sid := ""
		if c, err := r.Cookie(w.cookieName(r)); err == nil {
			sid = c.Value
		}
		rw.Header().Set("Content-Type", "text/event-stream")
		rw.Header().Set("Cache-Control", "no-store, no-transform") // un proxy ne met ni en tampon ni ne transforme le flux
		rw.Header().Set("X-Accel-Buffering", "no")
		ch := make(chan []byte, 4096)
		w.subMu.Lock()
		if w.subSess == nil {
			w.subSess = map[chan []byte]string{}
		}
		w.subs[ch], w.subSess[ch] = true, sid
		if w.subClient == nil {
			w.subClient = map[chan []byte]string{}
		}
		w.subClient[ch] = client
		var userInst *userSpace
		adminID := identityOf(r)
		sp := spaceOf(r)
		login := ""
		if adminID != nil {
			login = adminID.Login
		}
		if w.subUID == nil {
			w.subUID = map[chan []byte]string{}
		}
		w.subUID[ch] = sp.ID // une instance par identité, admin comprise : ses évènements de projet
		if sp.IsAdmin() {    // capacité server : la coque (App commune) en plus
			if w.subShell == nil {
				w.subShell = map[chan []byte]bool{}
			}
			w.subShell[ch] = true
		}
		userInst = w.space(sp, login)
		userInst.clients.Add(1)
		w.subMu.Unlock()
		userInst.clientOpen(client)
		defer func() { userInst.touch(); userInst.clients.Add(-1); userInst.clientClose(client) }()
		if sp.IsAdmin() && adminID != nil && adminID.Role == core.RoleAdmin && w.app != nil { // abonné admin : son compte (résolu hors verrou) personnalise l'état envoyé à ce flux
			go w.attachAdminSub(ch, *adminID)
		}
		defer func() {
			w.subMu.Lock()
			if w.subs[ch] {
				delete(w.subs, ch)
				delete(w.subSess, ch)
				delete(w.subUID, ch)
				delete(w.subShell, ch)
				delete(w.subClient, ch)
				close(ch)
			}
			w.subMu.Unlock()
		}()
		// chaque envoi a son échéance : une connexion figée fait échouer l'écriture au lieu de bloquer le gestionnaire
		send := func(format string, args ...any) bool {
			_ = rc.SetWriteDeadline(time.Now().Add(sseWriteTimeout.Get()))
			if _, err := fmt.Fprintf(rw, format, args...); err != nil {
				return false
			}
			return rc.Flush() == nil
		}
		if !send(": ok\n\n") {
			return
		}
		// évènement d'accueil (#198) : version et démarrage du serveur dès l'ouverture du flux, pour que le client
		// détecte une mise à jour ou un redémarrage même si son `init` a échoué pendant que le serveur démarrait
		if hello, err := json.Marshal(map[string]any{"name": "hello", "data": map[string]any{"server": serverInfo()}}); err == nil {
			if !send("data: %s\n\n", hello) {
				return
			}
		}
		// mode proxy : durée de vie bornée du flux (≈ renouvellement du cookie) ; le client se reconnecte, l'identité est revérifiée
		var maxLife <-chan time.Time
		if w.access == core.AccessProxy {
			t := time.NewTimer(sseMaxLife())
			defer t.Stop()
			maxLife = t.C
		}
		ping := time.NewTicker(ssePingEvery.Get())
		defer ping.Stop()
		check := time.NewTicker(checkEvery())
		defer check.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-maxLife:
				return
			case <-check.C:
				if !w.noToken() && !w.sessionAlive(sid) { // session expirée, évincée ou révoquée : flux fermé
					return
				}
			case <-ping.C:
				// commentaire (proxys, tampons) + vrai évènement : le client le voit en JS et détecte un flux à moitié ouvert
				if !send(": ping\n\ndata: {\"name\":\"ping\"}\n\n") {
					return
				}
			case b, ok := <-ch:
				if !ok {
					return
				}
				if !send("data: %s\n\n", b) {
					return
				}
			}
		}
	})
	// /files, /files/, /files//… : traités ICI, avant le routeur (qui redirigerait « /files » et nettoierait « // » en 307) :
	// racine et formes inconnues répondent 404 sans rien dire (#174)
	return w.secured(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == core.FilesPrefix || strings.HasPrefix(r.URL.Path, core.FilesPrefix+"/") {
			filesRoute(rw, r)
			return
		}
		mux.ServeHTTP(rw, r)
	}))
}

// signedOutFallback : page de déconnexion minimale (sans le fichier signed-out.html du client).
const signedOutFallback = `<!doctype html><html lang="fr"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Déconnecté</title>` +
	`<body style="font-family:system-ui,sans-serif;max-width:32rem;margin:15vh auto;padding:0 1rem"><h1>Déconnecté du launcher</h1>` +
	`<p>La session GitHub de ce navigateur reste ouverte : se reconnecter peut aboutir sans saisie.</p><p><a href="/">Se reconnecter</a></p></body></html>`

// tooManyPage : « Trop de tentatives » (style M2 A, sans ressource externe).
const tooManyPage = `<!doctype html><html lang="fr"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Trop de tentatives</title>` +
	`<body style="font-family:system-ui,sans-serif;max-width:32rem;margin:15vh auto;padding:0 1rem;background:#0F1217;color:#C9CED6"><h1>Trop de tentatives</h1>` +
	`<p>Trop de tentatives de connexion depuis cette adresse. Réessayer dans une minute.</p><p><a style="color:#60CDFF" href="/">Réessayer</a></p></body></html>`

// filesProject : nom de projet d'un chemin /files/<projet>/… ("" : racine ou chemin réservé).
func filesProject(p string) string {
	rest := strings.TrimPrefix(p, core.FilesPrefix+"/")
	name, _, _ := strings.Cut(rest, "/")
	if strings.HasPrefix(name, "__") {
		return ""
	}
	return name
}

// auditRecord : une entrée du journal d'audit (mode proxy seulement) ; l'erreur d'écriture n'interrompt pas l'appel (avertissement
// unique du journal), seules les méthodes R1 en dépendent (contrôle préalable à l'appel).
func (w *webBridge) auditRecord(r *http.Request, id *core.Principal, method, project string, ok bool, errs string) {
	if w.audit == nil || id == nil {
		return
	}
	_ = w.audit.Record(core.AuditEntry{User: id.Login, Role: id.Role, Src: requestSource(r), Method: method, Project: project, OK: ok, Err: errs})
}

// auditClientMethod : le nom d'une méthode d'appel vient du CLIENT — seule une méthode classée est journalisée sous son nom ; un client ne forge pas un évènement système
// (« trace.error », « backend.ok »…) sous son login. Les évènements système passent par Record directement.
func auditClientMethod(method string) string {
	if _, known := core.ClassOf(method); !known {
		return "unknown"
	}
	return method
}

// auditCall : journalise un appel /api/call — jamais d'argument, seulement le nom du projet qu'il porte.
func (w *webBridge) auditCall(r *http.Request, id *core.Principal, method string, args json.RawMessage, res any, err error, target string, r1 bool) {
	if w.audit == nil || id == nil {
		return
	}
	method = auditClientMethod(method)
	var a struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(args, &a)
	project := ""
	if a.Path != "" {
		project = core.CtrName(a.Path)
	}
	ok, es := err == nil, ""
	if err != nil {
		es = "error"
	}
	if m, isMap := res.(map[string]any); isMap {
		if _, forbid := m["forbidden"]; forbid {
			ok, es = false, "forbidden"
		} else if v, has := m["ok"].(bool); has && !v && ok {
			ok, es = false, "error"
		} else if inv, has := m["invalid"].(bool); has && inv && ok {
			ok, es = false, "invalid"
		}
	}
	if !r1 {
		target = ""
	}
	_ = w.audit.Record(core.AuditEntry{User: id.Login, Role: id.Role, Src: requestSource(r), Method: method, Project: project, Target: target, OK: ok, Err: es})
}

// sseMaxLife : durée de vie maximale d'un flux d'évènements en mode proxy : CL_AUTH_SESSION_REFRESH (défaut 1 h).
var sseMaxLife = func() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("CL_AUTH_SESSION_REFRESH")); err == nil && d > 0 {
		return d
	}
	return time.Hour
}

// ssePingEvery : cadence du ping du flux d'évènements (#198) ; remplacée dans les tests.
var ssePingEvery = tun.Of(15 * time.Second)

// configureListener : port, contrôle de Host selon l'écoute. Boucle locale : 127.0.0.1, localhost,
// [::1] ; toute autre écoute : les noms de desktop_web (hôte d'écoute, nom de la machine, localhost)
// et un avertissement à afficher (« hors boucle locale »).
func (w *webBridge) configureListener(ln net.Listener) (warn string) {
	ta, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return ""
	}
	w.strictHost, w.port = ta.IP.IsLoopback(), strconv.Itoa(ta.Port)
	if !w.strictHost {
		w.hosts = core.DesktopWebConf{Listen: ln.Addr().String()}.AllowedHosts(core.HubHost())
		return core.LANWarning(ln.Addr().String())
	}
	return ""
}

// newHTTPServer : serveur avec ses délais (en-têtes, inactivité) et la taille des en-têtes bornés.
func newHTTPServer(h http.Handler) *http.Server {
	return &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 1 << 16}
}

// runWebApp : crochet de test, appelé avec l'App créée par RunWeb (qui ne la rend pas) : un test l'arrête et attend ses tâches de fond
// avant l'effacement de ses dossiers temporaires (#270). Sans effet en production.
var runWebApp = tun.Of(func(*App) {})

// RunWeb : interface servie sur addr (« 127.0.0.1:0 » : port libre) ; open :
// ouvrir le navigateur par défaut. Bloque jusqu'à la sortie.
func RunWeb(addr string, open bool) error {
	core.SweepEnvFiles(core.EnvSweepAge)       // fichiers de variables résiduels d'un arrêt brutal (SIGKILL) : supprimés au démarrage (> 2 min) ...
	defer core.SweepEnvFiles(core.EnvSweepAge) // ... et à l'arrêt propre (#315)
	w := &webBridge{token: newToken(), subs: map[chan []byte]bool{}}
	w.spaces.emitTo = w.emitTo
	w.spaces.emitToClient = w.emitToClient
	// adresse publique : --url > CL_WEB_URL > desktop_web.url ; invalide : le serveur ne démarre pas
	c, _ := core.DesktopWebSetting() // c.URL : desktop_web.url, même quand l'interface de la fenêtre est éteinte
	pub, _, perr := effectivePublicURL(c)
	if perr != nil {
		return perr
	}
	w.public = pub
	// mode d'accès : CL_WEB_ACCESS > desktop_web.access > token ; valeur inconnue : le serveur ne démarre pas
	access, aerr := core.EffectiveWebAccess(c)
	if aerr != nil {
		return aerr
	}
	w.access = access
	// une base (sous-chemin public) n'a de sens que derrière oauth2-proxy : hors du mode proxy, le cookie de session du launcher
	// reste en Path=/ (__Host-) et fuirait vers les autres applications de l'hôte partagé
	if access != core.AccessProxy {
		if w.public != nil && w.public.Base != "" {
			return fmt.Errorf("adresse publique avec chemin (%s) réservée au mode proxy (CL_WEB_ACCESS=proxy) : le cookie de session du mode %s est en Path=/ et fuirait vers les autres applications de l'hôte", w.public.URL(), access)
		}
	}
	// mode proxy (v7.0.0) : listes de logins, adresses publiques supplémentaires ; réservé au cluster (fichier de réglages)
	go core.LegacyPurge()                                      // copies de YAML d'origine inutilisées depuis 180 jours (projets supprimés, JSON modifié depuis) : pas d'attente d'une prochaine conversion
	core.SetConfAuditHook(func(event, file, identity string) { // hors proxy : pas d'audit.jsonl, mais la conversion reste tracée au journal du launcher (#408)
		slog.Info("configuration", "evenement", event, "fichier", file, "identite", identity)
	})
	if access == core.AccessProxy {
		if !core.InCluster() && strings.TrimSpace(os.Getenv(core.WebAccessVar)) == "" {
			return errors.New("accès proxy : réservé au launcher de cluster")
		}
		if os.Getenv("CL_ALLOW_HOST_BACKEND") != "" { // une session tmux du conteneur du launcher forgerait l'identité (MAJ-3)
			return errors.New("backend host interdit derrière le proxy d'authentification")
		}
		auth, err := core.LoadAuthConf()
		if err != nil {
			return err
		}
		alts, err := core.ParseAltURLs(os.Getenv(core.WebAltURLsVar))
		if err != nil {
			return err
		}
		w.auth, w.alts, w.audit = auth, alts, core.NewAudit("")
		core.SetConfAuditHook(func(event, file, identity string) { // config.converted, config.yaml.ignored… dans audit.jsonl (#408) : fichier logique, identité, jamais de contenu
			user := identity
			if user == "" {
				user = "plateforme" // fichier hors de l'espace d'une identité (env d'un projet du poste, backends/env de la plateforme)
			}
			for _, k := range companionIdentities(auth, w.accounts) {
				if k.sp.ID == identity && k.login != "" {
					user = k.login
				}
			}
			_ = w.audit.Record(core.AuditEntry{User: user, Role: core.RoleUser, Method: event, Target: file, OK: !strings.HasSuffix(event, ".failed")})
		})
		core.SetVaultAudit(func(e core.AuditEntry) { _ = w.audit.Record(e) })              // vault.migrate, vault.key.created (#279)
		core.SetContainerSecurityAudit(func(e core.AuditEntry) { _ = w.audit.Record(e) })  // container.security, containersecurity.unreadable (#436)
		core.SetCompanionAuditHook(func(uid, event, backend string, f map[string]string) { // backend.companion.recreate (+ cause, ancien site) dans audit.jsonl (#405)
			if event == "backend.companion.error" { // échec de création en passe : visible au journal du launcher aussi (message nettoyé, jamais de secret)
				slog.Warn("compagnon : création impossible", "backend", backend, "kind", f["kind"], "msg", f["msg"])
			} else if f["cause"] == "" { // « ↻ Recréer » : déjà journalisé par backendCompanionRecreate
				return
			}
			user := uid
			for _, k := range companionIdentities(auth, w.accounts) {
				if k.sp.ID == uid && k.login != "" {
					user = k.login
				}
			}
			_ = w.audit.Record(core.AuditEntry{User: user, Role: core.RoleUser, Method: event, Target: backend, OK: f["result"] != "failed" && event != "backend.companion.error", Reason: companionAuditReason(f)})
		})
		w.accounts = core.NewAccountRegistry(auth)
		w.accounts.OnChange = w.revokeIdentity // changement d'état ou de rôle : effectif tout de suite (accounts.md §2)
		w.accounts.OnUnreadable = func(cause string) {
			_ = w.audit.Record(core.AuditEntry{Method: "registry.unreadable", Reason: cause})
		}
		w.accounts.OnLogin = func(uid, oldLogin, newLogin string) {
			_ = w.audit.Record(core.AuditEntry{Method: "account.login", Target: uid, OK: true, Reason: oldLogin + " → " + newLogin})
		}
		w.spaces.limits = func(uid string) (int, int) { // limites effectives : défauts globaux, surcharge du registre (tout compte, admins et local-admin compris)
			mp, mr := core.UserMaxProjects(), core.UserMaxRunning()
			if e, ok, err := w.accounts.Lookup(uid); err == nil && ok {
				if e.Limits.MaxProjects != nil {
					mp = *e.Limits.MaxProjects
				}
				if e.Limits.MaxRunning != nil {
					mr = *e.Limits.MaxRunning
				}
			}
			return mp, mr
		}
		w.spaces.audit = func(e core.AuditEntry) { _ = w.audit.Record(e) } // backend.unreachable / ok / paused / resumed (#259)
		if core.UsersAllowPrivate() {                                      // journalisé au démarrage (users.allowPrivateNetworks) : risque assumé par l'administrateur
			fmt.Println("⚠ users.allowPrivateNetworks actif : les backends des utilisateurs peuvent viser les plages privées et les noms internes (loopback, link-local, métadonnées, multicast restent refusés)")
		}
		core.SetAccountPrivateLookup(w.accounts.AllowPrivateOf) // #387 : option « réseaux privés » par compte (global OU compte) — publié APRÈS les rappels du registre : une passe de fond d'un serveur précédent ne lit plus un registre à moitié configuré
	}
	// jeton (mode « token » seulement) : CL_DESKTOP_TOKEN, sinon — dans un pod — le jeton conservé (il ne change plus à
	// chaque redémarrage du pod : un lien déjà distribué reste valable) ; hors cluster, toujours un nouveau jeton (#167).
	// Mode « none » : aucun jeton n'est tiré, lu ni écrit ; CL_DESKTOP_TOKEN est ignoré.
	if access == core.AccessNone || access == core.AccessProxy {
		w.token = ""
		removeDesktopWebToken() // le fichier d'un mode « token » précédent ne reste pas sur le volume (#F3)
	} else if t := os.Getenv("CL_DESKTOP_TOKEN"); t != "" {
		w.token = t
	} else if core.InCluster() {
		if t, err := desktopWebToken(); t != "" {
			w.token = t
			if err != nil {
				fmt.Fprintln(os.Stderr, "⚠ "+err.Error())
			}
		}
	}
	reapStop := make(chan struct{})
	defer close(reapStop)
	defer w.spaces.releaseAll()     // arrêt du serveur : les terminaux des utilisateurs sont détachés, leurs boucles de rattachement arrêtées
	go w.spaces.runReaper(reapStop) // instances des utilisateurs libérées après 10 min sans client
	csup := newCompanionSup(&w.spaces, func() []knownIdentity { return companionIdentities(w.auth, w.accounts) })
	csup.bind(reapStop)
	core.SetBackendsChangedHook(csup.kick) // backends.yaml ou identifiant de backend écrit : passe de cette identité sous 2 s (#405)
	go csup.run(reapStop)                  // compagnon de chaque identité, dès le démarrage (#381)
	a := NewApp(w.emit)
	runWebApp.Get()(a) // crochet de test : le test arrête et attend les tâches de fond de CETTE App (#270)
	a.web = true       // le presse-papiers de cette machine n'est jamais exposé à un client web
	w.app = a
	// relance après une mise à jour : l'ancien processus vient de libérer le port
	ln, err := listenRetry(addr, 10*time.Second)
	if err != nil {
		return err
	}
	warn := w.configureListener(ln)
	if m := core.AccessNoneRefusal(access, w.strictHost, w.public); m != "" { // garde du mode « none »
		_ = ln.Close()
		return errors.New(m)
	}
	if access == core.AccessProxy { // garde du mode « proxy » : boucle locale, adresse https, au moins un administrateur
		if m := w.auth.StartRefusal(w.strictHost, w.public); m != "" {
			_ = ln.Close()
			return errors.New(m)
		}
	}
	// port de santé dédié (CL_HEALTH_ADDR) : /healthz et /readyz seulement ; vide : sondes sur l'écoute principale
	var healthSrv *http.Server
	if ha := strings.TrimSpace(os.Getenv("CL_HEALTH_ADDR")); ha != "" {
		hln, herr := listenRetry(ha, 10*time.Second)
		if herr != nil {
			_ = ln.Close()
			return fmt.Errorf("port de santé %s : %v", ha, herr)
		}
		w.healthSeparate = true
		healthSrv = newHTTPServer(w.healthHandler())
		go func() { _ = healthSrv.Serve(hln) }()
		defer healthSrv.Close()
	}
	if warn != "" && !core.InCluster() { // en pod, l'écoute sur toutes les interfaces derrière l'Ingress est voulue
		fmt.Println("⚠ " + warn)
	}
	// mode serveur : l'interface est le processus lui-même, toujours « on » ; le commutateur desktop_web.enabled
	// ne s'y applique pas (#183)
	a.webui.mu.Lock()
	a.webui.state = WebUIState{State: "on", Listen: ln.Addr().String(), Lan: !w.strictHost, Warn: warn, Enabled: true, Server: true, URL: publicOrigin(w.public), Access: access}
	a.webui.mu.Unlock()
	url := fmt.Sprintf("http://%s/?t=%s", ln.Addr().String(), w.tokenNow())
	if w.public != nil {
		url = w.public.URL() + "/?t=" + w.tokenNow() // lien d'amorçage : l'adresse publique
	}
	if w.noToken() { // aucun jeton : l'adresse seule s'ouvre directement
		url = "http://" + ln.Addr().String() + "/"
		if w.public != nil {
			url = w.public.URL() + "/"
		}
	}
	if access == core.AccessProxy {
		// jamais la liste des logins, jamais de jeton
		fmt.Println("Claude Launcher (interface web) :", w.public.URL()+"/")
		fmt.Printf("Accès authentifié (oauth2-proxy, GitHub) : %d administrateur(s), %d utilisateur(s)\n", len(w.auth.Admins), len(w.auth.Users))
		fmt.Println("Arrêt par SIGTERM : serveur fermé, terminaux détachés ; les projets restent ouverts dans leurs pods.")
	} else if access == core.AccessNone {
		// aucun jeton : l'adresse seule (dans un pod la sortie part dans les journaux, sans rien de secret)
		base := "http://" + ln.Addr().String()
		if w.public != nil {
			base = w.public.URL()
		}
		fmt.Println("Claude Launcher (interface web) :", base+"/")
		fmt.Println("Accès sans jeton (CL_WEB_ACCESS=none) : l'accès repose sur l'écoute locale ou sur l'adresse publique https (Ingress, liste d'adresses).")
		if core.InCluster() {
			fmt.Println("Arrêt par SIGTERM : serveur fermé, terminaux détachés ; les projets restent ouverts dans leurs pods.")
		} else {
			fmt.Println("Ctrl+C pour arrêter (les sessions des projets continuent dans tmux).")
		}
	} else if core.InCluster() {
		// en pod, la sortie standard part dans les journaux (pods/log, collecte) : jamais le jeton. L'adresse est
		// donnée sans jeton, avec l'endroit où le lire.
		base := "http://" + ln.Addr().String()
		if w.public != nil {
			base = w.public.URL()
		}
		fmt.Println("Claude Launcher (mode serveur) :", base+"/")
		if os.Getenv("CL_DESKTOP_TOKEN") != "" {
			fmt.Println("Jeton d'accès : fourni par CL_DESKTOP_TOKEN ; lien d'amorçage : " + base + "/?t=<jeton>")
		} else {
			fmt.Println("Jeton d'accès : à lire dans " + desktopWebTokenPath() + " (conservé d'un démarrage à l'autre) ; lien d'amorçage : " + base + "/?t=<jeton>")
		}
		fmt.Println("Arrêt par SIGTERM : serveur fermé, terminaux détachés ; les projets restent ouverts dans leurs pods.")
	} else {
		fmt.Println("Claude Launcher (interface web) :", url)
		fmt.Println("Ctrl+C pour arrêter (les sessions des projets continuent dans tmux).")
	}
	srv := newHTTPServer(w.handler())
	done := make(chan struct{})
	quitHook.Set(func() {
		go func() {
			time.Sleep(200 * time.Millisecond)
			_ = srv.Close()
		}()
	})
	go func() {
		_ = srv.Serve(ln)
		close(done)
	}()
	// SIGTERM (arrêt d'un pod) et SIGINT : arrêt propre — serveur fermé, terminaux détachés (a.Stop après <-done),
	// code 0 ; les projets restent ouverts dans leurs pods / tmux (#167)
	defer onSignalOnce(func() { _ = srv.Close() }, syscall.SIGTERM, os.Interrupt)()
	// mise à jour installée : même adresse et même jeton pour le nouveau
	// binaire, port libéré avant de le lancer ; l'onglet ouvert se reconnecte
	// (flux d'événements) au lieu d'en ouvrir un second
	restartApp.Set(func() {
		bound := ln.Addr().String()
		_ = srv.Close()
		a.Stop()
		if err := relaunch(relaunchArgs(bound)...); err != nil {
			fmt.Fprintln(os.Stderr, "relance impossible :", err)
		}
		os.Exit(0)
	})
	if !w.noToken() {
		restartEnv.Set([]string{"CL_DESKTOP_TOKEN=" + w.token})
	}
	a.Start()
	if w.audit != nil {
		stopAudit := make(chan struct{})
		defer func() { close(stopAudit); _ = w.audit.Flush(true) }()
		go func() {
			t := time.NewTicker(30 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-t.C:
					_ = w.audit.Flush(false)
				case <-stopAudit:
					return
				}
			}
		}()
	}
	if open {
		openURL(url)
	}
	<-done
	a.Stop()
	return nil
}

// onSignalOnce : exécute fn au PREMIER des signaux sigs, puis rend leur traitement au système (signal.Stop) : un second
// signal tue le processus (abréger un arrêt lent). Rend la fonction qui retire la veille.
func onSignalOnce(fn func(), sigs ...os.Signal) (stop func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, sigs...)
	done := make(chan struct{})
	go func() {
		select {
		case <-ch:
			// la place du launcher est rendue TOUT DE SUITE (avant l'arrêt, parfois lent) : un arrêt qui finit en SIGKILL
			// ne laisse pas de témoin de présence, le successeur du même nom démarre sans attendre
			core.ReleasePresence()
			signal.Stop(ch) // traitement par défaut rétabli : le prochain signal est fatal
			fn()
		case <-done:
		}
	}()
	return func() { signal.Stop(ch); close(done) }
}

func openURL(url string) {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		c = exec.Command("open", url)
	default:
		c = exec.Command("xdg-open", url)
	}
	_ = c.Start()
}

// listenRetry : net.Listen, réessayé jusqu'à d si l'adresse est encore prise
// (port fixe libéré à l'instant par le processus précédent).
func listenRetry(addr string, d time.Duration) (net.Listener, error) {
	end := time.Now().Add(d)
	for {
		ln, err := net.Listen("tcp", addr)
		if err == nil || time.Now().After(end) || strings.HasSuffix(addr, ":0") {
			return ln, err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// requestSource : adresse source d'un appel web, pour le journal des écritures de secrets : l'adresse de la
// connexion et, derrière un ingress, X-Forwarded-For (indication, non fiable).
func requestSource(r *http.Request) string {
	s := r.RemoteAddr
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	if x := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); x != "" {
		if len(x) > 256 { // la QUEUE est gardée : Traefik ajoute la vraie adresse source en fin de chaîne
			x = x[len(x)-256:]
		}
		x = strings.Map(func(r rune) rune {
			if r < 0x20 || r == 0x7f {
				return -1
			}
			return r
		}, x)
		s += " (X-Forwarded-For: " + x + ")"
	}
	return s
}

// filesNavigation : navigation de premier niveau (Sec-Fetch-Mode=navigate, Sec-Fetch-Dest=document) : l'utilisateur — ou
// l'extension de navigateur de claude — ouvre un lien, comme une URL tapée ; acceptée quelle que soit sa provenance
// (Sec-Fetch-Site cross-site : lien d'un autre site, onglet ouvert par l'extension). Un cadre (iframe, frame), un objet
// (embed, object) ou un appel fetch/XHR d'un autre site restent refusés. Le contenu ne s'exécute qu'en origine opaque
// (CSP sandbox) : la page ouverte ne lit ni cookie ni /api de l'interface.
func filesNavigation(dest, mode string) bool { return dest == "document" && mode == "navigate" }

// filesSubresource : destination d'une sous-ressource de maquette (Sec-Fetch-Dest) ; un document, un cadre, un objet,
// un appel fetch/XHR (« empty ») ou l'absence de l'en-tête ne comptent pas.
func filesSubresource(dest string) bool {
	switch dest {
	case "style", "script", "image", "font", "audio", "video", "track":
		return true
	}
	return false
}

// auditBackendCall : audit « backend.call » d'un appel sortant d'un utilisateur vers un de ses backends (D5) — utilisateur, backend,
// opération, résultat ; JAMAIS d'adresse, de secret ni de réponse du backend.
func (w *webBridge) auditBackendCall(r *http.Request, id *core.Principal, method string, args json.RawMessage, res any, err error) {
	if w.audit == nil || id == nil {
		return
	}
	switch method {
	case "backendTest", "backendSecretSet", "backendSecretGet", "backendSecretDelete", "userBackendAdd", "userBackendRemove":
	default:
		return
	}
	var a struct {
		Backend json.RawMessage `json:"backend"`
		Name    string          `json:"name"`
	}
	_ = json.Unmarshal(args, &a)
	name := a.Name
	if json.Unmarshal(a.Backend, &name) != nil { // backendTest : objet {name…}
		var o struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(a.Backend, &o)
		name = o.Name
	}
	if len([]rune(name)) > 63 || !auditNameRE.MatchString(name) {
		name = ""
	}
	ok, es := err == nil, ""
	if err != nil {
		es = "error"
	}
	if m, isMap := res.(map[string]any); isMap {
		if v, has := m["ok"].(bool); has && !v {
			ok, es = false, "refused"
			if st, _ := m["status"].(int); st == 429 {
				es = "rate"
			}
		}
	}
	_ = w.audit.Record(core.AuditEntry{User: id.Login, Role: id.Role, Src: requestSource(r), Method: "backend.call", Target: method + ":" + name, OK: ok, Err: es})
}

var auditNameRE = regexp.MustCompile(`^[a-z0-9-]*$`)

// auditRecreate : audit « project.recreate » d'une recréation CONFIRMÉE de conteneur (projectApply avec jeton) : utilisateur, projet, résultat ; jamais
// les options ni le jeton.
func (w *webBridge) auditRecreate(r *http.Request, id *core.Principal, method string, args json.RawMessage, res any) {
	if w.audit == nil || id == nil || method != "projectApply" {
		return
	}
	var a struct {
		Path    string `json:"path"`
		Confirm string `json:"confirm"`
	}
	if json.Unmarshal(args, &a) != nil || a.Confirm == "" {
		return
	}
	ok := false
	if m, isMap := res.(map[string]any); isMap {
		ok, _ = m["ok"].(bool)
	}
	es := ""
	if !ok {
		es = "refused"
	}
	_ = w.audit.Record(core.AuditEntry{User: id.Login, Role: id.Role, Src: requestSource(r), Method: "project.recreate", Target: a.Path, OK: ok, Err: es})
}

// auditDelete : audit « project.delete » (#344), commun à l'espace admin et à l'espace utilisateur : qui, option de stockage, résumé git
// (clean / unverified / impossible:<raison>), nombre d'étapes réussies, résultat — jamais un nom de fichier, de branche ni un contenu.
// Un refus est aussi audité.
func (w *webBridge) auditDelete(r *http.Request, id *core.Principal, method string, args json.RawMessage, res any) {
	if w.audit == nil || id == nil || method != "projectDelete" {
		return
	}
	_ = w.audit.Record(deleteAuditEntry(id, requestSource(r), args, res))
}

func deleteAuditEntry(id *core.Principal, src string, args json.RawMessage, res any) core.AuditEntry {
	var a struct {
		Path          string `json:"path"`
		DeleteStorage bool   `json:"deleteStorage"`
	}
	_ = json.Unmarshal(args, &a)
	backend, name := "local", filepath.Base(a.Path) // projet du partage : nom du dossier ; projet d'utilisateur : backend/catégorie/nom
	if bn, _, n, err := core.ParseUserProjectID(a.Path); err == nil {
		backend, name = bn, n
	}
	ok, gitSum, done := false, "none", 0
	switch v := res.(type) {
	case core.DeleteResult:
		ok = v.OK
		if v.Git != "" {
			gitSum = v.Git
		}
		for _, s := range v.Steps {
			if s.OK {
				done++
			}
		}
	}
	es := ""
	if !ok {
		es = "refused"
	}
	return core.AuditEntry{User: id.Login, Role: id.Role, Src: src, Method: "project.delete",
		Target: fmt.Sprintf("project=%s backend=%s storage=%t git=%s steps=%d", name, backend, a.DeleteStorage, gitSum, done), OK: ok, Err: es}
}

// auditEnvSeal : audit « env.approve » (raison ui-save) d'un enregistrement de l'env.yaml du projet par l'interface qui a re-scellé l'approbation (#339) : utilisateur, projet ; jamais le contenu.
func (w *webBridge) auditEnvSeal(r *http.Request, id *core.Principal, method string, args json.RawMessage, res any) {
	if w.audit == nil || id == nil || method != "projectApply" {
		return
	}
	m, isMap := res.(map[string]any)
	if !isMap || m["sealed"] != true {
		return
	}
	var a struct {
		Path string `json:"path"`
	}
	if json.Unmarshal(args, &a) != nil {
		return
	}
	_ = w.audit.Record(core.AuditEntry{User: id.Login, Role: id.Role, Src: requestSource(r), Method: "env.approve", Target: a.Path, Reason: "ui-save", OK: true})
}

// shellOnlyMethods : méthodes qui ne sont JAMAIS servies par une instance d'identité à un client web : la fenêtre native (ou « desktop --web » pour quit et setTheme) en est seule maîtresse.
// Test : TestMethodesReserveesALaCoqueJamaisParLInstance.
var shellOnlyMethods = []string{"quit", "setTheme", "webUIOpen", "webUIRegen", "clipboardRead", "clipboardWrite"}

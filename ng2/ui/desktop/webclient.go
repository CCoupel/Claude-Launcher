package desktop

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"regexp"
	"sort"
	"time"
)

// ── Client = navigateur (v8.1.0, décision P9, #260 ; contracts/desktop-dispatch.md « Client = navigateur ») ──────────────────────────────────────────────────────────
//
// L'état d'interface (sélection, carte rafraîchie, équipe) appartient à un CLIENT : un navigateur (cookie cl_client, ou dérivé du cookie de session en mode jeton) ou la
// fenêtre native (nativeClient). Les onglets d'un même navigateur partagent le cookie, donc leur sélection.

// nativeClient : le client unique de la fenêtre native (Wails) ; aussi le client d'un appel sans client web (liaison, tests directs).
const nativeClient = "native"

var clientIDRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

// newClientID : 128 bits de crypto/rand, en hexadécimal.
func newClientID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// clientCookieName : même règle que le cookie de session (cookieName) : « __Host-cl_client » en https sans sous-chemin, « __Secure-cl_client » en https avec sous-chemin
// (« __Host- » exige Path=/), sinon « cl_client_<port> » (ou « cl_client »).
func (w *webBridge) clientCookieName(r *http.Request) string {
	if w.public != nil && w.public.HTTPS() {
		if baseOf(r) == "" {
			return "__Host-cl_client"
		}
		return "__Secure-cl_client"
	}
	port := w.port
	if port == "" {
		if _, p, err := net.SplitHostPort(r.Host); err == nil {
			port = p
		}
	}
	if port == "" {
		return "cl_client"
	}
	return "cl_client_" + port
}

// clientOf : le client de la requête. Mode jeton : les 16 premiers caractères hexadécimaux de SHA-256(cookie de session), aucun cookie posé. Modes « none » et « proxy » :
// le cookie cl_client ; absent ou mal formé (pas exactement 32 caractères hexadécimaux) il est remplacé par une valeur neuve, posée sur rw (HttpOnly, SameSite=Strict, Secure en
// https, Path = préfixe public, cookie de session du navigateur). rw nil : aucun cookie posé. Sans cookie lisible (refusé par le navigateur) chaque requête a le sien :
// le flux garde alors le sien (comportement 8.0.0 au pire). Jamais journalisé.
func (w *webBridge) clientOf(rw http.ResponseWriter, r *http.Request) (id string, fresh bool) {
	if !w.noToken() {
		if c, err := r.Cookie(w.cookieName(r)); err == nil && c.Value != "" {
			sum := sha256.Sum256([]byte(c.Value))
			return hex.EncodeToString(sum[:])[:16], false
		}
		return newClientID(), true
	}
	name := w.clientCookieName(r)
	uid := spaceOf(r).ID
	if c, err := r.Cookie(name); err == nil && clientIDRe.MatchString(c.Value) && w.claimClient(c.Value, uid) {
		return c.Value, false
	}
	id = newClientID() // pas revendiqué ici (un client à usage unique n'est pas mémorisé) : il l'est quand le navigateur le présente
	if rw != nil {
		path := baseOf(r)
		if path == "" {
			path = "/"
		}
		http.SetCookie(rw, &http.Cookie{Name: name, Value: id, Path: path, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: w.public != nil && w.public.HTTPS()})
	}
	return id, true
}

// emitToClient : évènement aux seuls flux du client de l'espace uid (cards, team) — jamais aux autres clients de la même identité.
func (w *webBridge) emitToClient(uid, client, name string, data any) {
	b, err := json.Marshal(map[string]any{"name": name, "data": data})
	if err != nil {
		return
	}
	w.subMu.Lock()
	defer w.subMu.Unlock()
	for ch := range w.subs {
		if w.subUID[ch] != uid || w.subClient[ch] != client {
			continue
		}
		select {
		case ch <- b:
		default: // tampon plein : abandonné (il se reconnecte), comme sendTo
			w.dropSubLocked(ch)
		}
	}
}

// dropSubLocked : retire et ferme un abonné (subMu tenu).
func (w *webBridge) dropSubLocked(ch chan []byte) {
	delete(w.subs, ch)
	delete(w.subSess, ch)
	delete(w.subUID, ch)
	delete(w.subShell, ch)
	delete(w.subClient, ch)
	close(ch)
}

// clientOwner : l'identité qui a reçu (ou la première utilisé) un client, et l'instant.
type clientOwner struct {
	uid string
	at  time.Time
}

const maxClientOwners = 20000

// claimClient : le client appartient à uid (inconnu : inscrit ; connu d'une AUTRE identité : refusé — un cookie copié vers une autre identité ne donne rien et est remplacé).
func (w *webBridge) claimClient(client, uid string) bool {
	now := time.Now()
	w.clMu.Lock()
	defer w.clMu.Unlock()
	if o, ok := w.clOwner[client]; ok {
		if o.uid != uid {
			return false
		}
		w.clOwner[client] = clientOwner{uid, now}
		return true
	}
	if w.clOwner == nil {
		w.clOwner = map[string]clientOwner{}
	}
	if len(w.clOwner) >= maxClientOwners { // plein : les plus anciens (LRU, un quart) sont retirés ; jamais une remise à zéro qui libérerait tous les clients
		type kv struct {
			k  string
			at time.Time
		}
		all := make([]kv, 0, len(w.clOwner))
		for k, o := range w.clOwner {
			all = append(all, kv{k, o.at})
		}
		sort.Slice(all, func(i, j int) bool { return all[i].at.Before(all[j].at) })
		for _, e := range all[:len(all)/4] {
			delete(w.clOwner, e.k)
		}
	}
	w.clOwner[client] = clientOwner{uid, now}
	return true
}

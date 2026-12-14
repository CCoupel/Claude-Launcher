package desktop

import (
	"bytes"
	"encoding/json"
	"sync/atomic"
	"time"
)

// userCardEvery : cadence de relecture de la carte des projets sélectionnés (l'admin : 2 s, refreshCards) ; var : réduite par les tests.
var userCardEvery = atomicDuration(3 * time.Second)

// clientGrace : après la fermeture du dernier flux d'un client, sa sélection est gardée ce temps (un rechargement de page la retrouve) puis retirée ; var : réduite par les tests.
var clientGrace = atomicDuration(60 * time.Second)

// clientSel : l'état d'un client (navigateur ou « native ») sur une instance : son projet sélectionné et ses flux ouverts (#260).
type clientSel struct {
	sel   string
	flows int
	gone  *time.Timer // nettoyage programmé quand le dernier flux s'est fermé
}

// cardLast : la dernière carte envoyée à un client (identifiant de projet et contenu).
type cardLast struct {
	id   string
	json []byte
}

// clientKey : "" (appel sans client web : fenêtre native, liaison, tests directs) est le client « native ».
func clientKey(c string) string {
	if c == "" {
		return nativeClient
	}
	return c
}

// clientLocked : l'état du client, créé à la demande (tabs.mu tenu).
func (u *userSpace) clientLocked(client string) *clientSel {
	if u.tabs.sels == nil {
		u.tabs.sels = map[string]*clientSel{}
	}
	cs := u.tabs.sels[client]
	if cs == nil {
		cs = &clientSel{}
		u.tabs.sels[client] = cs
	}
	return cs
}

// clientOpen : un flux d'évènements de plus pour ce client (l'ouverture d'une page, d'un onglet). Une nouvelle page reçoit de nouveau sa carte (rechargement).
func (u *userSpace) clientOpen(client string) {
	client = clientKey(client)
	u.tabs.mu.Lock()
	cs := u.clientLocked(client)
	cs.flows++
	if cs.gone != nil {
		cs.gone.Stop()
		cs.gone = nil
	}
	delete(u.tabs.cardLast, client)
	u.tabs.mu.Unlock()
	u.kickCard()
}

// clientClose : un flux de moins ; le dernier fermé, la sélection du client est retirée après clientGrace (un rechargement de page la retrouve) et la carte n'est plus calculée
// pour une sélection qui n'a plus aucun client.
func (u *userSpace) clientClose(client string) {
	client = clientKey(client)
	u.tabs.mu.Lock()
	defer u.tabs.mu.Unlock()
	cs := u.tabs.sels[client]
	if cs == nil {
		return
	}
	if cs.flows > 0 {
		cs.flows--
	}
	if cs.flows > 0 || client == nativeClient {
		return
	}
	u.armGoneLocked(client, cs)
}

// armGoneLocked : programme le retrait de l'entrée du client après clientGrace s'il n'a toujours aucun flux (tabs.mu tenu).
func (u *userSpace) armGoneLocked(client string, cs *clientSel) {
	if cs.gone != nil {
		cs.gone.Stop()
	}
	cs.gone = time.AfterFunc(clientGrace.get(), func() {
		u.tabs.mu.Lock()
		defer u.tabs.mu.Unlock()
		if cur := u.tabs.sels[client]; cur == cs && cs.flows == 0 {
			delete(u.tabs.sels, client)
			delete(u.tabs.cardLast, client)
		}
	})
}

// selOf : le projet sélectionné par un client.
func (u *userSpace) selOf(client string) string {
	u.tabs.mu.Lock()
	defer u.tabs.mu.Unlock()
	if cs := u.tabs.sels[clientKey(client)]; cs != nil {
		return cs.sel
	}
	return ""
}

// cardClients : les clients (avec un flux ouvert) qui ont ce projet sélectionné.
func (u *userSpace) cardClients(path string) []string {
	u.tabs.mu.Lock()
	defer u.tabs.mu.Unlock()
	var out []string
	for c, cs := range u.tabs.sels {
		if cs.sel == path && cs.flows > 0 {
			out = append(out, c)
		}
	}
	return out
}

// emitC : un évènement aux seuls flux d'un client ; sans émetteur par client (tests directs) : à tous les flux de l'identité, comme avant la v8.1.0.
func (u *userSpace) emitC(client, name string, data any) {
	if u.emitClient != nil {
		u.emitClient(client, name, data)
		return
	}
	if u.emit != nil {
		u.emit(name, data)
	}
}

// emitCards : la carte d'un projet aux seuls clients qui l'ont sélectionné.
func (u *userSpace) emitCards(path string, c userCard) { u.emitCardsAlso("", path, c) }

// emitCardsAlso : comme emitCards, et au client qui vient d'agir (reçoit toujours le résultat de son action, sélection ou non) ; "" : aucun de plus.
func (u *userSpace) emitCardsAlso(actor, path string, c userCard) {
	cl := u.cardClients(path)
	if actor != "" {
		have := false
		for _, x := range cl {
			have = have || x == actor
		}
		if !have {
			cl = append(cl, actor)
		}
	}
	if u.emitClient == nil { // sans émetteur par client : un seul envoi à l'identité
		if len(cl) > 0 && u.emit != nil {
			u.emit("cards", c)
		}
		return
	}
	for _, client := range cl {
		u.emitClient(client, "cards", c)
	}
}

// selectCard : mémorise le projet sélectionné PAR CE CLIENT et démarre (une fois) la boucle qui tient à jour les cartes sélectionnées.
func (u *userSpace) selectCard(client, id string) {
	client = clientKey(client)
	u.tabs.mu.Lock()
	cs := u.clientLocked(client)
	cs.sel = id
	if cs.flows == 0 && client != nativeClient { // aucun flux (jamais ouvert ou déjà fermé) : l'entrée est retirée à l'échéance, jamais gardée sans borne
		u.armGoneLocked(client, cs)
	}
	delete(u.tabs.cardLast, client)
	if u.tabs.cardKick == nil {
		u.tabs.cardKick = make(chan struct{}, 1)
	}
	u.tabs.mu.Unlock()
	u.tabs.cardOnce.Do(func() { go u.cardLoop() })
	if client == nativeClient && u.onSelect != nil { // la coque ne suit que la sélection de la fenêtre native (a.sel = client native)
		u.onSelect(id)
	}
}

// kickCard : relecture immédiate des cartes sélectionnées (après un démarrage, une fermeture, un changement d'état).
func (u *userSpace) kickCard() {
	u.tabs.mu.Lock()
	k := u.tabs.cardKick
	u.tabs.mu.Unlock()
	if k == nil {
		return
	}
	select {
	case k <- struct{}{}:
	default:
	}
}

// activeSels : projet sélectionné de chaque client qui a un flux ouvert (la fenêtre native en a un en permanence).
func (u *userSpace) activeSels() map[string]string {
	u.tabs.mu.Lock()
	defer u.tabs.mu.Unlock()
	out := map[string]string{}
	for c, cs := range u.tabs.sels {
		if cs.sel != "" && cs.flows > 0 {
			out[c] = cs.sel
		}
	}
	return out
}

// cardLoop : comme refreshCards / cardsLoop de l'admin — les cartes des projets sélectionnés (UNION des sélections des clients actifs, chacune lue une fois) sont relues toutes
// les userCardEvery et à chaque signal, et renvoyées seulement à leur client, seulement si elles ont changé ; rien tant qu'aucun client n'est connecté ; arrêtée avec l'instance.
func (u *userSpace) cardLoop() {
	tk := time.NewTicker(userCardEvery.get())
	defer tk.Stop()
	for {
		select {
		case <-u.done:
			return
		case <-tk.C:
		case <-u.tabs.cardKick:
		}
		if (u.emit == nil && u.emitClient == nil) || u.clients.Load() <= 0 || u.tabs.shut.Load() {
			continue
		}
		sels := u.activeSels()
		byID := map[string][]string{}
		for c, id := range sels {
			byID[id] = append(byID[id], c)
		}
		for id, clients := range byID {
			u.refreshResume(id)
			c := u.cardFor(id)
			b, _ := json.Marshal(c)
			for _, client := range clients {
				u.tabs.mu.Lock()
				cs := u.tabs.sels[client]
				still := cs != nil && cs.sel == id && cs.flows > 0
				l := u.tabs.cardLast[client]
				same := l.id == id && bytes.Equal(l.json, b)
				if still && !same {
					if u.tabs.cardLast == nil {
						u.tabs.cardLast = map[string]cardLast{}
					}
					u.tabs.cardLast[client] = cardLast{id, b}
				}
				u.tabs.mu.Unlock()
				if still && !same {
					u.emitC(client, "cards", c)
				}
			}
		}
	}
}

// durée lue par des goroutines de fond et réduite par les tests : accès atomique (pas de course entre un test et la boucle d'un test précédent).
type tunedDuration struct{ v atomic.Int64 }

func atomicDuration(d time.Duration) *tunedDuration {
	t := &tunedDuration{}
	t.v.Store(int64(d))
	return t
}

func (t *tunedDuration) get() time.Duration { return time.Duration(t.v.Load()) }

// set : nouvelle valeur ; rend la restauration de l'ancienne.
func (t *tunedDuration) set(d time.Duration) (restore func()) {
	old := t.v.Swap(int64(d))
	return func() { t.v.Store(old) }
}

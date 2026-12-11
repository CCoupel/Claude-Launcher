package desktop

import (
	"encoding/json"
	"sync/atomic"
	"time"
)

// userCardEvery : cadence de relecture de la carte du projet sélectionné (l'admin : 2 s, refreshCards) ; var : réduite par les tests.
var userCardEvery = atomicDuration(3 * time.Second)

// selectCard : mémorise le projet sélectionné et démarre (une fois) la boucle qui tient sa carte à jour.
func (u *userSpace) selectCard(id string) {
	u.tabs.mu.Lock()
	u.tabs.sel = id
	if u.tabs.cardKick == nil {
		u.tabs.cardKick = make(chan struct{}, 1)
	}
	u.tabs.mu.Unlock()
	u.tabs.cardOnce.Do(func() { go u.cardLoop() })
	if u.onSelect != nil {
		u.onSelect(id)
	}
}

// kickCard : relecture immédiate de la carte sélectionnée (après un démarrage, une fermeture, un changement d'état).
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

// cardLoop : comme refreshCards / cardsLoop de l'admin — la carte du projet sélectionné est relue toutes les userCardEvery et à chaque signal, et
// renvoyée seulement si elle a changé ; rien tant qu'aucun client n'est connecté ; arrêtée avec l'instance.
func (u *userSpace) cardLoop() {
	tk := time.NewTicker(userCardEvery.get())
	defer tk.Stop()
	var lastID string
	var lastJSON []byte
	for {
		select {
		case <-u.done:
			return
		case <-tk.C:
		case <-u.tabs.cardKick:
		}
		if u.emit == nil || u.clients.Load() <= 0 || u.tabs.shut.Load() {
			continue
		}
		u.tabs.mu.Lock()
		id := u.tabs.sel
		u.tabs.mu.Unlock()
		if id == "" {
			continue
		}
		u.refreshResume(id)
		c := u.cardFor(id)
		u.tabs.mu.Lock()
		still := u.tabs.sel == id
		u.tabs.mu.Unlock()
		if !still {
			continue
		}
		b, _ := json.Marshal(c)
		if id == lastID && string(b) == string(lastJSON) {
			continue
		}
		lastID, lastJSON = id, b
		u.emit("cards", c)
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

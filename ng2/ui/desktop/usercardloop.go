package desktop

import (
	"encoding/json"
	"time"
)

// userCardEvery : cadence de relecture de la carte du projet sélectionné (l'admin : 2 s, refreshCards) ; var : réduite par les tests.
var userCardEvery = 3 * time.Second

// selectCard : mémorise le projet sélectionné et démarre (une fois) la boucle qui tient sa carte à jour.
func (u *userSpace) selectCard(id string) {
	u.tabs.mu.Lock()
	u.tabs.sel = id
	if u.tabs.cardKick == nil {
		u.tabs.cardKick = make(chan struct{}, 1)
	}
	u.tabs.mu.Unlock()
	u.tabs.cardOnce.Do(func() { go u.cardLoop() })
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
	tk := time.NewTicker(userCardEvery)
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

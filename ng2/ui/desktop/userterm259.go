package desktop

import (
	"fmt"
	"time"

	"claude-launcher-ng2/core"
	"claude-launcher-ng2/internal/tun"
)

// Terminal d'un projet d'utilisateur dont l'exec est coupé (contracts/user-backends.md §10, #259) : l'onglet reste ouvert, « déconnecté », la saisie est refusée ; une tentative de
// rattachement par onglet, au rythme du sondeur (10 s, 20 s… 5 min), à la MÊME session tmux seulement (même objet : même date de création du pod ou du conteneur, et session présente) ;
// sinon la ligne « projet redémarré ou arrêté : Ouvrir pour le relancer », SANS démarrage. Fermer l'onglet arrête les tentatives ; pas de tentative tant que le backend est en pause.

// userReconnectEvery : pause entre deux tentatives ; 0 : le rythme du sondeur (NextProbeDelay). Réglée par les tests.
var userReconnectEvery = tun.Of(time.Duration(0))

func reconnectDelay(tries int) time.Duration {
	if d := userReconnectEvery.Get(); d > 0 {
		return d
	}
	return core.NextProbeDelay(tries)
}

// userConnectionLost : le client tmux s'est terminé sans que la session ait CERTAINEMENT disparu (backend injoignable, exec coupé) : ce n'est pas une fin de claude.
func (t *projTerm) userConnectionLost() bool {
	t.mu.Lock()
	det := t.detaching
	t.mu.Unlock()
	if det || t.hs().stopped() {
		return false
	}
	return !t.user.e.SessionAbsentSure(t.ctr)
}

// userReconnect : boucle de rattachement ; vrai : un nouveau client est attaché (le terminal reprend) ; faux : l'onglet est terminé ou fermé.
func (t *projTerm) userReconnect() bool {
	uo := t.user
	t.setState("disconnected", "backend "+uo.backend+" injoignable")
	for tries := 0; ; {
		d := reconnectDelay(tries)
		fmt.Fprintf(t, "\r\n\033[33m⊘ backend %s injoignable — nouvelle tentative dans %d s (session tmux intacte sur le backend)\033[0m\r\n", uo.backend, int(d/time.Second))
		// attente par tranches : la fermeture de l'onglet, l'arrêt du launcher ou la libération de l'instance l'interrompent sans attendre le délai complet
		for waited := time.Duration(0); waited < d; waited += 200 * time.Millisecond {
			select {
			case <-t.stop:
				return false
			case <-uo.u.done:
				return false
			case <-time.After(min(200*time.Millisecond, d-waited)):
			}
			if t.hs().stopped() {
				return false
			}
		}
		t.mu.Lock()
		det := t.detaching
		t.mu.Unlock()
		if det || t.hs().stopped() {
			return false
		}
		if uo.u.healthOf(uo.backend).State == core.StatePaused { // en pause : aucune tentative
			tries = 0
			continue
		}
		created, err := uo.e.ObjectCreated(t.ctr)
		if err != nil { // toujours injoignable
			tries++
			continue
		}
		// fail-closed : date d'origine inconnue, objet recréé, objet d'un autre propriétaire ou session disparue → aucun rattachement, jamais de démarrage
		if uo.created == "" || created != uo.created || uo.e.OwnerOf(t.ctr) != nil || uo.e.SessionAbsentSure(t.ctr) {
			fmt.Fprintf(t, "\r\n\033[33mprojet redémarré ou arrêté : Ouvrir pour le relancer\033[0m\r\n")
			t.setState("closed", "projet redémarré ou arrêté")
			t.hs().removeTab(t.path, t)
			return false
		}
		if aerr := t.attach(); aerr != nil {
			tries++
			continue
		}
		fmt.Fprintf(t, "\r\n\033[32m✓ rattaché\033[0m\r\n")
		t.setState("ready", "")
		t.spawn(t.watcher)
		return true
	}
}

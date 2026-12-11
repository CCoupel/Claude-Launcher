package desktop

import (
	"time"

	"claude-launcher-ng2/core"
)

// ── Déplacer / renommer un projet (#216, contracts/desktop-dispatch.md « projectMoveInfo » / « projectMove ») ──

// moveEnv : environnement du déplacement pour cette fenêtre — chemins : bases de config.conf ; « ouvert ici » : onglet ou
// session vue ; autre launcher : propriétaire vivant (vérification bornée).
func (a *App) moveEnv() core.MoveEnv {
	return core.MoveEnv{
		Roots:    a.conf().Roots,
		OpenHere: a.projectOpen,
		Foreign: func(path string) string {
			res := make(chan string, 1)
			go func() { res <- foreignOwner.Get()(path) }()
			select {
			case who := <-res:
				return who
			case <-time.After(foreignOwnerTimeout.Get()):
				return core.UnverifiablePrefix + " : propriétaire non vérifiable"
			}
		},
		Running: func(path string) string { // listing des moteurs : borné comme le propriétaire (un moteur qui ne répond pas ne bloque pas)
			res := make(chan string, 1)
			go func() { res <- runningOwner.Get()(path) }()
			select {
			case what := <-res:
				return what
			case <-time.After(foreignOwnerTimeout.Get()):
				return core.UnverifiablePrefix + " : conteneur non vérifiable"
			}
		},
	}
}

// moveArgs : arguments de projectMove.
type moveArgs struct {
	Path, Base, Category, Name string
	NewCategory                bool
}

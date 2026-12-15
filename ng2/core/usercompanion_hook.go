package core

import (
	"path/filepath"
	"sync/atomic"
)

// Point d'accroche « backends modifiés » (v8.2.0, #405 ; contracts/user-backends.md §4 bis « Relance automatique ») : appelé APRÈS une écriture réussie du backends.yaml d'une
// identité ou d'un identifiant de backend de son coffre. La liaison (ui/desktop) y branche la passe de réconciliation du compagnon ; jamais d'appel au backend dans la requête.
// Identité vide : fichier de la plateforme ou secret commun — toutes les identités sont concernées.

var backendsChangedHook atomic.Pointer[func(identity string)]

// SetBackendsChangedHook : pose (ou retire, nil) le rappel ; la liaison l'appelle une fois au démarrage du serveur.
func SetBackendsChangedHook(fn func(identity string)) {
	if fn == nil {
		backendsChangedHook.Store(nil)
		return
	}
	backendsChangedHook.Store(&fn)
}

func notifyBackendsChanged(identity string) {
	if h := backendsChangedHook.Load(); h != nil {
		(*h)(identity)
	}
}

// notifyBackendsFile : déduit l'identité du chemin d'un backends.yaml écrit (users/<identité>/backends.yaml, ou celui de la plateforme) ; tout autre fichier est ignoré.
func notifyBackendsFile(path string) {
	if filepath.Base(path) != "backends.json" {
		return
	}
	dir := filepath.Dir(path)
	switch {
	case filepath.Dir(dir) == filepath.Clean(UsersDir()):
		notifyBackendsChanged(filepath.Base(dir))
	case filepath.Clean(path) == filepath.Clean(BackendsPath()):
		notifyBackendsChanged("")
	}
}

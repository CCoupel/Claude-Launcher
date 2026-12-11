package desktop

import (
	"fmt"

	"claude-launcher-ng2/core"
)

// openNativeTab : fixture de test d'un onglet NATIF (projTerm de la coque sur un chemin de l'arbre) — ce que faisait App.open avant le retrait du code natif par chemin
// (E6 C1) : un onglet, l'ouverture inscrite à la barrière puis lancée. Sert aux tests de la mécanique de projTerm (surveillant, tailles, barrière d'ouverture) ;
// l'ouverture d'un projet du poste passe par l'instance (openUserProject).
func openNativeTab(a *App, path string, mode core.LaunchMode) (any, error) {
	a.mu.Lock()
	n, ok := a.node(path)
	t := a.terms[path]
	a.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("projet inconnu : %s", path)
	}
	if t != nil && !t.isReadOnly() && t.info().State != "error" {
		return map[string]any{"tab": path}, nil
	}
	t = newProjTerm(a, n, mode)
	if !a.addTab(t) {
		return map[string]any{"tab": path}, nil
	}
	a.openGate.begin()
	go func() {
		t.run()
		a.bg(a.readCtr)
	}()
	return map[string]any{"tab": path}, nil
}

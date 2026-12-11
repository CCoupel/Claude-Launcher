package desktop

import (
	"fmt"
	"os/exec"
	"strings"

	"claude-launcher-ng2/core"
	"claude-launcher-ng2/platform"
)

// LOT-1.4b E3b — opérations de l'instance sur un projet de l'HÔTE du poste (backend local) : la session vit dans le tmux local dédié, aucun conteneur à arrêter.

// hostTmux : commande tmux sur le socket dédié du poste (hors toute session tmux courante).
func hostTmux(args ...string) *exec.Cmd {
	c := platform.NoWindow(exec.Command("tmux", append([]string{"-L", deskSocket()}, args...)...))
	c.Env = core.EnvWithout("TMUX", "TMUX_PANE")
	return c
}

// askCloseHost : « Fermer » d'un projet de l'hôte — une question (claude + teammates · session fermée), jamais d'arrêt avant le « o ».
func (u *userSpace) askCloseHost(id, name, dir string) (any, error) {
	u.tabs.mu.Lock()
	_, busy := u.tabs.closing[id]
	u.tabs.mu.Unlock()
	if busy {
		return map[string]any{"msg": name + " : fermeture déjà en cours"}, nil
	}
	t := u.term(id)
	alive := hostSessionAlive(deskSocket(), hostSession(dir))
	pl := userClosePlan{id: id, name: name, hostDir: dir, session: alive, tab: t != nil}
	switch {
	case !alive && t == nil:
		return map[string]any{"msg": name + " : rien ne tourne, rien à fermer"}, nil
	case !alive: // onglet sans session : simplement retiré
		u.startCloseUser(pl)
		return map[string]any{"msg": "⏻ " + name + " : onglet fermé"}, nil
	}
	what := "claude"
	if t != nil {
		if l := t.lastLayout(); l != nil {
			if n := len(l.Panes) + t.hiddenCount() - 1; n > 0 {
				what += fmt.Sprintf(" + %d teammate(s)", n)
			}
		}
	}
	u.tabs.mu.Lock()
	if u.tabs.plans == nil {
		u.tabs.plans = map[string]userClosePlan{}
	}
	u.tabs.plans[id] = pl
	u.tabs.mu.Unlock()
	return map[string]any{"question": "Fermer " + name + " ? " + what + " · session de l'hôte fermée (rien n'est perdu) · o/N"}, nil
}

// runCloseHost : arrêt gracieux de la session claude (core.StopSession, comme runClose du natif), session tmux supprimée, onglet détaché.
func (u *userSpace) runCloseHost(pl userClosePlan, step func(string)) error {
	if pl.session {
		sess := hostSession(pl.hostDir)
		t := func(args ...string) (string, error) {
			b, err := hostTmux(args...).Output()
			return strings.TrimSpace(string(b)), err
		}
		if err := core.StopSession(t, "="+sess+":", false, closeWait, step); err != nil {
			return err
		}
		_ = hostTmux("kill-session", "-t", "="+sess).Run()
	}
	if t := u.term(pl.id); t != nil {
		userHost{u}.removeTab(pl.id, t)
		t.detach()
	}
	return nil
}

// hostSessions : sessions tmux vivantes du socket dédié du poste (nom → vrai) ; aucune si le serveur tmux n'existe pas.
func hostSessions() map[string]bool {
	out, err := hostTmux("list-sessions", "-F", "#{session_name}").Output()
	m := map[string]bool{}
	if err != nil {
		return m
	}
	for _, l := range strings.Fields(string(out)) {
		m[l] = true
	}
	return m
}

package desktop

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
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

// hostOpen : le projet de l'hôte est ouvert ici (onglet de l'instance) ou vivant (session tmux locale).
func (u *userSpace) hostOpen(id, dir string) bool {
	return u.term(id) != nil || hostSessionAlive(deskSocket(), hostSession(dir))
}

// hostMoveEnv : l'environnement des gardes (écriture de l'env.yaml, déplacement) pour l'hôte du poste — « ouvert » = onglet ou session locale ; propriétaire d'un autre launcher
// et conteneur actif : mêmes vérifications que partout (core).
func (u *userSpace) hostMoveEnv(id string) core.MoveEnv {
	st, _ := core.ResolveStation()
	return core.MoveEnv{Roots: []string{filepath.Join(st.Root, "PROJETS")}, OpenHere: func(path string) bool { return u.hostOpen(id, path) }}
}

// hostProjectSettings : réglages d'un projet de l'hôte — mêmes champs que l'admin (core.ReadProjectSettings), formulaire verrouillé (envLocked) tant que le projet est ouvert
// ou actif ailleurs (#216, pour toute identité).
func (u *userSpace) hostProjectSettings(id, dir string, raw json.RawMessage) (any, error) {
	var in struct {
		Changes []core.ConfigChange `json:"changes"`
	}
	_ = json.Unmarshal(raw, &in)
	s := core.ReadProjectSettings(dir, core.LoadConfig(), in.Changes)
	s.Assigned, s.Backend = true, core.HostBackendName
	s.Backends = []string{core.HostBackendName}
	b, _ := json.Marshal(s)
	out := map[string]any{}
	_ = json.Unmarshal(b, &out)
	open := u.hostOpen(id, dir)
	why := ""
	if blockers := core.EnvEditBlockers(u.hostMoveEnv(id), dir); len(blockers) > 0 {
		why = core.EnvEditMessage(blockers)
	}
	out["open"], out["envLocked"], out["envLockReason"] = open, why != "", why
	return out, nil
}

// hostProjectApply : applique les réglages d'un projet de l'hôte (core.ApplyProjectSettings, comme l'admin) ; le backend d'un projet existant ne change pas.
func (u *userSpace) hostProjectApply(id, dir string, raw json.RawMessage) (any, error) {
	var in core.ProjectChange
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("projectApply : arguments invalides : %v", err)
	}
	if in.Backend != nil && *in.Backend != core.HostBackendName {
		return map[string]any{"ok": false, "field": "backend", "msg": msgBackendFixed}, nil
	}
	env := u.hostMoveEnv(id)
	var envWarns []string
	in.EnvGuard = func() []string {
		b, w := core.EnvEditCheck(env, dir)
		envWarns = w
		if (in.Backend != nil || in.Image != nil) && len(w) > 0 {
			b = append(b, core.EnvBlockUnknown)
		}
		return b
	}
	in.EnvRecheck = func() []string { return core.EnvEditBlockers(core.MoveEnv{OpenHere: env.OpenHere}, dir) } // revérification rapide sous verrou : l'état local seulement
	r := core.ApplyProjectSettings(dir, u.hostOpen(id, dir), in)
	if r.Color {
		u.cfgForget()
		u.invalidate()
		if t := u.term(id); t != nil {
			t.setColor(u.colorOfID(id))
			t.applyNow()
		}
		userHost{u}.changed()
	}
	b, _ := json.Marshal(r)
	out := map[string]any{}
	_ = json.Unmarshal(b, &out)
	if len(envWarns) > 0 && r.OK {
		out["warn"] = envWarns[0]
	}
	return out, nil
}

package desktop

import (
	"claude-launcher-ng2/internal/tun"
	"os/exec"
	"time"

	"claude-launcher-ng2/core"
	"claude-launcher-ng2/platform"
)

// ── Rafraîchir un projet et forcer sa fermeture (#158) ────────────────────
// Contrat : contracts/desktop-dispatch.md (v6.2.0, LOT-3).

// refreshTimeout : délai global d'un rafraîchissement ; au-delà, le dernier
// évènement est émis avec ce qui n'a pas fini en erreur.
var refreshTimeout = tun.Of(30 * time.Second)

// RefreshStep : une étape de l'évènement `refresh`.
type RefreshStep struct {
	ID     string `json:"id"`
	State  string `json:"state"`            // wait, run, ok, err
	Msg    string `json:"msg,omitempty"`    // err : la cause ; ok : raison d'un « sans objet » (#448)
	ReadAt int64  `json:"readAt,omitempty"` // dernière lecture réussie (secondes Unix) : ok = maintenant, err = la valeur gardée (#448)
}

// RefreshEvent : avancement du rafraîchissement d'un projet.
type RefreshEvent struct {
	Path  string        `json:"path"`
	Steps []RefreshStep `json:"steps"`
	Done  bool          `json:"done"`
	Msg   string        `json:"msg"`
}

// hostSessionAlive : la session tmux locale d'un projet sur l'hôte existe.
func hostSessionAlive(sock, sess string) bool {
	c := platform.NoWindow(exec.Command("tmux", "-L", sock, "has-session", "-t", "="+sess))
	c.Env = core.EnvWithout("TMUX", "TMUX_PANE")
	return c.Run() == nil
}

// ── Fermeture forcée ──────────────────────────────────────────────────────

// backendIsK8s : le backend est de type k8s (instantané des backends, sans fichier).
func (a *App) backendIsK8s(name string) bool {
	if p := a.bkSnap.Load(); p != nil {
		for _, b := range *p {
			if b.Name == name {
				return b.K8s()
			}
		}
	}
	return false
}

// ctrUnreliableLocked : la dernière lecture des conteneurs n'est pas fiable (a.mu
// tenu) : jamais lue, ou backend en défaut, en erreur ou serveurs injoignables.
func (a *App) ctrUnreliableLocked(be string) string {
	return core.CtrUnreliable(be, a.ctr.Errs, a.ctr.Down, a.ctr.Diag)
}

// canForce : champ `canForce` de la ligne. Appelé avec a.mu tenu par Snapshot :
// pas d'appel tmux ici, seulement l'état de l'onglet.
func (a *App) canForce(path string, p core.ProjInfo) bool {
	t := a.terms[path]
	in := core.ForceInput{P: p, Tab: t != nil, K8s: a.backendIsK8s(p.Backend),
		Unreliable: a.ctrUnreliableLocked(p.Backend), NotRead: a.ctr.Env == nil}
	if t != nil && t.host.Load() {
		st := t.info().State
		in.HostGone = st == "closed" || st == "error"
	}
	ok, _, _ := core.ForceCloseable(in)
	return ok
}

// forceAsk : état au moment de la question de fermeture forcée.
type forceAsk struct {
	at         time.Time
	ctrRunning bool // le conteneur tournait déjà à la question
}

// forceAskTTL : au-delà, la question est tenue pour abandonnée (boîte annulée).
const forceAskTTL = 2 * time.Minute

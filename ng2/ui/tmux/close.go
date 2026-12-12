package tmux

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"claude-launcher-ng2/core"
)

// ── Fermeture d'un projet (#50) ───────────────────────────────────────────
//
// Ctrl+clic (ou Suppr) sur un projet du navigateur le ferme proprement :
//  1. « /exit » envoyé à claude (le leader) : sortie propre, marqueur posé, pas
//     de « ↺ » ensuite ;
//  2. attente de la fin de claude (core.StopSession), puis fermeture de la session tmux
//     (forcée si claude ne répond pas) : teammates compris ;
//  3. projet en conteneur : arrêt du conteneur (podman/docker stop ; k8s :
//     StatefulSet à 0 réplique, remis à 1 à l'ouverture suivante).
// Une session pilotée par un autre launcher n'est jamais fermée d'ici : il faut
// d'abord prendre la main (Entrée).

// closePlan : ce que fera la fermeture, décidé au Ctrl+clic. Seuls les projets d'identité se ferment d'ici : la
// fermeture (question, /exit, arrêt du conteneur ou du pod, fermeture forcée) est faite par l'instance de l'identité.
type closePlan struct {
	node     core.Node
	question string // vide : pas de question
	session  bool   // une session claude est à fermer
	window   bool   // fenêtre du hub à fermer
	force    bool   // fermeture forcée (#158) : conteneur, pod ou session disparu, ni /exit ni attente
	hubSess  string // session du hub…
	hubTgt   string // … et fenêtre du projet (=session:=fenêtre)
}

type closeMsg struct {
	path, step string
	done       bool
	err        error
}

// planClose : plan de fermeture du projet n, ou la raison du refus.
func (m model) planClose(n core.Node) (closePlan, string) {
	if _, busy := m.closing[n.Path]; busy {
		return closePlan{}, n.Name + " : fermeture déjà en cours"
	}
	if isUserID(n.Path) { // projet d'identité : question et arrêt faits par l'instance (mêmes règles que la fenêtre)
		if q := userSrc.AskForce(n.Path); q != "" { // affiché ouvert alors que le conteneur / la session n'existe plus
			return closePlan{node: n, question: q, force: true, window: tmuxWindows(targetSession(m.session))[n.Key],
				hubSess: targetSession(m.session), hubTgt: exactW(targetSession(m.session), n.Key)}, ""
		}
		q, msg := userSrc.AskClose(n.Path)
		if q == "" {
			return closePlan{}, msg
		}
		return closePlan{node: n, question: q, session: true, window: tmuxWindows(targetSession(m.session))[n.Key],
			hubSess: targetSession(m.session), hubTgt: exactW(targetSession(m.session), n.Key)}, ""
	}
	return closePlan{}, n.Name + " : projet hors identité — rien à fermer d'ici"
}

// startClose : lance la fermeture en tâche de fond ; l'avancement arrive par m.closeCh.
func (m *model) startClose(pl closePlan) tea.Cmd {
	if m.closing == nil {
		m.closing = map[string]string{}
	}
	first := m.closeCh == nil
	if first {
		m.closeCh = make(chan closeMsg, 32)
	}
	m.closing[pl.node.Path] = "fermeture…"
	ch := m.closeCh
	go func() {
		err := runClose(pl, func(s string) { ch <- closeMsg{path: pl.node.Path, step: s} })
		ch <- closeMsg{path: pl.node.Path, done: true, err: err}
	}()
	if first {
		return waitClose(ch)
	}
	return nil
}

func waitClose(ch <-chan closeMsg) tea.Cmd { return func() tea.Msg { return <-ch } }

// onClose : avancement d'une fermeture (pied du navigateur).
func (m model) onClose(c closeMsg) (model, tea.Cmd) {
	name := baseName(c.path)
	switch {
	case !c.done:
		m.closing[c.path] = c.step
		m.msg = "⏻ " + name + " : " + c.step
		return m, waitClose(m.closeCh)
	case c.err != nil:
		m.msg = "⚠ " + name + " : " + c.err.Error()
	default:
		m.msg = "✓ " + name + " fermé"
	}
	delete(m.closing, c.path)
	return m, tea.Batch(waitClose(m.closeCh), windowsCmd(m.session), ctrNowCmd(m.projectPaths(), 0),
		sessNowCmd(m.cfg, m.projectPaths()))
}

// runClose : fermeture d'un projet d'identité par l'instance (question déjà posée), puis fermeture de sa fenêtre du hub.
func runClose(pl closePlan, step func(string)) error {
	var err error
	if pl.force {
		err = userSrc.ConfirmForce(pl.node.Path)
	} else {
		err = userSrc.ConfirmClose(pl.node.Path, step)
	}
	if err != nil {
		return err
	}
	if pl.window {
		for i := 0; i < 20 && tmuxWindows(pl.hubSess)[pl.node.Key]; i++ {
			time.Sleep(100 * time.Millisecond)
		}
		_ = dtmux("kill-window", "-t", pl.hubTgt).Run()
	}
	return nil
}

// askClose : Ctrl+clic ou Suppr sur le projet n.
func (m model) askClose(n core.Node) (model, tea.Cmd) {
	if !n.Project {
		return m, nil
	}
	pl, why := m.planClose(n)
	if why != "" {
		m.msg = why
		return m, nil
	}
	if !m.launch {
		m.msg = "[dry-run] fermeture de " + n.Name
		return m, nil
	}
	m.closeAsk = &pl
	return m, nil
}

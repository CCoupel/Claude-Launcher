package tmux

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"claude-launcher-ng2/core"
)

// ── Fermeture d'un projet (#50) ───────────────────────────────────────────
//
// Ctrl+clic (ou Suppr) sur un projet du navigateur le ferme proprement :
//  1. « /exit » envoyé à claude (le leader) : sortie propre, marqueur posé, pas
//     de « ↺ » ensuite ;
//  2. attente de la fin de claude (closeWait), puis fermeture de la session tmux
//     (forcée si claude ne répond pas) : teammates compris ;
//  3. projet en conteneur : arrêt du conteneur (podman/docker stop ; k8s :
//     StatefulSet à 0 réplique, remis à 1 à l'ouverture suivante).
// Une session pilotée par un autre launcher n'est jamais fermée d'ici : il faut
// d'abord prendre la main (Entrée).

var closeWait = 30 * time.Second

// closePlan : ce que fera la fermeture, décidé au Ctrl+clic.
type closePlan struct {
	node     core.Node
	question string       // vide : pas de question (conteneur vide à arrêter)
	session  bool         // une session claude est à fermer
	window   bool         // fenêtre du hub à fermer
	abandon  bool         // session interrompue : la reprise est abandonnée
	user     bool         // projet d'identité : fermeture par l'instance (userSrc)
	force    bool         // fermeture forcée (#158) : conteneur, pod ou session disparu, ni /exit ni attente
	wasRun   bool         // … le conteneur tournait déjà à la question (relu avant d'agir)
	backend  string       // … son backend, pour relire l'état à la source
	engine   *core.Engine // projet en conteneur
	ctr      string       // … son conteneur (ou pod)
	hubSess  string       // session du hub…
	hubTgt   string       // … et fenêtre du projet (=session:=fenêtre)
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
			return closePlan{node: n, question: q, user: true, force: true, window: tmuxWindows(targetSession(m.session))[n.Key],
				hubSess: targetSession(m.session), hubTgt: exactW(targetSession(m.session), n.Key)}, ""
		}
		q, msg := userSrc.AskClose(n.Path)
		if q == "" {
			return closePlan{}, msg
		}
		return closePlan{node: n, question: q, session: true, user: true, window: tmuxWindows(targetSession(m.session))[n.Key],
			hubSess: targetSession(m.session), hubTgt: exactW(targetSession(m.session), n.Key)}, ""
	}
	p := m.projInfo(n)
	switch p.dot {
	case sessReadOnly, sessElse:
		who := p.live.Owner.Id
		return closePlan{}, n.Name + " : piloté par " + who + " — Entrée pour prendre la main, puis Ctrl+clic"
	}
	pl := closePlan{node: n, window: p.open, session: p.open || p.claudeLive(),
		hubSess: targetSession(m.session), hubTgt: exactW(targetSession(m.session), n.Key)}
	var what []string
	if b, ok := core.FindBackend(p.backend); ok && p.ctrKnown {
		if e, ok := core.EngineOf(b); ok {
			e = e.Of(p.ctr) // groupe de serveurs : celui du conteneur (#61)
			pl.engine, pl.ctr = &e, p.ctr.Name
		}
	}
	// #158 : affiché ouvert ou en erreur alors que le conteneur, le pod ou la session
	// n'existe plus : fermeture forcée (jamais si un autre launcher pilote : refusé plus haut)
	k8s := false
	if b, ok := core.FindBackend(p.backend); ok {
		k8s = b.K8s()
	}
	// (la reprise interrompue d'un projet sans session garde son « Abandonner » ci-dessous)
	abandonCase := p.dot == sessAnomaly && p.hasSess && !pl.session
	if ok, why, _ := core.ForceCloseable(core.ForceInput{P: p.core(), Tab: p.open, K8s: k8s,
		Unreliable: core.CtrUnreliable(p.backend, m.ctr.errs, m.ctr.down, m.ctr.diag)}); ok && !abandonCase {
		pl.force, pl.wasRun, pl.backend = true, p.ctrKnown && p.ctr.Running, p.backend
		pl.question = "Forcer la fermeture de " + n.Name + " ? " + why + " (sans attente) · o/N"
		if why == core.ForceWhyUnreachable {
			pl.question = "Forcer la fermeture de " + n.Name + " ? " + why + " — état local nettoyé seulement, rien côté backend · o/N"
		}
		return pl, ""
	}
	running := pl.engine != nil && (p.ctr.Running || p.ctr.Failed)
	stopText := ""
	if running {
		stopText = "conteneur arrêté"
		if pl.engine.B.K8s() {
			stopText = "pod k8s arrêté"
		}
		stopText += " (rien n'est perdu)"
	}
	switch p.dot {
	case sessNone:
		return closePlan{}, n.Name + " : rien ne tourne, rien à fermer"
	case sessReady:
		if !running {
			return closePlan{}, n.Name + " : rien à fermer"
		}
		return pl, "" // conteneur sans claude : arrêté sans question
	case sessAnomaly:
		switch {
		case p.hasSess && !pl.session:
			pl.abandon = true
			what = append(what, "reprise abandonnée (la conversation reste dans /resume)")
		case !running:
			return closePlan{}, n.Name + " : " + p.dotWhy
		}
	default:
		c := "claude"
		if t := m.teammates(p, pl); t > 0 {
			c += fmt.Sprintf(" + %d teammate(s)", t)
		}
		what = append(what, c)
	}
	if stopText != "" {
		what = append(what, stopText)
	}
	verb := "Fermer "
	if pl.abandon {
		verb = "Abandonner "
	}
	pl.question = verb + n.Name + " ? " + strings.Join(what, " · ") + " · o/N"
	return pl, ""
}

// teammates : panes de la session hors leader.
func (m model) teammates(p projInfo, pl closePlan) int {
	n := 0
	switch {
	case p.hasLive:
		n = p.live.Panes
	case pl.window:
		// fenêtre du projet et panes cachés de la réserve (#136)
		t := core.SessionTmux(func(args ...string) (string, error) { return tmuxOut(args...) })
		if ps, _, err := core.ProjectPanes(t, pl.hubTgt, core.ProjectHome(t, pl.hubTgt, false), false); err == nil {
			n = len(ps)
		}
	}
	return max(n-1, 0)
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

// sessionTmux : tmux de la session du projet — le hub (fenêtre du projet) ou
// celui du conteneur ; renvoie une commande « tmux args… » prête à lancer.
type sessionTmux = core.SessionTmux

func (pl closePlan) tmux() sessionTmux {
	if pl.engine != nil && pl.ctr != "" {
		e, name := *pl.engine, pl.ctr
		return func(args ...string) (string, error) { return e.Output(name, core.TmuxIn(args...)...) }
	}
	return func(args ...string) (string, error) { return tmuxOut(args...) }
}

// sessionTarget : cible tmux de la session (fenêtre du hub, ou session du conteneur).
func (pl closePlan) sessionTarget() string {
	if pl.engine != nil && pl.ctr != "" {
		return "=" + core.CtrSession + ":"
	}
	return pl.hubTgt
}

func runClose(pl closePlan, step func(string)) error {
	if pl.user {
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
	if pl.force {
		return runForceClose(pl, step)
	}
	if pl.abandon {
		// la conversation reste lisible (/resume) ; elle n'est plus proposée à la reprise
		m := core.CleanExitMarker(pl.node.Path) // au nom que lui donne claude (conteneur : chemin des backends)
		if err := os.MkdirAll(filepath.Dir(m), 0o755); err == nil {
			_ = os.WriteFile(m, nil, 0o644)
			now := time.Now()
			_ = os.Chtimes(m, now, now)
		}
		step("reprise abandonnée")
	}
	if pl.session {
		if pl.engine != nil {
			// dernier contrôle : quelqu'un a pu prendre la main depuis la question
			if o := pl.engine.Owner(pl.ctr); o.Alive() && o.Id != core.LauncherID() {
				return fmt.Errorf("piloté par %s depuis la question : fermeture annulée", o.Id)
			}
		}
		if err := stopSession(pl.tmux(), pl.sessionTarget(), pl.engine != nil && pl.ctr != "", step); err != nil {
			return err
		}
	}
	if pl.window {
		// conteneur : l'attache s'est terminée avec sa session et la fenêtre avec elle
		for i := 0; i < 20 && pl.engine != nil && tmuxWindows(pl.hubSess)[pl.node.Key]; i++ {
			time.Sleep(100 * time.Millisecond)
		}
		_ = dtmux("kill-window", "-t", pl.hubTgt).Run()
	}
	if pl.engine != nil {
		step("arrêt du conteneur…")
		if err := pl.engine.Stop(pl.node.Path, pl.ctr); err != nil {
			return err
		}
		if pl.engine.B.K8s() {
			step("pod arrêté (0 réplique)")
		} else {
			step("conteneur arrêté")
		}
	}
	return nil
}

// stopSession : /exit au leader, attente de sa sortie (closeWait), puis
// fermeture de la session tmux (core.StopSession).
func stopSession(t sessionTmux, target string, inCtr bool, step func(string)) error {
	return core.StopSession(t, target, inCtr, closeWait, step)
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
	if pl.question == "" {
		m.msg = "⏻ " + n.Name + " : arrêt du conteneur vide"
		return m, m.startClose(pl)
	}
	m.closeAsk = &pl
	return m, nil
}

// runForceClose (#158) : sans /exit ni attente — fenêtre du hub fermée, panes
// cachés orphelins tués, marque de sortie propre (la reprise ↺ est abandonnée),
// verrou de création périmé et fichier d'ordre supprimés (nettoyage commun
// core.CleanupProject), arrêt du conteneur demandé s'il existe encore.
func runForceClose(pl closePlan, step func(string)) error {
	// juste avant d'agir : état relu à la source ; le projet a pu revivre depuis la
	// question, ou la lecture échouer — rien n'est alors tué ni arrêté
	v := core.ReadCtrViewForced([]string{pl.node.Path})
	localOnly := core.CtrUnreliable(pl.backend, v.Errs, v.Down, v.Diag) != "" // backend injoignable : état local seulement
	if l, ok := v.Live[pl.node.Path]; ok && l.Claude || ok && l.Panes > 0 {
		return fmt.Errorf("une session est de nouveau vivante : fermeture forcée annulée, rien n'a été fermé")
	}
	cur, known := v.Found[pl.node.Path]
	if known && cur.Running && !pl.wasRun {
		return fmt.Errorf("son conteneur est de nouveau en marche : fermeture forcée annulée, rien n'a été fermé")
	}
	var orders []string
	if id, err := tmuxOut("display-message", "-p", "-t", pl.hubTgt, "#{window_id}"); err == nil && strings.TrimSpace(id) != "" {
		orders = append(orders, orderPath(strings.TrimSpace(id)))
	}
	if pl.window && dtmux("kill-window", "-t", pl.hubTgt).Run() == nil {
		step("fenêtre fermée")
	}
	hub := core.SessionTmux(func(args ...string) (string, error) { return tmuxOut(args...) })
	r := core.CleanupProject(pl.node.Path, hub, orders...)
	if r.Hidden > 0 {
		step(fmt.Sprintf("%d pane(s) caché(s) tué(s)", r.Hidden))
	}
	if r.Lock {
		step("verrou de création supprimé")
	}
	step("reprise abandonnée (marque de sortie propre)")
	if localOnly {
		step("état local seulement (backend injoignable) : rien n'est arrêté côté backend")
		return nil
	}
	if pl.engine != nil {
		if n := core.KillHiddenPanes(pl.tmux(), core.HomeCtr); n > 0 {
			step(fmt.Sprintf("%d pane(s) caché(s) du conteneur tué(s)", n))
		}
		if known && cur.Running && !cur.Failed { // en marche et sain : jamais arrêté d'ici
			step("conteneur en marche laissé tel quel")
			return nil
		}
		step("arrêt du conteneur…")
		if err := pl.engine.Stop(pl.node.Path, pl.ctr); err != nil {
			return err
		}
		step("arrêt du conteneur demandé")
	}
	return nil
}

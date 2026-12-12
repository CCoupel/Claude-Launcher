package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"time"

	"claude-launcher-ng2/core"
	"claude-launcher-ng2/platform"
)

// hostRefused : exécution sur l'hôte impossible (Windows : pas de tmux local).
func hostRefused() bool { return runtime.GOOS == "windows" }

// ── Onglets ───────────────────────────────────────────────────────────────

// addTab : enregistre t, sauf si le projet a déjà un onglet (deux ouvertures
// simultanées : double-clic et Entrée, ou reattach) ; false : t n'est pas pris.
func (a *App) addTab(t *projTerm) bool {
	a.mu.Lock()
	if a.terms[t.path] != nil {
		a.mu.Unlock()
		return false
	}
	a.terms[t.path] = t
	a.openTabs.Store(t.path, true)
	a.order = append(a.order, t.path)
	a.mu.Unlock()
	a.startAttention() // le relevé « teamleader en attente » tourne dès qu'un projet est ouvert (#223)
	a.changed()
	return true
}

// removeTab : retire l'onglet du projet path, s'il est encore celui de t
// (t nil : quel qu'il soit) — une ancienne session qui se termine ne retire
// pas l'onglet qui l'a remplacée.
func (a *App) removeTab(path string, t *projTerm) {
	a.mu.Lock()
	removed := a.terms[path]
	if removed == nil || t != nil && removed != t {
		a.mu.Unlock()
		return
	}
	delete(a.terms, path)
	a.forgetOpener(path) // la session est fermée : son ouvreur n'est plus connu (le prochain à ouvrir l'est)
	a.openTabs.Delete(path)
	for i, p := range a.order {
		if p == path {
			a.order = append(a.order[:i], a.order[i+1:]...)
			break
		}
	}
	a.mu.Unlock()
	removed.closeStop() // un onglet retiré (même en erreur) n'a plus de flusher ni de watcher vivants derrière lui
	a.changed()
	a.cardsChanged()
}

// detachTab : retire l'onglet sans fermer la session (elle continue dans tmux).
func (a *App) detachTab(path string) {
	t := a.term(path)
	if t != nil {
		t.detach()
	}
	a.removeTab(path, t)
}

// reattach : au démarrage, un onglet pour chaque session de projet encore vivante — sur l'hôte (tmux dédié) ou dans un conteneur de l'identité du poste si elle est à ce launcher ou à
// personne. UNE seule logique : celle de l'instance (reattachUser), jamais d'invite d'arrivée pour un projet piloté ailleurs.
func (a *App) reattach() {
	u := a.local.get(core.StationIdentity(), "")
	disc, _ := u.discover(true)
	es, _, _ := u.engines()
	var back []string
	for bn, d := range disc {
		if d == nil || d.err != nil {
			continue
		}
		for _, p := range d.projects {
			if !p.Running {
				continue
			}
			id := core.UserProjectID(bn, p.Category, p.Project)
			if e, ok := es[bn]; ok { // conteneur : seulement les sessions de ce launcher (#48), pas celles d'une autre machine
				if e.OwnerOf(p.Object) != nil { // piloté ailleurs : refus nommé du moteur
					continue
				}
			}
			if r, _ := u.reattachUser(id); r != nil {
				if m, ok := r.(map[string]any); ok && m["ok"] == true {
					back = append(back, p.Project)
				}
			}
		}
	}
	if len(back) > 0 {
		sort.Strings(back)
		a.setMsg("⬢ sessions retrouvées : " + strings.Join(back, ", "))
	}
}

// ── Fermeture (#50) : même plan que la coque ──────────────────────────────

type closePlan struct {
	path, name string
	question   string
	session    bool
	tab        bool
	abandon    bool
	engine     *core.Engine
	ctr        string
	host       *projTerm // projet sur l'hôte ouvert dans un onglet
}

var closeWait = 30 * time.Second

func (t *projTerm) lastLayout() *LayoutMsg {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.layout
}

// ── Création d'un projet, choix de l'exécution (F2) ───────────────────────

// ── Connexion claude.ai, diagnostic, outils, sortie ───────────────────────

// login : clic sur l'alerte de connexion : un onglet « login » lance
// claude /login sur ce poste, dans un pseudo-terminal.
func (a *App) login() error {
	bin := core.ClaudeBin()
	if strings.HasPrefix(bin, "'") {
		bin = strings.Trim(bin, "'")
	}
	path, err := exec.LookPath(bin)
	if err != nil {
		if core.InCluster() { // le pod du launcher n'embarque pas claude : la connexion se fait dans un projet ouvert (#175)
			return fmt.Errorf("connexion claude.ai : le pod du launcher n'a pas claude — ouvrir un projet, lancer /login dans son leader (la connexion est partagée par la config de claude commune), puis revenir ici")
		}
		return fmt.Errorf("claude introuvable sur ce poste : lancer /login dans le leader d'un projet ouvert")
	}
	key := "login:"
	if a.term(key) != nil {
		return nil
	}
	t := newProjTerm(a, core.Node{Path: key, Key: "login", Name: "login"}, core.LaunchNormal)
	a.addTab(t)
	go t.runPTY([]string{path, "/login"})
	return nil
}

// runPTY : onglet fait d'un seul terminal (pseudo-terminal local).
func (t *projTerm) runPTY(argv []string) {
	go t.flusher()
	w, h := t.size()
	home, _ := os.UserHomeDir()
	term, err := platform.StartTerminal(platform.TermSpec{Argv: argv, Dir: home, Cols: w, Rows: h})
	if err != nil {
		fmt.Fprintf(t, "\r\n⚠ %v\r\n", err)
		t.setState("error", err.Error())
		return
	}
	t.mu.Lock()
	t.pty = term
	t.mu.Unlock()
	t.setState("pty", "")
	buf := make([]byte, 32*1024)
	for {
		n, err := term.Read(buf)
		if n > 0 {
			_, _ = t.Write(buf[:n])
		}
		if err != nil {
			break
		}
	}
	_ = term.Wait()
	_ = term.Close()
	t.a.removeTab(t.path, t)
	go t.a.readUsage()
}

// diagText : sortie de « claude-launcher-ng2 backends » (même diagnostic).
func diagText() string {
	exe, err := platform.SelfExe()
	if err != nil {
		return err.Error()
	}
	c := platform.NoWindow(exec.Command(exe, "backends"))
	c.Env = append(os.Environ(), "CL_NO_UPDATE=1")
	out, err := c.CombinedOutput()
	if err != nil && len(out) == 0 {
		return err.Error()
	}
	return string(out)
}

// quitApp : « l » : launcher seul (projets gardés) ; « t » : tout fermer
// (sessions des projets de l'hôte arrêtées, conteneurs laissés à leur session,
// comme la coque qui ferme claude-hub).
func (a *App) quitApp(mode string) error {
	if mode == "t" && !hostRefused() {
		c := platform.NoWindow(exec.Command("tmux", "-L", deskSocket(), "kill-server"))
		c.Env = core.EnvWithout("TMUX", "TMUX_PANE")
		_ = c.Run()
	}
	go func() {
		a.Stop()
		quitHook.Get()()
	}()
	return nil
}

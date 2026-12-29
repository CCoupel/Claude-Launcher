package desktop

import (
	"context"
	"time"

	"claude-launcher-ng2/core"
	"claude-launcher-ng2/internal/tun"
)

// ── Nouveau projet : base, catégorie, nom (#214, contracts/desktop-dispatch.md « v6.6.0 ») ──

// BaseInfo : une base (racine de config.conf) proposée à la création.
type BaseInfo struct {
	Path    string `json:"path"`
	Missing bool   `json:"missing"`
}

// createArgs : arguments de `create` (contrat v6.6.0).
type createArgs struct {
	Base, Category string
	NewCategory    bool
	Name           string
	Source         string // empty (défaut) | git | template
	Raw            bool   // obsolète : ignoré (l'interface ne l'émet plus)
	Remote, URL    string
	Image, Backend string
}

// NewJob : création asynchrone en cours ou terminée (toutes sources : empty, template, git) ; champ `newJob` de l'instantané (contrat desktop-dispatch.md v7.1.1).
type NewJob struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Path   string       `json:"path,omitempty"`   // id du projet, connu dès la place réservée
	Source string       `json:"source,omitempty"` // empty | template | git
	Step   string       `json:"step"`
	Pct    int          `json:"pct"`
	State  string       `json:"state"`          // running, done, failed
	Steps  []NewJobStep `json:"steps"`          // liste fermée par source, émise en entier dès le début
	Tab    string       `json:"tab,omitempty"`  // state done : onglet ouvert
	Kept   bool         `json:"kept,omitempty"` // state failed : projet conservé arrêté (règle #302)
	Msg    string       `json:"msg,omitempty"`
}

// NewJobStep : une étape de la création : todo | running | done | failed ; s = secondes écoulées (figées une fois l'étape finie) ; phase : libellé de la phase du démarrage (étape « démarrage »).
type NewJobStep struct {
	Name  string `json:"name"`
	State string `json:"state"`
	S     int    `json:"s"`
	Phase string `json:"phase,omitempty"`
	// Items : liste à coches du démarrage (étape « démarrage » seulement), émise en entier, conservée à done / failed (desktop-dispatch.md v8.5.0, #466)
	Items []core.PhaseItem `json:"items,omitempty"`
	at    time.Time
}

// newSteps : toutes les étapes à faire.
func newSteps(names ...string) []NewJobStep {
	out := make([]NewJobStep, len(names))
	for i, n := range names {
		out[i] = NewJobStep{Name: n, State: "todo"}
	}
	return out
}

// jobSteps : liste fermée des étapes d'une création. container : le projet vit dans un conteneur (espace utilisateur, ou backend de l'admin).
func jobSteps(source string, userSpace, container bool) []string {
	switch {
	case userSpace && source == "git":
		return []string{"préparation", "création du conteneur", "démarrage", "clonage"}
	case userSpace:
		return []string{"préparation", "création du conteneur", "démarrage", "git init"}
	case source == "git":
		s := []string{"préparation", "réception", "résolution des deltas", "extraction"}
		if container {
			s = append(s, "démarrage")
		}
		return s
	}
	if container {
		return []string{"préparation", "git init", "démarrage"}
	}
	return []string{"préparation", "git init"}
}

// stepTo : l'étape name devient « en cours », les précédentes (en cours) sont finies ; un nom hors liste ne change aucune étape. Appelé sous le verrou du job.
func (j *createJob) stepTo(name string) {
	idx := -1
	for i := range j.Steps {
		if j.Steps[i].Name == name {
			idx = i
		}
	}
	if idx < 0 || j.Steps[idx].State != "todo" {
		return
	}
	now := time.Now()
	for i := 0; i < idx; i++ {
		if st := &j.Steps[i]; st.State == "todo" || st.State == "running" {
			if st.State == "todo" {
				st.at = now
			}
			st.State, st.S = "done", int(now.Sub(st.at).Seconds())
		}
	}
	j.Steps[idx].State, j.Steps[idx].at = "running", now
}

// endSteps : fin du job — ok : tout est fait ; sinon l'étape en cours est en échec (les suivantes restent à faire).
func (j *createJob) endSteps(ok bool) {
	now := time.Now()
	for i := range j.Steps {
		st := &j.Steps[i]
		switch {
		case ok && st.State != "done":
			if st.State == "todo" {
				st.at = now
			}
			st.State, st.S = "done", int(now.Sub(st.at).Seconds())
		case !ok && st.State == "running":
			st.State, st.S = "failed", int(now.Sub(st.at).Seconds())
		}
	}
}

// setPhase : libellé de phase de l'étape « démarrage ». Appelé sous le verrou du job.
func (j *createJob) setPhase(phase string) {
	for i := range j.Steps {
		if j.Steps[i].Name == "démarrage" {
			j.Steps[i].Phase = phase
		}
	}
}

// setItems : liste à coches de l'étape « démarrage » (copiée). Appelé sous le verrou du job.
func (j *createJob) setItems(items []core.PhaseItem) {
	for i := range j.Steps {
		if j.Steps[i].Name == "démarrage" {
			j.Steps[i].Items = append([]core.PhaseItem(nil), items...)
		}
	}
}

// frozen : copie de l'état pour l'instantané (étapes copiées, secondes des étapes en cours calculées à l'instant).
func (n NewJob) frozen() NewJob {
	n.Msg = core.SafeJobMessage(n.Msg) // un seul point pour tous les messages (admin, utilisateur, échec, annulation, conservé) : secrets masqués, contrôles C0/C1 et bidi retirés, borné
	n.Steps = append([]NewJobStep{}, n.Steps...)
	now := time.Now()
	for i := range n.Steps {
		if n.Steps[i].State == "running" {
			n.Steps[i].S = int(now.Sub(n.Steps[i].at).Seconds())
		}
	}
	return n
}

// newJobHold : durée pendant laquelle une création terminée reste dans l'instantané.
var newJobHold = tun.Of(30 * time.Second)

type createJob struct {
	NewJob
	cancel context.CancelFunc
	ctx    context.Context
}

// newJobSnapLocked : copie de l'état de la création (verrou propre, indépendant de a.mu).
func (a *App) newJobSnapLocked() *NewJob {
	a.jobMu.Lock()
	defer a.jobMu.Unlock()
	if a.job == nil {
		return nil
	}
	j := a.job.NewJob.frozen()
	return &j
}

// proposeInit : à l'ouverture (état « ready ») d'un projet qui attend sa proposition, évènement initProposal — une
// fois par processus et par projet.
func (a *App) proposeInit(path string) {
	if !core.InitProposalPending(path) {
		return
	}
	a.proposedMu.Lock()
	done := a.proposed[path]
	a.proposed[path] = true
	a.proposedMu.Unlock()
	if !done {
		a.emit("initProposal", map[string]any{"path": path})
	}
}

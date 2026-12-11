package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

// projectBases : racines configurées dans l'ordre de config.conf ; default = la seule base accessible, sinon la
// base du projet sélectionné dans l'arbre, sinon "".
func (a *App) projectBases() ([]BaseInfo, string) {
	roots := a.confNow().Roots
	bases := make([]BaseInfo, 0, len(roots))
	var ok []string
	for _, r := range roots {
		p := filepath.Clean(r)
		st, err := os.Stat(p)
		missing := err != nil || !st.IsDir()
		bases = append(bases, BaseInfo{Path: p, Missing: missing})
		if !missing {
			ok = append(ok, p)
		}
	}
	if len(ok) == 1 {
		return bases, ok[0]
	}
	a.mu.Lock()
	sel := a.sel
	a.mu.Unlock()
	for _, b := range ok {
		if sel != "" && (sel == b || strings.HasPrefix(sel, b+string(filepath.Separator))) {
			return bases, b
		}
	}
	return bases, ""
}

// pathFail : refus de chemin sous la forme { ok:false, field, msg } ; les autres erreurs restent des erreurs.
func pathFail(err error) (any, error) {
	if pe, ok := core.AsPathError(err); ok {
		return map[string]any{"ok": false, "field": pe.Field, "msg": pe.Msg}, nil
	}
	return nil, err
}

func (a *App) projectCategories(base string) (any, error) {
	cats, err := core.ListCategoriesIn(a.conf().Roots, base)
	if err != nil {
		return pathFail(err)
	}
	return map[string]any{"categories": cats}, nil
}

func (a *App) categoryCreate(base, category string) (any, error) {
	existed, err := core.CreateCategoryIn(a.conf().Roots, base, category)
	if err != nil {
		return pathFail(err)
	}
	return map[string]any{"ok": true, "path": category, "existed": existed}, nil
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
	// noCancel : le démarrage du conteneur est lancé (admin) : l'annulation n'est plus possible, elle est refusée avec un message (revue #351)
	noCancel bool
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

// setJob : modifie le job identifié par id (jamais un autre job qui l'aurait remplacé).
func (a *App) setJob(id string, fn func(j *createJob)) {
	a.jobMu.Lock()
	if a.job != nil && a.job.ID == id {
		fn(a.job)
	}
	a.jobMu.Unlock()
	a.changed()
}

// create : nouveau projet <base>/<catégorie>/<nom> (chemin contrôlé par core.CreateProjectDir : base inconnue, `..`,
// absolu et lien sortant refusés, même sur appel forgé), puis ouvert. Échec : le dossier créé par cet appel et les
// catégories qu'il a créées (vides) sont supprimés. Source « git » : asynchrone ({job}), voir cloneJob.
func (a *App) create(in createArgs) (any, error) {
	source := in.Source
	if source == "" {
		source = "empty"
	}
	switch source {
	case "empty", "template", "git":
	default:
		return nil, fmt.Errorf("source inconnue : %q", in.Source)
	}
	if source != "git" {
		if why := core.ValidateRemote(in.Remote); why != "" { // remote facultatif : refusé avant toute écriture
			return map[string]any{"ok": false, "field": "remote", "msg": why}, nil
		}
	}
	roots := a.confNow().Roots
	if source == "git" {
		if _, err := core.ValidateCloneURL(in.URL); err != nil {
			return map[string]any{"ok": false, "field": "url", "msg": err.Error()}, nil
		}
	}
	// TOUTES les sources sont asynchrones (#351) : place réservée AVANT toute écriture, test et pose sous un seul verrou (jamais deux créations à la fois)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	steps := jobSteps(source, false, in.Backend != "")
	job := &createJob{NewJob: NewJob{ID: newToken(), Name: strings.TrimSpace(in.Name), Source: source, Step: steps[0], State: "running", Steps: newSteps(steps...)}, cancel: cancel, ctx: ctx}
	job.stepTo(steps[0])
	a.jobMu.Lock()
	if a.job != nil && a.job.State == "running" {
		a.jobMu.Unlock()
		cancel()
		return map[string]any{"ok": false, "code": "busy", "msg": "création en cours : attends sa fin ou annule-la"}, nil
	}
	a.job = job
	a.jobMu.Unlock()
	a.changed()
	releaseJob := func() { // refus avant la création : la réservation est rendue
		job.cancel()
		a.jobMu.Lock()
		if a.job == job {
			a.job = nil
		}
		a.jobMu.Unlock()
		a.changed()
	}
	dir, undo, err := core.CreateProjectDir(roots, in.Base, in.Category, in.NewCategory, in.Name)
	if err != nil {
		releaseJob()
		return pathFail(err)
	}
	return a.startCreateJob(in, source, dir, undo, job)
}

// finishCreate : arbre relu, projet sélectionné et ouvert.
func (a *App) finishCreate(dir string, mode core.LaunchMode) (any, error) {
	a.rescan()
	a.mu.Lock()
	a.sel = dir
	a.mu.Unlock()
	go a.gitOne(dir, latestTemplate())
	r, err := a.open(dir, mode) // comme le bash : le projet créé est lancé aussitôt
	if err == nil {
		a.setMsg("✓ projet créé")
	}
	return r, err
}

// startCreateJob : création en tâche de fond de la place réservée par create ; progression par étapes dans l'instantané (newJob), annulable (createCancel).
func (a *App) startCreateJob(in createArgs, source, dir string, undo func() string, job *createJob) (any, error) {
	id, ctx, cancel := job.ID, job.ctx, job.cancel
	a.setJob(id, func(j *createJob) { j.Name, j.Path = filepath.Base(dir), dir })
	a.bgGate.begin()
	go func() {
		defer a.bgGate.end()
		defer cancel()
		fail := func(msg string) { // tout ce que la création avait fait est défait
			note := undo()
			a.setJob(id, func(j *createJob) { j.State, j.Msg = "failed", msg+" — "+note; j.endSteps(false) })
			a.holdJob(id)
		}
		step := func(name string) { a.setJob(id, func(j *createJob) { j.Step = name; j.stepTo(name) }) }
		if source == "git" {
			// entrée d'approbation posée AVANT le clonage : un clone interrompu ne devient jamais de confiance (retirée par undo)
			if err := core.RegisterClone(dir, in.URL, in.Image); err != nil {
				fail("registre d'approbation : " + err.Error())
				return
			}
			auth := core.CloneAuth{Token: core.StationGithubToken(), Backend: in.Backend}
			err := core.CloneProject(ctx, in.URL, dir, auth, func(name string, pct int) {
				a.setJob(id, func(j *createJob) { j.Step, j.Pct = name, pct; j.stepTo(name) })
			})
			switch {
			case errors.Is(err, context.Canceled):
				fail("annulée")
				return
			case err != nil:
				fail(err.Error())
				return
			}
			// l'état (none / pending) est décidé sur le contenu du DÉPÔT seul, AVANT ApplyExec : l'env.yaml qu'ApplyExec écrit
			// ensuite est celui du launcher (empreinte re-scellée), jamais un « pending » sur son propre fichier (#215)
			if _, err := core.MarkEnvPending(dir, in.URL, in.Image); err != nil {
				fail("registre d'approbation : " + err.Error())
				return
			}
			if err := core.ApplyExec(dir, in.Image, in.Backend); err != nil {
				fail("env.yaml : " + err.Error())
				return
			}
		} else {
			if err := core.ApplyExec(dir, in.Image, in.Backend); err != nil {
				fail("env.yaml : " + err.Error())
				return
			}
			step("git init")
			// Projet brut (empty) et Template projet : dossier + git init, remote lié seulement s'il est fourni. Jamais de
			// /init-project d'office ni de CLAUDE.md minimal : `raw` (obsolète) est ignoré (#215).
			if err := core.InitProject(dir, false, in.Remote); err != nil {
				fail(err.Error())
				return
			}
			if source == "template" {
				if err := core.MarkInitProposed(dir); err != nil {
					fail("marqueur /init-project : " + err.Error())
					return
				}
			}
			if ctx.Err() != nil {
				fail("annulée")
				return
			}
		}
		if in.Backend != "" {
			a.setJob(id, func(j *createJob) { j.noCancel = true })
			step("démarrage")
		}
		// « terminé » seulement si le projet s'ouvre ; sinon échec visible (le projet créé reste en place : kept)
		r, err := a.finishCreate(dir, core.LaunchNormal)
		if err != nil {
			a.setJob(id, func(j *createJob) {
				j.State, j.Msg, j.Kept = "failed", "créé, mais ouverture impossible : "+err.Error(), true
				j.endSteps(false)
			})
		} else {
			tab := ""
			if m, ok := r.(map[string]any); ok {
				tab, _ = m["tab"].(string)
			}
			if tab == "" {
				tab = dir // admin : l'id d'onglet est le chemin du projet
			}
			a.setJob(id, func(j *createJob) {
				j.State, j.Step, j.Pct, j.Msg, j.Tab = "done", "terminé", 100, "", tab
				j.endSteps(true)
			})
		}
		a.holdJob(id)
	}()
	return map[string]any{"ok": true, "job": id}, nil
}

// holdJob : l'état final reste lisible newJobHold, puis disparaît de l'instantané.
func (a *App) holdJob(id string) {
	time.AfterFunc(newJobHold.Get(), func() {
		a.jobMu.Lock()
		if a.job != nil && a.job.ID == id && a.job.State != "running" {
			a.job = nil
		}
		a.jobMu.Unlock()
		a.changed()
	})
}

// createCancel : arrête le clonage (le nettoyage est celui d'un échec) ; sur une création terminée : retire son état.
func (a *App) createCancel(id string) (any, error) {
	a.jobMu.Lock()
	j := a.job
	if j == nil || j.ID != id {
		a.jobMu.Unlock()
		return map[string]any{"ok": false, "msg": "aucune création"}, nil
	}
	if j.State == "running" {
		noCancel, cancel := j.noCancel, j.cancel
		a.jobMu.Unlock()
		if noCancel {
			return map[string]any{"ok": false, "msg": "annulation impossible : le projet est créé, son démarrage est en cours (annulation possible jusqu'au démarrage) — supprime-le ensuite si besoin"}, nil
		}
		cancel()
		return map[string]any{"ok": true}, nil
	}
	a.job = nil
	a.jobMu.Unlock()
	a.changed()
	return map[string]any{"ok": true}, nil
}

// initProposalAnswer : réponse à la proposition /init-project d'un projet créé depuis le template. run : la commande
// est tapée dans le leader et le marqueur retiré ; sinon la proposition n'est plus faite avant le prochain lancement.
func (a *App) initProposalAnswer(path string, run bool) (any, error) {
	a.mu.Lock()
	n, known := a.node(path)
	a.mu.Unlock()
	if !known || !n.Project || !core.InitProposalPending(path) { // un projet connu, portant le marqueur : rien d'autre
		return map[string]any{"ok": false, "msg": "aucune proposition en attente"}, nil
	}
	a.proposedMu.Lock()
	a.proposed[path] = true
	a.proposedMu.Unlock()
	if !run {
		return map[string]any{"ok": true}, nil
	}
	t := a.term(path)
	if t == nil {
		return map[string]any{"ok": false, "msg": "projet non ouvert"}, nil
	}
	leader := ""
	if l := t.lastLayout(); l != nil {
		leader = l.Leader // le leader est celui de la dernière mise en page publiée
	}
	if leader == "" {
		return map[string]any{"ok": false, "msg": "le leader n'est pas encore prêt : réessayer dans un instant"}, nil // marqueur gardé
	}
	if why := t.input(leader, "/init-project\r"); why != "" {
		return map[string]any{"ok": false, "msg": "saisie refusée : " + why}, nil
	}
	core.ClearInitProposal(path)
	return map[string]any{"ok": true}, nil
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

// envTrustInfo : la question d'approbation de l'environnement d'un projet cloné.
func (a *App) envTrustInfo(path string) (any, error) {
	if !a.knownProject(path) {
		return nil, fmt.Errorf("projet inconnu : %s", path)
	}
	info, err := core.EnvTrustInfoFor(path)
	if err != nil {
		return map[string]any{"ok": false, "msg": err.Error()}, nil
	}
	return info, nil
}

// envTrustAnswer : accept (définitif) puis ouverture ; ignore (socle choisi seul) puis ouverture ; cancel (rien).
func (a *App) envTrustAnswer(path, choice, sha string) (any, error) {
	if !a.knownProject(path) {
		return nil, fmt.Errorf("projet inconnu : %s", path)
	}
	retry, err := core.AnswerEnvTrust(path, choice, sha)
	switch {
	case retry:
		return map[string]any{"ok": false, "msg": err.Error(), "retry": true}, nil
	case err != nil:
		return map[string]any{"ok": false, "msg": err.Error()}, nil
	case choice == "cancel":
		return map[string]any{"ok": true}, nil
	}
	return a.open(path, core.LaunchNormal)
}

// envTrustReview : « Revoir » des réglages — l'entrée repasse à pending (projet fermé seulement).
func (a *App) envTrustReview(path string) map[string]any {
	if a.projectOpen(path) {
		return map[string]any{"ok": false, "msg": "projet ouvert : le fermer avant de revoir son environnement"}
	}
	if err := core.ReviewEnvTrust(path); err != nil {
		return map[string]any{"ok": false, "msg": err.Error()}
	}
	return map[string]any{"ok": true}
}

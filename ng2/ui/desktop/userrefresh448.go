package desktop

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"claude-launcher-ng2/core"
)

// ⟳ d'un projet de l'utilisateur (#448 ; contracts/desktop-dispatch.md « refreshProject — réalignement ») : toutes les méta-données du projet sont relues, chaque
// source par sa lecture FORCÉE (…Force : ignore son cache, attend la lecture, garde la dernière valeur en cas d'échec). Jamais « ok » sur une valeur en cache.

// userRefreshMin : délai minimal entre deux ⟳ du même projet (P6) ; remplaçable par les tests.
var userRefreshMin = atomicDuration(30 * time.Second)

// Identifiants d'étapes, dans l'ordre de l'évènement `refresh`.
const (
	stepStart   = "start"
	stepCtr     = "ctr"
	stepGit     = "git"
	stepGithub  = "github"
	stepResume  = "resume"
	stepClaude  = "claude"
	stepDisplay = "display"
)

// refreshStepOrder : les étapes, dans l'ordre (mêmes ids poste, serveur, conteneur et hôte).
var refreshStepOrder = []string{stepStart, stepCtr, stepGit, stepGithub, stepResume, stepClaude, stepDisplay}

// refreshState : mémoire des ⟳ d'un espace (sous refSt) — fin du dernier ⟳ et dernière lecture réussie de chaque étape, par projet.
type refreshState struct {
	mu     sync.Mutex
	doneAt map[string]time.Time
	readAt map[string]map[string]time.Time
}

// recentRefresh : le projet id a été rafraîchi il y a moins de userRefreshMin ; rend le délai restant (arrondi en secondes au-dessus) et l'heure de fin.
func (u *userSpace) recentRefresh(id string, now time.Time) (retryIn int, at time.Time, recent bool) {
	u.refSt.mu.Lock()
	defer u.refSt.mu.Unlock()
	at = u.refSt.doneAt[id]
	if at.IsZero() {
		return 0, time.Time{}, false
	}
	left := userRefreshMin.get() - now.Sub(at)
	if left <= 0 {
		return 0, at, false
	}
	return int((left + time.Second - 1) / time.Second), at, true
}

// refreshedAt : fin du dernier ⟳ du projet (zéro : jamais) — champ `refreshedAt` de la ligne.
func (u *userSpace) refreshedAt(id string) time.Time {
	u.refSt.mu.Lock()
	defer u.refSt.mu.Unlock()
	return u.refSt.doneAt[id]
}

func (u *userSpace) markRefreshed(id string, now time.Time) {
	u.refSt.mu.Lock()
	if u.refSt.doneAt == nil {
		u.refSt.doneAt = map[string]time.Time{}
	}
	u.refSt.doneAt[id] = now
	u.refSt.mu.Unlock()
}

// recentReply : la réponse d'un ⟳ trop proche du précédent — aucune lecture n'a eu lieu.
func recentReply(retryIn int, at time.Time, now time.Time) map[string]any {
	ago := int(now.Sub(at) / time.Second)
	return map[string]any{"ok": false, "code": "recent", "retryIn": retryIn, "readAt": at.Unix(),
		"msg": fmt.Sprintf("relu il y a %d s — à nouveau dans %d s", ago, retryIn)}
}

// refreshTrack : avancement d'un ⟳ — les étapes, leur message et leur dernière lecture réussie ; émet l'évènement `refresh`.
type refreshTrack struct {
	u    *userSpace
	id   string
	mu   sync.Mutex
	st   []RefreshStep
	fin  bool // finish() a émis done:true : plus aucun évènement ni changement d'étape ensuite (goroutines de lecture tardives)
	emit func(RefreshEvent)
}

func (u *userSpace) newRefreshTrack(id string) *refreshTrack {
	t := &refreshTrack{u: u, id: id, emit: func(ev RefreshEvent) {
		if u.emit != nil {
			u.emit("refresh", ev)
		}
	}}
	for _, s := range refreshStepOrder {
		t.st = append(t.st, RefreshStep{ID: s, State: "wait"})
	}
	return t
}

func (t *refreshTrack) idx(step string) int {
	for i := range t.st {
		if t.st[i].ID == step {
			return i
		}
	}
	return -1
}

// flush : l'évènement avec l'état courant (t.mu tenu).
func (t *refreshTrack) flush(done bool, msg string) {
	t.emit(RefreshEvent{Path: t.id, Steps: append([]RefreshStep(nil), t.st...), Done: done, Msg: msg})
}

func (t *refreshTrack) run(step string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.idx(step); i >= 0 && !t.fin {
		t.st[i].State, t.st[i].Msg = "run", ""
		t.flush(false, "")
	}
}

// ok : l'étape est relue (note : raison d'un « sans objet », jamais une erreur rouge).
func (t *refreshTrack) ok(step, note string) {
	now := time.Now()
	t.u.noteRead(t.id, step, now)
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.idx(step); i >= 0 && !t.fin {
		t.st[i].State, t.st[i].Msg, t.st[i].ReadAt = "ok", note, now.Unix()
		t.flush(false, "")
	}
}

// err : l'étape n'a pas pu être relue ; readAt = dernière lecture réussie (la valeur gardée).
func (t *refreshTrack) err(step, msg string) {
	last := t.u.lastRead(t.id, step)
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.idx(step); i >= 0 && !t.fin {
		t.st[i].State, t.st[i].Msg, t.st[i].ReadAt = "err", msg, 0
		if !last.IsZero() {
			t.st[i].ReadAt = last.Unix()
		}
		t.flush(false, "")
	}
}

// finish : étapes non terminées → err (non relues : msg si l'abandon a une cause, sinon délai dépassé) ; le dernier évènement (done:true). Rend le nombre d'étapes en erreur.
func (t *refreshTrack) finish(msg string) (errs int) {
	why := "délai dépassé"
	if msg != "" {
		why = msg
	}
	t.mu.Lock()
	if t.fin {
		t.mu.Unlock()
		return 0
	}
	t.fin = true
	for i := range t.st {
		if t.st[i].State == "wait" || t.st[i].State == "run" {
			last := t.u.lastRead(t.id, t.st[i].ID)
			t.st[i].State, t.st[i].Msg, t.st[i].ReadAt = "err", "non relu : "+why, 0
			if !last.IsZero() {
				t.st[i].ReadAt = last.Unix()
			}
		}
		if t.st[i].State == "err" {
			errs++
		}
	}
	t.flush(true, msg)
	t.mu.Unlock()
	return errs
}

func (u *userSpace) noteRead(id, step string, at time.Time) {
	u.refSt.mu.Lock()
	defer u.refSt.mu.Unlock()
	if u.refSt.readAt == nil {
		u.refSt.readAt = map[string]map[string]time.Time{}
	}
	if u.refSt.readAt[id] == nil {
		u.refSt.readAt[id] = map[string]time.Time{}
	}
	u.refSt.readAt[id][step] = at
}

func (u *userSpace) lastRead(id, step string) time.Time {
	u.refSt.mu.Lock()
	defer u.refSt.mu.Unlock()
	return u.refSt.readAt[id][step]
}

// errText : le texte d'une cause d'échec d'étape, sans secret.
func errText(err error) string {
	if err == nil {
		return ""
	}
	return core.ScrubMessage(err.Error())
}

// ── Lectures forcées ──────────────────────────────────────────────────────

// invalidateDisc : la découverte des conteneurs est relue à la prochaine lecture ; l'instantané des projets est LAISSÉ (invalidation ciblée par le ⟳, #448).
func (u *userSpace) invalidateDisc() {
	u.proj.mu.Lock()
	u.proj.gen++
	u.proj.disc = nil
	u.proj.flight = nil
	u.proj.mu.Unlock()
}

// snapForce : l'instantané du SEUL projet relu maintenant (invalidé, puis lu) ; stale ou erreur : échec (la valeur gardée garde son heure).
func (u *userSpace) snapForce(ctx context.Context, backend string, files func() core.ProjectFiles, cat, proj string) (core.ProjectSnapshot, error) {
	u.snapInvalidate(backend, cat, proj)
	s, stale, err := u.snapshotOf(ctx, backend, files, cat, proj)
	if err == nil && stale {
		err = errors.New("compagnon indisponible : instantané ancien conservé")
	}
	return s, err
}

// msForce : milestones, PR ouvertes et dernière release du dépôt (origin) relus MAINTENANT par le lecteur REST, sans tenir compte du cache de 5 min. Rend l'heure de la lecture ;
// sur échec la dernière valeur est gardée (et son heure). Un délai imposé par GitHub n'est jamais contourné (core.GhRateLimitError).
func (u *userSpace) msForce(ctx context.Context, id, origin string) (time.Time, error) {
	owner, repo, ok := core.ParseGithubRepo(origin)
	if !ok {
		return time.Time{}, nil // dépôt hors GitHub : sans objet
	}
	token, _, err := u.sp.ResolveGithubToken(&u.ghOAuth)
	if err != nil {
		return time.Time{}, err
	}
	if token == "" {
		return time.Time{}, core.ErrMsNoToken
	}
	key := msKeyOf(id, owner, repo, token)
	c := &u.msCache
	c.mu.Lock()
	if c.m == nil {
		c.m = map[string]*userMsEntry{}
	}
	e := c.m[key]
	if e == nil {
		e = &userMsEntry{}
		c.m[key] = e
	}
	if time.Now().Before(e.until) { // délai imposé par GitHub : aucun appel avant
		err := &core.GhRateLimitError{Until: e.until}
		c.mu.Unlock()
		return e.okAt, err
	}
	c.mu.Unlock()
	st, rerr := (*userMsGetterV.Load())(ctx, token, owner, repo)
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	e.at = now // le drapeau loading d'une relecture de fond en cours n'est pas touché
	var rl *core.GhRateLimitError
	if errors.As(rerr, &rl) {
		e.until = rl.Until
	}
	if rerr != nil {
		e.err = rerr // la dernière valeur (e.st) reste affichable avec son heure (e.okAt)
		return e.okAt, rerr
	}
	e.st, e.err, e.okAt, e.until = st, nil, now, time.Time{}
	go u.kickCard()
	return now, nil
}

// resumeForce : dernière conversation du projet relue MAINTENANT dans son conteneur (en marche) ; sans conteneur en marche : sans objet. Échec : valeur gardée.
func (u *userSpace) resumeForce(id string) (time.Time, error) {
	eng, p, _, found, err := u.findProject(id)
	if err != nil {
		return time.Time{}, err
	}
	if !found || !p.Running {
		return time.Time{}, nil
	}
	rel, gerr := u.gateOf().AcquireExec(u.sp.ID)
	if gerr != nil {
		return time.Time{}, gerr
	}
	defer rel()
	r, ok, rerr := eng.UserLastSession(p.Object, core.UserProjectDir(p.Category, p.Project))
	if rerr != nil {
		return time.Time{}, rerr
	}
	now := time.Now()
	c := &u.resumeCache
	c.mu.Lock()
	if c.m == nil {
		c.m = map[string]*userResumeEntry{}
	}
	e := c.m[id]
	if e == nil {
		e = &userResumeEntry{}
		c.m[id] = e
	}
	e.r, e.ok, e.at = r, ok, now
	c.mu.Unlock()
	return now, nil
}

// claudeLoginForce : connexion /login de claude du backend relue MAINTENANT (compagnon). Compagnon injoignable : échec, l'ancienne valeur reste ; backend sans compagnon (hôte) : sans objet.
func (u *userSpace) claudeLoginForce(backend string) (time.Time, error) {
	if backend == "" {
		return time.Time{}, nil
	}
	es, _, err := u.enginesRead()
	if err != nil {
		return time.Time{}, err
	}
	eng, ok := es[backend]
	if !ok {
		return time.Time{}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	present, perr := eng.ClaudeCredPresent(ctx)
	if perr != nil {
		return time.Time{}, perr
	}
	st := loginAbsent
	if present {
		st = loginPresent
	}
	now := time.Now()
	u.loginMu.Lock()
	if u.credLogin == nil {
		u.credLogin = map[string]claudeLoginEntry{}
	}
	u.credLogin[backend] = claudeLoginEntry{st, now}
	u.loginMu.Unlock()
	return now, nil
}

// displayForce : réglages d'affichage (state.json) et cause du dernier échec relus MAINTENANT ; échec : valeurs gardées.
func (u *userSpace) displayForce(e core.Engine, p core.UserProject) (time.Time, error) {
	m, err := e.ReadStoppedState(p.Category, p.Project)
	if err != nil {
		return time.Time{}, err
	}
	now := time.Now()
	d := dispEntry{at: now}
	if m != nil {
		d.color, d.layout, d.hideIdle, d.fail = m.Color, m.Layout, m.HideIdle, m.Fail
		u.rememberDisplay(core.UserProjectID(p.Backend, p.Category, p.Project), &d.color, &d.layout, &d.hideIdle)
	}
	if !p.Running && d.fail == nil {
		d.fail = e.StoppedFail(p.Object)
	}
	u.proj.mu.Lock()
	if u.proj.disp == nil {
		u.proj.disp = map[string]dispEntry{}
	}
	u.proj.disp[p.Object] = d
	u.proj.mu.Unlock()
	return now, nil
}

// metaSteps : les étapes relues APRÈS git, en parallèle (github, resume, claude, display), bornées par ctx ; chacune rend son état dans t. origin : origine du dépôt (instantané).
func (u *userSpace) metaSteps(ctx context.Context, t *refreshTrack, id, backend, origin string, display func() (time.Time, error)) {
	var wg sync.WaitGroup
	do := func(step string, f func() (time.Time, error), ignore func(error) bool) {
		wg.Add(1)
		t.run(step)
		go func() {
			defer wg.Done()
			at, err := f()
			switch {
			case err == nil:
				note := ""
				if at.IsZero() {
					note = "sans objet"
				}
				t.ok(step, note)
			case ignore != nil && ignore(err):
				t.ok(step, errText(err))
			default:
				var rl *core.GhRateLimitError
				if errors.As(err, &rl) {
					t.err(step, rl.Error())
				} else {
					t.err(step, "non relu : "+errText(err))
				}
			}
		}()
	}
	do(stepGithub, func() (time.Time, error) { return u.msForce(ctx, id, origin) }, func(err error) bool { return errors.Is(err, core.ErrMsNoToken) })
	do(stepResume, func() (time.Time, error) { return u.resumeForce(id) }, nil)
	do(stepClaude, func() (time.Time, error) { return u.claudeLoginForce(backend) }, nil)
	do(stepDisplay, display, nil)
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done(): // étapes non finies : finish() les passe en err daté
	}
}

package desktop

import (
	"bufio"
	"claude-launcher-ng2/internal/tun"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"claude-launcher-ng2/core"
)

// Terminal d'un projet d'UTILISATEUR (LOT-3.2 jalon 4) : le MÊME projTerm que celui de l'admin (tmux -C par exec, panes, saisie, redimensionnement) ;
// seul son hôte change — celui de l'instance de l'utilisateur : onglets, évènements et messages propres à son identité, aucune configuration ni
// fichier de l'administrateur, plafond de 40 exec par utilisateur.

// userOpen : ce qu'un terminal d'utilisateur sait de son projet.
type userOpen struct {
	u       *userSpace
	e       core.Engine
	backend string
	cat, nm string
	key     []byte
	release func() // plafond d'exec : libéré à la fermeture de l'onglet
	relOnce sync.Once
	gateUID string
	host    bool // projet de l'HÔTE du poste (backend local) : tmux local, jamais un moteur ; dir = son dossier réel
	dir     string
	created string // date de création de l'objet (pod ou conteneur) à l'ouverture : « la même session » au rattachement (#259)
}

func (o *userOpen) releaseGate() {
	o.relOnce.Do(func() {
		if o.release != nil {
			o.release()
		}
	})
}

// userTabs : onglets ouverts de l'instance.
type userTabs struct {
	mu         sync.Mutex
	gate       openGate // ouvertures en cours (begin à la création de l'onglet, end à la fin de run) : attendues par App.Stop (#198), l'arrêt ne les annule pas
	terms      map[string]*projTerm
	order      []string
	msg        string
	closing    map[string]string // fermetures en cours (id → étape)
	plans      map[string]userClosePlan
	refreshing map[string]bool
	forceAsked map[string]time.Time
	push       atomic.Bool // un état est déjà programmé
	shut       atomic.Bool // instance libérée
	teamPush   atomic.Bool
	pushMu     sync.Mutex            // pushState : un envoi à la fois, dans l'ordre de calcul (un état lent ne dépasse jamais un plus récent, #275)
	sels       map[string]*clientSel // sélection PAR CLIENT (navigateur ou « native », #260) : la carte et l'équipe vont aux seuls flux de leur client
	cardLast   map[string]cardLast   // dernière carte envoyée à chaque client (renvoyée seulement si elle change)
	cardKick   chan struct{}
	cardOnce   sync.Once
}

// userHost : hôte des terminaux d'une instance utilisateur (termHost).
type userHost struct{ u *userSpace }

func (h userHost) Emit(name string, data any) {
	if h.u.emit != nil {
		h.u.emit(name, data)
	}
}

// changed : état renvoyé à l'interface, regroupé (au plus un envoi par 100 ms).
func (h userHost) changed() {
	if h.u.tabs.push.CompareAndSwap(false, true) {
		time.AfterFunc(100*time.Millisecond, func() {
			h.u.tabs.push.Store(false)
			h.u.pushState()
		})
	}
}
func (h userHost) proposeInit(path string) { go h.u.proposeInit(path) }
func (h userHost) endOpen()                { h.u.tabs.gate.end() }

// jamais la configuration de l'administrateur
func (h userHost) conf() core.Config                              { return h.u.config() }
func (h userHost) confRefresh(bool)                               {}
func (h userHost) stopped() bool                                  { return h.u.tabs.shut.Load() }
func (h userHost) readSessions()                                  {}
func (h userHost) pushTeam(path string)                           { h.u.pushTeamNow(path) }
func (h userHost) trace(string, string, time.Duration, ...string) {}
func (h userHost) setMsg(m string) {
	h.u.tabs.mu.Lock()
	h.u.tabs.msg = m
	h.u.tabs.mu.Unlock()
	h.changed()
}

// setMsgSoon : posé tout de suite, dans l'ordre des appels (setMsg ne prend que tabs.mu, jamais d'attente longue) : une goroutine par message les réordonnait (refus « trop gros » puis « lecture seule » rapprochés)
func (h userHost) setMsgSoon(m string) { h.setMsg(m) }
func (h userHost) clearMsgIf(m string) {
	h.u.tabs.mu.Lock()
	if h.u.tabs.msg == m {
		h.u.tabs.msg = ""
	}
	h.u.tabs.mu.Unlock()
}
func (h userHost) readCtr() { h.u.invalidateSoft("", nil); h.changed() }
func (h userHost) removeTab(path string, t *projTerm) {
	ts := &h.u.tabs
	ts.mu.Lock()
	removed := ts.terms[path]
	if removed == nil || t != nil && removed != t {
		ts.mu.Unlock()
		return
	}
	delete(ts.terms, path)
	for i, p := range ts.order {
		if p == path {
			ts.order = append(ts.order[:i], ts.order[i+1:]...)
			break
		}
	}
	ts.mu.Unlock()
	removed.closeStop() // un onglet retiré (même en erreur) n'a plus de flusher ni de watcher vivants derrière lui
	if cur := cur0(t); cur != nil {
		cur.releaseGate()
	}
	h.changed()
}

func cur0(t *projTerm) *userOpen {
	if t == nil {
		return nil
	}
	return t.user
}

func (u *userSpace) term(path string) *projTerm {
	u.tabs.mu.Lock()
	defer u.tabs.mu.Unlock()
	return u.tabs.terms[path]
}

func (u *userSpace) tabInfos() []TabInfo {
	u.tabs.mu.Lock()
	var ts []*projTerm
	for _, p := range u.tabs.order {
		if t := u.tabs.terms[p]; t != nil {
			ts = append(ts, t)
		}
	}
	u.tabs.mu.Unlock()
	out := make([]TabInfo, 0, len(ts))
	u.tabs.mu.Lock()
	defer u.tabs.mu.Unlock()
	for _, t := range ts {
		ti := t.info()
		if at, ok := u.attn[t.path]; ok {
			ti.Attention = attentionInfo(at)
		}
		out = append(out, ti)
	}
	return out
}

// closeTerms : détache tous les onglets (instance libérée ou arrêt) ; les sessions continuent dans les conteneurs. En PARALLÈLE et bornée : un client tmux bloqué ne retient
// pas les autres (2 s avant l'arrêt forcé de son arbre de processus, 3 s au plus).
func (u *userSpace) closeTerms() {
	now := time.Now()
	u.closeTermsBy(now.Add(2*time.Second), now.Add(3*time.Second))
}

// closeTermsBy : closeTerms sous l'échéance donnée (App.Stop : échéance unique #221 partagée avec les terminaux de la coque).
func (u *userSpace) closeTermsBy(force, end time.Time) {
	u.tabs.shut.Store(true)
	if u.done != nil {
		u.doneOnce.Do(func() { close(u.done) })
	}
	u.tabs.mu.Lock()
	var ts []*projTerm
	for _, t := range u.tabs.terms {
		ts = append(ts, t)
	}
	u.tabs.mu.Unlock()
	var wg sync.WaitGroup
	for _, t := range ts {
		wg.Add(1)
		go func(t *projTerm) { defer wg.Done(); t.detachBy(force, end) }(t)
	}
	wg.Wait()
}

// prepareUser : ouverture du projet d'un utilisateur dans son terminal (équivalent de prepare, sans rien de l'administrateur).
func (t *projTerm) prepareUser() error {
	uo := t.user
	// l'ouverture s'arrête avec l'onglet (Fermer, Forcer, détachement) : sans cela l'attente du démarrage et le verrou du projet survivent à la fermeture et la relance reste sur « démarrage en cours »
	octx, ocancel := context.WithCancel(context.Background())
	defer ocancel()
	go func() {
		select {
		case <-t.stop:
			ocancel()
		case <-octx.Done():
		}
	}()
	oio, ghNotes := uo.u.userOpenIO(uo.backend, uo.cat, uo.nm, core.CtrOpenIO{
		Ctx:   octx,
		Out:   t,
		In:    bufio.NewReader(&lineReader{t: t}),
		Size:  t.size,
		Owner: func(o core.OwnerInfo) string { return core.OwnerChoiceIO(o, t, bufio.NewReader(&lineReader{t: t})) },
	})
	op, err := uo.e.OpenUserProject(uo.key, uo.cat, uo.nm, oio)
	oio.GithubToken, oio.ClaudeToken = "", "" // les variables locales sont effacées ; la valeur ne vit plus que dans le contexte de l'ouverture (jamais journalisée)
	ghNotes = append(ghNotes, op.Notices...)
	uo.u.setProjectNotices(ghNotes, t.path, uo.cat+"/"+uo.nm) // les notes de l'ouverture nomment le projet et portent son chemin (#311)
	for _, n := range ghNotes {
		fmt.Fprintf(t, "\033[33m⚠ %s\033[0m\r\n", n)
	}
	var na core.ErrUserEnvNotApproved
	if errors.As(err, &na) { // approbation demandée dans l'interface ; rien de plus n'est lancé
		if files, ferr := uo.e.UserEnvFiles(uo.cat, uo.nm); ferr == nil {
			t.hs().Emit("envTrust", core.UserEnvTrustInfo(t.path, files, na.Changed))
		}
		t.setState("closed", "environnement à approuver")
		t.hs().removeTab(t.path, t)
		return nil
	}
	if err != nil {
		return err
	}
	if op.Canceled {
		t.setState("closed", "ouverture annulée")
		t.hs().removeTab(t.path, t)
		return nil
	}
	running := true // le conteneur vient d'être (re)démarré par l'ouverture : la découverte en cache (« arrêté ») est périmée — corrigée tout de suite, relue en fond
	uo.u.invalidateSoft(t.path, &running)
	t.hs().changed()
	t.mu.Lock()
	t.e, t.ctr, t.readOnly = op.E, op.Name, op.ReadOnly
	if op.ReadOnly {
		t.owner = op.E.Owner(op.Name).Id
	}
	t.sess, t.win = core.CtrSession, "="+core.CtrSession+":"
	t.mu.Unlock()
	if c, cerr := op.E.ObjectCreated(op.Name); cerr == nil {
		uo.created = c
	}
	return nil
}

// openUserProject : ouvre (ou retrouve) l'onglet d'un projet de l'utilisateur.
func (u *userSpace) openUserProject(id string) (any, error) {
	bn, cat, name, err := core.ParseUserProjectID(id)
	if err != nil {
		return refusal("path", "invalid", err.Error()), nil
	}
	if dir, ok := u.hostProjectDir(bn, cat, name); ok { // backend LOCAL « host » du poste : tmux local, aucun moteur
		if r := u.hostAssignment(dir, cat, name); r != nil { // affectation v7 à un backend conteneur : refusée, jamais d'ouverture silencieuse sur l'hôte
			return r, nil
		}
		rel, m := u.reserveStart(id, false) // limite des projets en marche (#246) : un projet déjà ouvert ne compte pas deux fois
		if m != nil {
			return m, nil
		}
		defer rel()
		return u.openHostProject(id, bn, cat, name, dir)
	}
	es, _, _ := u.engines()
	e, ok := es[bn]
	if !ok {
		return refusal("backend", "invalid", "backend inconnu dans vos réglages"), nil
	}
	if g := u.secretGate(bn); g != nil {
		return g, nil
	}
	if msg := u.legacyContainer(e, cat, name); msg != "" {
		return refusal("path", "legacy", msg), nil
	}
	if t := u.term(id); t == nil { // pas d'onglet : le projet doit EXISTER chez l'utilisateur (open ne crée jamais ; seul « create » crée)
		if _, _, found := u.owned(id); !found {
			return refusal("path", "invalid", "projet introuvable"), nil
		}
	}
	if t := u.term(id); t != nil {
		if !t.isReadOnly() && t.info().State != "error" {
			return map[string]any{"tab": id}, nil
		}
		t.detach()
	}
	resv, lm := u.reserveStart(id, false) // limite des projets en marche (#246) : contrôle et réservation sous le verrou de l'identité, jusqu'à la publication de l'onglet
	if lm != nil {
		return lm, nil
	}
	defer resv()
	key, err := u.sp.ApprovalKey()
	if err != nil {
		return refusal("", "invalid", "clé d'approbation indisponible"), nil
	}
	rel, gerr := u.gateOf().AcquireExec(u.sp.ID)
	if gerr != nil {
		return map[string]any{"ok": false, "code": "rate", "status": 429, "msg": gerr.Error()}, nil
	}
	uo := &userOpen{u: u, e: e, backend: bn, cat: cat, nm: name, key: key, release: rel}
	t := &projTerm{h: userHost{u}, user: uo, path: id, key: id, name: name, color: u.colorOfID(id), mode: core.LaunchNormal,
		lines: make(chan string, 16), state: "opening", seen: map[string]bool{}, seeding: map[string]bool{},
		carry: map[string][]byte{}, flushCh: make(chan struct{}, 1), stop: make(chan struct{}),
		prepDone: make(chan struct{})} // créé AVANT la publication de l'onglet : Fermer le lit sans verrou (#367)
	u.tabs.mu.Lock()
	if u.tabs.terms == nil {
		u.tabs.terms = map[string]*projTerm{}
	}
	if u.tabs.terms[id] != nil {
		u.tabs.mu.Unlock()
		uo.releaseGate()
		return map[string]any{"tab": id}, nil
	}
	u.tabs.terms[id] = t
	u.tabs.order = append(u.tabs.order, id)
	u.tabs.shut.Store(false)
	u.tabs.mu.Unlock()
	u.tabs.gate.begin() // inscrite dès la publication de l'onglet : l'arrêt attend aussi une ouverture encore avant son goroutine
	userTermPublishedHook.Get()(t)
	userHost{u}.changed()
	u.attnOnce.Do(func() { go u.attentionLoop() })
	go func() {
		defer t.endPrep() // filet : aucune ouverture n'a été tentée (run rend la main sans prepare)
		t.run()
		u.invalidateSoft("", nil)
	}()
	return map[string]any{"tab": id}, nil
}

// userTermPublishedHook : point d'observation des tests, appelé dès que l'onglet est publié ; vide en production.
var userTermPublishedHook = tun.Of(func(*projTerm) {})

// detachUserTab : l'onglet est détaché (client tmux fermé) et retiré côté serveur ; le conteneur et la session claude continuent.
func (u *userSpace) detachUserTab(id string) (any, error) {
	if _, _, _, err := core.ParseUserProjectID(id); err != nil {
		return refusal("path", "invalid", err.Error()), nil
	}
	if t := u.term(id); t != nil {
		userHost{u}.removeTab(id, t) // l'onglet quitte l'état poussé AVANT l'attente (bornée) de la fin du terminal (#275)
		t.detach()
	}
	u.pushState()
	return map[string]any{"ok": true}, nil
}

// envTrustAnswer : réponse à la question d'approbation (accept | cancel) ; « ignore » n'existe pas pour un projet d'utilisateur.
func (u *userSpace) envTrustAnswer(a userProjArgs) (any, error) {
	if _, _, _, err := core.ParseUserProjectID(a.Path); err != nil {
		return refusal("path", "invalid", err.Error()), nil
	}
	switch a.Choice {
	case "cancel", "ignore":
		return map[string]any{"ok": true}, nil
	case "accept":
	default:
		return map[string]any{"ok": false, "msg": "choix inconnu : " + a.Choice}, nil
	}
	if r := u.approveEnv(a.Path, a.SHA); r != nil {
		return r, nil
	}
	return u.openUserProject(a.Path)
}

// approveEnv : « accepter » l'environnement (sceau HMAC du projet, clé de l'identité) — commun à la fenêtre, au web et au hub. Nil : approuvé ; sinon la réponse de refus
// ({ok:false, msg[, retry]} — retry : l'environnement a changé pendant la question).
func (u *userSpace) approveEnv(id, sha string) map[string]any {
	_, cat, name, err := core.ParseUserProjectID(id)
	if err != nil {
		return refusal("path", "invalid", err.Error())
	}
	if _, _, found := u.owned(id); !found {
		return refusal("path", "invalid", "projet introuvable")
	}
	e, ok := u.engineFor(id)
	if !ok {
		return refusal("backend", "invalid", "backend inconnu")
	}
	files, ferr := e.UserEnvFiles(cat, name)
	if ferr != nil {
		return map[string]any{"ok": false, "msg": ferr.Error()}
	}
	if core.UserEnvSHA(files) != sha {
		return map[string]any{"ok": false, "msg": "l'environnement a encore changé", "retry": true}
	}
	key, kerr := u.sp.ApprovalKey()
	if kerr != nil {
		return map[string]any{"ok": false, "msg": "clé d'approbation indisponible"}
	}
	if err := e.ApproveUserEnv(key, cat, name, files); err != nil {
		return map[string]any{"ok": false, "msg": core.ScrubMessage(err.Error())}
	}
	return nil
}

// termCall : routes term* de l'instance — mêmes effets que l'App commune, sur les onglets de l'utilisateur.
func (u *userSpace) termCall(method string, a userProjArgs) (any, error) {
	t := u.term(a.Path)
	switch method {
	case "termInput":
		if u.tabs.shut.Load() { // instance libérée (arrêt) : plus aucune écriture vers un terminal
			return map[string]any{"ok": false, "msg": "interface arrêtée"}, nil
		}
		if t != nil {
			if a.Binary {
				a.Data = binaryBytes(a.Data)
			}
			if t.info().State == "disconnected" { // backend injoignable : la saisie est refusée avec la raison (§10)
				return map[string]any{"ok": false, "reason": "disconnected", "msg": "backend " + t.user.backend + " injoignable : saisie refusée, le terminal se rattache dès son retour"}, nil
			}
			if why := t.input(a.Pane, a.Data); why != "" {
				return t.inputRefusal(why), nil // le motif est aussi dit en pied de volet (au plus une fois par seconde)
			}
		}
	case "termResize":
		if t != nil {
			t.resize(a.Cols, a.Rows)
		}
	case "termFocus":
		if t != nil {
			t.focus(a.Pane)
		}
	case "termZoom":
		if t != nil {
			t.zoom(a.Pane)
		}
	case "resizePane":
		if t != nil {
			t.resizePane(a.Pane, a.Kind, a.Cols)
		}
	case "launchInput":
		if t != nil {
			t.launchInput(a.Data)
		}
	case "termSync":
		if t != nil {
			go t.resync()
		}
	}
	return nil, nil
}

func (u *userSpace) tabMsg() string {
	u.tabs.mu.Lock()
	defer u.tabs.mu.Unlock()
	return u.tabs.msg
}

func (u *userSpace) closingOf(id string) string {
	u.tabs.mu.Lock()
	defer u.tabs.mu.Unlock()
	return u.tabs.closing[id]
}

func (u *userSpace) colorOfID(id string) string {
	_, _, nm, err := core.ParseUserProjectID(id)
	if err != nil {
		return "75"
	}
	return u.colorFor(id, nm)
}

// hostProjectDir : dossier réel d'un projet du backend local « host » de cette instance (hors cluster, identité du poste), s'il existe.
func (u *userSpace) hostProjectDir(bn, cat, name string) (string, bool) {
	bs, err := u.sp.LoadBackends()
	if err != nil {
		return "", false
	}
	isHost := false
	for _, b := range bs {
		isHost = isHost || (b.Name == bn && b.Type == "host")
	}
	st, serr := core.ResolveStation()
	if !isHost || serr != nil || st.Identity.ID != u.sp.ID || core.InCluster() {
		return "", false
	}
	dir := filepath.Join(st.Root, "PROJETS", cat, name)
	// le chemin RÉEL doit rester sous PROJETS de l'identité (un lien d'un projet ou de sa catégorie vers une autre identité ou un autre endroit est refusé) ;
	// le dossier n'existe pas encore (création) : son plus proche ancêtre existant est contrôlé
	probe := dir
	for {
		if _, err := os.Lstat(probe); err == nil {
			break
		}
		next := filepath.Dir(probe)
		if next == probe {
			break
		}
		probe = next
	}
	if rd, err := filepath.EvalSymlinks(probe); err == nil {
		if rr, err := filepath.EvalSymlinks(filepath.Join(st.Root, "PROJETS")); err != nil || !strings.HasPrefix(rd+string(filepath.Separator), rr+string(filepath.Separator)) {
			return "", false
		}
	}
	return dir, true
}

// openHostProject : ouvre (ou retrouve) l'onglet d'un projet de l'hôte du poste — même onglet (projTerm) que pour un conteneur, session tmux locale (prepareHostUser).
func (u *userSpace) openHostProject(id, bn, cat, name, dir string) (any, error) {
	if t := u.term(id); t != nil {
		if !t.isReadOnly() && t.info().State != "error" {
			return map[string]any{"tab": id}, nil
		}
		t.detach()
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return refusal("path", "invalid", "projet introuvable"), nil
	}
	uo := &userOpen{u: u, backend: bn, cat: cat, nm: name, host: true, dir: dir}
	t := &projTerm{h: userHost{u}, user: uo, path: id, key: id, name: name, color: u.colorOfID(id), mode: core.LaunchNormal,
		lines: make(chan string, 16), state: "opening", seen: map[string]bool{}, seeding: map[string]bool{},
		carry: map[string][]byte{}, flushCh: make(chan struct{}, 1), stop: make(chan struct{}),
		prepDone: make(chan struct{})}
	u.tabs.mu.Lock()
	if u.tabs.terms == nil {
		u.tabs.terms = map[string]*projTerm{}
	}
	if u.tabs.terms[id] != nil {
		u.tabs.mu.Unlock()
		return map[string]any{"tab": id}, nil
	}
	u.tabs.terms[id] = t
	u.tabs.order = append(u.tabs.order, id)
	u.tabs.shut.Store(false)
	u.tabs.mu.Unlock()
	u.tabs.gate.begin() // inscrite dès la publication de l'onglet : l'arrêt attend aussi une ouverture encore avant son goroutine
	userTermPublishedHook.Get()(t)
	userHost{u}.changed()
	u.attnOnce.Do(func() { go u.attentionLoop() })
	go func() {
		defer t.endPrep()
		t.run()
		u.invalidateSoft("", nil)
	}()
	return map[string]any{"tab": id}, nil
}

// prepareHostUser : ouverture d'un projet de l'hôte pour l'identité du poste — démarrage tapé dans une session tmux locale, avec la configuration de SON espace.
func (t *projTerm) prepareHostUser() error {
	cfg := t.user.u.config()
	synced := core.SyncLauncherEnv(cfg)
	if !synced { // jamais de secret tapé dans la session (argv, scrollback, historique) : ouverture SANS eux, et on le dit
		fmt.Fprintf(t, "\033[33m⚠ %s\033[0m\r\n", "variables du launcher (jeton GitHub, EXTRA_ENVS) non transmises : settings.json de claude non inscriptible — aucun secret n'est tapé dans la session")
	}
	start, copyInit := core.StartCommands(cfg, t.user.dir, latestTemplate(), t.mode)
	return t.prepareHost(cfg, start, copyInit, synced)
}

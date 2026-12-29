package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"sync"
	"time"
)

// API des projets d'un utilisateur (LOT-3.2 tâches 13–16) : découverte par labels, création / clone / déplacement / suppression dans le conteneur,
// plan de démarrage (P20), plafonds par utilisateur (D5). Le git du launcher n'est JAMAIS lancé : tout passe par le conteneur.

// ObjMeta : un objet (StatefulSet, conteneur) vu par ses noms et labels.
type ObjMeta struct {
	Name        string
	Labels      map[string]string
	Annotations map[string]string
	Running     bool
}

// OwnedProjects : objets cl.launcher=ng2 ET cl.user=<uid> exactement, hors sauvegardes (cl.state=old, cl.recreate-of).
func OwnedProjects(uid string, objs []ObjMeta) []ObjMeta {
	var out []ObjMeta
	if uid == "" {
		return out
	}
	for _, o := range objs {
		l := o.Labels
		if l["cl.launcher"] != "ng2" || l["cl.user"] != uid || l["cl.state"] == "old" || l["cl.recreate-of"] != "" {
			continue
		}
		out = append(out, o)
	}
	return out
}

// listObjects : objets du backend portant cl.launcher=ng2 (docker/podman : « ps -a » ; k8s : StatefulSets).
func (e Engine) listObjects() ([]ObjMeta, error) {
	if e.B.K8s() {
		out, err := e.output(e.kcmdD(userReadTimeout, "get", "statefulsets", "-l", "cl.launcher=ng2", "-o", "json"), maxListOut)
		if err != nil {
			return nil, errors.New("lecture des StatefulSets impossible")
		}
		var l struct {
			Items []struct {
				Metadata struct {
					Name   string            `json:"name"`
					Labels map[string]string `json:"labels"`
				} `json:"metadata"`
			} `json:"items"`
		}
		if json.Unmarshal(out, &l) != nil {
			return nil, errors.New("réponse illisible")
		}
		var objs []ObjMeta
		for _, it := range l.Items {
			if IsCompanionObject(it.Metadata.Name, it.Metadata.Labels) {
				continue
			}
			objs = append(objs, ObjMeta{Name: it.Metadata.Name, Labels: it.Metadata.Labels})
		}
		return objs, nil
	}
	out, err := e.output(e.cmdD(userReadTimeout, "ps", "-a", "--filter", "label=cl.launcher=ng2", "--format", "{{.Names}} {{.Labels}}"), maxListOut)
	if err != nil {
		return nil, errors.New("lecture des conteneurs impossible")
	}
	var objs []ObjMeta
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' })
		if len(f) == 0 {
			continue
		}
		o := ObjMeta{Name: f[0], Labels: map[string]string{}}
		for _, kv := range f[1:] {
			if k, v, ok := strings.Cut(kv, "="); ok {
				o.Labels[k] = v
			}
		}
		if IsCompanionObject(o.Name, o.Labels) {
			continue
		}
		objs = append(objs, o)
	}
	return objs, nil
}

// CreateProject : crée l'objet labellisé du projet (limite, noms et dépôt validés AVANT toute commande) ; avec un dépôt : démarre le conteneur puis
// clone DANS le conteneur, sous l'uid du traitement (arguments positionnels après « -- »).
func (sp Identity) CreateProject(e Engine, cat, name, repo string) error {
	return sp.CreateProjectImage(e, cat, name, repo, sp.UserDefaultImageOf())
}

// ErrProjectLimit : nombre maximal de projets atteint.
type ErrProjectLimit struct {
	Msg       string
	Used, Max int
}

func (e ErrProjectLimit) Error() string { return e.Msg }

// CreateProjectImage : CreateProject avec l'image (déjà validée par l'appelant) ; point d'entrée UNIQUE de la création — limite et création atomiques par utilisateur.
func (sp Identity) CreateProjectImage(e Engine, cat, name, repo, image string) error {
	if msg := ValidUserProjectName(cat); msg != "" {
		return errors.New("catégorie : " + msg)
	}
	if msg := ValidUserProjectName(name); msg != "" {
		return errors.New("nom : " + msg)
	}
	if repo != "" {
		if _, err := ValidateCloneURL(repo); err != nil {
			return fmt.Errorf("dépôt : %w", err)
		}
	}
	unlock := lockUserCreate(e.B.uid) // limite + création atomiques par utilisateur
	defer unlock()
	if e.B.IsPool() { // pool (#285) : machine choisie comme à l'ouverture (jamais de question ici : une machine injoignable refuse la création)
		if perr := e.poolCreatePrecheck(cat, name); perr != nil {
			return perr
		}
		pe, pu, perr := e.PlaceUser(cat, name, Asker{})
		if perr != nil {
			return perr
		}
		defer pu()
		e = pe
	}
	objs, lerr := e.listObjects()
	if lerr != nil && e.B.K8s() {
		return errors.New("lecture des projets impossible : réessaie dans un instant")
	}
	owned := OwnedProjects(e.B.uid, objs)
	if p := CheckProjectLimitFor(e.B.uid, len(owned)); p != nil {
		return ErrProjectLimit{p.Msg, len(owned), UserProjectMax(e.B.uid)}
	}
	obj := e.ObjectName(cat, name)
	for _, o := range objs {
		if o.Name == obj {
			return errors.New("un projet porte déjà ce nom")
		}
	}
	if err := e.CreateUserProject(cat, name, image); err != nil {
		return err
	}
	if repo == "" {
		return nil
	}
	if err := e.startRaw(cat, name); err != nil {
		return err
	}
	return e.runInD(userCloneTimeout, obj, "git", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null", "-c", "protocol.ext.allow=never", "clone", "--", repo, UserProjectDir(cat, name))
}

// runIn : commande dans le conteneur du projet, sous l'uid du traitement.
func (e Engine) runIn(obj string, argv ...string) error {
	return e.runInD(userCmdTimeout, obj, argv...)
}

// runInD : runIn avec le délai d ; la sortie (erreur) est bornée à 64 Kio.
func (e Engine) runInD(d time.Duration, obj string, argv ...string) error {
	return e.runInCtx(context.Background(), d, obj, argv...)
}

// goneRetryFor, goneRetryGap : une commande dont le conteneur n'existe pas (encore) — pod en ContainerCreating, conteneur qui redémarre — est reprise pendant ce délai au plus (la commande n'a
// alors PAS tourné : la reprise ne peut pas la jouer deux fois). Variables : tests.
var (
	goneRetryFor = 90 * time.Second
	goneRetryGap = 2 * time.Second
)

// runInCtx : runInD annulable par ctx ; « container not found » est repris, borné (goneRetryFor).
func (e Engine) runInCtx(ctx context.Context, d time.Duration, obj string, argv ...string) error {
	deadline := time.Now().Add(goneRetryFor)
	for {
		c := e.newCmdCtx(ctx, d, e.ExecArgv(obj, false, false, argv...))
		eb := &cappedBuf{max: 4 << 10}
		c.Stderr = eb
		out, err := readBounded(c, maxSmallOut)
		if err == nil || errors.Is(err, ErrOutputTooLarge) {
			return nil
		}
		msg := ScrubMessage(firstLine(string(out)+eb.b.String(), err))
		// « conteneur disparu » se juge sur stderr et l'erreur d'exec SEULEMENT : une commande qui a tourné et écrit « no such container » sur sa sortie standard ne doit jamais être rejouée (#320 nit 4)
		if !isContainerGone(ScrubMessage(firstLine(eb.b.String(), err))) {
			return errors.New("commande dans le conteneur impossible : " + msg)
		}
		if r := e.bootstrapRefusal(obj); r != "" { // conteneur arrêté sur un refus du bootstrap : sa raison, sans reprise
			return errors.New(r)
		}
		if time.Now().Add(goneRetryGap).After(deadline) || ctx.Err() != nil {
			return errors.New("commande dans le conteneur impossible : " + msg)
		}
		select {
		case <-ctx.Done():
			return errors.New("commande dans le conteneur impossible : " + msg)
		case <-time.After(goneRetryGap):
		}
	}
}

// DeleteProjectObject : supprime l'OBJET d'exécution du projet (StatefulSet, ou conteneur sans `-v`) ; refuse un objet d'un autre uid ; objet absent = succès
// (reprise sûre). Ne démarre rien, ne touche ni au dossier, ni au PVC, ni au volume (#344, remplace l'ancien DeleteProject).
func (sp Identity) DeleteProjectObject(e Engine, cat, name string) error {
	obj := e.ObjectName(cat, name)
	gone, known := e.objectGone(obj)
	if !known {
		return errors.New("l'état de l'objet du projet n'a pas pu être lu (réseau ou autorisation) : réessaie, rien n'a été supprimé")
	}
	if gone { // reprise après interruption : objet déjà supprimé (réponse DÉFINITIVE de l'API) = succès
		return nil
	}
	if err := e.ownerOf(obj); err != nil {
		return err
	}
	return e.removeObject(obj)
}

// ObjectGone : objectGone pour les appelants hors du paquet.
func (e Engine) ObjectGone(obj string) (gone, known bool) { return e.objectGone(obj) }

// objectGone : réponse DÉFINITIVE de l'API sur l'existence de l'objet — gone vrai = il n'existe plus ; known faux = réponse impossible (réseau, autorisation, outil absent) : jamais « absent » déduit d'un texte d'erreur.
// docker/podman : liste filtrée par nom, comparaison EXACTE du nom ; k8s : `get --ignore-not-found`.
func (e Engine) objectGone(obj string) (gone, known bool) {
	if e.B.K8s() {
		out, err := e.output(e.kcmdD(userReadTimeout, "get", "statefulset", obj, "--ignore-not-found", "-o", "name"), maxSmallOut)
		if err != nil {
			return false, false
		}
		return strings.TrimSpace(string(out)) == "", true
	}
	out, err := e.output(e.cmdD(userReadTimeout, "ps", "-a", "--filter", "name="+obj, "--format", "{{.Names}}"), maxSmallOut)
	if err != nil {
		return false, false
	}
	for _, l := range strings.Split(string(out), "\n") {
		if strings.TrimPrefix(strings.TrimSpace(l), "/") == obj {
			return false, true
		}
	}
	return true, true
}

func isObjectAbsent(err error) bool {
	m := strings.ToLower(err.Error())
	return strings.Contains(m, "not found") || strings.Contains(m, "no such") || strings.Contains(m, "introuvable")
}

func (e Engine) ownerOf(obj string) error {
	if e.B.K8s() {
		return e.VerifyOwnerK8s(obj)
	}
	return e.VerifyOwner(e.B.uid, obj)
}

// OwnerOf : l'objet porte l'étiquette cl.user de cet espace (sinon erreur) — vérifié avant tout rattachement à un objet de même nom.
func (e Engine) OwnerOf(obj string) error { return e.ownerOf(obj) }

func (e Engine) removeObject(obj string) error {
	if e.B.K8s() {
		return e.kcmd("delete", "statefulset", obj, "--wait=true", "--ignore-not-found").Run()
	}
	_ = e.cmd("stop", obj).Run()
	if out, err := e.cmd("rm", "-f", obj).CombinedOutput(); err != nil && !isObjectAbsent(errors.New(string(out))) {
		return err
	}
	return nil
}

// StartPlan : ce qu'un déclencheur doit faire d'un projet (P20).
type StartPlan struct{ Start, Session, Reread bool }

// ── plafonds par utilisateur (D5) ─────────────────────────────────────────

var (
	ErrGateExec    = errors.New("trop de processus d'exec simultanés (40 au plus)")
	ErrGateStreams = errors.New("trop de flux de fichiers simultanés (4 au plus)")
)

const (
	gateExecMax   = 40
	gateStreamMax = 4
)

// UserGate : compteurs d'exec et de flux /files par utilisateur.
type UserGate struct {
	mu      sync.Mutex
	execs   map[string]int
	streams map[string]int
}

func NewUserGate() *UserGate { return &UserGate{execs: map[string]int{}, streams: map[string]int{}} }

func (g *UserGate) acquire(m map[string]int, max int, uid string, errv error) (func(), error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if m[uid] >= max {
		return nil, errv
	}
	m[uid]++
	var once sync.Once
	return func() {
		once.Do(func() {
			g.mu.Lock()
			if m[uid] > 0 {
				m[uid]--
			}
			g.mu.Unlock()
		})
	}, nil
}

// AcquireExec : un processus d'exec de plus pour l'utilisateur (libération idempotente).
func (g *UserGate) AcquireExec(uid string) (func(), error) {
	return g.acquire(g.execs, gateExecMax, uid, ErrGateExec)
}

// AcquireStream : un flux /files de plus pour l'utilisateur.
func (g *UserGate) AcquireStream(uid string) (func(), error) {
	return g.acquire(g.streams, gateStreamMax, uid, ErrGateStreams)
}

// RefreshUserMeta : relit l'état git du projet EN MARCHE (commandes git exécutées dans le conteneur, jamais le git du launcher) et le range sur le
// backend : annotation cl.meta (k8s) ou .claude-launcher/state.json dans le volume (docker/podman). Un projet sans dépôt : état vide valide.
func (e Engine) RefreshUserMeta(cat, name string, now time.Time) error {
	obj, dir := e.ObjectName(cat, name), UserProjectDir(cat, name)
	// git dans un dépôt potentiellement hostile : ni moniteur de fichiers ni hooks (le .git/config du projet ne lance aucun programme), délai et sortie bornés
	run := func(argv ...string) string {
		pre := []string{"git", "-C", dir, "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null", "-c", "core.pager=cat", "-c", "protocol.ext.allow=never"}
		out, _ := e.execOut(obj, userReadTimeout, maxGitOut, nil, append(pre, argv...)...)
		return strings.TrimSpace(string(out))
	}
	defer lockMeta(obj)()
	m := ProjectMeta{Seen: now.UTC(), Team: []string{}}
	cur, rerr := e.readMetaNow(cat, name)
	if rerr != nil { // lecture ratée : rien n'est écrit (jamais un état reconstruit qui efface les réglages d'affichage)
		return rerr
	}
	if cur != nil { // les réglages d'affichage (couleur…) survivent à la relecture de l'état
		m.Color, m.Layout, m.HideIdle, m.Res = cur.Color, cur.Layout, cur.HideIdle, cur.Res
		m.Model, m.Effort = cur.Model, cur.Effort
	}
	m.Branch, m.Head = run("rev-parse", "--abbrev-ref", "HEAD"), run("rev-parse", "--short", "HEAD")
	m.Dirty = run("status", "--porcelain", "--untracked-files=normal") != "" // sortie plafonnée : un seul octet suffit à dire « modifié »
	if badMetaStr(m.Branch, 128) {
		m.Branch = ""
	}
	if badMetaStr(m.Head, 64) {
		m.Head = ""
	}
	if e.B.K8s() {
		return e.WriteUserMeta(obj, m)
	}
	b, err := m.JSON()
	if err != nil {
		return err
	}
	if err := e.ownerOf(obj); err != nil {
		return err
	}
	return e.safeWrite(obj, dir+"/.claude-launcher/state.json", b, maxUserMeta)
}

// ReadStoppedState : état (state.json) d'un projet docker/podman ARRÊTÉ, lu par le compagnon (4 Kio au plus) ;
// jamais exécuté ni démarré. k8s : l'état est dans l'annotation cl.meta (découverte).
func (e Engine) ReadStoppedState(cat, name string) (*ProjectMeta, error) {
	if e.B.K8s() {
		return nil, errors.New("k8s : annotation cl.meta")
	}
	raw, found, err := e.readProjectFile(UserProjectDir(cat, name)+"/.claude-launcher/state.json", maxUserMeta+1) // par le compagnon (LOT-2.2), jamais « cp » depuis le conteneur du projet
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.New("état absent")
	}
	if len(raw) > maxUserMeta {
		return nil, errors.New("état illisible")
	}
	m, err := ParseProjectState(raw)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

var createLocks sync.Map // uid → *sync.Mutex

// lockUserCreate : sérialise les créations d'un même utilisateur (la limite de projets ne se contourne pas en parallèle).
func lockUserCreate(uid string) func() {
	m, _ := createLocks.LoadOrStore(uid, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// objectImage : image enregistrée sur l'objet du projet (label ou annotation cl.image) ; vide si illisible.
func (e Engine) objectImage(obj string) string {
	var b []byte
	var err error
	if e.B.K8s() {
		b, err = e.output(e.kcmdD(userReadTimeout, "get", "statefulset", obj, "-o", `jsonpath={.metadata.annotations.cl\.image}`), maxSmallOut)
	} else {
		b, err = e.output(e.cmdD(userReadTimeout, "inspect", "-f", `{{index .Config.Labels "cl.image"}}`, obj), maxSmallOut)
	}
	img := strings.TrimSpace(string(b))
	if err != nil || CheckUserImage(img) != nil {
		return ""
	}
	return img
}

// ── création complète (conformité LOT-3.2 : mêmes sources que l'admin) ────────────────────────────────────

// CreateOpts : ce que « create » demande — Source « empty » (git init, remote facultatif), « template » (idem + marqueur /init-project à proposer) ou
// « git » (clone de URL) ; Image : déjà vérifiée contre la liste blanche de l'utilisateur par l'appelant.
type CreateOpts struct {
	Source, URL, Remote, Image string
	Progress                   func(step string, pct int)
	Phase                      func(phase string) // libellé de la phase du démarrage, « <groupe> : <texte> » (newJob.steps[].phase, #335)
	Items                      func([]PhaseItem)  // liste à coches COMPLÈTE du démarrage, à chaque changement (newJob.steps[].items, #466)
}

// gitHardening : options de git dans un dépôt potentiellement hostile (aucun programme lancé par le .git/config du projet).
var gitHardening = []string{"-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null", "-c", "protocol.ext.allow=never"}

// CreateProjectFull : limite et unicité, objet labellisé, démarrage, puis — empty/template : « git init » (+ « remote add origin »), marqueur du template ;
// git : clone DANS le conteneur, annulable par ctx. Tout git s'exécute dans le conteneur sous l'uid du traitement (jamais celui du launcher). Un échec ou une
// annulation défait ce que cet appel a créé (dossier du projet et objet) : DiscardProject.
func (sp Identity) CreateProjectFull(ctx context.Context, e Engine, cat, name string, o CreateOpts) error {
	progress := o.Progress
	if progress == nil {
		progress = func(string, int) {}
	}
	if msg := ValidUserProjectName(cat); msg != "" {
		return errors.New("catégorie : " + msg)
	}
	if msg := ValidUserProjectName(name); msg != "" {
		return errors.New("nom : " + msg)
	}
	switch o.Source {
	case "", "empty", "template":
		if why := ValidateRemote(o.Remote); why != "" {
			return errors.New(why)
		}
	case "git":
		if _, err := ValidateCloneURL(o.URL); err != nil {
			return fmt.Errorf("dépôt : %w", err)
		}
	default:
		return fmt.Errorf("source inconnue : %q", o.Source)
	}
	// les fichiers du projet (marqueur, env.yaml) s'écrivent PAR LE COMPAGNON (LOT-2.2) : il est garanti PRÊT avant la moindre création (jamais de projet à moitié créé ni d'objet retiré faute de compagnon) ; attente
	// bornée et annulable, refus nommé sinon (user-backends.md §4 bis « Création »)
	if err := e.awaitCompanion(ctx, progress); err != nil {
		return err
	}
	unlock := lockUserCreate(e.B.uid)
	released := false
	release := func() {
		if !released {
			released = true
			unlock()
		}
	}
	defer release()
	progress("préparation", 5)
	if e.B.IsPool() { // pool (#285) : quota et unicité du nom sur TOUTES les machines, puis machine choisie (jamais de question : une machine injoignable refuse)
		if perr := e.poolCreatePrecheck(cat, name); perr != nil {
			return perr
		}
		pe, pu, perr := e.PlaceUser(cat, name, Asker{})
		if perr != nil {
			return perr
		}
		defer pu()
		e = pe
	}
	objs, lerr := e.listObjects()
	if lerr != nil && e.B.K8s() {
		return errors.New("lecture des projets impossible : réessaie dans un instant")
	}
	if n := len(OwnedProjects(e.B.uid, objs)); CheckProjectLimitFor(e.B.uid, n) != nil {
		return ErrProjectLimit{CheckProjectLimitFor(e.B.uid, n).Msg, n, UserProjectMax(e.B.uid)}
	}
	obj := e.ObjectName(cat, name)
	for _, x := range objs {
		if x.Name == obj {
			return ErrNameTaken
		}
	}
	image := o.Image
	if image == "" {
		image = sp.UserDefaultImageOf()
	}
	progress("création du conteneur", 15)
	if err := e.CreateUserProject(cat, name, image); err != nil {
		if ctx.Err() != nil { // annulée pendant la création : l'objet a pu être créé juste avant l'arrêt de la commande — retiré, jamais laissé orphelin ; mais JAMAIS si le nom était déjà pris : l'objet qui existe est celui d'un autre projet
			if !isNameTaken(err) {
				e.discardProject(cat, name, false)
			}
			return context.Canceled
		}
		return err
	}
	release() // le nom et le quota sont réservés (l'objet existe) : le verrou ne couvre PAS la durée du clone
	dir := UserProjectDir(cat, name)
	preexisted := true // dossier du projet déjà dans le volume (même nom, projet orphelin) : jamais effacé par un échec de CET appel — faux SEULEMENT si la mesure répond « absent »
	fail := func(err error) error {
		e.discardProject(cat, name, !preexisted)
		if ctx.Err() != nil {
			return context.Canceled
		}
		return err
	}
	// échec de démarrage lié à l'ENVIRONNEMENT (bootstrap refusé, outils manquants, réseau, droits) : le projet, son objet et son dossier sont CONSERVÉS (arrêtés, pas de boucle de redémarrage) ;
	// l'utilisateur change l'image ou les options puis rouvre. Seul l'abandon par l'utilisateur annule la création.
	recorded := false
	if o.Phase != nil {
		ctx = withPhaseHook(ctx, o.Phase)
	}
	if o.Items != nil {
		ctx = withItemsHook(ctx, o.Items)
	}
	ctx = withFailRecorder(ctx, func(msg string) { recorded = true; e.writeFail(cat, name, msg) })
	keep := func(err error) error {
		if ctx.Err() != nil {
			return fail(err)
		}
		if !recorded { // délai, démarrage refusé : le conteneur tourne encore (ou l'objet est lisible) : la cause est rangée avant l'arrêt
			e.writeFail(cat, name, err.Error())
		}
		e.stopObj(obj)
		if strings.Contains(err.Error(), "conservé") { // le message nommé le dit déjà (outils manquants)
			return &ProjectKeptError{Msg: err.Error()}
		}
		return &ProjectKeptError{Msg: fmt.Sprintf("%s — le projet est conservé (arrêté) : change l'image ou rouvre-le pour réessayer", err.Error())}
	}
	progress("démarrage", 30)
	if err := e.startRaw(cat, name); err != nil {
		return keep(err)
	}
	// le conteneur doit avoir FINI son démarrage (marqueur) avant tout exec : sinon « container not found » ; s'il s'est arrêté sur un refus du bootstrap, c'est cette raison qui est dite
	// premier démarrage avec l'environnement COMMUN seul (celui du projet n'est lisible qu'une fois le conteneur démarré) : le démarrage l'attend, puis joue paquets et setup ; l'ouverture compare ensuite l'environnement
	// complet (template, projet) à celui-ci et redémarre le conteneur avant la première session s'il diffère (#328)
	atEnv, werr := e.waitUserReadyEnv(ctx, obj, io.Discard, userReadyWait, true)
	if werr != nil {
		return keep(werr)
	}
	if atEnv {
		first := envGroups{Project: EnvSpec{Image: image}}
		if cs, cerr := NewIdentity(e.B.uid); cerr == nil {
			first.Common, _ = cs.UserEnvSpecNote()
		}
		if err := e.deliverUserEnv(ctx, obj, first); err != nil {
			return keep(err)
		}
		if err := e.waitUserReady(ctx, obj, io.Discard, time.Duration(first.merged().UserReadyCeiling())*time.Second); err != nil {
			return keep(err)
		}
	}
	// échec fermé : « absent » doit être AFFIRMÉ sur la sortie standard (un code de sortie 1 est ambigu : kubectl exec l'emploie aussi pour ses propres
	// erreurs) ; toute autre issue (délai, exec en erreur, sortie vide ou autre) laisse « préexistant » — le dossier n'est jamais effacé
	var mesure strings.Builder
	merr := e.ExecD(userReadTimeout, obj, false, nil, &mesure, "sh", "-c", `test -d "$1" && echo present || echo absent`, "sh", dir)
	preexisted = !(merr == nil && strings.TrimSpace(mesure.String()) == "absent")
	if o.Source == "git" {
		progress("clonage", 50)
		args := append(append([]string{"git"}, gitHardening...), "clone", "--", o.URL, dir)
		if err := e.runInCtx(ctx, userCloneTimeout, obj, args...); err != nil {
			return fail(err)
		}
		progress("terminé", 95)
		return nil
	}
	progress("git init", 60)
	if err := e.runInCtx(ctx, userCmdTimeout, obj, append(append([]string{"git"}, gitHardening...), "init", "--", dir)...); err != nil {
		return fail(err)
	}
	if r := strings.TrimSpace(o.Remote); r != "" {
		if err := e.runInCtx(ctx, userCmdTimeout, obj, append(append([]string{"git", "-C", dir}, gitHardening...), "remote", "add", "origin", r)...); err != nil {
			return fail(err)
		}
	}
	if o.Source == "template" {
		if err := e.MarkUserInitProposed(cat, name); err != nil {
			return fail(err)
		}
	}
	// env.yaml du projet : l'image choisie, écrite par le launcher (comme ApplyExec chez l'admin) ; scellée : rien à approuver pour ce contenu-là. Un
	// dossier préexistant garde son propre env.yaml.
	if !preexisted {
		ib, _ := ConfToJSON([]byte("image: " + image + "\n"))
		files := map[string][]byte{"env.json": ib}
		if err := e.WriteUserEnv(cat, name, ib); err != nil {
			return fail(err)
		}
		if key, kerr := sp.ApprovalKey(); kerr == nil {
			_ = e.ApproveUserEnv(key, cat, name, files)
		}
	}
	progress("terminé", 95)
	return nil
}

// DiscardProject : défait un projet que l'appelant vient de créer (échec, annulation) : dossier puis objet. Au mieux, sans erreur.
func (e Engine) DiscardProject(cat, name string) { e.discardProject(cat, name, true) }

// discardProject : removeDir faux (le dossier existait AVANT cet appel : projet orphelin du même nom) — les fichiers de l'utilisateur sont laissés, seul
// l'objet créé par cet appel est retiré.
func (e Engine) discardProject(cat, name string, removeDir bool) {
	obj := e.ObjectName(cat, name)
	if oerr := e.ownerOf(obj); oerr != nil { // jamais l'objet (ni le dossier) d'un autre : propriété vérifiée comme partout (audit sécurité m6) ; l'échec est dit, pas silencieux
		log.Printf("création annulée : objet %s non retiré (propriété non vérifiée : %s) — objet orphelin à supprimer", obj, ScrubMessage(oerr.Error()))
		return
	}
	if removeDir { // par l'interface fichiers (compagnon), jamais par le conteneur du projet
		ctx, cancel := context.WithTimeout(context.Background(), deleteRemoveTimeout)
		_ = e.Files().RemoveDir(ctx, cat, name)
		cancel()
	}
	_ = e.removeObject(obj)
}

// InitProposedMarker : marqueur « /init-project à proposer » d'un projet créé depuis le template (hors des commits : .git/info/exclude).
func InitProposedMarker(cat, name string) string {
	return UserProjectDir(cat, name) + "/.claude-launcher/init-proposed"
}

// MarkUserInitProposed : pose le marqueur sous l'uid du traitement, dans le volume du projet, et l'exclut de git.
func (e Engine) MarkUserInitProposed(cat, name string) error {
	obj, dir := e.ObjectName(cat, name), UserProjectDir(cat, name)
	if err := e.safeWrite(obj, InitProposedMarker(cat, name), []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 256); err != nil {
		return errors.New("marqueur /init-project impossible à écrire : " + err.Error())
	}
	// exclu de git : ligne ajoutée au .git/info/exclude (lu, complété, réécrit sans suivre de lien)
	exc := dir + "/.git/info/exclude"
	cur, has, rerr := e.readUserFile(exc, 64<<10)
	if rerr != nil { // jamais d'écriture sans lecture réussie : un échec de lecture ne doit pas remplacer le fichier existant
		return nil
	}
	if !strings.Contains(string(cur), "/.claude-launcher/init-proposed") {
		_ = e.writeProjectFile(exc, append(cur, []byte("/.claude-launcher/init-proposed\n")...), 64<<10+64, UserFileSum(cur, has)) // condensé : changé entre-temps → refus, rien d'écrit
	}
	return nil
}

// InitProposalPending : le projet (en marche) attend sa proposition /init-project.
func (e Engine) InitProposalPending(cat, name string) bool {
	return e.ExecD(userReadTimeout, e.ObjectName(cat, name), false, nil, io.Discard, "test", "-f", InitProposedMarker(cat, name)) == nil
}

// ClearInitProposal : retire le marqueur.
func (e Engine) ClearInitProposal(cat, name string) {
	_ = e.runIn(e.ObjectName(cat, name), "rm", "-f", "--", InitProposedMarker(cat, name))
}

// ── carte « État » d'un projet en marche (lue par exec, bornée) ───────────────────────────────────────────

// UserCardFile : une entrée de premier niveau du projet.
type UserCardFile struct {
	Name   string
	Dir    bool
	Change string // code git (M, A, D, ?) ; « ● » pour un dossier modifié
}

// UserCard : ce que la carte de l'administrateur affiche, lu dans le conteneur : branche, modifications, avance / retard, dernier message, version, fichiers.
type UserCard struct {
	IsRepo            bool
	Branch            string
	Dirty, Upstream   bool
	Ahead, Behind     int
	LastMsg, VerLocal string
	Origin            string // remote.origin.url tel que lu (500 caractères au plus) : analysé par ParseGithubRepo, jamais affiché
	Files             []UserCardFile
}

// userCardScript : git ne s'exécute QUE sur un dépôt dont la configuration est sûre (v8.2.1, #416, audit M1) : le dépôt est du contenu non fiable, et le compagnon voit `.claude` (jeton /login).
// Mêmes refus que CheckGit (projectdelete.go, GitConfigExecutable) en échec fermé : `.git` ordinaire (ni lien, ni fichier), sans commondir / config.worktree / gitdir, sans section include ou filter, sans clé après l'en-tête d'une section (`[diff "x"] textconv=…`),
// ni clé qui lance une commande (clean, smudge, process, fsmonitor, sshCommand, textconv, external, worktree…) ; configuration système et globale ignorées. Sinon : pas de git, seule la liste des fichiers.
const userCardScript = `d="$1"
export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null GIT_TERMINAL_PROMPT=0 GIT_OPTIONAL_LOCKS=0
G() { git -C "$d" -c core.fsmonitor=false -c core.hooksPath=/dev/null -c core.pager=cat -c core.untrackedCache=false -c diff.ignoreSubmodules=all -c protocol.ext.allow=never --no-optional-locks "$@"; }
[ -d "$d" ] || exit 3
gd="$d/.git"; safe=
if [ -d "$gd" ] && [ ! -L "$gd" ] && [ -f "$gd/config" ] && [ ! -L "$gd/config" ] && [ ! -e "$gd/commondir" ] && [ ! -e "$gd/config.worktree" ] && [ ! -e "$gd/gitdir" ] &&
  ! grep -qiE '^[[:space:]]*\[[[:space:]]*(include|filter)|^[[:space:]]*\[[^]]*\][[:space:]]*[^][:space:]#;]|^[[:space:]]*(clean|smudge|process|fsmonitor|sshcommand|textconv|external|command|driver|proxycommand|packobjectshook|cmd|program|worktree)[[:space:]]*(=|$)' "$gd/config" 2>/dev/null; then safe=1; fi
if [ -n "$safe" ] && b=$(G rev-parse --abbrev-ref HEAD 2>/dev/null); then
  printf 'R\n'
  printf 'B %s\n' "$(printf %s "$b" | head -n 1 | head -c 200)"
  printf 'L %s\n' "$(G log -1 --format=%s 2>/dev/null | head -n 1 | head -c 300)"
  printf 'O %s\n' "$(G config --get remote.origin.url 2>/dev/null | head -n 1 | head -c 500)"
  printf 'V %s\n' "$(G describe --tags --always 2>/dev/null | head -n 1 | head -c 100)"
  printf 'C %s\n' "$(G rev-list --left-right --count '@{u}...HEAD' 2>/dev/null | head -n 1 | head -c 40)"
  G status --porcelain 2>/dev/null | head -n 500 | head -c 60000 | sed 's/^/S /'
fi
ls -1Ap -- "$d" 2>/dev/null | head -n 300 | sed 's/^/F /'`

// cleanLine : texte lu d'un conteneur — sans caractère de contrôle ni balise, borné ; il ne sert qu'à l'affichage.
func cleanLine(s string, n int) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x20 || r == 0x7f || r == '<' || r == '>' {
			continue
		}
		b.WriteRune(r)
	}
	if r := []rune(b.String()); len(r) > n {
		return string(r[:n])
	}
	return b.String()
}

// ReadUserCard : la carte du projet (en marche), UNE exécution bornée (15 s, 128 Kio) ; jamais de git du launcher.
func (e Engine) ReadUserCard(cat, name string) (UserCard, error) {
	var c UserCard
	obj, dir := e.ObjectName(cat, name), UserProjectDir(cat, name)
	out, err := e.execOut(obj, userReadTimeout, 128<<10, nil, "sh", "-c", userCardScript, "sh", dir)
	if err != nil && !errors.Is(err, ErrOutputTooLarge) {
		return c, errors.New("lecture du projet impossible")
	}
	return parseUserCard(out), nil
}

// parseUserCard : la sortie de userCardScript (lignes R, B, L, O, V, C, S, F) rendue en carte.
func parseUserCard(out []byte) UserCard {
	var c UserCard
	changes := map[string]string{}
	for _, l := range strings.Split(string(out), "\n") {
		if len(l) < 2 {
			if l == "R" {
				c.IsRepo = true
			}
			continue
		}
		switch l[0] {
		case 'B':
			c.Branch = cleanLine(strings.TrimPrefix(l, "B "), 200)
		case 'L':
			c.LastMsg = cleanLine(strings.TrimPrefix(l, "L "), 300)
		case 'O':
			c.Origin = cleanLine(strings.TrimPrefix(l, "O "), 500)
		case 'V':
			c.VerLocal = cleanLine(strings.TrimPrefix(l, "V "), 100)
		case 'C':
			var b, a int
			if n, _ := fmt.Sscanf(strings.TrimPrefix(l, "C "), "%d %d", &b, &a); n == 2 && a >= 0 && b >= 0 && a < 1e6 && b < 1e6 {
				c.Upstream, c.Behind, c.Ahead = true, b, a
			}
		case 'S':
			if len(l) > 5 {
				code, p := strings.TrimSpace(l[2:4]), strings.TrimSpace(l[5:])
				if i := strings.Index(p, " -> "); i >= 0 {
					p = p[i+4:]
				}
				p = strings.Trim(p, `"`)
				top, rest, nested := strings.Cut(p, "/")
				_ = rest
				if top == "" || sensitiveRel(top) {
					continue
				}
				c.Dirty = true
				if nested {
					changes[top] = "●"
				} else if code != "" {
					changes[top] = cleanLine(code[:1], 1)
				}
			}
		case 'F':
			n := strings.TrimPrefix(l, "F ")
			dirEnt := strings.HasSuffix(n, "/")
			n = strings.TrimSuffix(n, "/")
			if n == "" || strings.HasPrefix(n, ".") || sensitiveRel(n) {
				continue
			}
			c.Files = append(c.Files, UserCardFile{Name: cleanLine(n, 200), Dir: dirEnt})
		}
	}
	for i := range c.Files {
		c.Files[i].Change = changes[c.Files[i].Name]
	}
	return c
}

// ── env.yaml d'un projet, lu et écrit PAR EXEC (jamais le disque du launcher) ───────────────────────────

// UserEnvText : env.yaml et env-template.yaml du projet EN MARCHE (64 Kio au plus chacun) ; has* : le fichier existe.
func (e Engine) UserEnvText(cat, name string) (project, template []byte, hasProject, hasTemplate bool, err error) {
	files, err := e.UserEnvFiles(cat, name)
	if err != nil {
		return nil, nil, false, false, err
	}
	project, _, hasProject = UserEnvPick(files, "env")
	template, _, hasTemplate = UserEnvPick(files, "env-template")
	return project, template, hasProject, hasTemplate, nil
}

// UserEnvToken : jeton d'édition d'un env.yaml (condensé du contenu) — le « mtime » des réglages : un contenu modifié entre-temps donne un conflit.
func UserEnvToken(content []byte, exists bool) string {
	if !exists {
		return ""
	}
	return UserEnvSHA(map[string][]byte{"env.yaml": content})
}

// WriteUserEnv : écrit l'env.yaml du projet (≤ 64 Kio) sous l'uid du traitement ; l'approbation scellée n'est plus valable (contenu changé : redemandée).
func (e Engine) WriteUserEnv(cat, name string, content []byte) error {
	return e.WriteUserEnvIf(cat, name, content, "")
}

// WriteUserEnvIf : WriteUserEnv avec condensé attendu (UserFileSum du contenu lu à l'ouverture, ou CompanionExpectAbsent) ; fichier changé depuis : ErrCompanionStale, rien n'est écrit.
func (e Engine) WriteUserEnvIf(cat, name string, content []byte, expectSum string) error {
	if len(content) > maxUserEnvFile {
		return errors.New("env.yaml trop gros (64 Kio au plus)")
	}
	obj := e.ObjectName(cat, name)
	if err := e.ownerOf(obj); err != nil {
		return err
	}
	e.migrateUserEnv(cat, name, io.Discard) // un env.yaml seulement à la racine est d'abord déplacé : jamais deux fichiers (le repli de lecture reste sans ambiguïté)
	jb, err := ConfToJSON(content)          // écriture toujours en env.json (#408)
	if err != nil {
		return fmt.Errorf("env.json : %w", err)
	}
	return e.writeProjectFile(UserEnvPathOf(cat, name, "env.json"), jb, maxUserEnvFile, expectSum)
}

// ProjectKeptError : la création a échoué après la création du conteneur ; le projet est conservé arrêté (règle #302). Drapeau explicite pour l'appelant (newJob.kept), sans lire le texte du message.
type ProjectKeptError struct{ Msg string }

func (e *ProjectKeptError) Error() string { return e.Msg }

// PlanStart : « open » démarre et ouvre une session ; « f5 » démarre SANS session puis relit l'état ; « probe » (sondage de 10 s) ne démarre JAMAIS ;
// tout autre déclencheur : rien (échec fermé).
func PlanStart(trigger string, stoppedByUser bool) StartPlan {
	switch trigger {
	case "open":
		return StartPlan{Start: true, Session: true}
	case "f5":
		return StartPlan{Start: true, Reread: true}
	}
	return StartPlan{}
}

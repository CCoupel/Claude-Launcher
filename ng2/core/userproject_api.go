package core

import (
	"context"
	"archive/tar"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
		objs = append(objs, o)
	}
	return objs, nil
}

// CreateProject : crée l'objet labellisé du projet (limite, noms et dépôt validés AVANT toute commande) ; avec un dépôt : démarre le conteneur puis
// clone DANS le conteneur, sous l'uid du traitement (arguments positionnels après « -- »).
func (sp Space) CreateProject(e Engine, cat, name, repo string) error {
	return sp.CreateProjectImage(e, cat, name, repo, sp.UserDefaultImageOf())
}

// ErrProjectLimit : nombre maximal de projets atteint.
type ErrProjectLimit struct{ Msg string }

func (e ErrProjectLimit) Error() string { return e.Msg }

// CreateProjectImage : CreateProject avec l'image (déjà validée par l'appelant) ; point d'entrée UNIQUE de la création — limite et création atomiques par utilisateur.
func (sp Space) CreateProjectImage(e Engine, cat, name, repo, image string) error {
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
	objs, lerr := e.listObjects()
	if lerr != nil && e.B.K8s() {
		return errors.New("lecture des projets impossible : réessaie dans un instant")
	}
	owned := OwnedProjects(e.B.uid, objs)
	if p := CheckProjectLimit(len(owned)); p != nil {
		return ErrProjectLimit{p.Msg}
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
	return e.runInD(userLongTimeout, obj, "git", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null", "-c", "protocol.ext.allow=never", "clone", "--", repo, UserProjectDir(cat, name))
}

// runIn : commande dans le conteneur du projet, sous l'uid du traitement.
func (e Engine) runIn(obj string, argv ...string) error {
	return e.runInD(userCmdTimeout, obj, argv...)
}

// runInD : runIn avec le délai d ; la sortie (erreur) est bornée à 64 Kio.
func (e Engine) runInD(d time.Duration, obj string, argv ...string) error {
	return e.runInCtx(context.Background(), d, obj, argv...)
}

// runInCtx : runInD annulable par ctx.
func (e Engine) runInCtx(ctx context.Context, d time.Duration, obj string, argv ...string) error {
	c := e.newCmdCtx(ctx, d, e.ExecArgv(obj, false, false, argv...))
	eb := &cappedBuf{max: 4 << 10}
	c.Stderr = eb
	out, err := readBounded(c, maxSmallOut)
	if err != nil && !errors.Is(err, ErrOutputTooLarge) {
		return errors.New("commande dans le conteneur impossible : " + ScrubMessage(firstLine(string(out)+eb.b.String(), err)))
	}
	return nil
}

// DeleteProject : supprime le dossier du projet (dans le conteneur) puis l'objet ; refuse un objet d'un autre uid. Jamais le volume ni le PVC.
func (sp Space) DeleteProject(e Engine, cat, name string) error {
	obj := e.ObjectName(cat, name)
	if err := e.ownerOf(obj); err != nil {
		return err
	}
	if err := e.StartUserProject(cat, name); err != nil {
		return err
	}
	if err := e.runIn(obj, "rm", "-rf", "--", UserProjectDir(cat, name)); err != nil {
		return err
	}
	return e.removeObject(obj)
}

func (e Engine) ownerOf(obj string) error {
	if e.B.K8s() {
		return e.VerifyOwnerK8s(obj)
	}
	return e.VerifyOwner(e.B.uid, obj)
}

func (e Engine) removeObject(obj string) error {
	if e.B.K8s() {
		return e.kcmd("delete", "statefulset", obj, "--wait=true").Run()
	}
	_ = e.cmd("stop", obj).Run()
	return e.cmd("rm", "-f", obj).Run()
}

// MoveProject : déplace/renomme un projet DANS LE MÊME backend : dossier déplacé dans le conteneur (mv --), puis objet recréé aux nouveaux labels.
func (sp Space) MoveProject(e Engine, cat, name, newCat, newName string) error {
	if ValidUserProjectName(newCat) != "" || ValidUserProjectName(newName) != "" {
		return errors.New("nouveau nom invalide")
	}
	obj := e.ObjectName(cat, name)
	if err := e.ownerOf(obj); err != nil {
		return err
	}
	if cat == newCat && name == newName {
		return errors.New("même emplacement")
	}
	objs, lerr := e.listObjects()
	if lerr != nil && e.B.K8s() { // échec fermé (voir CreateUserProject)
		return errors.New("lecture des projets impossible : réessaie dans un instant")
	}
	for _, o := range objs {
		if o.Name == e.ObjectName(newCat, newName) {
			return errors.New("un projet porte déjà ce nom")
		}
	}
	image := e.objectImage(obj) // l'image du projet suit le déplacement (les options par projet ne suivent pas : à refaire)
	if image == "" {
		image = sp.UserDefaultImageOf()
	}
	if err := e.StartUserProject(cat, name); err != nil {
		return err
	}
	if err := e.runIn(obj, "mkdir", "-p", "--", "/space/PROJETS/"+newCat); err != nil {
		return err
	}
	if err := e.runIn(obj, "mv", "-n", "--", UserProjectDir(cat, name), UserProjectDir(newCat, newName)); err != nil {
		return err
	}
	// le nouvel objet est créé AVANT de retirer l'ancien : un échec ne perd pas le projet (dossier remis en place)
	if err := e.CreateUserProject(newCat, newName, image); err != nil {
		_ = e.runIn(obj, "mv", "--", UserProjectDir(newCat, newName), UserProjectDir(cat, name))
		return err
	}
	return e.removeObject(obj)
}

// StartPlan : ce qu'un déclencheur doit faire d'un projet (P20).
type StartPlan struct{ Start, Session, Reread bool }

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
	m := ProjectMeta{Seen: now.UTC(), Team: []string{}}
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
	if err := e.runIn(obj, "mkdir", "-p", "--", dir+"/.claude-launcher"); err != nil {
		return err
	}
	return e.ExecD(userCmdTimeout, obj, false, bytes.NewReader(b), io.Discard, "tee", "--", dir+"/.claude-launcher/state.json")
}

// ReadStoppedState : état (state.json) d'un projet docker/podman ARRÊTÉ, lu par « cp » (archive tar sur la sortie, 4 Kio au plus, une seule entrée) ;
// jamais exécuté ni démarré. k8s : l'état est dans l'annotation cl.meta (découverte).
func (e Engine) ReadStoppedState(cat, name string) (*ProjectMeta, error) {
	if e.B.K8s() {
		return nil, errors.New("k8s : annotation cl.meta")
	}
	obj := e.ObjectName(cat, name)
	if err := e.VerifyOwner(e.B.uid, obj); err != nil {
		return nil, err
	}
	// archive tar lue EN FLUX : en-tête d'abord (régulier, taille ≤ 4 Kio), puis au plus 4 Kio ; au-delà la commande est tuée (jamais tout en mémoire)
	c := e.cmdD(userReadTimeout, "cp", obj+":"+UserProjectDir(cat, name)+"/.claude-launcher/state.json", "-")
	pipe, err := c.StdoutPipe()
	if err != nil || c.Start() != nil {
		return nil, errors.New("état absent")
	}
	defer func() { _ = c.Process.Kill(); _ = c.Wait() }()
	tr := tar.NewReader(io.LimitReader(pipe, 64<<10))
	h, err := tr.Next()
	if err != nil || h.Typeflag != tar.TypeReg || h.Size > maxUserMeta {
		return nil, errors.New("état illisible")
	}
	raw, err := io.ReadAll(io.LimitReader(tr, maxUserMeta+1))
	if err != nil || len(raw) > maxUserMeta {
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
}

// gitHardening : options de git dans un dépôt potentiellement hostile (aucun programme lancé par le .git/config du projet).
var gitHardening = []string{"-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null", "-c", "protocol.ext.allow=never"}

// CreateProjectFull : limite et unicité, objet labellisé, démarrage, puis — empty/template : « git init » (+ « remote add origin »), marqueur du template ;
// git : clone DANS le conteneur, annulable par ctx. Tout git s'exécute dans le conteneur sous l'uid du traitement (jamais celui du launcher). Un échec ou une
// annulation défait ce que cet appel a créé (dossier du projet et objet) : DiscardProject.
func (sp Space) CreateProjectFull(ctx context.Context, e Engine, cat, name string, o CreateOpts) error {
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
	unlock := lockUserCreate(e.B.uid)
	defer unlock()
	progress("préparation", 5)
	objs, lerr := e.listObjects()
	if lerr != nil && e.B.K8s() {
		return errors.New("lecture des projets impossible : réessaie dans un instant")
	}
	if p := CheckProjectLimit(len(OwnedProjects(e.B.uid, objs))); p != nil {
		return ErrProjectLimit{p.Msg}
	}
	obj := e.ObjectName(cat, name)
	for _, x := range objs {
		if x.Name == obj {
			return errors.New("un projet porte déjà ce nom")
		}
	}
	image := o.Image
	if image == "" {
		image = sp.UserDefaultImageOf()
	}
	progress("création du conteneur", 15)
	if err := e.CreateUserProject(cat, name, image); err != nil {
		return err
	}
	dir := UserProjectDir(cat, name)
	fail := func(err error) error {
		e.DiscardProject(cat, name)
		if ctx.Err() != nil {
			return context.Canceled
		}
		return err
	}
	progress("démarrage", 30)
	if err := e.startRaw(cat, name); err != nil {
		return fail(err)
	}
	if o.Source == "git" {
		progress("clonage", 50)
		args := append(append([]string{"git"}, gitHardening...), "clone", "--", o.URL, dir)
		if err := e.runInCtx(ctx, userLongTimeout, obj, args...); err != nil {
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
	progress("terminé", 95)
	return nil
}

// DiscardProject : défait un projet que l'appelant vient de créer (échec, annulation) : dossier (si le conteneur répond) puis objet. Au mieux, sans erreur.
func (e Engine) DiscardProject(cat, name string) {
	obj := e.ObjectName(cat, name)
	_ = e.runIn(obj, "rm", "-rf", "--", UserProjectDir(cat, name))
	_ = e.removeObject(obj)
}

// InitProposedMarker : marqueur « /init-project à proposer » d'un projet créé depuis le template (hors des commits : .git/info/exclude).
func InitProposedMarker(cat, name string) string {
	return UserProjectDir(cat, name) + "/.claude-launcher/init-proposed"
}

// MarkUserInitProposed : pose le marqueur sous l'uid du traitement, dans le volume du projet, et l'exclut de git.
func (e Engine) MarkUserInitProposed(cat, name string) error {
	obj, dir := e.ObjectName(cat, name), UserProjectDir(cat, name)
	if err := e.runIn(obj, "mkdir", "-p", "--", dir+"/.claude-launcher"); err != nil {
		return err
	}
	if err := e.ExecD(userCmdTimeout, obj, false, strings.NewReader(time.Now().UTC().Format(time.RFC3339)+"\n"), io.Discard, "tee", "--", InitProposedMarker(cat, name)); err != nil {
		return errors.New("marqueur /init-project impossible à écrire")
	}
	_ = e.ExecD(userCmdTimeout, obj, false, strings.NewReader("/.claude-launcher/init-proposed\n"), io.Discard, "tee", "-a", "--", dir+"/.git/info/exclude")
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

package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os/exec"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gopkg.in/yaml.v3"
)

// Opérations du compagnon de fichiers (v7.2.0, #363) : superviseur, création idempotente, recréation avec drain, réconciliation, exec gardé. Contrat : contracts/user-backends.md §4 bis.

// companionImageFrom : defaults.image du backends.yaml de l'utilisateur (image valide), sinon "" (image par défaut de la plateforme).
func companionImageFrom(b []byte) string {
	var f struct {
		Defaults struct {
			Image string `yaml:"image"`
		} `yaml:"defaults"`
	}
	if yaml.Unmarshal(b, &f) != nil {
		return ""
	}
	if im := strings.TrimSpace(f.Defaults.Image); im != "" && CheckUserImage(im) == nil {
		return im
	}
	return ""
}

// ── superviseur ────────────────────────────────────────────────────────────

// companion : superviseur UNIQUE d'un utilisateur × backend dans le processus du launcher.
type companion struct {
	life   lifeLock
	flight sync.Mutex // une création / réconciliation à la fois : les appels concurrents attendent, puis trouvent l'objet existant (« existe déjà » = succès)

	kicking   atomic.Bool // une création en tâche de fond est en cours (kickCompanion)
	mu        sync.Mutex
	state     CompanionState
	known     bool
	setAt     time.Time   // dernière pose de l'état (relecture récente : companionFresh)
	staleKey  string      // ancien site dont la suppression échoue : dernier (site|cause) audité (un même échec n'est consigné qu'une fois)
	staleFrom time.Time   // premier échec de cette série (abandon après companionStaleMax)
	lastErr   string      // dernier échec de création audité (un même échec n'est consigné qu'une fois, pas à chaque passe)
	retryStep int         // outils standard : 1 → 2 → 4 → 8 → 16 → 30 min
	nextRetry time.Time   // prochain nouvel essai des outils (zéro : aucun en attente)
	cfgKick   bool        // la configuration vient de changer (ResetCompanionRetry) : une recréation auto est tracée « config » (sinon « obsolete »)
	host      string      // pool : serveur du compagnon (adresse), appris à la dernière lecture
	recreated []time.Time // #444 : recréations automatiques « obsolete » de la série en cours (plafond companionRecreateMax)
	loopOn    bool        // #444 : plafond atteint — état d'erreur « loop » tant qu'une définition obsolète persiste
}

// Plafond (#444) : au plus companionRecreateMax recréations automatiques « obsolete » par compagnon ; au-delà, état d'erreur nommé « loop », plus aucune recréation automatique tant que la série dure
// (aucune fenêtre de temps : rien ne reprend seul ; seuls « Recréer » ou un changement de configuration remettent le décompte à zéro).
const companionRecreateMax = 3

// errCompanionLoop : le compagnon est jugé obsolète à répétition (plafond de recréations atteint).
var errCompanionLoop = errors.New("compagnon recréé en boucle : recréations automatiques suspendues (plafond de 3 atteint) — vérifie les deux définitions dans l'audit, puis « Recréer »")

// recreateAllowed : enregistre une recréation automatique « obsolete » ; faux (plafond atteint, rien n'est enregistré) : état « loop » posé, audité une seule fois par série. Une passe « config » (la configuration
// vient de changer) ne compte pas.
func (e Engine) recreateAllowed(c *companion, def string) bool {
	c.mu.Lock()
	if c.cfgKick {
		c.mu.Unlock()
		return true
	}
	if len(c.recreated) >= companionRecreateMax {
		first := !c.loopOn
		c.loopOn = true
		c.mu.Unlock()
		if first {
			companionAudit(e, "backend.companion.error", map[string]string{"kind": "loop", "msg": errCompanionLoop.Error(), "old": def, "new": e.companionDef(e.companionImage())})
		}
		return false
	}
	c.recreated = append(c.recreated, time.Now())
	c.loopOn = false
	c.mu.Unlock()
	return true
}

var companions = struct {
	sync.Mutex
	m map[string]*companion
}{m: map[string]*companion{}}

func (e Engine) supervisor() *companion {
	k := e.B.uid + "|" + e.B.Name
	companions.Lock()
	defer companions.Unlock()
	c := companions.m[k]
	if c == nil {
		c = &companion{}
		companions.m[k] = c
	}
	return c
}

// forgetCompanion : retire le superviseur (backend supprimé) — ainsi qu'au retour des tests.
func (e Engine) forgetCompanion() {
	companions.Lock()
	delete(companions.m, e.B.uid+"|"+e.B.Name)
	companions.Unlock()
}

// CompanionOps : opérations en cours (« attente de N opérations en cours »).
func (e Engine) CompanionOps() int { return e.supervisor().life.Ops() }

// companionStateAge : ancienneté de l'état en cache (grande si jamais lu).
func (e Engine) companionStateAge() time.Duration {
	c := e.supervisor()
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.known {
		return time.Hour
	}
	return time.Since(c.setAt)
}

// CompanionStatus : dernier état connu (cache de la réconciliation) — jamais une lecture du backend. Jamais lu : « absent ».
func (e Engine) CompanionStatus() CompanionState {
	c := e.supervisor()
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.known {
		return CompanionState{Kind: "absent"}
	}
	st := c.state
	if len(st.Missing) > 0 && !c.nextRetry.IsZero() {
		st.RetryAt = c.nextRetry.UTC().Format(time.RFC3339)
	}
	return st
}

func (c *companion) knownHost() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.host
}

func (c *companion) set(s CompanionState) CompanionState {
	c.mu.Lock()
	if c.known && c.state.Kind == s.Kind && c.state.ErrKind == s.ErrKind && c.state.Since != "" {
		s.Since = c.state.Since // même état qu'avant : l'ancienneté se conserve
	} else {
		s.Since = time.Now().UTC().Format(time.RFC3339)
	}
	c.state, c.known, c.setAt = s, true, time.Now()
	if s.Kind != "error" {
		c.lastErr = "" // la prochaine panne sera consignée de nouveau
	}
	c.mu.Unlock()
	return s
}

// ── lecture de l'objet ─────────────────────────────────────────────────────

var errCompanionAbsent = errors.New("compagnon absent")

// companionObj : ce que le backend dit de l'objet compagnon.
type companionObj struct {
	Name     string    // nom de l'objet trouvé (le nom courant, ou un ancien nom à remplacer)
	Others   []string  // autres objets du même utilisateur × backend (doublons, anciens noms) : supprimés à la recréation
	Restarts int       // k8s : redémarrages du conteneur
	Last     string    // k8s : raison de la dernière fin (OOMKilled, Error…)
	Waiting  string    // k8s : raison d'attente en cours (CrashLoopBackOff…)
	Finished time.Time // k8s : fin du dernier arrêt du conteneur (zéro : inconnue)
	PodErr   bool      // k8s : la lecture du pod a échoué (droit « get pods » manquant ou API muette)
	Running  bool
	Def      string
	User     string
	Backend  string
	Image    string
	RunAs    string // « uid-gid » de création (label companionUIDLabel) ; vide : compagnon antérieur au label
}

func labelsOf(s string) map[string]string {
	m := map[string]string{}
	for _, kv := range strings.Split(s, ",") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			m[k] = v
		}
	}
	return m
}

// companionInspect : lit l'objet compagnon de CE moteur (une machine). errCompanionAbsent s'il n'existe pas ; toute autre erreur : backend illisible. Liste filtrée sur le label (aucun texte d'erreur lu).
func (e Engine) companionInspect() (companionObj, error) {
	name := e.CompanionName()
	if e.B.K8s() {
		out, err := e.output(e.kcmdD(userReadTimeout, "get", "statefulsets", "-l", CompanionLabel+"=files,cl.user="+e.B.uid, "-o", "json"), maxListOut)
		if err != nil {
			return companionObj{}, errors.New("lecture du compagnon impossible")
		}
		var l struct {
			Items []struct {
				Metadata struct {
					Name        string            `json:"name"`
					Labels      map[string]string `json:"labels"`
					Annotations map[string]string `json:"annotations"`
				} `json:"metadata"`
				Spec struct {
					Replicas int `json:"replicas"`
				} `json:"spec"`
				Status struct {
					ReadyReplicas int `json:"readyReplicas"`
				} `json:"status"`
			} `json:"items"`
		}
		if json.Unmarshal(out, &l) != nil {
			return companionObj{}, errors.New("réponse illisible")
		}
		var objs []companionObj
		for _, it := range l.Items {
			if it.Metadata.Labels["cl.backend"] != e.B.Name || it.Metadata.Labels[CompanionLabel] != "files" || it.Metadata.Labels["cl.user"] != e.B.uid {
				continue
			}
			objs = append(objs, companionObj{Name: it.Metadata.Name, Running: it.Spec.Replicas > 0 && it.Status.ReadyReplicas > 0, Def: it.Metadata.Labels[companionDef],
				User: it.Metadata.Labels["cl.user"], Backend: it.Metadata.Labels["cl.backend"], Image: it.Metadata.Annotations["cl.image"], RunAs: it.Metadata.Labels[companionUIDLabel]})
		}
		if obj, ok := e.pickCompanion(objs, name); ok {
			e.companionPodHealth(&obj, obj.Name)
			return obj, nil
		}
		return companionObj{}, errCompanionAbsent
	}
	out, err := e.output(e.cmdD(userReadTimeout, "ps", "-a", "--filter", "label="+CompanionLabel+"=files", "--filter", "label=cl.user="+e.B.uid,
		"--format", "{{.Names}}|{{.State}}|{{.Image}}|{{.Labels}}"), maxListOut)
	if err != nil {
		return companionObj{}, errors.New("lecture du compagnon impossible")
	}
	var objs []companionObj
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.SplitN(line, "|", 4)
		if len(f) != 4 {
			continue
		}
		l := labelsOf(f[3])
		if l["cl.backend"] != e.B.Name || l[CompanionLabel] != "files" || l["cl.user"] != e.B.uid { // le filtre du moteur n'est pas une preuve : seul un objet portant l'étiquette du compagnon peut être pris pour lui (et donc recréé/supprimé)
			continue
		}
		objs = append(objs, companionObj{Name: f[0], Running: f[1] == "running", Def: l[companionDef], User: l["cl.user"], Backend: l["cl.backend"], Image: l["cl.image"], RunAs: l[companionUIDLabel]})
	}
	if obj, ok := e.pickCompanion(objs, name); ok {
		return obj, nil
	}
	return companionObj{}, errCompanionAbsent
}

// pickCompanion : l'objet de ce backend — celui qui porte le nom courant, sinon le premier ; les autres (anciens noms, doublons) sont rendus dans Others pour être supprimés.
func (e Engine) pickCompanion(objs []companionObj, current string) (companionObj, bool) {
	if len(objs) == 0 {
		return companionObj{}, false
	}
	i := 0
	for k, o := range objs {
		if o.Name == current {
			i = k
		}
	}
	obj := objs[i]
	for k, o := range objs {
		if k != i {
			obj.Others = append(obj.Others, o.Name)
		}
	}
	return obj, true
}

// renamed : l'objet porte un ancien nom ou existe en double : à remplacer.
func (o companionObj) renamed(current string) bool { return o.Name != current || len(o.Others) > 0 }

// names : tous les noms d'objets à supprimer pour ce compagnon.
func (o companionObj) names() []string { return append([]string{o.Name}, o.Others...) }

// ── pool : machine du compagnon ────────────────────────────────────────────

// companionEngine : moteur de la machine du compagnon. Hors pool : le moteur lui-même. Pool : la machine où l'objet existe ; sinon (found faux) la première machine joignable hors drain.
// down : machines qui n'ont pas répondu ; erreur seulement si aucune machine utilisable.
func (e Engine) companionEngine() (eng Engine, found bool, down map[string]error, err error) {
	if !e.B.IsPool() {
		return e, true, nil, nil
	}
	down = map[string]error{}
	var firstUp *Engine
	hosts := e.B.Hosts
	if k := e.supervisor().knownHost(); k != "" { // machine connue du compagnon d'abord : un seul inspect en régime normal
		for i, h := range hosts {
			if h == k {
				hosts = append([]string{h}, append(append([]string{}, hosts[:i]...), hosts[i+1:]...)...)
				break
			}
		}
	}
	for _, h := range hosts {
		he := Engine{e.B.At(h)}
		rel, serr := he.B.poolSlot()
		if serr != nil {
			down[e.B.machine(h)] = serr
			continue
		}
		_, ierr := he.companionInspect()
		rel()
		switch {
		case ierr == nil:
			return he, true, down, nil
		case errors.Is(ierr, errCompanionAbsent):
			if firstUp == nil && !e.B.Drain[h] {
				c := he
				firstUp = &c
			}
		default:
			down[e.B.machine(h)] = ierr
		}
	}
	if firstUp != nil {
		return *firstUp, false, down, nil
	}
	if len(down) == len(e.B.Hosts) {
		return e, false, down, errors.New("aucune machine du pool ne répond (" + DownText(down) + ")")
	}
	return e, false, down, errors.New("aucune machine du pool disponible (en drain)")
}

// ── état ───────────────────────────────────────────────────────────────────

// readMarks : marqueurs du compagnon en marche (ready, phase, tools-missing, prereq-missing), lus par UN exec sous l'uid du backend.
func (e Engine) readMarks(ctx context.Context) (ready bool, phase, tools, prereq string, err error) {
	uid, gid, uerr := e.companionRunAs()
	if uerr != nil {
		return false, "", "", "", uerr
	}
	src := `K="${CL_MARK:-` + companionMarkDir + `}"; [ -f "$K/ready" ] && echo ready; for f in phase tools-missing prereq-missing; do [ -f "$K/$f" ] && printf '%s=%s\n' "$f" "$(head -c 200 "$K/$f")"; done; true`
	b, rerr := readBounded(e.newCmdCtx(ctx, userReadTimeout, e.companionExecArgv(uid, gid, false, "sh", "-c", src)), 1024)
	if rerr != nil {
		return false, "", "", "", errors.New("lecture des marqueurs du compagnon impossible")
	}
	for _, l := range strings.Split(string(b), "\n") {
		switch {
		case l == "ready":
			ready = true
		case strings.HasPrefix(l, "phase="):
			phase = strings.TrimSpace(strings.TrimPrefix(l, "phase="))
		case strings.HasPrefix(l, "tools-missing="):
			tools = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(l, "tools-missing="), "tools-missing:"))
		case strings.HasPrefix(l, "prereq-missing="):
			prereq = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(l, "prereq-missing="), "prereq-missing:"))
		}
	}
	return ready, phase, tools, prereq, nil
}

// companionStateFrom : état d'après l'objet et ses marqueurs.
func (e Engine) companionStateFrom(ctx context.Context, obj companionObj, image string) CompanionState {
	st := CompanionState{Image: obj.Image}
	if st.Image == "" {
		st.Image = image
	}
	if msg := obj.crashLoop(); msg != "" { // jamais « démarrage… » sans fin : l'état d'erreur nomme la cause ; le nouvel essai est la prochaine passe de réconciliation
		st.Kind, st.ErrKind, st.Msg = "error", "crashloop", msg
		return st // pas de « nouvel essai » : aucune action automatique, seul « Recréer » agit ; l'état est relu à chaque passe
	}
	if !obj.Running {
		st.Kind = "starting"
		return st.withPodErr(obj)
	}
	ready, phase, tools, prereq, err := e.readMarks(ctx)
	switch {
	case err != nil:
		st.Kind = "starting"
	case prereq != "":
		st.Kind, st.ErrKind, st.Msg = "error", "tools", "outils manquants : "+prereq
	case !ready:
		st.Kind = "starting"
		if phase == "tools" {
			st.Phase = "tools"
		}
	default:
		st.Kind = "running"
		for _, m := range strings.Fields(tools) {
			st.Missing = append(st.Missing, m)
			if m == "git" {
				st.GitMissing = true
			}
		}
		if len(st.Missing) > 0 {
			st.Msg = "outils standard non installés : " + strings.Join(st.Missing, ", ")
			if st.GitMissing {
				st.Kind, st.ErrKind = "error", "tools" // réglages possibles (Usable), suppression refusée (DeleteOK)
			}
		}
	}
	return st.withPodErr(obj)
}

// RefreshCompanionState : état lu maintenant (objet puis marqueurs), mis en cache. Ne crée ni ne modifie rien.
func (e Engine) RefreshCompanionState(ctx context.Context) CompanionState {
	c := e.supervisor()
	if e.B.Paused {
		return c.set(CompanionState{Kind: "paused"})
	}
	if poolRefused(e) {
		return c.set(CompanionState{Kind: "error", ErrKind: "shared", Msg: "volume non partagé entre les machines du pool"})
	}
	im := e.companionImage()
	eng, found, down, err := e.companionEngine()
	if err != nil {
		st := CompanionState{Kind: "error", ErrKind: "unreachable", Msg: "backend injoignable"}
		if len(down) > 0 && len(down) < len(e.B.Hosts) {
			st.Msg = DownText(down) + " injoignable(s)"
		}
		return c.set(st)
	}
	if !found {
		return c.set(CompanionState{Kind: "absent", Image: im})
	}
	c.mu.Lock()
	c.host = eng.B.Host
	c.mu.Unlock()
	obj, ierr := eng.companionInspect()
	switch {
	case errors.Is(ierr, errCompanionAbsent):
		return c.set(CompanionState{Kind: "absent", Image: im})
	case ierr != nil:
		return c.set(CompanionState{Kind: "error", ErrKind: "unreachable", Msg: "backend injoignable"})
	// redondant avec companionInspect (filtre cl.user/cl.backend/cl.companion côté launcher) : défense en profondeur avant destruction
	case obj.User != e.B.uid || (obj.Backend != "" && obj.Backend != e.B.Name):
		return c.set(CompanionState{Kind: "error", ErrKind: "storage", Msg: "un autre backend de ton compte utilise déjà le compagnon de ce moteur"})
	}
	if n, ok := companionDefSchema(obj.Def); ok && n > CompanionSchema {
		return c.set(CompanionState{Kind: "error", ErrKind: "newer", Msg: ErrCompanionNewer.Error(), Image: obj.Image})
	}
	st := eng.companionStateFrom(ctx, obj, im)
	if e.B.IsPool() {
		st.Machine = e.B.machine(eng.B.Host)
	}
	c.mu.Lock()
	loop := c.loopOn
	c.mu.Unlock()
	if loop && st.Kind == "running" { // #444 : plafond de recréations atteint — état d'erreur nommé, le compagnon en marche reste utilisable
		st.Kind, st.ErrKind, st.Msg = "error", "loop", errCompanionLoop.Error()
	}
	return c.set(st)
}

// ── création, démarrage, arrêt, suppression ────────────────────────────────

// createCompanion : crée le compagnon sur CE moteur. « Existe déjà » = succès (création idempotente, plusieurs launchers sur la même racine). docker/podman : sous-chemin de volume, sinon repli
// « moteur ancien » (volume entier, .claude visible) — décidé sur le code de sortie de la création, jamais sur un texte libre.
func (e Engine) createCompanion(ctx context.Context, image string) error {
	if e.B.K8s() {
		raw, err := e.companionK8sManifest(image)
		if err != nil {
			return err
		}
		c := e.newCmdCtx(ctx, userCmdTimeout, e.kubectl("create", "-f", "-"))
		c.Stdin = bytes.NewReader(raw)
		out, err := combinedOut(c)
		if err != nil {
			if nameTakenOutput(string(out)) {
				return nil
			}
			if pe := ExplainApplyError(string(out)); pe != nil {
				return pe
			}
			return errors.New("création du compagnon impossible : " + ScrubMessage(firstLine(string(out), err)))
		}
		return nil
	}
	if !volumeNameRE.MatchString(e.B.Volume) {
		return errors.New("backend docker d'utilisateur : volume obligatoire")
	}
	if !userCtrRE.MatchString(e.CompanionName()) {
		return errors.New("nom de compagnon invalide")
	}
	// sous-chemin obligatoire (P5) : docker < 26 / podman < 5 → refus nommé, jamais de montage du volume entier
	if sub, known, version := e.engineSubpathOK(); known && !sub {
		return &companionEngineError{engine: e.B.engine(), backend: e.B.Name, version: safeName(version)}
	}
	argv, aerr := e.companionRunArgv(image)
	if aerr != nil {
		return aerr
	}
	if derr := e.ensureIdentityDirs(ctx, image, "", ""); derr != nil { // les sous-chemins de volume exigent que <identité>/PROJETS existe
		return derr
	}
	out, err := combinedOut(e.newCmdCtx(ctx, 5*time.Minute, e.cli(argv...))) // 5 min : tirage de l'image
	if err == nil || nameTakenOutput(string(out)) {
		return nil
	}
	return errors.New("création du compagnon impossible : " + ScrubMessage(firstLine(string(out), err)))
}

// companionEngineError : le moteur ne gère pas les sous-chemins de volume (état error{kind: engine}).
type companionEngineError struct{ engine, backend, version string }

func (e *companionEngineError) Error() string {
	min := "docker ≥ 26"
	if e.engine == "podman" {
		min = "podman ≥ 5"
	}
	return "moteur trop ancien : docker ≥ 26 / podman ≥ 5 requis (sous-chemin de volume) — mets à jour le moteur du backend « " + e.backend + " » (" + min + ")"
}

// companionErrKind : cause nommée d'un échec de création : « engine » (sous-chemin refusé), sinon « image ».
func companionErrKind(err error) string {
	var ce *companionEngineError
	if errors.As(err, &ce) {
		return "engine"
	}
	return "image"
}

func (e Engine) startCompanion(ctx context.Context, name string) error {
	var c *exec.Cmd
	if e.B.K8s() {
		c = e.newCmdCtx(ctx, userCmdTimeout, e.kubectl("scale", "statefulset", name, "--replicas=1"))
	} else {
		c = e.newCmdCtx(ctx, userCmdTimeout, e.cli("start", name))
	}
	if _, err := combinedOut(c); err != nil {
		return errors.New("démarrage du compagnon impossible")
	}
	return nil
}

func (e Engine) stopCompanionObj(ctx context.Context, name string) error {
	var c *exec.Cmd
	if e.B.K8s() {
		c = e.newCmdCtx(ctx, userCmdTimeout, e.kubectl("scale", "statefulset", name, "--replicas=0"))
	} else {
		c = e.newCmdCtx(ctx, userCmdTimeout, e.cli("stop", name))
	}
	if _, err := combinedOut(c); err != nil {
		return errors.New("arrêt du compagnon impossible")
	}
	return nil
}

// removeCompanionObj : supprime l'objet (jamais le volume ni le PVC).
func (e Engine) removeCompanionObj(ctx context.Context, name string) error {
	var c *exec.Cmd
	if e.B.K8s() {
		c = e.newCmdCtx(ctx, userCmdTimeout, e.kubectl("delete", "statefulset", name, "--ignore-not-found"))
	} else {
		c = e.newCmdCtx(ctx, userCmdTimeout, e.cli("rm", "-f", name))
	}
	if _, err := combinedOut(c); err != nil {
		return errors.New("suppression du compagnon impossible")
	}
	return nil
}

// ── cycle de vie public ────────────────────────────────────────────────────

// companionObsolete : la définition lue n'est plus celle voulue (image, schéma, uid/gid, sous-chemin, backend, script ou ressources).
func (e Engine) companionObsolete(def, image string) bool {
	return def != e.companionDef(image)
}

// EnsureCompanion : le compagnon existe, tourne et est à jour. Idempotent et singleflight (« existe déjà » = succès). Absent : créé ; arrêté : démarré ; définition obsolète : drain puis
// recréation (au-delà de 2 min : reportée, errCompanionDrain) ; d'un schéma plus récent : ErrCompanionNewer, jamais recréé ; pool au volume non partagé : jamais créé.
func (e Engine) EnsureCompanion(ctx context.Context) error {
	if !e.B.owned() || e.B.uid == "" {
		return errors.New("backend d'utilisateur attendu")
	}
	c := e.supervisor()
	c.flight.Lock()
	defer c.flight.Unlock()
	return e.ensureLocked(ctx, c)
}

func (e Engine) ensureLocked(ctx context.Context, c *companion) error {
	if poolRefused(e) && e.refusedStill(ctx, c) { // un refus est revu à chaque passe (levé au premier constat conforme)
		return ErrCompanionRefused
	}
	im := e.companionImage()
	eng, found, _, err := e.companionEngine()
	if err != nil {
		c.set(CompanionState{Kind: "error", ErrKind: "unreachable", Msg: "backend injoignable"})
		return err
	}
	if !found {
		if e.refusedStill(ctx, c) { // jamais de création sans volume partagé vérifié
			return ErrCompanionRefused
		}
		if cerr := eng.createCompanion(ctx, im); cerr != nil {
			e.companionCreateFailed(c, cerr, im)
			return cerr
		}
		e.RefreshCompanionState(ctx)
		return nil
	}
	obj, ierr := eng.companionInspect()
	switch {
	case errors.Is(ierr, errCompanionAbsent):
		if e.refusedStill(ctx, c) {
			return ErrCompanionRefused
		}
		if cerr := eng.createCompanion(ctx, im); cerr != nil {
			e.companionCreateFailed(c, cerr, im)
			return cerr
		}
	case ierr != nil:
		c.set(CompanionState{Kind: "error", ErrKind: "unreachable", Msg: "backend injoignable"})
		return ierr
	// redondant avec companionInspect (filtre cl.user/cl.backend/cl.companion côté launcher) : défense en profondeur avant destruction
	case obj.User != e.B.uid || (obj.Backend != "" && obj.Backend != e.B.Name):
		c.set(CompanionState{Kind: "error", ErrKind: "storage", Msg: "un autre backend de ton compte utilise déjà le compagnon de ce moteur"})
		return errors.New("compagnon d'un autre backend")
	default:
		if n, ok := companionDefSchema(obj.Def); ok && n > CompanionSchema {
			c.set(CompanionState{Kind: "error", ErrKind: "newer", Msg: ErrCompanionNewer.Error(), Image: obj.Image})
			return ErrCompanionNewer
		}
		if e.companionObsolete(obj.Def, im) || obj.renamed(e.CompanionName()) { // définition obsolète, ancien nom (cl-<h8>-files) ou doublon : remplacé, jamais deux compagnons pour un utilisateur × backend
			if !e.recreateAllowed(c, obj.Def) { // #444 : jamais de boucle de recréation
				e.RefreshCompanionState(ctx)
				return errCompanionLoop
			}
			if rerr := e.recreateLocked(ctx, c, true); rerr != nil {
				return rerr
			}
			break
		}
		c.mu.Lock()
		c.loopOn = false // définition à jour : plus de série en cours
		c.mu.Unlock()
		if !obj.Running {
			if serr := eng.startCompanion(ctx, obj.Name); serr != nil {
				return serr
			}
		}
	}
	e.RefreshCompanionState(ctx)
	return nil
}

// RecreateCompanion : supprime puis recrée le compagnon, sans toucher au stockage. Drain borné (2 min) dans les deux cas ; au-delà : ErrCompanionDrain (auto : reporté à la réconciliation suivante ; « Recréer » : « attente de N opérations en cours »)
// de ctx (« attente de N opérations en cours » : CompanionOps).
func (e Engine) RecreateCompanion(ctx context.Context, auto bool) error {
	if !e.B.owned() || e.B.uid == "" {
		return errors.New("backend d'utilisateur attendu")
	}
	c := e.supervisor()
	c.flight.Lock() // ordre unique des verrous : flight, puis cycle de vie (jamais l'inverse)
	defer c.flight.Unlock()
	if poolRefused(e) {
		return ErrCompanionRefused
	}
	return e.recreateLocked(ctx, c, auto)
}

func (e Engine) recreateLocked(ctx context.Context, c *companion, auto bool) error {
	if err := c.life.Lock(ctx, companionDrainMax); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return errCompanionDrain
		}
		return err
	}
	defer c.life.Unlock()
	cause := ""
	if auto {
		c.mu.Lock()
		cause = "obsolete"
		if c.cfgKick {
			cause = "config"
		}
		c.mu.Unlock()
	}
	return e.recreateBody(ctx, c, cause)
}

// recreateBody : suppression puis création, verrou de cycle de vie exclusif tenu par l'appelant.
func (e Engine) recreateBody(ctx context.Context, c *companion, cause string) error {
	im := e.companionImage()
	eng, found, _, err := e.companionEngine()
	if err != nil {
		return err
	}
	oldDef := ""
	if found {
		var names []string // jamais de repli « par nom » : un inspect en échec est une erreur nommée (rien n'est supprimé), seul « absent » (réponse définitive) n'a rien à retirer
		obj, ierr := eng.companionInspect()
		if ierr != nil && !errors.Is(ierr, errCompanionAbsent) {
			return ierr
		}
		if ierr == nil {
			oldDef = obj.Def
			if n, ok := companionDefSchema(obj.Def); ok && n > CompanionSchema {
				c.set(CompanionState{Kind: "error", ErrKind: "newer", Msg: ErrCompanionNewer.Error()})
				return ErrCompanionNewer
			}
			// redondant avec companionInspect (filtre cl.user/cl.backend/cl.companion côté launcher) : défense en profondeur avant destruction
			if obj.User != e.B.uid {
				return errors.New("compagnon d'un autre utilisateur")
			}
			names = obj.names()
		}
		for _, n := range names {
			if rerr := eng.removeCompanionObj(ctx, n); rerr != nil {
				return rerr
			}
		}
	}
	c.mu.Lock()
	c.retryStep, c.nextRetry = 0, time.Time{}
	if cause == "" { // « Recréer » manuel : le décompte repart de zéro (#444)
		c.recreated, c.loopOn = nil, false
	}
	c.mu.Unlock()
	if cerr := eng.createCompanion(ctx, im); cerr != nil {
		e.companionCreateFailed(c, cerr, im)
		return cerr
	}
	var f map[string]string
	if cause != "" {
		f = map[string]string{"cause": cause}
		if cause == "obsolete" { // #444 : de quoi comprendre une recréation répétée — définition relue, définition calculée, uid:gid et d'où il vient
			uid, gid := e.B.runAs()
			f["old"], f["new"] = oldDef, e.companionDef(im)
			f["run_as"], f["src"] = fmt.Sprintf("%d:%d", uid, gid), e.B.RunAsSource()
		}
	}
	companionAudit(e, "backend.companion.recreate", f)
	e.RefreshCompanionState(ctx)
	return nil
}

// companionCreateFailed : état « error » et, une seule fois par cause, évènement d'audit backend.companion.error (kind, msg nettoyé) — un échec de création en passe n'était visible que dans la
// fiche du backend (v8.2.0, #405). Une création réussie ou une modification du backend (ResetCompanionRetry) ré-arme la consignation.
func (e Engine) companionCreateFailed(c *companion, cerr error, im string) {
	kind := companionErrKind(cerr)
	c.set(CompanionState{Kind: "error", ErrKind: kind, Msg: cerr.Error(), Image: im})
	msg := ScrubMessage(cerr.Error())
	c.mu.Lock()
	same := c.lastErr == kind // clé = la cause seule : un message variable (identifiant, durée) ne contourne pas le plafond
	c.lastErr = kind
	c.mu.Unlock()
	if !same {
		companionAudit(e, "backend.companion.error", map[string]string{"kind": kind, "msg": msg})
	}
}

// ResetCompanionRetry : la configuration du backend vient de changer (v8.2.0, #405) — l'attente croissante des outils standard repart de zéro (nouvel essai immédiat) et une recréation
// automatique de la passe est tracée « config ». Aucune commande vers le backend.
func (e Engine) ResetCompanionRetry() {
	c := e.supervisor()
	c.mu.Lock()
	c.retryStep, c.nextRetry = 0, time.Time{}
	c.cfgKick = true
	c.recreated, c.loopOn = nil, false // une modification de configuration relance le décompte (#444)
	c.lastErr, c.staleKey, c.staleFrom = "", "", time.Time{}
	c.mu.Unlock()
}

// EndCompanionKick : fin d'une passe déclenchée par une modification (l'étiquette « config » ne vaut que pour cette passe).
func (e Engine) EndCompanionKick() {
	c := e.supervisor()
	c.mu.Lock()
	c.cfgKick = false
	c.mu.Unlock()
}

// RemoveSupersededCompanion : le site du backend a changé (v8.2.0, #405) — supprime le compagnon de l'ANCIEN site (e = ancienne configuration), après drain, en meilleur effort. Jamais le
// stockage, jamais un objet hors filtre (utilisateur et backend vérifiés). Le superviseur (état, verrous) est conservé : il sert au compagnon du nouveau site. Échec : l'appelant le journalise.
func (e Engine) RemoveSupersededCompanion(ctx context.Context) error {
	c := e.supervisor()
	site := e.companionSiteLabel()
	err := e.removeSuperseded(ctx)
	f := map[string]string{"cause": "site", "old": site}
	if err == nil {
		c.mu.Lock()
		c.staleKey, c.staleFrom = "", time.Time{}
		c.mu.Unlock()
		companionAudit(e, "backend.companion.recreate", f)
		return nil
	}
	// échec : consigné une seule fois par (ancien site, cause) ; ensuite au journal en Debug ; abandon (dernière entrée) au bout de companionStaleMax
	why := "failed"
	if errors.Is(err, errCompanionDrain) {
		why = "drain"
	}
	key := site + "|" + why
	c.mu.Lock()
	first := c.staleKey != key
	if first {
		c.staleKey, c.staleFrom = key, time.Now()
	}
	abandon := !first && time.Since(c.staleFrom) > companionStaleMax
	c.mu.Unlock()
	switch {
	case abandon:
		f["result"] = "abandoned"
		companionAudit(e, "backend.companion.recreate", f)
		slog.Warn("compagnon : ancien site abandonné, à supprimer à la main", "backend", e.B.Name, "site", site)
		c.mu.Lock()
		c.staleKey, c.staleFrom = "", time.Time{}
		c.mu.Unlock()
		return ErrCompanionAbandoned
	case first:
		f["result"] = "failed"
		f["why"] = why
		companionAudit(e, "backend.companion.recreate", f)
		slog.Warn("compagnon : suppression sur l'ancien site impossible, nouvel essai à la passe suivante", "backend", e.B.Name, "site", site, "err", ScrubMessage(err.Error()))
	default:
		slog.Debug("compagnon : suppression sur l'ancien site toujours impossible", "backend", e.B.Name, "site", site)
	}
	return err
}

// companionStaleMax : durée après laquelle on cesse de retenter la suppression d'un ancien site injoignable (variable : les tests la raccourcissent).
var companionStaleMax = 24 * time.Hour

// ErrCompanionAbandoned : la suppression de l'ancien site est abandonnée (dernière entrée d'audit posée) ; l'appelant n'a plus rien à retenter.
var ErrCompanionAbandoned = errors.New("ancien compagnon abandonné : à supprimer à la main")

func (e Engine) removeSuperseded(ctx context.Context) error {
	if !e.B.owned() || e.B.uid == "" {
		return errors.New("backend d'utilisateur attendu")
	}
	c := e.supervisor()
	c.flight.Lock()
	defer c.flight.Unlock()
	if err := c.life.Lock(ctx, companionDrainMax); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return errCompanionDrain
		}
		return err
	}
	defer c.life.Unlock()
	eng, found, _, err := e.companionEngine()
	if err != nil || !found {
		return err
	}
	obj, ierr := eng.companionInspect()
	if ierr != nil {
		if errors.Is(ierr, errCompanionAbsent) {
			return nil
		}
		return ierr
	}
	if obj.User != e.B.uid || (obj.Backend != "" && obj.Backend != e.B.Name) {
		return nil
	}
	for _, n := range obj.names() {
		if rerr := eng.removeCompanionObj(ctx, n); rerr != nil {
			return rerr
		}
	}
	c.mu.Lock()
	c.known, c.host = false, ""
	c.mu.Unlock()
	return nil
}

// RemoveCompanion : supprime le compagnon après drain (backend supprimé). Jamais le stockage.
func (e Engine) RemoveCompanion(ctx context.Context) error {
	c := e.supervisor()
	c.flight.Lock()
	defer c.flight.Unlock()
	if err := c.life.Lock(ctx, companionDrainMax); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return errCompanionDrain
		}
		return err
	}
	defer c.life.Unlock()
	eng, found, _, err := e.companionEngine()
	if err != nil {
		return err
	}
	if found {
		if obj, ierr := eng.companionInspect(); ierr == nil && obj.User == e.B.uid {
			for _, n := range obj.names() {
				if rerr := eng.removeCompanionObj(ctx, n); rerr != nil {
					return rerr
				}
			}
		}
	}
	e.forgetCompanion()
	return nil
}

// ReconcileCompanion : une passe de réconciliation d'un backend (au démarrage du launcher, puis chaque minute). deleted : backend supprimé → compagnon supprimé après drain ; paused : arrêté ;
// refusé (pool au volume non partagé) : jamais créé ; sinon (avec ou sans projet, depuis 8.2.0) créé, démarré ou recréé s'il est obsolète, et nouvel essai des outils standard échelonné.
func (e Engine) ReconcileCompanion(ctx context.Context, hasProjects, paused, deleted bool) error {
	if !e.B.owned() || e.B.uid == "" {
		return errors.New("backend d'utilisateur attendu")
	}
	c := e.supervisor()
	switch {
	case deleted:
		return e.RemoveCompanion(ctx)
	case paused:
		c.flight.Lock()
		defer c.flight.Unlock()
		if eng, found, _, err := e.companionEngine(); err == nil && found {
			if obj, ierr := eng.companionInspect(); ierr == nil && obj.User == e.B.uid && obj.Running {
				if serr := c.life.Lock(ctx, companionDrainMax); serr != nil {
					return errCompanionDrain
				}
				var err error
				for _, n := range obj.names() {
					if err = eng.stopCompanionObj(ctx, n); err != nil {
						break
					}
				}
				c.life.Unlock()
				if err != nil {
					return err
				}
			}
		}
		c.set(CompanionState{Kind: "paused"})
		return nil
	}
	// v8.2.0 (#405, P1) : chaque backend déclaré (hors pause, hors pool refusé) a son compagnon, avec ou sans projet — hasProjects ne sert plus qu'à l'appelant.
	if err := e.EnsureCompanion(ctx); err != nil {
		return err
	}
	e.retryCompanionTools(ctx)
	return nil
}

// retryCompanionTools : outils standard manquants (échec d'installation) : nouvel essai échelonné (1, 2, 4, 8, 16 puis 30 min) par exec ROOT de UserToolsEssential dans le compagnon en marche,
// sans redémarrage. Plus rien de manquant : l'échéancier est remis à zéro.
func (e Engine) retryCompanionTools(ctx context.Context) {
	c := e.supervisor()
	st := e.RefreshCompanionState(ctx)
	if len(st.Missing) == 0 {
		c.mu.Lock()
		c.retryStep, c.nextRetry = 0, time.Time{}
		c.mu.Unlock()
		return
	}
	now := time.Now()
	c.mu.Lock()
	due := c.nextRetry.IsZero() || !now.Before(c.nextRetry)
	first := c.nextRetry.IsZero()
	if first {
		c.nextRetry = now.Add(time.Minute) // le démarrage vient d'essayer : premier nouvel essai dans 1 min
		due = false
	}
	c.mu.Unlock()
	if !due {
		return
	}
	eng, found, _, err := e.companionEngine()
	if err != nil || !found {
		return
	}
	if c.life.RLock(ctx, companionWaitMax) != nil {
		return
	}
	uid, gid, uerr := e.companionRunAs()
	if uerr != nil {
		c.life.RUnlock()
		return
	}
	cmd := eng.newCmdCtx(ctx, 3*time.Minute, eng.companionExecArgv(uid, gid, true, "env", "CL_UID="+strconv.FormatInt(uid, 10), "CL_GID="+strconv.FormatInt(gid, 10), "sh", "-c", companionToolsRetry))
	_, _ = combinedOut(cmd)
	c.life.RUnlock()
	c.mu.Lock()
	step := time.Minute << c.retryStep
	if step > 30*time.Minute {
		step = 30 * time.Minute
	} else {
		c.retryStep++
	}
	c.nextRetry = time.Now().Add(step)
	c.mu.Unlock()
	e.RefreshCompanionState(ctx)
}

// ── exec gardé ─────────────────────────────────────────────────────────────

// companionPath : « /space/PROJETS/<cat>/<proj> », construit par le launcher (jamais un chemin de l'appelant) ; noms validés.
func companionPath(cat, proj string) (string, error) {
	if ValidUserProjectName(cat) != "" || ValidUserProjectName(proj) != "" {
		return "", errors.New("nom de projet invalide")
	}
	p := companionMount + "/" + cat + "/" + proj
	return p, guardCompanionPath(p)
}

// guardCompanionPath : le chemin (réel ou construit) est exactement /space/PROJETS/<cat>/<proj> (profondeur 2) — refuse /space/.claude et dessous, tout chemin hors de /space/PROJETS/
// (le volume entier n'est jamais monté). Appelé avant toute commande.
func guardCompanionPath(real string) error {
	rest, ok := strings.CutPrefix(real, companionMount+"/")
	if !ok {
		return errors.New("chemin refusé : hors de /space/PROJETS")
	}
	p := strings.Split(rest, "/")
	if len(p) != 2 {
		return errors.New("chemin refusé : /space/PROJETS/<catégorie>/<projet> attendu")
	}
	for _, s := range p {
		if s == "" || s == "." || s == ".." || !userSegRE.MatchString(s) {
			return errors.New("chemin refusé : segment invalide")
		}
	}
	return nil
}

// companionGuardSrc : gardes du dossier du projet avant toute opération (sortie 11 : absent, 12 : lien dans le chemin, 13 : propriétaire différent de l'uid du projet). $1 : chemin.
const companionGuardSrc = `p="$1"
[ -d "$p" ] || exit 11
[ ! -L "$p" ] || exit 12
[ "$(realpath -- "$p")" = "$p" ] || exit 12
[ "$(stat -c %%u -- "$p")" = "%d" ] || exit 13
`

// CompanionExec : exécute script (« sh -c ») dans le compagnon, sous l'uid:gid du projet, avec le dossier du projet pour $1 — après les gardes : le dossier doit exister (jamais créé ici), appartenir à
// l'uid, ne contenir aucun lien dans son chemin. stdin : contenu éventuel. Sous le verrou PARTAGÉ du cycle de vie (attente bornée pendant une recréation), compté dans AcquireExec.
func (e Engine) CompanionExec(ctx context.Context, uid, gid int, cat, proj string, stdin io.Reader, script string) ([]byte, error) {
	return e.companionExecArgs(ctx, uid, gid, cat, proj, stdin, script)
}

// companionExecArgs : CompanionExec avec des arguments positionnels supplémentaires ($2, $3…).
func (e Engine) companionExecArgs(ctx context.Context, uid, gid int, cat, proj string, stdin io.Reader, script string, args ...string) ([]byte, error) {
	return e.companionRun(ctx, 2*time.Minute, true, uid, gid, cat, proj, stdin, script, args...)
}

// errCompanionNoProject : le dossier du projet n'existe pas (jamais créé par le compagnon).
var errCompanionNoProject = errors.New("dossier du projet absent : rien n'est créé par le compagnon")

// companionRun : exécution dans le compagnon sous l'uid du projet. guard : gardes du dossier (companionGuardSrc) avant script ; faux (lectures de la suppression : le dossier peut être absent) : argv direct,
// script = programme et args = ses arguments, sans shell — réservé à des commandes de LECTURE fixes (la suppression, elle, passe toujours par guard).
func (e Engine) companionRun(ctx context.Context, timeout time.Duration, guard bool, uid, gid int, cat, proj string, stdin io.Reader, script string, args ...string) ([]byte, error) {
	var path string
	if guard || cat != "" || proj != "" { // sans projet (listage de l'arbre PROJETS) : ni chemin ni gardes de dossier
		var err error
		if path, err = companionPath(cat, proj); err != nil {
			return nil, err
		}
	}
	if !validID(int64(uid)) || !validID(int64(gid)) {
		return nil, errors.New("identité du traitement invalide (jamais root)")
	}
	if st := e.CompanionStatus(); st.Kind == "error" && !st.Usable() || st.Kind == "paused" {
		return nil, errors.New(st.Refusal())
	}
	if g := e.B.gate; g != nil {
		rel, gerr := g.AcquireExec(e.B.uid)
		if gerr != nil {
			return nil, gerr
		}
		defer rel()
	}
	c := e.supervisor()
	if lerr := c.life.RLock(ctx, companionWaitMax); lerr != nil {
		return nil, lerr
	}
	defer c.life.RUnlock()
	eng, found, _, eerr := e.companionEngine()
	if eerr != nil || !found {
		return nil, errors.New("compagnon injoignable ou absent")
	}
	argv := append([]string{script}, args...)
	if guard {
		argv = append([]string{"sh", "-c", fmt.Sprintf(companionGuardSrc, uid) + script, "sh", path}, args...)
	}
	cmd := eng.newCmdCtx(ctx, timeout, eng.companionExecArgv(int64(uid), int64(gid), false, argv...))
	if stdin != nil {
		cmd.Stdin = stdin
	}
	out, rerr := readBounded(cmd, maxListOut)
	var ee *exec.ExitError
	if errors.As(rerr, &ee) {
		switch ee.ExitCode() {
		case 11:
			return out, errCompanionNoProject
		case 12:
			return out, errors.New("refusé : un lien symbolique se trouve dans le chemin du projet")
		case 13:
			return out, errors.New("refusé : le dossier n'appartient pas à l'utilisateur du backend (fichiers de ce projet encore à l'ancien utilisateur) : ouvre le projet une fois pour terminer le changement d'utilisateur")
		}
	}
	if guard && rerr != nil && errors.As(rerr, &ee) && !errors.Is(rerr, context.DeadlineExceeded) && ctx.Err() == nil { // guard faux (lectures de la suppression) : traduit par CompanionDeleteFS (run, Lstat), qui garde les codes 3 et 4 propres à ses scripts
		return out, e.translateExecErr(ctx, rerr, 2, 4, 5, 6, 14, 15, 16, 17, 20) // codes propres aux scripts : traduits par leurs appelants
	}
	return out, rerr
}

// companionExecFailure : cause NOMMÉE d'un échec d'exec dans le compagnon — jamais « exit status N » seul. Compagnon devenu indisponible (arrêté, à 0 réplique, pause…) : refus nommant le compagnon (état relu) ;
// sinon code de sortie traduit (le script ne sort avec 1 que sur une commande refusée : permission, dossier non vide…). Les codes propres aux scripts (2, 4, 5, 6, 11–15, 20…) sont traduits par leurs appelants.
func (e Engine) companionExecFailure(ctx context.Context, ee *exec.ExitError, raw error) error {
	if st := e.RefreshCompanionState(ctx); !st.Usable() {
		return e.companionErr(errors.New(st.Refusal()))
	}
	switch code := ee.ExitCode(); code {
	case 126, 127:
		return e.companionErr(errors.New("outil absent ou non exécutable dans le compagnon (code " + strconv.Itoa(code) + ")"))
	case 137, 143, -1:
		return e.companionErr(errors.New("opération interrompue (le compagnon a été arrêté ou a manqué de mémoire)"))
	case 1: // sortie 1 : commande refusée dans le compagnon (permission, dossier non vide, fichier verrouillé) OU échec de l'exec lui-même (kubectl sort aussi en 1)
		return e.companionErr(errors.New("opération refusée ou exécution impossible dans le compagnon (code 1) : permission refusée, dossier non vide, fichier verrouillé ou pod injoignable"))
	default:
		return e.companionErr(errors.New("opération en échec dans ton stockage (code " + strconv.Itoa(code) + ")"))
	}
}

var sha256HexRE = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ── lecture et écriture de fichiers d'un projet ────────────────────────────

// ErrCompanionStale : le fichier a changé depuis sa lecture (condensé attendu différent) — rien n'est écrit.
var ErrCompanionStale = errors.New("modifié depuis l'affichage : recharge")

// CompanionExpectAbsent : condensé attendu « le fichier n'existe pas encore ».
const CompanionExpectAbsent = "absent"

// companionMaxFile : taille maximale d'un fichier écrit ou lu par le compagnon (env.yaml, trust.json, state.json…).
const companionMaxFile = 64 << 10

// companionRel : chemin relatif sûr d'un fichier du projet — jamais absolu, jamais « .. », segments simples.
func companionRel(rel string) error {
	if rel == "" || strings.HasPrefix(rel, "/") || len(rel) > 200 {
		return errors.New("chemin de fichier invalide")
	}
	for _, s := range strings.Split(rel, "/") {
		if s == "" || s == "." || s == ".." || strings.ContainsAny(s, " \t\n\r'\"\\$`*?[]") {
			return errors.New("chemin de fichier invalide")
		}
	}
	return nil
}

// companionWriteSrc : écriture ATOMIQUE sans lien d'un fichier du projet, sous l'uid du projet (après les gardes du dossier). $2 : fichier relatif ; $3 : taille maximale ; $4 : condensé attendu
// (« » aucun, « absent » le fichier n'existe pas, sinon sha256 du contenu lu). Dossier du projet jamais créé ; sous-dossiers créés ; temporaires .cl-tmp.* de plus de 10 min nettoyés.
const companionWriteSrc = `rel="$2"; t="$p/$rel"; d=${t%/*}
case "$rel" in /*|*..*) exit 2 ;; esac
dr=${rel%/*}; [ "$dr" != "$rel" ] || dr=""
c="$p"; oi=$IFS; IFS=/
for s in $dr; do c="$c/$s"; if [ -L "$c" ]; then IFS=$oi; exit 4; fi; if [ -e "$c" ] && [ ! -d "$c" ]; then IFS=$oi; exit 4; fi; done
IFS=$oi
mkdir -p -- "$d" || exit 2
rd=$(realpath -- "$d") || exit 4; case "$rd" in "$p"|"$p"/*) ;; *) exit 4 ;; esac
if [ -L "$t" ] || [ -d "$t" ] || [ -p "$t" ] || [ -S "$t" ] || [ -b "$t" ] || [ -c "$t" ]; then exit 5; fi
find "$d" -maxdepth 1 -name '.cl-tmp.*' -mmin +10 -exec rm -f -- {} + 2>/dev/null
if [ "$4" = absent ]; then [ ! -e "$t" ] || exit 6
elif [ -n "$4" ]; then cur=""; [ -f "$t" ] && cur=$(sha256sum -- "$t" | cut -d' ' -f1); [ "$cur" = "$4" ] || exit 6; fi
tmp=$(mktemp -- "$d/.cl-tmp.XXXXXX") || exit 2
trap 'rm -f -- "$tmp"' EXIT
head -qc "$3" | tee -- "$tmp" >/dev/null || exit 2
[ "$(wc -c < "$tmp" | tr -d ' ')" = "$5" ] || exit 2
mv -f -- "$tmp" "$t" && trap - EXIT`

// CompanionWriteFile : écrit rel (relatif au dossier du projet) par le compagnon. expectSum : condensé attendu ("" aucun, CompanionExpectAbsent, ou sha256 hex du contenu lu) ; fichier changé
// depuis : ErrCompanionStale, rien n'est écrit.
func (e Engine) CompanionWriteFile(ctx context.Context, uid, gid int, cat, proj, rel string, content []byte, expectSum string) error {
	if err := companionRel(rel); err != nil {
		return err
	}
	if len(content) > companionMaxFile {
		return errors.New("contenu trop gros")
	}
	if expectSum != "" && expectSum != CompanionExpectAbsent && !sha256HexRE.MatchString(expectSum) {
		return errors.New("condensé attendu invalide")
	}
	script := companionWriteSrc + "\n"
	_, err := e.companionExecArgs(ctx, uid, gid, cat, proj, bytes.NewReader(content), script, rel, strconv.Itoa(len(content)+1), expectSum, strconv.Itoa(len(content)))
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		switch ee.ExitCode() {
		case 6:
			return ErrCompanionStale
		case 4:
			return errors.New("écriture refusée : un lien symbolique se trouve dans le chemin du dossier")
		case 5:
			return errors.New("écriture refusée : la cible est un lien ou n'est pas un fichier ordinaire")
		}
		return errors.New("écriture impossible dans ton stockage")
	}
	return err
}

// CompanionReadFile : lit rel (≤ 64 Kio) par le compagnon ; fichier absent : erreur fs.ErrNotExist.
func (e Engine) CompanionReadFile(ctx context.Context, uid, gid int, cat, proj, rel string) ([]byte, error) {
	if err := companionRel(rel); err != nil {
		return nil, err
	}
	const src = `t="$p/$2"; [ -e "$t" ] || exit 20
[ -f "$t" ] && [ ! -L "$t" ] || exit 5
rt=$(realpath -- "$t") || exit 4; case "$rt" in "$p"/*) ;; *) exit 4 ;; esac
head -c "$3" -- "$rt"`
	out, err := e.companionExecArgs(ctx, uid, gid, cat, proj, nil, src, rel, strconv.Itoa(companionMaxFile))
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		switch ee.ExitCode() {
		case 20:
			return nil, fs.ErrNotExist
		case 4, 5:
			return nil, errors.New("lecture refusée : la cible n'est pas un fichier ordinaire du projet")
		}
	}
	return out, err
}

// companionClaudeMount : montage en LECTURE SEULE de <identité>/.claude dans le compagnon (#416, P1) ; seules des opérations nommées y lisent (ClaudeCredPresent).
const companionClaudeMount = "/space/.claude"

// claudeCredSrc : présence de la connexion /login de claude : fichier ordinaire (ni lien, ni autre type), non vide. Ne lit JAMAIS le contenu : seul « oui » ou « non » sort.
const claudeCredSrc = `f=/space/.claude/.credentials.json
if [ -f "$f" ] && [ ! -L "$f" ] && [ -s "$f" ]; then echo oui; else echo non; fi`

// ClaudeCredPresent : la connexion /login de claude (.credentials.json) de l'identité est présente et non vide, constatée par le compagnon sur le montage en lecture seule.
// Jamais le contenu du fichier. Erreur (compagnon absent, arrêté, injoignable) : l'état est INCONNU — l'appelant n'en tire aucune alerte.
func (e Engine) ClaudeCredPresent(ctx context.Context) (bool, error) {
	uid, gid, uerr := e.companionRunAs()
	if uerr != nil {
		return false, uerr
	}
	out, err := e.companionRun(ctx, 30*time.Second, false, int(uid), int(gid), "", "", nil, "sh", "-c", claudeCredSrc)
	if err != nil {
		return false, err
	}
	switch strings.TrimSpace(string(out)) {
	case "oui":
		return true, nil
	case "non":
		return false, nil
	}
	return false, errors.New("réponse du compagnon illisible")
}

// teamConfigSrc : lecture de /space/.claude/teams/<team>/config.json ($1 : team déjà validée) — dossiers et fichier ordinaires (ni lien à aucun segment), realpath sous le dossier des teams, ≤ 64 Kio.
// Sorties : 20 absent, 5 non ordinaire / lien, 4 hors des teams, 6 trop gros. Jamais inboxes/, ni aucun autre fichier de .claude.
const teamConfigSrc = `b=` + companionClaudeMount + `/teams
[ -e "$b" ] || exit 20
[ -d "$b" ] && [ ! -L "$b" ] || exit 5
d="$b/$1"; [ -e "$d" ] || exit 20
[ -d "$d" ] && [ ! -L "$d" ] || exit 5
f="$d/config.json"; [ -e "$f" ] || exit 20
[ -f "$f" ] && [ ! -L "$f" ] || exit 5
[ "$(stat -c %h -- "$f")" = 1 ] || exit 5 # lien dur vers un autre fichier de .claude : refusé
rt=$(realpath -- "$f") || exit 4; case "$rt" in "$b"/*) ;; *) exit 4 ;; esac
sz=$(stat -c %s -- "$rt") || exit 4; [ "$sz" -le 65536 ] || exit 6
head -c 65536 -- "$rt"`

// ReadTeamConfig : la config de team (JSON validé) lue par le compagnon sur le montage .claude en lecture seule (#419). team : un segment (userSegRE) ; refus sans exec sinon. Absente : fs.ErrNotExist.
func (e Engine) ReadTeamConfig(ctx context.Context, team string) ([]byte, error) {
	if !userSegRE.MatchString(team) {
		return nil, errors.New("nom de team invalide")
	}
	uid, gid, uerr := e.companionRunAs()
	if uerr != nil {
		return nil, uerr
	}
	out, err := e.companionRun(ctx, 30*time.Second, false, int(uid), int(gid), "", "", nil, "sh", "-c", teamConfigSrc, "sh", team)
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		switch ee.ExitCode() {
		case 20:
			return nil, fs.ErrNotExist
		case 4, 5:
			return nil, errors.New("lecture refusée : la config de team n'est pas un fichier ordinaire des teams")
		case 6:
			return nil, errors.New("config de team trop grosse")
		}
	}
	if err != nil {
		return nil, err
	}
	if !json.Valid(out) {
		return nil, errors.New("config de team illisible")
	}
	return out, nil
}

// teamsScanSrc : les configs de team qui mentionnent PROJETS/<catégorie>/<projet> ($1, préfiltre ; Go vérifie le cwd exact ; 400 dossiers parcourus du plus récent, 20 retenues) — mêmes gardes que teamConfigSrc par team ; noms sûrs seulement. Format : « @@T <nom> <taille> », octets, saut de ligne ; « @@END ».
const teamsScanSrc = `b=` + companionClaudeMount + `/teams
if [ -d "$b" ] && [ ! -L "$b" ]; then n=0
for d in $(ls -1t "$b" 2>/dev/null | head -n 400); do
case "$d" in *[!A-Za-z0-9._-]*|.*|-*) continue ;; esac
f="$b/$d/config.json"; [ -d "$b/$d" ] && [ ! -L "$b/$d" ] && [ -f "$f" ] && [ ! -L "$f" ] || continue
[ "$(stat -c %h -- "$f")" = 1 ] || continue
rt=$(realpath -- "$f") || continue; case "$rt" in "$b"/*) ;; *) continue ;; esac
sz=$(stat -c %s -- "$rt") || continue; [ "$sz" -le 65536 ] || continue
grep -qF -- "$1" "$rt" 2>/dev/null || continue
printf '@@T %s %s\n' "$d" "$sz"; head -c "$sz" -- "$rt"; printf '\n'
n=$((n+1)); [ "$n" -lt 20 ] || break
done; fi
printf '@@END\n'`

// FindProjectTeam : la team du projet (cat, name) — la plus récemment modifiée dont le leader a pour cwd le dossier du projet dans le conteneur —, lue par le compagnon (UN exec, #419).
// Aucune team : (nil, nil). Compagnon indisponible ou sortie illisible : erreur (jamais « pas de team » inventé).
func (e Engine) FindProjectTeam(ctx context.Context, cat, name string) (*TeamConfig, error) {
	tc, _, err := e.FindProjectTeamNamed(ctx, cat, name)
	return tc, err
}

// FindProjectTeamNamed : FindProjectTeam + le nom du dossier de la team trouvée (mémorisable : ReadTeamConfig le relit sans rescanner).
func (e Engine) FindProjectTeamNamed(ctx context.Context, cat, name string) (*TeamConfig, string, error) {
	if ValidUserProjectName(cat) != "" || ValidUserProjectName(name) != "" {
		return nil, "", errors.New("nom de projet invalide")
	}
	uid, gid, uerr := e.companionRunAs()
	if uerr != nil {
		return nil, "", uerr
	}
	out, err := e.companionRun(ctx, 30*time.Second, false, int(uid), int(gid), "", "", nil, "sh", "-c", teamsScanSrc, "sh", "PROJETS/"+cat+"/"+name)
	if err != nil {
		return nil, "", err
	}
	return pickProjectTeam(out, UserProjectDir(cat, name))
}

// pickProjectTeam : la première team (la plus récente) de la sortie de teamsScanSrc dont le leader est dans dir.
func pickProjectTeam(out []byte, dir string) (*TeamConfig, string, error) {
	bad := errors.New("configs de team illisibles")
	rest := out
	for {
		if bytes.Equal(rest, []byte("@@END\n")) {
			return nil, "", nil
		}
		line, tail, ok := bytes.Cut(rest, []byte("\n"))
		f := strings.Fields(string(line))
		if !ok || len(f) != 3 || f[0] != "@@T" || !userSegRE.MatchString(f[1]) {
			return nil, "", bad
		}
		n, err := strconv.Atoi(f[2])
		if err != nil || n < 0 || n > companionMaxFile || len(tail) < n+1 || tail[n] != '\n' {
			return nil, "", bad
		}
		var tc TeamConfig
		if json.Unmarshal(tail[:n], &tc) == nil && path.Clean(tc.LeaderCwd()) == path.Clean(dir) && tc.LeaderCwd() != "" {
			return &tc, f[1], nil
		}
		rest = tail[n+1:]
	}
}

// ── verrou par projet des opérations de fichiers ───────────────────────────

var projectFileLocks sync.Map // uid|backend|cat|proj → chan struct{} (capacité 1)

func projectFileLock(key string) chan struct{} {
	c, _ := projectFileLocks.LoadOrStore(key, make(chan struct{}, 1))
	return c.(chan struct{})
}

// ProjectFileKey : clé du verrou par projet des opérations de fichiers (suppression, réglages, écriture d'env).
func ProjectFileKey(uid, backend, cat, proj string) string {
	return uid + "|" + backend + "|" + cat + "|" + proj
}

// TryLockProjectFiles : verrou par projet pour la suppression : déjà tenu → refus immédiat (jamais mis en file).
func TryLockProjectFiles(key string) (func(), error) {
	c := projectFileLock(key)
	select {
	case c <- struct{}{}:
		return func() { <-c }, nil
	default:
		return nil, errors.New("une opération sur les fichiers de ce projet est déjà en cours")
	}
}

// LockProjectFiles : verrou par projet des opérations qui attendent (écritures de réglages) ; attente bornée par max et ctx.
func LockProjectFiles(ctx context.Context, key string, max time.Duration) (func(), error) {
	c := projectFileLock(key)
	t := time.NewTimer(max)
	defer t.Stop()
	select {
	case c <- struct{}{}:
		return func() { <-c }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-t.C:
		return nil, errors.New("une opération sur les fichiers de ce projet est en cours : réessaie")
	}
}

// ── volume partagé : enregistrement et test ────────────────────────────────

// PoolsSharedProblem : pour un backends.yaml proposé, le premier pool docker/podman dont le volume n'est pas partagé (message + remède), "" si tout est conforme ou invérifiable
// (machine muette : jamais un faux refus). Lit les déclarations, jamais un secret.
func (s Identity) PoolsSharedProblem(ctx context.Context, content []byte) string {
	bs, err := loadBackendsData(content, nil)
	if err != nil {
		return ""
	}
	for _, b := range bs {
		if !b.IsPool() || b.K8s() {
			continue
		}
		b.user, b.vault, b.uid = true, s.VaultDir(), s.ID
		if r := (Engine{b}).PoolShared(ctx); r.Kind == "refused" {
			return r.Msg + " : " + r.Remedy
		}
	}
	return ""
}

// refusedStill : pool dont le volume n'est pas partagé (vérifié maintenant par le repère) ; état d'erreur posé. Hors pool : faux. Machine muette : faux (jamais un faux refus).
func (e Engine) refusedStill(ctx context.Context, c *companion) bool {
	if !e.B.IsPool() || len(e.B.Hosts) < 2 {
		return false
	}
	if r := e.RefreshPoolShared(ctx); r.Kind == "refused" {
		c.set(CompanionState{Kind: "error", ErrKind: "shared", Msg: "volume non partagé entre les machines du pool"})
		return true
	}
	return false
}

// Seuils de la boucle de redémarrage : au moins 3 redémarrages avec une cause d'arrêt brutale (OOMKilled / Error) ou l'attente CrashLoopBackOff.
const companionLoopRestarts = 3

// companionPodHealth : redémarrages et cause du dernier arrêt du pod du compagnon k8s (une lecture ; échec : rien n'est ajouté, l'état reste « démarrage »).
func (e Engine) companionPodHealth(obj *companionObj, name string) {
	out, err := e.output(e.kcmdD(userReadTimeout, "get", "pods", "-l", "cl.ctr="+name, "-o", "json"), maxSmallOut) // liste filtrée : un pod pas encore créé n'est PAS une erreur (NotFound)
	if err != nil {
		obj.PodErr = true
		return
	}
	var pl struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Status podStatus `json:"status"`
		} `json:"items"`
	}
	if json.Unmarshal(out, &pl) != nil {
		obj.PodErr = true
		return
	}
	for _, it := range pl.Items {
		if it.Metadata.Name != UserPodName(name) {
			continue
		}
		for _, c := range it.Status.ContainerStatuses {
			if c.Name == "main" {
				obj.Restarts, obj.Last, obj.Waiting, obj.Finished = c.RestartCount, c.LastState.Terminated.Reason, c.State.Waiting.Reason, c.LastState.Terminated.FinishedAt
			}
		}
	}
}

// podStatus : état des conteneurs d'un pod (redémarrages, cause du dernier arrêt, attente en cours).
type podStatus struct {
	ContainerStatuses []struct {
		Name         string `json:"name"`
		RestartCount int    `json:"restartCount"`
		State        struct {
			Waiting struct {
				Reason string `json:"reason"`
			} `json:"waiting"`
		} `json:"state"`
		LastState struct {
			Terminated struct {
				Reason     string    `json:"reason"`
				FinishedAt time.Time `json:"finishedAt"`
			} `json:"terminated"`
		} `json:"lastState"`
	} `json:"containerStatuses"`
}

// companionLoopRecent : un arrêt plus ancien n'est plus une boucle (restartCount ne redescend jamais : un pod sain redémarré il y a une semaine reste « running »).
const companionLoopRecent = 15 * time.Minute

// crashLoop : le compagnon redémarre en boucle (cause nommée), sinon "". Boucle = au moins 3 redémarrages ET (attente CrashLoopBackOff en cours, OU dernier arrêt brutal récent, ≤ 15 min).
func (o companionObj) crashLoop() string {
	if o.Restarts < companionLoopRestarts {
		return ""
	}
	recent := !o.Finished.IsZero() && time.Since(o.Finished) <= companionLoopRecent
	if o.Waiting != "CrashLoopBackOff" && !recent {
		return ""
	}
	switch {
	case o.Last == "OOMKilled":
		return fmt.Sprintf("le compagnon est tué en boucle : mémoire insuffisante (OOMKilled, %d redémarrages)", o.Restarts)
	case o.Waiting == "CrashLoopBackOff" || o.Last == "Error":
		return fmt.Sprintf("le compagnon redémarre en boucle (%d redémarrages) : voir les journaux du pod", o.Restarts)
	}
	return ""
}

// withPodErr : état « starting » dont le pod n'a pas pu être lu : la cause probable est nommée (jamais silencieux).
func (st CompanionState) withPodErr(o companionObj) CompanionState {
	if st.Kind == "starting" && o.PodErr && st.Msg == "" {
		st.Msg = "état du pod illisible : vérifie le droit « get pods » du backend (Tester)"
	}
	return st
}

// translateExecErr : err (échec d'exec dans le compagnon) en cause nommée, sauf les codes de sortie `keep` (propres à l'appelant, laissés bruts) ; autre erreur : inchangée.
func (e Engine) translateExecErr(ctx context.Context, err error, keep ...int) error {
	var ee *exec.ExitError
	if err == nil || !errors.As(err, &ee) || errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
		return err
	}
	for _, k := range keep {
		if ee.ExitCode() == k {
			return err
		}
	}
	return e.companionExecFailure(ctx, ee, err)
}

// companionUIDLabel : « uid-gid » (valeurs de k8s : pas de « : ») sous lequel le pid 1 du compagnon tourne (CL_UID/CL_GID de sa création) ; hors de l'empreinte cl.companion.def (#444).
const companionUIDLabel = "cl.companion.uid"

// companionRunAs : uid:gid RÉEL du compagnon (celui de sa création, relu sur l'objet — jamais l'uid désiré actuel ni celui du chart). Objet absent : l'uid désiré ;
// objet illisible : refus nommé (I1), jamais un repli. Compagnon antérieur au label : l'uid désiré (même valeur qu'à sa création, sauf changement non encore recréé).
func (e Engine) companionRunAs() (uid, gid int64, err error) {
	eng, found, _, cerr := e.companionEngine()
	if cerr != nil {
		return 0, 0, e.companionErr(errors.New(errUIDUnreadable))
	}
	if !found {
		u, g := e.B.runAs()
		return u, g, nil
	}
	obj, ierr := eng.companionInspect()
	switch {
	case errors.Is(ierr, errCompanionAbsent):
		u, g := e.B.runAs()
		return u, g, nil
	case ierr != nil:
		return 0, 0, e.companionErr(errors.New(errUIDUnreadable))
	}
	if u, g, ok := parseUIDLabel(obj.RunAs); ok && validID(u) && validID(g) {
		return u, g, nil
	}
	u, g := e.B.runAs()
	return u, g, nil
}

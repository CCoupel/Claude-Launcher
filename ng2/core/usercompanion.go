package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Compagnon de fichiers (v7.2.0, #363 ; contracts/user-backends.md §4 bis, docs/adr/0002-conteneur-compagnon.md) : un conteneur permanent, sans session ni port, par
// utilisateur × backend (pool : un pour le pool). Seul chemin des fichiers des projets : chaque opération est un exec qui entre en root puis passe aussitôt à l'uid du projet.
// Ce fichier : l'objet (nom, labels, empreinte de définition, manifeste k8s, arguments docker/podman), son script de démarrage, le superviseur (singleton, verrou de cycle de
// vie avec drain borné), l'état exposé et la réconciliation. Le compagnon ne porte JAMAIS cl.launcher=ng2 : la découverte (filtres sur ce label) ne le voit pas.

const (
	// CompanionLabel / companionDefLabel : labels du compagnon (jamais cl.launcher).
	CompanionLabel = "cl.companion"
	companionDef   = "cl.companion.def"
	// CompanionSchema : version de schéma de la définition. Un launcher ne recrée JAMAIS un compagnon d'un schéma plus récent (modes poste : plusieurs launchers sur la même racine).
	CompanionSchema = 2 // v8 : montage <identité>/PROJETS (les compagnons 7.2.0, schéma 1, sont recréés)
	// companionMount : dossier monté du stockage du backend.
	companionMount = "/space/PROJETS"
	// companionMarksDefault : dossier des marqueurs du démarrage (système de fichiers du compagnon, hors PROJETS/), lus pour la phase et les outils manquants.
	companionMarksDefault = UserMarkDir
)

// Bornes du cycle de vie (variables : les tests les raccourcissent, SetCompanionTimersForTest).
var (
	companionDrainMax = 2 * time.Minute  // attente maximale de la fin des opérations en cours avant une recréation automatique
	companionWaitMax  = 30 * time.Second // attente maximale d'une opération arrivée pendant une recréation
	// companionMarkDir : dossier des marqueurs lu par le launcher (le script le pose par ${CL_MARK:-…} ; les tests le déplacent).
	companionMarkDir = companionMarksDefault
)

// SetCompanionTimersForTest : raccourcit le drain et l'attente des opérations ; restore remet les valeurs.
func SetCompanionTimersForTest(drain, wait time.Duration) (restore func()) {
	d, w := companionDrainMax, companionWaitMax
	companionDrainMax, companionWaitMax = drain, wait
	return func() { companionDrainMax, companionWaitMax = d, w }
}

// Erreurs nommées (le texte n'est jamais celui du moteur).
var (
	ErrCompanionRecreating = errors.New("compagnon en cours de recréation : réessaie dans un instant")
	ErrCompanionNewer      = errors.New("compagnon d'une version plus récente du launcher")
	ErrCompanionRefused    = errors.New("compagnon indisponible : volume du pool non partagé entre les machines")
	ErrCompanionBusy       = errors.New("compagnon occupé : des opérations sont encore en cours")
	errCompanionDrain      = errors.New("recréation reportée : opérations encore en cours après 2 min")
	ErrCompanionDrain      = errCompanionDrain // exporté : « Recréer » dit « attente de N opérations en cours »
)

// CompanionAuditHook : journal d'audit (entrées backend.companion.*), posé par la liaison ; nil hors espace d'utilisateur.
var CompanionAuditHook func(uid, event, backend string, fields map[string]string)

var companionAuditMu sync.RWMutex

// SetCompanionAuditHook : pose le journal d'audit du compagnon (la liaison, au démarrage du serveur) — sous verrou : des passes de fond d'un serveur précédent peuvent encore lire le rappel.
func SetCompanionAuditHook(fn func(uid, event, backend string, fields map[string]string)) {
	companionAuditMu.Lock()
	CompanionAuditHook = fn
	companionAuditMu.Unlock()
}

func companionAudit(e Engine, event string, fields map[string]string) {
	companionAuditMu.RLock()
	h := CompanionAuditHook
	companionAuditMu.RUnlock()
	if h != nil {
		h(e.B.uid, event, e.B.Name, fields)
	}
}

// CompanionState : état exposé du compagnon (backendStates.companion).
type CompanionState struct {
	Kind       string   `json:"state"`                // running | starting | error | paused | absent
	Phase      string   `json:"phase,omitempty"`      // starting : « tools » (installation des outils standard)
	ErrKind    string   `json:"kind,omitempty"`       // error : tools | image | storage | shared | unreachable | newer
	Msg        string   `json:"msg,omitempty"`        // cause nommée, jamais le texte du moteur
	Image      string   `json:"image,omitempty"`      //
	Machine    string   `json:"machine,omitempty"`    // pool : machine du compagnon
	GitMissing bool     `json:"gitMissing,omitempty"` // git absent après échec : suppression refusée
	Missing    []string `json:"missing,omitempty"`    // outils standard absents (mention)
	Since      string   `json:"since,omitempty"`      // RFC3339 : depuis quand l'état dure (vu par ce launcher)
	RetryAt    string   `json:"retryAt,omitempty"`    // RFC3339 : prochain nouvel essai des outils standard (seulement avec Missing)
}

// Usable : les lectures et écritures de fichiers sont possibles (en marche, ou git seul manquant).
func (s CompanionState) Usable() bool {
	return s.Kind == "running" || (s.Kind == "error" && s.ErrKind == "tools" && s.GitMissing) || (s.Kind == "error" && s.ErrKind == "loop") // loop (#444) : le compagnon en marche reste utilisable
}

// DeleteOK : la suppression est permise (compagnon utilisable ET git présent).
func (s CompanionState) DeleteOK() bool { return s.Usable() && !s.GitMissing }

// Refusal : cause nommée d'un compagnon inutilisable ("" s'il est utilisable).
func (s CompanionState) Refusal() string {
	if s.Usable() {
		return ""
	}
	switch s.Kind {
	case "paused":
		return "compagnon arrêté : backend en pause"
	case "absent":
		return "compagnon absent : il sera créé à la prochaine réconciliation (ou « Recréer »)"
	case "starting":
		if s.Phase == "tools" {
			return "compagnon en démarrage : installation des outils standard"
		}
		return "compagnon en démarrage : réessaie dans un instant"
	}
	if s.Msg != "" {
		return "compagnon indisponible : " + s.Msg
	}
	return "compagnon indisponible"
}

// ── nommage, empreinte, script ─────────────────────────────────────────────

func uidHash8(uid string) string {
	h := sha256.Sum256([]byte(uid))
	return hex.EncodeToString(h[:4])
}

// CompanionObjName : « cl-<h8>--files-<backend> » (lisible : l'utilisateur et le backend s'y reconnaissent). Le double tiret après h8 est IMPOSSIBLE pour un projet — un projet est
// « cl-<h8>-<cat>-<projet> » avec une catégorie non vide qui ne commence pas par « - » (dnsSlug) : aucune collision possible, quelle que soit la catégorie ou le nom du projet.
// Le nom du backend est repris tel quel s'il est déjà un label DNS de 24 caractères au plus ; sinon son slug suivi de 6 hex de son condensé (deux backends distincts, deux noms distincts).
// Au plus 3+8+8+24+7 = 50 caractères : pod « -0 » et hostname restent sous 63. Ancien nom (QUALIF 7.2.0.1) : « cl-<h8>-files », reconnu par son label et remplacé à la réconciliation.
func CompanionObjName(uid, backend string) string {
	return "cl-" + uidHash8(uid) + "--files-" + companionBackendSlug(backend)
}

var companionSlugRE = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

var companionHashedRE = regexp.MustCompile(`-[0-9a-f]{6}$`)

// companionBackendSlug : jamais ambigu — un nom repris tel quel ne finit pas par « -<6 hex> » (forme réservée aux noms réduits), donc un nom brut ne peut égaler un nom réduit.
// Deux noms réduits distincts ne collisionnent que sur 24 bits de condensé ET le même slug de 17 caractères (même utilisateur seulement) : accepté.
func companionBackendSlug(b string) string {
	if len(b) <= 24 && companionSlugRE.MatchString(b) && !companionHashedRE.MatchString(b) {
		return b
	}
	h := sha256.Sum256([]byte(b))
	return dnsSlug(b, 17, "backend") + "-" + hex.EncodeToString(h[:3])
}

// CompanionName : nom de l'objet compagnon de ce backend.
func (e Engine) CompanionName() string { return CompanionObjName(e.B.uid, e.B.Name) }

// legacyCompanionName : nom d'avant #371 cycle 2 (un seul compagnon par utilisateur et moteur).
func legacyCompanionName(uid string) string { return "cl-" + uidHash8(uid) + "-files" }

// IsCompanionObject : l'objet est un compagnon (label cl.companion=files) — jamais un projet, une trace, une charge ni une purge.
func IsCompanionObject(name string, labels map[string]string) bool {
	return labels[CompanionLabel] == "files"
}

// CompanionImage : image du compagnon — defaults.image de l'utilisateur, sinon l'image par défaut de la plateforme ; jamais l'image d'un projet.
func (e Engine) companionImage() string {
	if im := strings.TrimSpace(e.B.CompanionImg); im != "" && CheckUserImage(im) == nil {
		return im
	}
	return UserDefaultImage()
}

// companionRequired : outils requis du compagnon, contrôlés au démarrage par `command -v` (spécification §4 bis).
const companionRequired = "sh test head tee mktemp mv rm mkdir realpath find rmdir ls stat sha256sum setpriv"

// companionHead : tête commune du démarrage et du nouvel essai — identité du traitement (CL_UID / CL_GID : entiers non nuls, jamais root), dossier des marqueurs, SP.
const companionHead = `K="${CL_MARK:-` + companionMarksDefault + `}"; U="$CL_UID"; G="$CL_GID"
{ [ "$U" -ge 1 ] && [ "$G" -ge 1 ]; } 2>/dev/null || { echo "identité du traitement invalide (jamais root)" >&2; exit 1; }
SP="setpriv --reuid=$U --regid=$G --clear-groups --inh-caps=-all"
mkdir -p "$K" 2>/dev/null && chown "$U:$G" "$K" 2>/dev/null
chown -h "$U:$G" ` + companionMount + ` 2>/dev/null
`

// companionMarkWrite : pose les marqueurs `tools-missing` et `ready` sous l'uid (jamais une écriture root dans un dossier lisible par l'uid). Variables : SP, K, miss.
const companionMarkWrite = `$SP env MISS="$miss" K="$K" sh -c 'mkdir -p "$K" 2>/dev/null; if [ -n "$MISS" ]; then echo "tools-missing:$MISS" > "$K/tools-missing"; else rm -f "$K/tools-missing"; fi; rm -f "$K/phase"; : > "$K/ready"' 2>/dev/null
`

// companionScript : script « sh -c » du compagnon (pid 1 root le temps du démarrage) — vérification des prérequis et de setpriv, jeu d'outils standard par UserToolsEssential INCLUS À
// L'IDENTIQUE (seulement ce qui manque, dans le système de fichiers du compagnon, jamais sous PROJETS/), puis pid 1 `sleep` sous l'uid du backend : aucun processus root ne reste.
// Rien d'autre de l'étape 4 des projets (ni sudoers, ni gh auth, ni paquets ou setup de l'utilisateur). L'identité vient de CL_UID / CL_GID (posés par le launcher).
const companionScript = companionHead + `rm -f "$K/ready" "$K/phase" "$K/prereq-missing" "$K/tools-missing" 2>/dev/null
pm=""; for c in ` + companionRequired + `; do command -v $c >/dev/null 2>&1 || pm="$pm $c"; done
command -v find >/dev/null 2>&1 && ! find /dev/null -maxdepth 0 -printf x >/dev/null 2>&1 && pm="$pm find(-printf)"
if [ -z "$pm" ] && ! E=$($SP true 2>&1); then pm="$pm setpriv"; fi
if [ -n "$pm" ]; then echo "prereq-missing:$pm" > "$K/prereq-missing"; chmod 0644 "$K/prereq-missing" 2>/dev/null; echo "outils manquants :$pm" >&2; exec sleep 2147483647; fi
` + UserToolsEssential + companionMarkWrite + `exec $SP sh -c 'trap "exit 0" TERM INT; while :; do sleep 3600 & wait $!; done'
`

// companionToolsRetry : nouvel essai des outils standard dans le compagnon EN MARCHE (exec root, sans redémarrage) — même code que le démarrage.
const companionToolsRetry = companionHead + UserToolsEssential + companionMarkWrite

// companionDef : valeur du label cl.companion.def « <schéma>.<empreinte> » — image, schéma, sous-chemin monté <identité>/PROJETS, volume (docker) ou PVC et namespace (k8s) et
// script. Ne dépend JAMAIS de la liste des projets : créer ou supprimer un projet ne recrée jamais le compagnon. Ne dépend PLUS de l'uid/gid (#444) : le compagnon opère sous l'uid de chaque projet
// (exec setpriv) ; un changement d'uid (Mes paramètres, backend) ne le recrée donc pas. CL_UID / CL_GID ne servent qu'au démarrage (propriétaire du dossier des marqueurs et de PROJETS) : figés à la création.
func (e Engine) companionDef(image string) string {
	mount, _ := ProjectsSub(e.B.uid) // sous-chemin monté : <identité>/PROJETS
	claude, _ := ClaudeSub(e.B.uid)  // + <identité>/.claude en lecture seule (#416) : recrée une fois les compagnons existants
	parts := []string{strconv.Itoa(CompanionSchema), image, mount, claude + ":ro",
		e.B.Volume, e.B.PVC, e.B.Namespace, e.B.Type, companionScript, companionResources} // les ressources font partie de la définition : les changer recrée les compagnons
	if p := e.companionPlacement(); p != "" { // placement (v8.2.0, #405) : seulement s'il est renseigné — sans placement, l'empreinte reste celle de 8.1.x (aucune recréation en masse)
		parts = append(parts, p)
	}
	src := strings.Join(parts, "\x00")
	h := sha256.Sum256([]byte(src))
	return strconv.Itoa(CompanionSchema) + "." + hex.EncodeToString(h[:6])
}

// companionPlacement : nodeSelector et affinity du backend (seules clés de `pod` reprises par le compagnon), en JSON canonique (clés triées) ; "" sans placement.
func (e Engine) companionPlacement() string {
	m := map[string]any{}
	for _, k := range []string{"nodeSelector", "affinity"} {
		v, ok := e.B.Pod[k]
		if !ok {
			continue
		}
		b, err := json.Marshal(v)
		if err != nil {
			b = []byte(fmt.Sprint(v))
		}
		switch string(b) {
		case "null", "{}", "[]", `""`:
			continue
		}
		m[k] = json.RawMessage(b)
	}
	if len(m) == 0 {
		return ""
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// companionSite : emplacement du compagnon (type, contexte, kubeconfig, namespace, adresse, machines du pool, TLS), forme canonique. Un site différent : l'ancien compagnon est supprimé par
// l'ancienne configuration (v8.2.0, #405). Jamais le contenu d'un secret : le kubeconfig n'y figure que par sa référence.
func (e Engine) companionSite() string {
	b := e.B
	hosts := append([]string{}, b.Hosts...)
	sort.Strings(hosts)
	tls := ""
	if b.TLS != nil {
		tls = fmt.Sprintf("%t/%v", b.TLS.Enabled, b.TLS.verifies())
	}
	return strings.Join([]string{b.Type, b.Engine, b.EngHost, b.Context, fmt.Sprint(b.Kubeconfig), b.Namespace, b.Host, b.Pool, strings.Join(hosts, ","), tls}, "\x00")
}

// SameCompanionSite : les deux moteurs désignent le même emplacement de compagnon.
func (e Engine) SameCompanionSite(o Engine) bool { return e.companionSite() == o.companionSite() }

// companionSiteLabel : forme lisible du site pour l'audit (jamais un identifiant ni un chemin de coffre).
func (e Engine) companionSiteLabel() string {
	b := e.B
	where := b.Host
	if where == "" && len(b.Hosts) > 0 {
		where = strings.Join(b.Hosts, ",")
	}
	if b.K8s() {
		where = b.Context + "/" + b.Namespace
	}
	return b.Type + ":" + where
}

// companionDefSchema : version de schéma d'un label cl.companion.def ; ok faux : forme inconnue.
func companionDefSchema(def string) (int, bool) {
	s, h, found := strings.Cut(def, ".")
	n, err := strconv.Atoi(s)
	return n, found && err == nil && h != ""
}

// ── manifeste k8s et arguments docker/podman ───────────────────────────────

// Ressources du compagnon k8s : requests modestes (il dort), limites assez larges pour l'installation des outils standard (apt-get update + install tmux git curl sudo gh dépasse
// 128 Mi : OOMKilled en boucle, #371 QUALIF 7.2.0.1). docker/podman : aucune limite posée par le launcher, donc pas de OOM de son fait.
const (
	companionReqCPU, companionReqMem = "10m", "32Mi"
	companionLimCPU, companionLimMem = "500m", "512Mi"
	companionResources               = companionReqCPU + "/" + companionReqMem + "/" + companionLimCPU + "/" + companionLimMem
)

// companionK8sManifest : StatefulSet du compagnon k8s — 1 réplique, PVC du backend en subPath PROJETS (+ <identité>/.claude en lecture seule, #416), root pour le pid 1 et les exec, aucun Service ni port, aucun jeton de ServiceAccount.
func (e Engine) companionK8sManifest(image string) ([]byte, error) {
	if !dnsLabelRE.MatchString(e.B.PVC) || !dnsLabelRE.MatchString(e.B.Namespace) {
		return nil, errors.New("backend k8s d'utilisateur : namespace et pvc obligatoires")
	}
	projectsSub, err := ProjectsSub(e.B.uid)
	if err != nil {
		return nil, err
	}
	claudeSub, err := ClaudeSub(e.B.uid)
	if err != nil {
		return nil, err
	}
	obj := e.CompanionName()
	uid, gid := e.B.runAs()
	labels := map[string]string{CompanionLabel: "files", "cl.user": e.B.uid, "cl.backend": e.B.Name, "cl.ctr": obj, companionDef: e.companionDef(image), companionUIDLabel: strconv.FormatInt(uid, 10) + "-" + strconv.FormatInt(gid, 10)}
	ctr := map[string]any{
		"name": "main", "image": image, "command": []string{"sh", "-c", companionScript}, "workingDir": "/",
		"env":          []map[string]string{{"name": "LANG", "value": "C.UTF-8"}, {"name": "CL_UID", "value": strconv.FormatInt(uid, 10)}, {"name": "CL_GID", "value": strconv.FormatInt(gid, 10)}},
		"volumeMounts": []map[string]any{{"name": "space", "mountPath": companionMount, "subPath": projectsSub}, {"name": "space", "mountPath": companionClaudeMount, "subPath": claudeSub, "readOnly": true}}, // .claude : lecture seule (#416)
		"securityContext": map[string]any{
			"runAsUser": 0, "allowPrivilegeEscalation": false,
			"capabilities":           map[string]any{"drop": []string{"ALL"}, "add": []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "SETUID", "SETGID"}},
			"seccompProfile":         map[string]any{"type": "RuntimeDefault"},
			"privileged":             false,
			"readOnlyRootFilesystem": false,
		},
		"resources": map[string]any{"requests": map[string]string{"cpu": companionReqCPU, "memory": companionReqMem}, "limits": map[string]string{"cpu": companionLimCPU, "memory": companionLimMem}},
	}
	spec := map[string]any{
		"terminationGracePeriodSeconds": 5, "automountServiceAccountToken": false, "enableServiceLinks": false,
		"containers": []map[string]any{ctr},
		"volumes":    []map[string]any{{"name": "space", "persistentVolumeClaim": map[string]any{"claimName": e.B.PVC}}},
	}
	for k, v := range e.B.Pod { // placement du backend seulement (liste blanche) ; les ressources du compagnon sont fixes
		if k == "nodeSelector" || k == "affinity" {
			spec[k] = v
		}
	}
	ann := map[string]string{"cl.image": image}
	m := map[string]any{
		"apiVersion": "apps/v1", "kind": "StatefulSet",
		"metadata": map[string]any{"name": obj, "labels": labels, "annotations": ann},
		"spec": map[string]any{
			"replicas": 1, "serviceName": obj,
			"selector": map[string]any{"matchLabels": map[string]string{"cl.ctr": obj}},
			"template": map[string]any{"metadata": map[string]any{"labels": labels, "annotations": ann}, "spec": spec},
		},
	}
	return json.Marshal(m)
}

// companionRunArgv : argv « run -d » du compagnon docker/podman — sous-chemin de volume <identité>/PROJETS + <identité>/.claude en lecture seule (#416 ; jamais le volume entier ni une autre identité). Aucun
// port publié, réseau par défaut (installation des outils standard), mêmes capacités que les projets, jamais cl.launcher.
func (e Engine) companionRunArgv(image string) ([]string, error) {
	projectsSub, err := ProjectsSub(e.B.uid)
	if err != nil {
		return nil, err
	}
	claudeSub, err := ClaudeSub(e.B.uid)
	if err != nil {
		return nil, err
	}
	uid, gid := e.B.runAs()
	opt := "volume-subpath="
	if e.B.engine() == "podman" {
		opt = "subpath="
	}
	mnt := "type=volume,src=" + e.B.Volume + ",dst=" + companionMount + "," + opt + projectsSub
	mntClaude := "type=volume,src=" + e.B.Volume + ",dst=" + companionClaudeMount + "," + opt + claudeSub + ",readonly" // .claude : lecture seule (#416)
	return []string{"run", "-d", "--name", e.CompanionName(), "--restart", "unless-stopped",
		"--label", CompanionLabel + "=files", "--label", "cl.user=" + e.B.uid, "--label", "cl.backend=" + e.B.Name,
		"--label", companionDef + "=" + e.companionDef(image), "--label", "cl.image=" + image, "--label", companionUIDLabel + "=" + strconv.FormatInt(uid, 10) + "-" + strconv.FormatInt(gid, 10),
		"--mount", mnt, "--mount", mntClaude, "--workdir", "/",
		"-e", "LANG=C.UTF-8", "-e", "CL_UID=" + strconv.FormatInt(uid, 10), "-e", "CL_GID=" + strconv.FormatInt(gid, 10),
		"--cap-drop=ALL", "--cap-add=CHOWN", "--cap-add=DAC_OVERRIDE", "--cap-add=FOWNER", "--cap-add=SETUID", "--cap-add=SETGID",
		image, "sh", "-c", companionScript}, nil
}

// engineSubpathOK : le moteur gère les sous-chemins de volume (docker ≥ 26, podman ≥ 5). known faux : version illisible (essai à faire).
func (e Engine) engineSubpathOK() (ok, known bool, version string) {
	format, min := "{{.Server.Version}}", 26
	if e.B.engine() == "podman" {
		format, min = "{{.Version}}", 5
	}
	out, err := e.output(e.cmdD(userReadTimeout, "version", "--format", format), 64)
	if err != nil {
		return false, false, ""
	}
	v := strings.TrimSpace(string(out))
	major, _, _ := strings.Cut(v, ".")
	n, perr := strconv.Atoi(major)
	if perr != nil {
		return false, false, v
	}
	return n >= min, true, v
}

// ── exec ───────────────────────────────────────────────────────────────────

// companionExecArgv : exec dans le compagnon. Sous l'uid:gid donné (docker/podman : -u ; k8s : setpriv), jamais en root sur le contenu ; root=true : exec root (nouvel essai des outils seulement).
func (e Engine) companionExecArgv(uid, gid int64, root bool, argv ...string) []string {
	name := e.CompanionName()
	if e.B.K8s() {
		a := []string{"exec", "-i", UserPodName(name), "-c", "main", "--"}
		if !root {
			a = append(a, strings.Fields(SetprivPrefix(uid, gid))...)
			a = append(a, "env", "LANG=C.UTF-8")
		}
		return e.kubectl(append(a, argv...)...)
	}
	user := fmt.Sprintf("%d:%d", uid, gid)
	if root {
		user = "0:0"
	}
	return e.cli(append([]string{"exec", "-i", "-u", user, name}, argv...)...)
}

// ── superviseur ────────────────────────────────────────────────────────────

// lifeLock : verrou de cycle de vie avec attentes BORNÉES. Opérations : partagé (plusieurs projets en parallèle) ; recréation, arrêt, suppression : exclusif (drain). Un exclusif en attente
// bloque les nouveaux partagés (pas de famine). Jamais de file illimitée.
type lifeLock struct {
	mu      sync.Mutex
	ops     int
	excl    bool
	pending int
	ch      chan struct{} // fermé et remplacé à chaque changement : réveil de tous les attentes
}

func (l *lifeLock) init() {
	if l.ch == nil {
		l.ch = make(chan struct{})
	}
}

func (l *lifeLock) wake() { close(l.ch); l.ch = make(chan struct{}) }

// wait : attend que try() (appelée sous verrou) réussisse, au plus max, ou jusqu'à ctx.
func (l *lifeLock) wait(ctx context.Context, max time.Duration, try func() bool) error {
	t := time.NewTimer(max)
	defer t.Stop()
	for {
		l.mu.Lock()
		l.init()
		if try() {
			l.mu.Unlock()
			return nil
		}
		ch := l.ch
		l.mu.Unlock()
		select {
		case <-ch:
		case <-t.C:
			return context.DeadlineExceeded
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// RLock : verrou partagé ; ErrCompanionRecreating au bout de max pendant une recréation.
func (l *lifeLock) RLock(ctx context.Context, max time.Duration) error {
	err := l.wait(ctx, max, func() bool {
		if l.excl || l.pending > 0 {
			return false
		}
		l.ops++
		return true
	})
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrCompanionRecreating
	}
	return err
}

func (l *lifeLock) RUnlock() {
	l.mu.Lock()
	l.init()
	l.ops--
	l.wake()
	l.mu.Unlock()
}

// Lock : verrou exclusif — drain : attend la fin des opérations en cours, au plus max. Échec (délai) : rien n'est pris, les opérations en attente reprennent.
func (l *lifeLock) Lock(ctx context.Context, max time.Duration) error {
	l.mu.Lock()
	l.init()
	l.pending++
	l.mu.Unlock()
	err := l.wait(ctx, max, func() bool {
		if l.excl || l.ops > 0 {
			return false
		}
		l.excl = true
		return true
	})
	l.mu.Lock()
	l.pending--
	if err != nil {
		l.wake()
	}
	l.mu.Unlock()
	return err
}

func (l *lifeLock) Unlock() {
	l.mu.Lock()
	l.init()
	l.excl = false
	l.wake()
	l.mu.Unlock()
}

// Ops : opérations en cours (« attente de N opérations en cours »).
func (l *lifeLock) Ops() int { l.mu.Lock(); defer l.mu.Unlock(); return l.ops }

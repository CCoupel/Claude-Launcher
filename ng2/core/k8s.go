package core

import (
	"bytes"
	"claude-launcher-ng2/platform"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"runtime"
	"sort"
	"strings"
	"time"
)

// ── Backend Kubernetes (#45) ──────────────────────────────────────────────
//
// Un projet = un StatefulSet (1 réplique) « clx-<projet>-<empreinte> », dont le
// pod « …-0 » tourne en root (bootstrap) ; les commandes utilisateur passent par
// su vers l'utilisateur créé au bootstrap (kubectl exec n'a pas de -u). Le
// stockage partagé est fait de PVC ReadWriteMany, chacun monté au chemin de sa
// racine partagée (« volumes » : racine → PVC), donc aux mêmes chemins que sur la
// machine du launcher. Labels cl.launcher / cl.backend / cl.ctr (listing),
// annotations cl.project / cl.image (le chemin n'est pas une valeur de label).

func (b BackendConf) K8s() bool { return b.Type == "k8s" }

func (e Engine) kubectl(args ...string) []string {
	if e.B.owned() { // backend d'utilisateur : kubeconfig de SON coffre et namespace déclaré, sinon kubectl n'est pas lancé (S15, S30)
		ka, err := e.B.kubeconfigArgs()
		if err != nil {
			return kubectlRefused(err)
		}
		if e.B.Namespace == "" {
			return kubectlRefused(errors.New("namespace obligatoire pour un backend d'utilisateur"))
		}
		out := append(append(envUnset(), "kubectl"), ka...)
		return append(append(out, "-n", e.B.Namespace), args...)
	}
	out := []string{"kubectl"}
	if (k8sViaServiceAccount(e.B) || e.B.hasKubeconfig()) && os.Getenv("KUBECONFIG") != "" {
		out = []string{"env", "-u", "KUBECONFIG", "kubectl"} // ServiceAccount du pod ou kubeconfig du backend : jamais le kubeconfig de l'environnement
	}
	if e.B.hasKubeconfig() { // kubeconfig du backend (#193) : prioritaire, jamais de repli sur le ServiceAccount
		ka, err := e.B.kubeconfigArgs()
		if err != nil {
			return kubectlRefused(err) // refusé : kubectl n'est pas lancé
		}
		out = append(out, ka...)
	}
	if e.B.Context != "" && !k8sViaServiceAccount(e.B) { // en cluster sans kubeconfig : contexte ignoré (ServiceAccount du pod)
		out = append(out, "--context", e.B.Context)
	}
	return append(append(out, "-n", k8sNamespace(e.B)), args...)
}

func (e Engine) kcmd(args ...string) *exec.Cmd { return e.kcmdD(userCmdTimeout, args...) }

// kcmdD : kcmd avec le délai d (backend d'utilisateur ; sans effet pour l'admin).
func (e Engine) kcmdD(d time.Duration, args ...string) *exec.Cmd {
	return e.newCmd(d, e.kubectl(args...))
}

// k8sName : nom du StatefulSet d'un projet, « <catégorie>-<projet> » ; son pod
// (et hostname, imposé par le StatefulSet) : « <catégorie>-<projet>-0 ».
func k8sName(proj string) string { return CtrName(proj) }

func k8sPod(proj string) string { return k8sName(proj) + "-0" }

// legacyK8sName : StatefulSet d'avant v5.6 (« clx-<projet>-<empreinte> »).
func legacyK8sName(proj string) string {
	return "clx-" + strings.TrimPrefix(legacyCtrName(proj), "cl-")
}

// k8sHas : le StatefulSet existe.
func (e Engine) k8sHas(name string) bool {
	return e.kcmd("get", "statefulset", name, "-o", "name").Run() == nil
}

// CtrRef : ce que vise « exec » pour un projet : son pod (k8s) ou son conteneur.
// k8s : un StatefulSet d'avant v5.6 encore là garde son nom jusqu'à sa migration.
func CtrRef(b BackendConf, proj string) string {
	if b.K8s() {
		if e := (Engine{b}); !e.k8sHas(k8sName(proj)) && e.k8sHas(legacyK8sName(proj)) {
			return legacyK8sName(proj) + "-0"
		}
		return k8sPod(proj)
	}
	return CtrName(proj)
}

// k8sExecArgv : kubectl exec ; en utilisateur, via su (résolu par son uid).
func (e Engine) k8sExecArgv(pod string, root, tty bool, argv ...string) []string {
	a := []string{"exec", "-i"}
	if tty {
		a = append(a, "-t")
	}
	a = append(a, pod, "-c", "main", "--")
	if root {
		return e.kubectl(append(a, argv...)...)
	}
	q := make([]string, len(argv))
	for i, s := range argv {
		q[i] = Shq(s)
	}
	cmd := "exec env LANG=C.UTF-8"
	if tty {
		cmd += " TERM=tmux-256color"
	}
	cmd += " " + strings.Join(q, " ")
	u := CtrUser()
	return e.kubectl(append(a, "sh", "-c", k8sAsUser(u.UID, u.GID, tty), "sh", cmd)...)
}

// k8sAsUser : script sh qui exécute "$1" sous l'utilisateur uid (kubectl exec
// n'a pas de -u). Avec un terminal, setpriv plutôt que su : « su -c » ouvre une
// nouvelle session sans terminal de contrôle, et le client tmux ne reçoit alors
// plus SIGWINCH (fenêtre du projet jamais redimensionnée). su reste le repli
// (image sans setpriv) ; l'environnement posé est celui que su poserait.
func k8sAsUser(uid, gid int, tty bool) string {
	su := fmt.Sprintf(`exec su -s /bin/sh "$(getent passwd %d | cut -d: -f1)" -c "$1"`, uid)
	if !tty {
		return su
	}
	return fmt.Sprintf(`if command -v setpriv >/dev/null 2>&1; then `+
		`u=$(getent passwd %d | cut -d: -f1); h=$(getent passwd %d | cut -d: -f6); `+
		`exec setpriv --reuid=%d --regid=%d --init-groups env HOME="$h" USER="$u" LOGNAME="$u" SHELL=/bin/sh sh -c "$1"; fi; %s`,
		uid, uid, uid, gid, su)
}

// k8sState : phase du pod ("Running"…) et image en place ; "" si absent.
func (e Engine) k8sState(proj string) (phase, image string) {
	phase, image, _, _, _, _ = e.k8sStateFull(k8sName(proj))
	return phase, image
}

// k8sStateFull : phase du pod du StatefulSet name, image, empreintes des
// dossiers « local » et du placement (cl.sched, #60), projet (cl.project), modèle
// de montage (cl.mounts : "v2" depuis v7.0.0, "" avant — #253).
func (e Engine) k8sStateFull(name string) (phase, image, local, sched, project, mounts string) {
	b, err := e.kcmd("get", "statefulset", name, "-o", `jsonpath={.metadata.annotations.cl\.image}|{.metadata.annotations.cl\.local}|{.metadata.annotations.cl\.sched}|{.metadata.annotations.cl\.project}|{.metadata.annotations.cl\.mounts}`).Output()
	if err != nil {
		return "", "", "", "", "", ""
	}
	f := strings.SplitN(strings.TrimSpace(string(b)), "|", 5)
	for len(f) < 5 {
		f = append(f, "")
	}
	image, local, sched, project, mounts = f[0], f[1], f[2], f[3], f[4]
	p, _ := e.kcmd("get", "pod", name+"-0", "-o", "jsonpath={.status.phase}").Output()
	phase = strings.TrimSpace(string(p))
	if phase == "" {
		phase = "Pending"
	}
	return phase, image, local, sched, project, mounts
}

// k8sPodCurrent : le pod porte l'image, les dossiers « local » et le modèle de
// montage attendus, et n'est pas en cours de suppression.
func (e Engine) k8sPodCurrent(pod string, env EnvSpec) bool {
	b, err := e.kcmd("get", "pod", pod, "-o",
		`jsonpath={.metadata.annotations.cl\.image}|{.metadata.annotations.cl\.local}|{.metadata.annotations.cl\.sched}|{.metadata.annotations.cl\.mounts}|{.metadata.deletionTimestamp}`).Output()
	if err != nil {
		return false
	}
	f := strings.SplitN(strings.TrimSpace(string(b)), "|", 5)
	return len(f) == 5 && f[0] == env.Image && f[1] == env.localKey() && f[2] == e.B.schedKey() && f[3] == mountsModel && f[4] == ""
}

func (e Engine) k8sEnsure(proj string, env EnvSpec, log io.Writer) (string, error) {
	if e.B.owned() {
		return e.ensureUser(proj, env, log)
	}
	if err := e.checkShared(proj); err != nil {
		return "", err
	}
	if err := ensureSharedConfig(); err != nil {
		return "", err
	}
	pod := k8sPod(proj)
	phase, image, local, sched, owner, mounts := e.k8sStateFull(k8sName(proj))
	if phase == "" {
		// StatefulSet d'avant v5.6 : gardé tant que son pod tourne à jour (sa
		// session continue), sinon supprimé et recréé sous le nouveau nom
		old := legacyK8sName(proj)
		if lp, li, ll, _, _, _ := e.k8sStateFull(old); lp == "Running" && li == env.Image && ll == env.localKey() {
			fmt.Fprintf(log, "  StatefulSet %s (ancien nom) conservé : renommé %s à sa prochaine ouverture après fermeture\n", old, k8sName(proj))
			return old + "-0", nil
		} else if lp != "" {
			fmt.Fprintf(log, "  ancien StatefulSet %s supprimé : recréé sous le nom %s\n", old, k8sName(proj))
			_ = e.kcmd("delete", "statefulset", old, "--wait=true", "--timeout=60s").Run()
		}
	}
	if phase != "" && owner != "" && owner != RemotePath(proj) {
		return "", fmt.Errorf("StatefulSet %s déjà pris par le projet %s : renommer la catégorie ou le projet", k8sName(proj), owner)
	}
	if phase == "Running" && image == env.Image && local == env.localKey() {
		// placement changé (#60) : jamais appliqué à un pod en marche (le recréer
		// couperait sa session) ; il le sera au prochain démarrage du pod
		if sched != e.B.schedKey() {
			fmt.Fprintf(log, "  placement modifié dans backends.yaml : appliqué au prochain démarrage du pod\n")
		}
		// montages d'avant v7.0.0 (#253, P6) : pod conservé, session intacte ;
		// recréé au modèle restreint à sa prochaine ouverture
		if mounts != mountsModel {
			fmt.Fprintf(log, "  %s\n", OldMountsNote)
		}
		return pod, nil
	}
	if phase == "" {
		fmt.Fprintf(log, "  création du StatefulSet %s (%s)…\n", k8sName(proj), env.Image)
	} else if phase == "Pending" && image == env.Image && local == env.localKey() {
		fmt.Fprintf(log, "  pod arrêté : remise à 1 réplique…\n")
	} else if image != env.Image {
		fmt.Fprintf(log, "  image changée (%s → %s) : pod recréé\n", image, env.Image)
	} else if local != env.localKey() {
		fmt.Fprintf(log, "  dossiers « local » changés : pod recréé\n")
	}
	man, err := e.k8sManifest(proj, env)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	c := e.kcmd("apply", "-f", "-")
	c.Stdin, c.Stdout, c.Stderr = bytes.NewReader(man), &out, &out
	if err := c.Run(); err != nil {
		return "", fmt.Errorf("kubectl apply : %v (%s)", err, strings.TrimSpace(out.String()))
	}
	fmt.Fprintf(log, "  attente du pod %s…\n", pod)
	// le pod peut ne pas exister encore à l'instant de l'apply
	deadline := time.Now().Add(5 * time.Minute)
	for time.Now().Before(deadline) {
		w := e.kcmd("wait", "--for=condition=Ready", "pod/"+pod, "--timeout=20s")
		if b, err := w.CombinedOutput(); err == nil {
			// un pod recréé (image ou dossiers « local » changés) : le pod prêt doit
			// être le NOUVEAU (ses annotations), pas l'ancien encore en arrêt
			if e.k8sPodCurrent(pod, env) {
				return pod, nil
			}
		} else if s := string(b); strings.Contains(s, "ImagePull") || strings.Contains(s, "ErrImage") {
			return "", fmt.Errorf("image %s : %s", env.Image, strings.TrimSpace(s))
		}
		time.Sleep(2 * time.Second)
	}
	ev, _ := e.kcmd("get", "events", "--field-selector", "involvedObject.name="+pod, "-o",
		"jsonpath={range .items[*]}{.reason}: {.message}{\"\\n\"}{end}").Output()
	return "", fmt.Errorf("pod %s pas prêt après 5 min :\n%s", pod, strings.TrimSpace(string(ev)))
}

// mountsModel : valeur de l'annotation cl.mounts du modèle de montage restreint
// (v7.0.0, #253). Un pod sans elle monte les racines des volumes en entier.
const mountsModel = "v2"

// OldMountsNote : avertissement d'un pod en marche à l'ancien modèle de montage.
const OldMountsNote = "Montages d'avant v7.0.0 : fermer puis rouvrir le projet pour les restreindre"

// volumeFor : volume (racine, PVC) qui contient p — la racine la plus longue — et
// le subPath de p dans ce volume (sans « / » initial). Erreur si deux racines
// identiques (après Clean) déclarent des PVC différents.
func (b BackendConf) volumeFor(p string) (root, claim, sub string, ok bool, err error) {
	p = path.Clean(p)
	rs := make([]string, 0, len(b.Volumes))
	for r := range b.Volumes {
		rs = append(rs, r)
	}
	sort.Strings(rs)
	claims := map[string]string{}
	for _, r := range rs {
		cr := path.Clean(r)
		if c, dup := claims[cr]; dup && c != b.Volumes[r] {
			return "", "", "", false, fmt.Errorf("volumes : la racine %s est déclarée avec deux PVC (%s, %s)", cr, c, b.Volumes[r])
		}
		claims[cr] = b.Volumes[r]
	}
	for cr, c := range claims {
		if (p == cr || strings.HasPrefix(p, strings.TrimSuffix(cr, "/")+"/")) && len(cr) > len(root) {
			root, claim, ok = cr, c, true
			sub = strings.TrimPrefix(strings.TrimPrefix(p, cr), "/")
		}
	}
	return root, claim, sub, ok, nil
}

// sharedMounts : volumeMounts (subPath) et volumes PVC des chemins donnés (vus du
// pod), dédupliqués ; un chemin hors de tout volume du backend est refusé.
func (e Engine) sharedMounts(paths ...string) (mounts, vols []map[string]any, err error) {
	roots := make([]string, 0, len(e.B.Volumes))
	for r := range e.B.Volumes {
		roots = append(roots, path.Clean(r))
	}
	sort.Strings(roots)
	vname := map[string]string{} // racine → nom de volume
	seen := map[string]bool{}
	for _, p := range paths {
		root, claim, sub, ok, verr := e.B.volumeFor(p)
		if verr != nil {
			return nil, nil, verr
		}
		if ok && sub == "" {
			// racine de volume = tout le stockage partagé monté : contourne le durcissement #253
			return nil, nil, fmt.Errorf("stockage partagé : %s est la racine du volume %s : monter un sous-dossier (dossier du projet, CLAUDE_CONFIG_DIR), jamais la racine", path.Clean(p), claim)
		}
		if !ok {
			return nil, nil, fmt.Errorf("stockage partagé : %s hors de tout volume du backend %s (%s)", p, e.B.Name, strings.Join(roots, ", "))
		}
		v, have := vname[root]
		if !have {
			for i, r := range roots {
				if r == root {
					v = fmt.Sprintf("shared%d", i)
				}
			}
			vname[root] = v
			vols = append(vols, map[string]any{"name": v, "persistentVolumeClaim": map[string]any{"claimName": claim}})
		}
		mp := path.Clean(p)
		if seen[mp] {
			continue
		}
		seen[mp] = true
		m := map[string]any{"name": v, "mountPath": mp}
		if sub != "" {
			m["subPath"] = sub
		}
		mounts = append(mounts, m)
	}
	return mounts, vols, nil
}

func (e Engine) k8sManifest(proj string, env EnvSpec) ([]byte, error) {
	if e.B.owned() { // constructeur DÉDIÉ : jamais placePod ni withResources (liste blanche fermée, non root)
		return e.userManifest(proj, env)
	}
	// chemins et identité vus du pod (pathmap.go ; Linux : inchangés)
	home := CtrUser().Home
	rp := RemotePath(proj)
	name := k8sName(proj)
	// stockage partagé : seuls le dossier du projet et CLAUDE_CONFIG_DIR sont montés,
	// en subPath de leur volume (#253) — jamais une racine entière
	mounts, vols, err := e.sharedMounts(rp, RemotePath(ClaudeDir()))
	if err != nil {
		return nil, err
	}
	// dossiers « local » : emptyDir du pod, monté par-dessus le dossier du projet
	for i, p := range env.localPaths(proj) {
		v := fmt.Sprintf("local%d", i)
		mounts = append(mounts, map[string]any{"name": v, "mountPath": p})
		vols = append(vols, map[string]any{"name": v, "emptyDir": map[string]any{}})
	}
	labels := map[string]string{"cl.launcher": "ng2", "cl.backend": e.B.Name, "cl.ctr": name}
	ann := map[string]string{"cl.project": rp, "cl.image": env.Image, "cl.local": env.localKey(), "cl.sched": e.B.schedKey(),
		"cl.mounts": mountsModel}
	envs := []map[string]string{{"name": "HOME", "value": home}, {"name": "CLAUDE_CONFIG_DIR", "value": RemotePath(ClaudeDir())},
		{"name": "LANG", "value": "C.UTF-8"}, {"name": "DISABLE_AUTOUPDATER", "value": "1"}}
	m := map[string]any{
		"apiVersion": "apps/v1", "kind": "StatefulSet",
		"metadata": map[string]any{"name": name, "labels": labels, "annotations": ann},
		"spec": map[string]any{
			"replicas": 1, "serviceName": name,
			"selector": map[string]any{"matchLabels": map[string]string{"cl.ctr": name}},
			"template": map[string]any{
				"metadata": map[string]any{"labels": labels, "annotations": ann},
				"spec": map[string]any{
					"terminationGracePeriodSeconds": 10,
					// pas de jeton d'API dans les pods projets (#253) ; « pod » peut le rétablir
					"automountServiceAccountToken": false,
					"containers": []map[string]any{e.B.withResources(map[string]any{
						"name": "main", "image": env.Image, "command": []string{"sh", "-c", pid1},
						"workingDir": rp, "env": envs, "volumeMounts": mounts,
						"securityContext": map[string]any{"runAsUser": 0},
					})},
					"volumes": vols,
				},
			},
		},
	}
	e.B.placePod(m["spec"].(map[string]any)["template"].(map[string]any)["spec"].(map[string]any))
	return json.Marshal(m)
}

// ── Placement des pods (#60) ──────────────────────────────────────────────
//
// spread (défaut : oui) : topologySpreadConstraints par node sur les pods NG2 du
// backend, en ScheduleAnyway — jamais de pod bloqué en Pending quand il y a plus
// de projets que de nodes, et une répartition équilibrée. pod : clés ajoutées
// au spec du pod (resources : au conteneur). Leur empreinte (cl.sched) n'est
// appliquée qu'au démarrage d'un pod arrêté, jamais à une session vivante.

// podKeys : clés admises sous « pod » (le reste du spec est géré par NG2).
var podKeys = map[string]bool{
	"nodeSelector": true, "affinity": true, "tolerations": true, "topologySpreadConstraints": true,
	"priorityClassName": true, "serviceAccountName": true, "automountServiceAccountToken": true,
	"runtimeClassName": true, "schedulerName": true, "nodeName": true, "imagePullSecrets": true,
	"dnsPolicy": true, "dnsConfig": true, "hostAliases": true, "terminationGracePeriodSeconds": true,
	"securityContext": true, "resources": true,
}

func validatePod(pod map[string]any) error {
	var bad []string
	for k := range pod {
		if !podKeys[k] {
			bad = append(bad, k)
		}
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		keys := make([]string, 0, len(podKeys))
		for k := range podKeys {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return fmt.Errorf("pod : clé(s) %s non admise(s) (conteneurs et volumes sont gérés par NG2) ; admises : %s",
			strings.Join(bad, ", "), strings.Join(keys, ", "))
	}
	if _, err := json.Marshal(pod); err != nil {
		return fmt.Errorf("pod : %w", err)
	}
	return nil
}

func (b BackendConf) spread() bool { return b.Spread == nil || *b.Spread }

// spreadConstraint : un pod NG2 de ce backend de plus par node au plus que sur
// le node le moins chargé, sans jamais bloquer.
func (b BackendConf) spreadConstraint() map[string]any {
	return map[string]any{
		"maxSkew": 1, "topologyKey": "kubernetes.io/hostname", "whenUnsatisfiable": "ScheduleAnyway",
		"labelSelector": map[string]any{"matchLabels": map[string]string{"cl.launcher": "ng2", "cl.backend": b.Name}},
	}
}

// placePod : spread et clés « pod » (hors resources) ajoutées au spec du pod.
func (b BackendConf) placePod(spec map[string]any) {
	var tsc []any
	if b.spread() {
		tsc = append(tsc, b.spreadConstraint())
	}
	for k, v := range b.Pod {
		switch k {
		case "resources":
		case "topologySpreadConstraints": // les siennes s'ajoutent à celle de spread
			if l, ok := v.([]any); ok {
				tsc = append(tsc, l...)
			}
		default:
			spec[k] = v
		}
	}
	if len(tsc) > 0 {
		spec["topologySpreadConstraints"] = tsc
	}
}

// withResources : « pod.resources » appliqué au conteneur principal.
func (b BackendConf) withResources(c map[string]any) map[string]any {
	if r, ok := b.Pod["resources"]; ok {
		c["resources"] = r
	}
	return c
}

// schedKey : empreinte du placement (annotation cl.sched).
func (b BackendConf) schedKey() string {
	j, _ := json.Marshal(map[string]any{"spread": b.spread(), "pod": b.Pod})
	h := sha256.Sum256(j)
	return hex.EncodeToString(h[:])[:12]
}

// PlacementText : placement en clair (claude-launcher-ng2 backends).
func (b BackendConf) PlacementText() string {
	t := "répartition par node : non"
	if b.spread() {
		t = "répartition par node : oui"
	}
	if len(b.Pod) > 0 {
		keys := make([]string, 0, len(b.Pod))
		for k := range b.Pod {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		t += " ; pod : " + strings.Join(keys, ", ")
	}
	return t
}

func (e Engine) K8sList() ([]Found, error) {
	b, err := e.kcmd("get", "statefulsets", "-l", "cl.launcher=ng2,cl.backend="+e.B.Name, "-o",
		`jsonpath={range .items[*]}{.metadata.name}|{.spec.replicas}|{.status.readyReplicas}|{.metadata.annotations.cl\.project}|{.metadata.annotations.cl\.mounts}{"\n"}{end}`).Output()
	if err != nil {
		return nil, err
	}
	var out []Found
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		// nom|réplicas voulues|prêtes|projet ; 0 réplique = arrêté (fermeture #50)
		f := strings.SplitN(l, "|", 5)
		if len(f) != 5 || f[3] == "" {
			continue
		}
		out = append(out, Found{Backend: e.B.Name, Name: f[0] + "-0", Project: LocalPath(f[3]), Running: f[2] == "1",
			Failed: f[1] == "1" && f[2] != "1", OldMounts: f[1] == "1" && f[4] != mountsModel})
	}
	return out, nil
}

// K8sNodes : node de chaque pod NG2 du backend (pour « backends »).
func (e Engine) K8sNodes() map[string]string {
	out := map[string]string{}
	b, err := e.kcmd("get", "pods", "-l", "cl.launcher=ng2,cl.backend="+e.B.Name, "-o",
		`jsonpath={range .items[*]}{.metadata.name}|{.spec.nodeName}{"\n"}{end}`).Output()
	if err != nil {
		return out
	}
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if p, n, ok := strings.Cut(l, "|"); ok && n != "" {
			out[p] = n
		}
	}
	return out
}

// k8sReachFix : remède à un cluster injoignable (logique pure). Sous Windows,
// un contexte inconnu vient le plus souvent d'un kubeconfig resté sur le hub
// Linux : kubectl du poste lit %USERPROFILE%\.kube\config (ou KUBECONFIG).
func k8sReachFix(goos, msg string) string {
	fix := "vérifier kubectl config get-contexts / ~/.kube/config"
	if goos == "windows" && strings.Contains(msg, "does not exist") && strings.Contains(msg, "context") {
		fix += " — sous Windows, kubectl lit %USERPROFILE%\\.kube\\config : y copier le ~/.kube/config du hub Linux (ex. depuis WSL : cp ~/.kube/config /mnt/c/Users/<vous>/.kube/config), ou pointer KUBECONFIG vers lui (setx KUBECONFIG \\\\wsl.localhost\\<distribution>\\home\\<vous>\\.kube\\config)"
	}
	return fix
}

// droits exigés du ServiceAccount du pod, dans l'ordre (contracts/launcher-env.md) : verbe, ressource.
var k8sRequiredRights = [][3]string{ // verbe, ressource, sous-ressource (« kubectl auth can-i … --subresource= »)
	{"get", "statefulsets", ""}, {"list", "statefulsets", ""}, {"create", "statefulsets", ""}, {"patch", "statefulsets", ""}, {"delete", "statefulsets", ""},
	{"patch", "statefulsets", "scale"}, {"update", "statefulsets", "scale"},
	{"get", "pods", ""}, {"list", "pods", ""}, {"delete", "pods", ""},
	{"create", "pods", "exec"}, {"get", "pods", "log"},
	{"list", "events", ""},
	{"get", "persistentvolumeclaims", ""},
}

// canIArgs : arguments de « kubectl auth can-i » d'un droit. Une sous-ressource se donne par --subresource : écrite
// « pods/exec », kubectl la lit comme « le pod nommé exec » (faux négatif) ou « le StatefulSet nommé scale » (faux positif).
func canIArgs(r [3]string) []string {
	a := []string{"auth", "can-i", r[0], r[1]}
	if r[2] != "" {
		a = append(a, "--subresource="+r[2])
	}
	return a
}

// rightLabel : « create pods/exec » (affichage).
func rightLabel(r [3]string) string {
	if r[2] != "" {
		return r[0] + " " + r[1] + "/" + r[2]
	}
	return r[0] + " " + r[1]
}

// k8sStepsInCluster : diagnostic d'un backend k8s depuis le pod du launcher (kubectl via le ServiceAccount).
// Pas de « get namespace » (il exigerait un ClusterRole) ; les droits sont contrôlés un par un ; chaque PVC doit
// aussi être monté dans le pod du launcher au chemin déclaré.
func k8sStepsInCluster(b BackendConf, e Engine, ns string, steps []TestStep) []TestStep {
	out, err := runQuiet(15*time.Second, e.kubectl("auth", "can-i", "list", "pods")...)
	if err != nil && strings.TrimSpace(out) != "no" {
		return append(steps, TestStep{Label: "cluster joignable (ServiceAccount du pod)",
			Detail: "cluster injoignable (ServiceAccount du pod) : " + firstLine(out, err),
			Fix:    "vérifier que le pod a un ServiceAccount (automountServiceAccountToken) et que l'API du cluster est joignable depuis le pod"})
	}
	steps = append(steps, TestStep{Label: "cluster joignable, namespace " + ns + " (ServiceAccount du pod)", OK: true})
	if b.Context != "" { // information : le backends.yaml du hub est utilisé tel quel dans le pod
		steps = append(steps, TestStep{Label: "contexte « " + b.Context + " » ignoré", OK: true,
			Detail: "contexte « " + b.Context + " » ignoré : ServiceAccount du pod"})
	}
	missing, unchecked := 0, false
	for _, r := range k8sRequiredRights {
		o, rerr := runQuiet(15*time.Second, e.kubectl(canIArgs(r)...)...)
		lbl := rightLabel(r)
		switch ans := strings.TrimSpace(o); {
		case ans == "yes":
		case ans == "no": // réponse de l'API : le droit manque vraiment
			missing++
			steps = append(steps, TestStep{Label: "droit " + lbl, Detail: "droit manquant : " + lbl,
				Fix: "mettre à jour le Role du chart (helm upgrade) : le ServiceAccount du pod doit pouvoir " + lbl + " dans " + ns})
		default: // l'appel lui-même a échoué (réseau, API, délai) : le droit n'est pas vérifiable, pas forcément absent
			unchecked = true
			steps = append(steps, TestStep{Label: "droit " + lbl, Detail: "droit non vérifiable : " + lbl + " : " + firstLine(o, rerr),
				Fix: "kubectl auth can-i n'a pas répondu : vérifier la joignabilité de l'API depuis le pod, puis relancer le test (les droits restants ne sont pas contrôlés)"})
		}
		if unchecked {
			break // pas 12 × 15 s sur une API injoignable
		}
	}
	if missing == 0 && !unchecked {
		steps = append(steps, TestStep{Label: "droits dans " + ns, OK: true, Detail: "tous les droits du launcher accordés au ServiceAccount"})
	}
	if unchecked {
		return steps // volumes et montages non contrôlés tant que l'API ne répond pas
	}
	steps = k8sVolumeSteps(b, e, ns, steps)
	steps = append(steps, k8sMountedSteps(b, e)...)
	return append(steps, k8sHardeningSteps(b, e)...)
}

// k8sMountedSteps : chaque PVC déclaré est monté dans le pod du launcher au chemin déclaré.
func k8sMountedSteps(b BackendConf, e Engine) []TestStep {
	if len(b.Volumes) == 0 {
		return nil
	}
	self := platform.RealHostName()
	out, err := runQuiet(15*time.Second, e.kubectl("get", "pod", self, "-o", "json")...)
	if err != nil {
		return []TestStep{{Label: "volumes montés dans le pod du launcher", Detail: "pod du launcher illisible (" + self + ") : " + firstLine(out, err),
			Fix: "le Role du chart doit permettre « get pods » ; le nom du pod est celui de la machine (hostname)"}}
	}
	mounted := podMounts(out) // chemin de montage → PVC
	var steps []TestStep
	roots := make([]string, 0, len(b.Volumes))
	for r := range b.Volumes {
		roots = append(roots, r)
	}
	sort.Strings(roots)
	for _, r := range roots {
		pvc := b.Volumes[r]
		label := "PVC " + pvc + " monté dans le pod du launcher"
		if mounted[strings.TrimRight(r, "/")] == pvc {
			steps = append(steps, TestStep{Label: label, OK: true, Detail: r})
		} else {
			steps = append(steps, TestStep{Label: label, Detail: "volume " + pvc + " non monté dans le pod du launcher à " + r,
				Fix: "monter le PVC " + pvc + " à " + r + " dans le pod du launcher (valeurs du chart : rootBase / volumes)"})
		}
	}
	return steps
}

// podMounts : « chemin de montage → claimName » d'un pod (JSON de kubectl get pod -o json).
func podMounts(podJSON string) map[string]string {
	var p struct {
		Spec struct {
			Volumes []struct {
				Name string `json:"name"`
				PVC  *struct {
					Claim string `json:"claimName"`
				} `json:"persistentVolumeClaim"`
			} `json:"volumes"`
			Containers []struct {
				Mounts []struct {
					Name string `json:"name"`
					Path string `json:"mountPath"`
				} `json:"volumeMounts"`
			} `json:"containers"`
		} `json:"spec"`
	}
	out := map[string]string{}
	if json.Unmarshal([]byte(podJSON), &p) != nil {
		return out
	}
	claim := map[string]string{}
	for _, v := range p.Spec.Volumes {
		if v.PVC != nil {
			claim[v.Name] = v.PVC.Claim
		}
	}
	for _, c := range p.Spec.Containers {
		for _, m := range c.Mounts {
			if cl, ok := claim[m.Name]; ok {
				out[strings.TrimRight(m.Path, "/")] = cl
			}
		}
	}
	return out
}

// k8sProblems : kubectl, contexte, namespace, droits, PVC (liés, ReadWriteMany).
func k8sProblems(b BackendConf) []Problem {
	var out []Problem
	for _, st := range k8sSteps(b) {
		if !st.OK && !st.Warn { // un avertissement ne bloque pas le backend (#269)
			out = append(out, Problem{st.Detail, st.Fix})
		}
	}
	return out
}

// k8sSteps : contrôles d'un backend k8s, dans l'ordre (kubectl, namespace,
// droits, volumes déclarés, un PVC par volume). Le premier échec parmi les
// quatre premiers arrête la suite ; chaque PVC est jugé séparément.
func k8sSteps(b BackendConf) []TestStep {
	if _, err := exec.LookPath("kubectl"); err != nil {
		return []TestStep{{Label: "outil requis : kubectl", Detail: "kubectl absent de cette machine",
			Fix: "l'installer (https://kubernetes.io/docs/tasks/tools/) et configurer ~/.kube/config"}}
	}
	steps := []TestStep{{Label: "outil requis : kubectl", OK: true}}
	if b.hasKubeconfig() {
		ks, ok := kubeconfigSteps(b)
		if steps = append(steps, ks...); !ok {
			return steps
		}
	}
	e := Engine{b}
	ns := k8sNamespace(b)
	if k8sViaServiceAccount(b) {
		return k8sStepsInCluster(b, e, ns, steps)
	}
	if out, err := runQuiet(15*time.Second, e.kubectl("get", "namespace", ns, "-o", "name")...); err != nil {
		if strings.Contains(out, "NotFound") || strings.Contains(out, "not found") {
			return append(steps, TestStep{Label: "namespace " + ns, Detail: "namespace " + ns + " absent",
				Fix: "le créer : kubectl" + ctxArg(b) + " create namespace " + ns})
		}
		msg := firstLine(out, err)
		return append(steps, TestStep{Label: "cluster joignable", Detail: "cluster injoignable (contexte « " + b.Context + " ») : " + msg,
			Fix: k8sReachFix(runtime.GOOS, msg)})
	}
	steps = append(steps, TestStep{Label: "cluster joignable, namespace " + ns, OK: true})
	if out, _ := runQuiet(15*time.Second, e.kubectl("auth", "can-i", "create", "statefulsets")...); strings.TrimSpace(out) != "yes" {
		return append(steps, TestStep{Label: "droits dans " + ns, Detail: "droit de créer des StatefulSets refusé dans " + ns,
			Fix: "accorder un rôle (ex. edit) sur le namespace " + ns})
	}
	steps = append(steps, TestStep{Label: "droits dans " + ns, OK: true, Detail: "création de StatefulSets autorisée"})
	steps = k8sVolumeSteps(b, e, ns, steps)
	return append(steps, k8sHardeningSteps(b, e)...)
}

// k8sHardeningSteps (#253) : jeton de ServiceAccount des pods projets (monté
// seulement si « pod.automountServiceAccountToken: true »), puis pods en marche
// au modèle de montage d'avant v7.0.0 (conservés jusqu'à leur réouverture).
func k8sHardeningSteps(b BackendConf, e Engine) []TestStep {
	var steps []TestStep
	if v, ok := b.Pod["automountServiceAccountToken"].(bool); ok && v {
		steps = append(steps, TestStep{Label: "jeton de ServiceAccount des pods projets",
			Detail: "jeton de ServiceAccount monté dans les pods projets (pod.automountServiceAccountToken: true)",
			Fix:    "retirer « automountServiceAccountToken » de pod dans " + BackendsPath() + " : les pods projets n'ont pas besoin de l'API du cluster"})
	} else {
		steps = append(steps, TestStep{Label: "jeton de ServiceAccount des pods projets", OK: true, Detail: "non monté"})
	}
	// sans saut de ligne dans le jsonpath : une entrée « nom|réplicas|cl.mounts » par StatefulSet
	out, err := runQuiet(15*time.Second, e.kubectl("get", "statefulsets", "-l", "cl.launcher=ng2,cl.backend="+b.Name, "-o",
		`jsonpath={range .items[*]}{.metadata.name}|{.spec.replicas}|{.metadata.annotations.cl\.mounts} {end}`)...)
	if err == nil {
		var old []string
		for _, ent := range strings.Fields(out) {
			if f := strings.SplitN(ent, "|", 3); len(f) == 3 && f[1] == "1" && f[2] != mountsModel {
				old = append(old, f[0]+"-0")
			}
		}
		if len(old) > 0 {
			sort.Strings(old)
			steps = append(steps, TestStep{Label: "montages des pods projets", Warn: true,
				Detail: OldMountsNote + " (" + strings.Join(old, ", ") + ")",
				Fix:    "fermer puis rouvrir ces projets : leurs pods sont recréés avec le dossier du projet et CLAUDE_CONFIG_DIR seulement"})
		}
	}
	return steps
}

// k8sVolumeSteps : volumes déclarés puis un PVC par volume (présent, lié, ReadWriteMany) ; chaque PVC est jugé séparément.
func k8sVolumeSteps(b BackendConf, e Engine, ns string, steps []TestStep) []TestStep {
	if len(b.Volumes) == 0 {
		return append(steps, TestStep{Label: "volumes partagés", Detail: "aucun volume partagé déclaré",
			Fix: "« volumes: { /racine/partagée: <pvc ReadWriteMany> } » dans " + BackendsPath()})
	}
	roots := make([]string, 0, len(b.Volumes))
	for r := range b.Volumes {
		roots = append(roots, r)
	}
	sort.Strings(roots)
	for _, r := range roots {
		pvc := b.Volumes[r]
		label := "PVC " + pvc + " (" + r + ")"
		s, err := runQuiet(15*time.Second, e.kubectl("get", "pvc", pvc, "-o", "jsonpath={.status.phase} {.spec.accessModes}")...)
		switch {
		case err != nil:
			steps = append(steps, TestStep{Label: label, Detail: "PVC " + pvc + " (pour " + r + ") absent de " + ns,
				Fix: "créer un PVC ReadWriteMany sur le stockage partagé (ex. MooseFS : PV csi.moosefs.com, volumeAttributes.mfsSubDir = le dossier qui correspond à " + r + ")"})
		case !strings.HasPrefix(s, "Bound"):
			steps = append(steps, TestStep{Label: label, Detail: "PVC " + pvc + " non lié (" + s + ")",
				Fix: "vérifier son PV : kubectl" + ctxArg(b) + " -n " + ns + " describe pvc " + pvc})
		case !strings.Contains(s, "ReadWriteMany"):
			steps = append(steps, TestStep{Label: label, Detail: "PVC " + pvc + " sans ReadWriteMany (" + s + ")",
				Fix: "le recréer en ReadWriteMany : plusieurs pods et la machine du launcher y accèdent"})
		default:
			steps = append(steps, TestStep{Label: label, OK: true, Detail: s})
		}
	}
	return steps
}

func ctxArg(b BackendConf) string {
	if b.hasKubeconfig() {
		f, _ := b.kubeconfigFile()
		a := " --kubeconfig " + f
		if b.Context != "" {
			a += " --context " + b.Context
		}
		return a
	}
	if b.Context != "" && !k8sViaServiceAccount(b) {
		return " --context " + b.Context
	}
	return ""
}

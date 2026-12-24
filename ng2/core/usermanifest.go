package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Constructeur DÉDIÉ du manifeste k8s et de l'argv docker/podman d'un projet d'UTILISATEUR (LOT-3.2 E2, sécurité T1…T11 : liste blanche
// fermée). Il ne réutilise NI placePod, NI withResources, NI les clés « pod » du backend, NI l'argv du backend de l'admin : seuls les
// champs ci-dessous existent, tout le reste est absent. Pods et conteneurs NON root (2000:2000 par défaut), jamais 0.

// UsersRunAsUIDVar, UsersRunAsGIDVar : users.runAs.uid / gid posés par le chart ; défaut 2000:2000.
const (
	UsersRunAsUIDVar = "CL_USERS_RUN_AS_UID"
	UsersRunAsGIDVar = "CL_USERS_RUN_AS_GID"
)

const defaultRunAs = 2000

// UserRunAs : identité des conteneurs de projet d'un utilisateur — chart, jamais 0 (valeur invalide : défaut).
func UserRunAs() (uid, gid int64) {
	uid, gid = defaultRunAs, defaultRunAs
	if u, err := strconv.ParseInt(strings.TrimSpace(os.Getenv(UsersRunAsUIDVar)), 10, 64); err == nil && validID(u) {
		uid = u
	}
	if g, err := strconv.ParseInt(strings.TrimSpace(os.Getenv(UsersRunAsGIDVar)), 10, 64); err == nil && validID(g) {
		gid = g
	}
	return uid, gid
}

// validID : identifiant d'utilisateur ou de groupe admis pour un conteneur d'utilisateur (jamais 0).
func validID(n int64) bool { return n >= 1 && n <= 4294967294 }

// runAs : identité d'un projet de ce backend — run_as du backend, sinon le réglage du chart, jamais root.
func (b BackendConf) runAs() (uid, gid int64) {
	ok := func(r *RunAsConf) bool { return r != nil && validID(r.UID) && validID(r.GID) }
	if b.user && ok(b.RunAs) { // B : backend propre de l'identité
		return b.RunAs.UID, b.RunAs.GID
	}
	if b.usr != nil && ok(b.usr.RunAs) { // U : Mes paramètres, tous les backends de l'identité (P4 : plateforme comprise)
		return b.usr.RunAs.UID, b.usr.RunAs.GID
	}
	if ok(b.RunAs) { // backend de la plateforme : sa valeur est un défaut (P), sous U
		return b.RunAs.UID, b.RunAs.GID
	}
	return UserRunAs() // chart (P)
}

var (
	userSegRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)
	// image : référence de dépôt en minuscules (registre[:port]/chemin), étiquette facultative, condensé sha256 facultatif (64 hex)
	userImageRE = regexp.MustCompile(`^(?:[a-z0-9]+(?:[._-][a-z0-9]+)*(?::[0-9]+)?/)?[a-z0-9]+(?:[._-][a-z0-9]+)*(?:/[a-z0-9]+(?:[._-][a-z0-9]+)*)*(?::[A-Za-z0-9_][A-Za-z0-9_.-]{0,127})?(?:@sha256:[a-f0-9]{64})?$`)
	userCtrRE   = regexp.MustCompile(`^cl-[a-z0-9][a-z0-9-]{0,59}$`)
)

// userProj : « /space/PROJETS/<catégorie>/<projet> » (chemin vu du conteneur) → catégorie et projet ; tout autre chemin est refusé.
func userProj(proj string) (cat, name string, err error) {
	rest, ok := strings.CutPrefix(proj, "/space/PROJETS/")
	if !ok {
		return "", "", errors.New("projet : chemin /space/PROJETS/<catégorie>/<projet> attendu")
	}
	p := strings.Split(rest, "/")
	if len(p) != 2 || !userSegRE.MatchString(p[0]) || !userSegRE.MatchString(p[1]) || p[0] == ".." || p[1] == ".." {
		return "", "", errors.New("projet : catégorie et nom simples attendus (lettres, chiffres, « . », « _ », « - »)")
	}
	return p[0], p[1], nil
}

// CheckUserImage : référence d'image admise pour un projet d'utilisateur — jamais un drapeau, un espace ni un caractère de shell.
func CheckUserImage(image string) error {
	if len(image) > 255 || !userImageRE.MatchString(image) {
		return errors.New("image refusée : référence d'image simple attendue (registre/nom:étiquette ou @sha256:…)")
	}
	return nil
}

// UserObjName : nom de l'objet (StatefulSet, conteneur) d'un projet d'utilisateur — « cl-<8 hex du condensé de l'uid>-<catégorie>-<projet> »,
// DNS-1123, 63 caractères au plus : deux utilisateurs ne se confondent jamais (T9).
func UserObjName(uid, cat, proj string) string {
	h := sha256.Sum256([]byte(uid))
	return "cl-" + hex.EncodeToString(h[:4]) + "-" + dnsSlug(cat, 20, "projets") + "-" + dnsSlug(proj, 30, "projet")
}

// userCommon : contrôles communs aux deux constructeurs.
func (e Engine) userCommon(proj string, env EnvSpec) (cat, name string, err error) {
	if !e.B.owned() || e.B.uid == "" {
		return "", "", errors.New("backend d'utilisateur attendu")
	}
	if cat, name, err = userProj(proj); err != nil {
		return "", "", err
	}
	if err := CheckUserImage(env.Image); err != nil {
		return "", "", err
	}
	if len(env.Mounts) > 0 || len(env.Local) > 0 { // montages hôte et dossiers « local » : jamais pour un utilisateur
		return "", "", errors.New("env.yaml : « mounts » et « local » ne sont pas admis sur un backend d'utilisateur")
	}
	return cat, name, nil
}

// userLabels : étiquettes d'un objet de projet d'utilisateur (cl.user, cl.category, cl.project : base de la découverte, §5).
func (e Engine) userLabels(obj, cat, name string) map[string]string {
	return map[string]string{"cl.launcher": "ng2", "cl.backend": e.B.Name, "cl.user": e.B.uid, "cl.category": cat, "cl.project": name, "cl.ctr": obj}
}

// userPodOptions : défauts du backend admis pour le pod — resources, nodeSelector, affinity SEULEMENT (liste blanche fermée).
func (e Engine) userPodOptions(spec, ctr map[string]any) {
	for k, v := range e.B.Pod {
		switch k {
		case "resources":
			ctr["resources"] = v
		case "nodeSelector", "affinity":
			spec[k] = v
		}
	}
	if r, _ := e.B.effectivePodResources(ResSet{}); r != nil { // U sous B (#438) ; sans U, la valeur du backend telle quelle (RS1)
		ctr["resources"] = r
	}
}

// userManifest : StatefulSet d'un projet d'utilisateur. PVC DÉCLARÉ monté en subPath (dossier du projet et .claude), jamais la racine ;
// aucun PVC créé ; non root ; securityContext durci ; environnement et commande fixés par le launcher.
func (e Engine) userManifest(proj string, env EnvSpec) ([]byte, error) {
	return e.userManifestN(proj, env, 1)
}

// userManifestN : userManifest avec le nombre de répliques voulu (0 : projet créé arrêté).
func (e Engine) userManifestN(proj string, env EnvSpec, replicas int) ([]byte, error) {
	cat, name, err := e.userCommon(proj, env)
	if err != nil {
		return nil, err
	}
	if !dnsLabelRE.MatchString(e.B.PVC) || !dnsLabelRE.MatchString(e.B.Namespace) {
		return nil, errors.New("backend k8s d'utilisateur : namespace et pvc obligatoires")
	}
	projSub, err := ProjectSub(e.B.uid, cat, name)
	if err != nil {
		return nil, err
	}
	claudeSub, _ := ClaudeSub(e.B.uid)
	obj := UserObjName(e.B.uid, cat, name)
	uid, gid := e.B.runAs()
	labels := e.userLabels(obj, cat, name)
	labels[userUIDLabel], labels[userResLabel] = fmt.Sprintf("%d-%d", uid, gid), "1"                                                                                           // #438 : uid appliqué à l'objet ; projet de la v8.2.4 (hérite de tout)
	labels[userBootLabel] = userBootVersion                                                                                                                                    // marqueurs du démarrage propres au conteneur (#318) : lu par le launcher sur le pod
	ann := map[string]string{"cl.image": env.Image, "cl.mounts": mountsModel, "cl.boot": bootHash(UserBootstrapScript(int(uid), int(gid))), "cl.env": UserEnvFingerprint(env)} // cl.env : empreinte de l'environnement à la création (informatif ; le marqueur env-fp du conteneur fait foi)
	sec := e.B.secProfile()
	ann["cl.sec"] = sec.Fingerprint() // droits du conteneur (#436) : empreinte du profil posé (absente = base)
	tmplAnn, appArmorCtx := ann, map[string]any(nil)
	if sec.AppArmor == SecUnconfined { // AppArmor désactivé : champ du conteneur (API >= 1.30), sinon annotation du pod ; jamais les deux
		if e.apparmorField() {
			appArmorCtx = map[string]any{"type": SecUnconfined}
		} else {
			tmplAnn = map[string]string{}
			for k, v := range ann {
				tmplAnn[k] = v
			}
			tmplAnn[apparmorAnnotation] = "unconfined"
		}
	}
	envs := []map[string]string{{"name": "HOME", "value": "/space/.claude/home"}, {"name": "CLAUDE_CONFIG_DIR", "value": "/space/.claude"},
		{"name": "XDG_CONFIG_HOME", "value": "/space/.claude/home/.config"}, {"name": "LANG", "value": "C.UTF-8"}, {"name": "DISABLE_AUTOUPDATER", "value": "1"}}
	ctr := map[string]any{
		"name": "main", "image": env.Image, "command": []string{"sh", "-c", UserBootstrapScript(int(uid), int(gid))}, "workingDir": proj, "env": envs,
		"volumeMounts": []map[string]any{
			{"name": "space", "mountPath": proj, "subPath": projSub},
			{"name": "space", "mountPath": "/space/.claude", "subPath": claudeSub},
		},
		"securityContext": map[string]any{
			// démarrage ROOT pour le bootstrap seulement (D3 révisée) : paquets, chown unique du stockage, puis setpriv définitif vers uid:gid ;
			// runAsNonRoot n'est PAS posé (le profil PodSecurity « restricted » refuse root : baseline requise)
			"runAsUser": 0, "allowPrivilegeEscalation": true, // sudo (P5', #330) : le profil PodSecurity baseline l'admet ; no_new_privs retiré
			"capabilities":           map[string]any{"drop": []string{"ALL"}, "add": sec.AllCaps()}, // les cinq de la base puis le profil (#436)
			"seccompProfile":         map[string]any{"type": sec.Canon().Seccomp},
			"privileged":             false,
			"readOnlyRootFilesystem": false,
		},
	}
	if appArmorCtx != nil {
		ctr["securityContext"].(map[string]any)["appArmorProfile"] = appArmorCtx
	}
	spec := map[string]any{
		"terminationGracePeriodSeconds": 10, "automountServiceAccountToken": false, "enableServiceLinks": false,
		"containers": []map[string]any{ctr},
		"volumes":    []map[string]any{{"name": "space", "persistentVolumeClaim": map[string]any{"claimName": e.B.PVC}}},
	}
	e.userPodOptions(spec, ctr)
	m := map[string]any{
		"apiVersion": "apps/v1", "kind": "StatefulSet",
		"metadata": map[string]any{"name": obj, "labels": labels, "annotations": ann},
		"spec": map[string]any{
			"replicas": replicas, "serviceName": obj,
			"selector": map[string]any{"matchLabels": map[string]string{"cl.ctr": obj}},
			"template": map[string]any{"metadata": map[string]any{"labels": labels, "annotations": tmplAnn}, "spec": spec},
		},
	}
	return json.Marshal(m)
}

// userRunArgs : argv « docker run » d'un projet d'utilisateur — volume nommé DÉCLARÉ monté en sous-chemins <identité>/PROJETS/<cat>/<projet> et <identité>/.claude (jamais le volume entier ni un montage de l'hôte),
// démarrage root, toutes capacités retirées puis les cinq (sudo à la demande, #330) ; aucune option libre, aucune valeur de l'utilisateur interprétée.
func (e Engine) userRunArgs(name, proj string, env EnvSpec) ([]string, error) {
	return e.userRunArgsOpts(name, proj, env, e.userDefaultOptions().Args())
}

// userDefaultOptions : options conteneur par défaut (valeurs proposées) — surchargées par celles du projet.
func (e Engine) userDefaultOptions() ContainerOptions {
	return e.B.effectiveContainerOptions(ResSet{}) // P (valeurs proposées) sous U : sans réglage, les mêmes valeurs qu'avant (RS1)
}

// userRunArgsOpts : userRunArgs avec les options du conteneur (--cpus=… déjà validées par ParseContainerOptions), avant l'image.
func (e Engine) userRunArgsOpts(name, proj string, env EnvSpec, opts []string) ([]string, error) {
	cat, pname, err := e.userCommon(proj, env)
	if err != nil {
		return nil, err
	}
	if !userCtrRE.MatchString(name) {
		return nil, errors.New("nom de conteneur invalide")
	}
	if !volumeNameRE.MatchString(e.B.Volume) {
		return nil, errors.New("backend docker d'utilisateur : volume obligatoire")
	}
	projSub, err := ProjectSub(e.B.uid, cat, pname)
	if err != nil {
		return nil, err
	}
	claudeSub, _ := ClaudeSub(e.B.uid)
	sp := "volume-subpath="
	if e.B.engine() == "podman" {
		sp = "subpath="
	}
	uid, gid := e.B.runAs()
	l := e.userLabels(name, cat, pname)
	// « create » puis « start » (contrat §5 bis) ; options en --opt=valeur, volume nommé par --mount=type=volume ; jamais « -v », jamais de
	// montage de l'hôte ; aucune valeur de l'utilisateur n'est un argument séparé qui pourrait se lire comme un drapeau
	args := []string{"create", "--name=" + name, "--hostname=" + dnsSlug(pname, 30, "projet"),
		"--label=cl.launcher=ng2", "--label=" + userBootLabel + "=" + userBootVersion, "--label=cl.backend=" + l["cl.backend"], "--label=cl.user=" + l["cl.user"],
		"--label=cl.category=" + cat, "--label=cl.project=" + pname, "--label=cl.image=" + env.Image, "--label=cl.env=" + UserEnvFingerprint(env), "--label=cl.created=" + time.Now().UTC().Format("20060102T150405Z"),
		"--label=" + userUIDLabel + "=" + fmt.Sprintf("%d-%d", uid, gid), "--label=" + userResLabel + "=1", // #438 : uid appliqué à l'objet ; projet de la v8.2.4 (hérite de tout)
		"--mount=type=volume,src=" + e.B.Volume + ",dst=" + proj + "," + sp + projSub, "--mount=type=volume,src=" + e.B.Volume + ",dst=/space/.claude," + sp + claudeSub, "--workdir=" + proj,
		"-e", "HOME=/space/.claude/home", "-e", "CLAUDE_CONFIG_DIR=/space/.claude", "-e", "XDG_CONFIG_HOME=/space/.claude/home/.config",
		"-e", "LANG=C.UTF-8", "-e", "DISABLE_AUTOUPDATER=1",
		// démarrage ROOT (bootstrap) : capacités minimales, passage définitif à uid:gid par setpriv ; « --user » seulement sur chaque exec
		"--cap-drop=ALL"}
	if ownerRE.MatchString(e.B.prevOwner) { // #438 : changement d'uid signalé par le launcher (jamais une saisie) ; le script le revalide
		args = append(args, "-e", "CL_PREV_OWNER="+e.B.prevOwner)
	}
	sec := e.B.secProfile() // droits du conteneur (#436) : les cinq de la base puis le profil effectif de l'identité
	for _, c := range sec.AllCaps() {
		args = append(args, "--cap-add="+c) // UNE option par capacité : docker et podman refusent une liste ; pas de no-new-privileges (sudo, P5', #330)
	}
	args = append(args, secOptArgs(sec)...)
	args = append(args, opts...)
	return append(args, env.Image, "sh", "-c", UserBootstrapScript(int(uid), int(gid))), nil
}

// UserPodName : le pod d'un projet k8s d'utilisateur d'après le nom de son objet — « kubectl exec » vise un POD, jamais le StatefulSet : un nom logique (cl-<hash>-<cat>-<projet>,
// ObjectName) reçoit le suffixe « -0 » de la réplique unique ; un nom de pod (« …-0 », issu de la découverte ou de l'ouverture) est gardé. UN SEUL point de résolution : tout
// exec d'un backend d'utilisateur passe par userExecArgv. Limite : un projet dont le NOM finit par « -0 » est pris pour un pod déjà résolu.
func UserPodName(name string) string {
	if strings.HasSuffix(name, "-0") {
		return name
	}
	return name + "-0"
}

// userExecArgv : exec dans le conteneur d'un projet d'utilisateur, TOUJOURS sous l'uid du traitement. docker/podman : « exec --user=<uid>:<gid> » ;
// k8s : « kubectl exec … -- setpriv … env … <argv> » (positionnel, aucun shell, aucun repli sur su ni sur --init-groups).
func (e Engine) userExecArgv(name string, tty bool, argv ...string) []string {
	uid, gid, uok := e.execUID(strings.TrimSuffix(name, "-0")) // #438 (RS4) : l'uid APPLIQUÉ à l'objet, jamais l'uid désiré
	if !uok {                                                  // I1 : illisible → la commande échoue avec un message nommé (rien ne s'exécute sous un autre uid)
		fail := []string{"sh", "-c", "echo '" + errUIDUnreadable + "' >&2; exit 1"}
		if e.B.K8s() {
			return e.kubectl(append([]string{"exec", UserPodName(name), "-c", "main", "--"}, fail...)...)
		}
		return e.cli(append([]string{"exec", name}, fail...)...)
	}
	if e.B.K8s() {
		a := []string{"exec", "-i"}
		if tty {
			a = append(a, "-t")
		}
		for i, x := range argv {
			if x == "/etc/cl-tmux.conf" {
				argv = append([]string(nil), argv...)
				argv[i] = UserTmuxConf
			}
		}
		a = append(a, UserPodName(name), "-c", "main", "--")
		a = append(a, strings.Fields(SetprivPrefix(uid, gid))...)
		a = append(a, "env")
		a = append(a, userEnvPairs...)
		a = append(a, "LANG=C.UTF-8")
		if tty {
			a = append(a, "TERM=tmux-256color")
		}
		return e.kubectl(append(a, argv...)...)
	}
	a := []string{"exec", "-i", "--user=" + fmt.Sprintf("%d:%d", uid, gid)}
	if tty {
		a = []string{"exec", "-i", "-t", "--user=" + fmt.Sprintf("%d:%d", uid, gid), "-e", "TERM=tmux-256color"}
	}
	a = append(a, "-e", "LANG=C.UTF-8")
	for _, kv := range userEnvPairs { // docker exec n'hérite pas de l'environnement posé au démarrage du processus 1
		a = append(a, "-e", kv)
	}
	for i, x := range argv { // conf tmux du projet : dans le stockage de l'utilisateur (aucun /etc écrit par l'uid)
		if x == "/etc/cl-tmux.conf" {
			argv = append([]string(nil), argv...)
			argv[i] = UserTmuxConf
		}
	}
	return e.cli(append(append(a, name), argv...)...)
}

// RunAsValues : identité du traitement d'un projet de ce backend (run_as du backend, sinon le réglage du chart).
func (b BackendConf) RunAsValues() (uid, gid int64) { return b.runAs() }

// bootHash : empreinte courte du script de démarrage (bootstrap root) d'un projet — notée dans l'objet pour détecter qu'il vient d'une version plus ancienne du launcher.
func bootHash(script string) string {
	h := sha256.Sum256([]byte(script))
	return hex.EncodeToString(h[:6])
}

// userBootOutdated : l'objet du projet a-t-il été créé par une définition de démarrage antérieure (gh, sudo requis : label cl.boot ≠ version courante ; k8s : annotation cl.boot ≠ empreinte du
// script courant) ? running : il a un pod / conteneur en marche (k8s : réplique ≠ 0 ; docker/podman : State.Running). ok faux : illisible (jamais de mise à niveau sur un doute).
func (e Engine) userBootOutdated(obj string) (outdated, running, ok bool) {
	if e.B.K8s() {
		uid, gid, uok := e.execUID(obj) // #438 : le script de l'uid APPLIQUÉ à l'objet (un changement d'uid se traite par applyUserOwner, pas comme une définition périmée)
		if !uok {
			return false, false, false
		}
		want := bootHash(UserBootstrapScript(int(uid), int(gid)))
		out, err := e.output(e.kcmd("get", "statefulset", obj, "-o", `jsonpath={.metadata.annotations.cl\.boot}|{.spec.replicas}|{.spec.template.metadata.labels.cl\.boot}`), 256)
		if err != nil {
			return false, false, false
		}
		cur, rest, _ := strings.Cut(strings.TrimSpace(string(out)), "|")
		rep, lab, _ := strings.Cut(rest, "|")
		if v, aerr := strconv.Atoi(lab); aerr == nil && v > bootVersionNum() { // créé par une version plus récente : jamais de retour en arrière
			return false, rep != "0" && rep != "", true
		}
		return cur != want, rep != "0" && rep != "", true
	}
	out, err := e.output(e.cmdD(userReadTimeout, "inspect", "-f", `{{index .Config.Labels "`+userBootLabel+`"}}|{{.State.Running}}`, obj), 256)
	if err != nil {
		return false, false, false
	}
	cur, run, found := strings.Cut(strings.TrimSpace(string(out)), "|")
	if !found { // forme inattendue (ancien moteur) : le label seul
		cur, run = strings.TrimSpace(string(out)), ""
	}
	v, aerr := strconv.Atoi(cur)
	return aerr != nil || v < bootVersionNum(), run == "true", true // un label plus récent (launcher plus ancien) n'est jamais « mis à niveau » vers un script plus ancien
}

func bootVersionNum() int { n, _ := strconv.Atoi(userBootVersion); return n }

// patchUserBootstrap (k8s) : le gabarit du StatefulSet reçoit le script courant, le label cl.boot et allowPrivilegeEscalation: true (sudo, #330). Rend vrai si le patch est appliqué.
func (e Engine) patchUserBootstrap(obj string, log io.Writer) bool {
	uid, gid, uok := e.execUID(obj) // #438 : l'uid appliqué à l'objet (un autre uid : applyUserOwner)
	if !uok {
		return false
	}
	script := UserBootstrapScript(int(uid), int(gid))
	want := bootHash(script)
	patch, _ := json.Marshal(map[string]any{
		"metadata": map[string]any{"annotations": map[string]string{"cl.boot": want}},
		"spec": map[string]any{"template": map[string]any{
			"metadata": map[string]any{"annotations": map[string]string{"cl.boot": want}, "labels": map[string]string{userBootLabel: userBootVersion}},
			"spec": map[string]any{"containers": []map[string]any{{"name": "main", "command": []string{"sh", "-c", script},
				"securityContext": map[string]any{"allowPrivilegeEscalation": true}}}}, // sudo (#330) : la définition antérieure interdisait tout regain de privilèges
		}},
	})
	if perr := e.kcmd("patch", "statefulset", obj, "-p", string(patch)).Run(); perr != nil {
		fmt.Fprintf(log, "  \033[33m⚠ mise à jour du script de démarrage impossible : les outils fournis par le démarrage peuvent manquer\033[0m\n")
		return false
	}
	return true
}

// refreshUserBootstrap : un projet k8s ARRÊTÉ dont le StatefulSet porte une définition de démarrage antérieure (annotation cl.boot absente ou différente) reçoit la définition courante AVANT
// d'être démarré (patch du gabarit — script, label, allowPrivilegeEscalation —, sans redémarrage puisqu'il n'a aucune réplique). Un projet en marche est traité par upgradeUserBoot
// (question si une session existe). docker/podman : la définition d'un conteneur ne se change pas (recréation, upgradeUserBoot).
func (e Engine) refreshUserBootstrap(obj string, log io.Writer) {
	if !e.B.K8s() {
		return
	}
	outdated, running, ok := e.userBootOutdated(obj)
	if !ok || !outdated {
		return
	}
	if running { // la mise à niveau (question si une session existe) est faite par upgradeUserBoot ; ici seulement le rappel d'un refus
		fmt.Fprintf(log, "  \033[33m⚠ %s\033[0m\n", e.upgradeNoticeFor(obj))
		return
	}
	e.patchUserBootstrap(obj, log)
}

// userUpgradeNotice : bandeau d'un conteneur antérieur dont la mise à niveau a été refusée (§8).
const userUpgradeNoticeV3 = "environnement du projet non appliqué : le conteneur doit d'abord être mis à niveau (Ferme puis Ouvre le projet)"

// userBootNum : version (label cl.boot) de l'objet ; 0 si absente ou illisible.
func (e Engine) userBootNum(obj string) int { n, _ := e.userBootNumOK(obj); return n }

// userBootNumOK : ok faux quand la lecture a échoué (version inconnue, jamais confondue avec « 0 »).
func (e Engine) userBootNumOK(obj string) (int, bool) {
	var out []byte
	var err error
	if e.B.K8s() {
		out, err = e.output(e.kcmd("get", "statefulset", obj, "-o", `jsonpath={.spec.template.metadata.labels.cl\.boot}`), 64)
	} else {
		out, err = e.output(e.cmdD(userReadTimeout, "inspect", "-f", `{{index .Config.Labels "`+userBootLabel+`"}}`, obj), 64)
	}
	if err != nil {
		return 0, false
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return n, true
}

// upgradeNoticeFor / upgradeQuestionFor : textes selon la version du conteneur (cl.boot 3 : gh et sudo présents, pas de phase env).
func (e Engine) upgradeNoticeFor(obj string) string {
	switch e.userBootNum(obj) {
	case 4:
		return userUpgradeNoticeV4
	case 3:
		return userUpgradeNoticeV3
	}
	return userUpgradeNotice
}

// userUpgradeNoticeV4 : cl.boot=4 (gh, sudo, phase env, paquets, setup présents) : seul le démarrage « fichiers seulement » manque ; en phase env l'environnement est déposé quand même, sinon un environnement modifié n'est pas appliqué (bandeau à l'ouverture).
const userUpgradeNoticeV4 = "mise à niveau du conteneur reportée (réglages d'un projet fermé indisponibles) : Ferme puis Ouvre le projet"

func (e Engine) upgradeQuestionFor(obj string) string {
	if e.userBootNum(obj) == 4 {
		return "Le conteneur a été créé par une version antérieure du démarrage (sans le démarrage « fichiers seulement »). Le mettre à niveau maintenant ? La session en cours sera fermée. [o/N] "
	}
	if e.userBootNum(obj) == 3 {
		return "Le conteneur a été créé par une version antérieure du démarrage (paquets et setup du projet non appliqués au démarrage). Le mettre à niveau maintenant ? La session en cours sera fermée. [o/N] "
	}
	return "Le conteneur a été créé par une version antérieure du démarrage (sans gh ni sudo). Le mettre à niveau maintenant ? La session en cours sera fermée. [o/N] "
}

const userUpgradeNotice = "gh absent : Ferme puis Ouvre le projet pour terminer son démarrage (conteneur créé par une version antérieure du démarrage : gh et sudo manquent)"

// upgradeUserBoot : (#327, #NEW-A) un conteneur EN MARCHE créé par une définition de démarrage antérieure (sans gh ni sudo) est mis à niveau à l'ouverture. Sans session : sans question
// (k8s : patch du gabarit puis nouveau pod ; docker/podman : recréation P27, mêmes labels et même volume, retour arrière). Avec session : « [o/N] » — pas d'entrée ou autre réponse = non, rien ne change
// et le bandeau est rendu. Un projet arrêté n'est pas traité ici (k8s : refreshUserBootstrap ; docker/podman arrêté : recréé sans question, aucune session). Seulement l'objet de l'appelant.
func (e Engine) upgradeUserBoot(cat, name string, a Asker, log io.Writer) (notices []string) {
	obj := e.ObjectName(cat, name)
	if e.ownerOf(obj) != nil {
		return nil
	}
	outdated, running, ok := e.userBootOutdated(obj)
	if !ok || !outdated {
		return nil
	}
	if e.B.K8s() && !running {
		return nil // refreshUserBootstrap (ensureUser)
	}
	session := e.HasSession(obj) // un exec n'aboutit que sur un conteneur en marche
	if !session && running && e.Exec(obj, false, nil, io.Discard, "true") != nil {
		session = true // état illisible (exec impossible) : une session est POSSIBLE → question, jamais de suppression silencieuse
	}
	running = running || session
	if session {
		if a.Out == nil || a.In == nil {
			return []string{e.upgradeNoticeFor(obj)}
		}
		if r := a.ask(e.upgradeQuestionFor(obj)); r != "o" && r != "y" {
			return []string{e.upgradeNoticeFor(obj)}
		}
	} else {
		fmt.Fprintf(log, "  conteneur créé par une version antérieure du démarrage : mise à niveau\n")
	}
	if e.B.K8s() {
		if !e.patchUserBootstrap(obj, log) {
			return []string{e.upgradeNoticeFor(obj)}
		}
		_ = e.kcmd("delete", "pod", UserPodName(obj), "--wait=false").Run() // pas d'attente du renouvellement progressif : le nouveau pod démarre tout de suite avec la définition courante
		return nil
	}
	if err := e.recreateUserCtr(cat, name, obj, running, log); err != nil {
		fmt.Fprintf(log, "  \033[33m⚠ mise à niveau impossible : %s\033[0m\n", ScrubMessage(err.Error()))
		return []string{e.upgradeNoticeFor(obj)}
	}
	return nil
}

// recreateUserCtr : recrée un conteneur docker/podman (déroulé P27) avec la définition courante — image du conteneur actuel (illisible : abandon) et ses options (cpus, mémoire, pids, shm ; illisibles : défauts du backend, dits), mêmes labels d'identité, même volume.
func (e Engine) recreateUserCtr(cat, name, obj string, running bool, log io.Writer) error {
	return e.recreateUserCtrWith(cat, name, obj, running, log, nil)
}

// recreateUserCtrWith : recreateUserCtr avec une préparation (beforeStart) du conteneur créé avant son démarrage.
func (e Engine) recreateUserCtrWith(cat, name, obj string, running bool, log io.Writer, beforeStart func(name string) error) error {
	img, err := e.output(e.cmdD(userReadTimeout, "inspect", "-f", "{{.Config.Image}}", obj), maxSmallOut)
	image := strings.TrimSpace(string(img))
	if err != nil || CheckUserImage(image) != nil {
		return errors.New("image du conteneur illisible : rien n'est recréé (l'image du projet n'est jamais remplacée par celle par défaut)")
	}
	co := e.userDefaultOptions()
	if eff, ok := e.effectiveCtrOptions(cat, name, obj); ok { // #438 : valeurs EFFECTIVES (J, B, U, P), jamais celles de l'ancien conteneur (qui perdaient gpus)
		co = eff
	} else if v, verr := e.UserProjectValues(cat, name); verr != nil {
		fmt.Fprintf(log, "  \033[33m⚠ options du conteneur (cpus, mémoire…) illisibles : valeurs par défaut du backend appliquées au nouveau conteneur\033[0m\n")
	} else if c, ps := ParseContainerOptionsFor(e.B.Type, ContainerRaw{Cpus: v["cpus"], Memory: v["memory"], PidsLimit: v["pids_limit"], ShmSize: v["shm_size"], Gpus: v["gpus"]}); len(ps) > 0 {
		fmt.Fprintf(log, "  \033[33m⚠ options du conteneur invalides : valeurs par défaut du backend appliquées au nouveau conteneur\033[0m\n")
	} else {
		co = c
	}
	args, err := e.RecreateArgs(cat, name, image, co)
	if err != nil {
		return err
	}
	return e.recreateContainer(obj, args, e.RecreateToken(obj, args), running, time.Now(), beforeStart)
}

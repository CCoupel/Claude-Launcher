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
	if r := b.RunAs; r != nil && validID(r.UID) && validID(r.GID) {
		return r.UID, r.GID
	}
	return UserRunAs()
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
	if !e.B.user || e.B.uid == "" {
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
	obj := UserObjName(e.B.uid, cat, name)
	uid, gid := e.B.runAs()
	labels := e.userLabels(obj, cat, name)
	labels[userBootLabel] = userBootVersion // marqueurs du démarrage propres au conteneur (#318) : lu par le launcher sur le pod
	ann := map[string]string{"cl.image": env.Image, "cl.mounts": mountsModel, "cl.boot": bootHash(UserBootstrapScript(int(uid), int(gid)))}
	envs := []map[string]string{{"name": "HOME", "value": "/space/.claude/home"}, {"name": "CLAUDE_CONFIG_DIR", "value": "/space/.claude"},
		{"name": "XDG_CONFIG_HOME", "value": "/space/.claude/home/.config"}, {"name": "LANG", "value": "C.UTF-8"}, {"name": "DISABLE_AUTOUPDATER", "value": "1"}}
	ctr := map[string]any{
		"name": "main", "image": env.Image, "command": []string{"sh", "-c", UserBootstrapScript(int(uid), int(gid))}, "workingDir": proj, "env": envs,
		"volumeMounts": []map[string]any{
			{"name": "space", "mountPath": proj, "subPath": "PROJETS/" + cat + "/" + name},
			{"name": "space", "mountPath": "/space/.claude", "subPath": ".claude"},
		},
		"securityContext": map[string]any{
			// démarrage ROOT pour le bootstrap seulement (D3 révisée) : paquets, chown unique du stockage, puis setpriv définitif vers uid:gid ;
			// runAsNonRoot n'est PAS posé (le profil PodSecurity « restricted » refuse root : baseline requise)
			"runAsUser": 0, "allowPrivilegeEscalation": false,
			"capabilities":           map[string]any{"drop": []string{"ALL"}, "add": []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "SETUID", "SETGID"}},
			"seccompProfile":         map[string]any{"type": "RuntimeDefault"},
			"privileged":             false,
			"readOnlyRootFilesystem": false,
		},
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
			"template": map[string]any{"metadata": map[string]any{"labels": labels, "annotations": ann}, "spec": spec},
		},
	}
	return json.Marshal(m)
}

// userRunArgs : argv « docker run » d'un projet d'utilisateur — volume nommé DÉCLARÉ monté sur /space (jamais un montage de l'hôte),
// non root, toutes capacités retirées, no-new-privileges ; aucune option libre, aucune valeur de l'utilisateur interprétée.
func (e Engine) userRunArgs(name, proj string, env EnvSpec) ([]string, error) {
	return e.userRunArgsOpts(name, proj, env, e.userDefaultOptions().Args())
}

// userDefaultOptions : options conteneur par défaut (valeurs proposées) — surchargées par celles du projet.
func (e Engine) userDefaultOptions() ContainerOptions {
	c, _ := ParseContainerOptionsFor(e.B.Type, DefaultContainerRaw())
	return c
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
	uid, gid := e.B.runAs()
	l := e.userLabels(name, cat, pname)
	// « create » puis « start » (contrat §5 bis) ; options en --opt=valeur, volume nommé par --mount=type=volume ; jamais « -v », jamais de
	// montage de l'hôte ; aucune valeur de l'utilisateur n'est un argument séparé qui pourrait se lire comme un drapeau
	args := []string{"create", "--name=" + name, "--hostname=" + dnsSlug(pname, 30, "projet"),
		"--label=cl.launcher=ng2", "--label=" + userBootLabel + "=" + userBootVersion, "--label=cl.backend=" + l["cl.backend"], "--label=cl.user=" + l["cl.user"],
		"--label=cl.category=" + cat, "--label=cl.project=" + pname, "--label=cl.image=" + env.Image, "--label=cl.created=" + time.Now().UTC().Format("20060102T150405Z"),
		"--mount=type=volume,src=" + e.B.Volume + ",dst=/space", "--workdir=" + proj,
		"-e", "HOME=/space/.claude/home", "-e", "CLAUDE_CONFIG_DIR=/space/.claude", "-e", "XDG_CONFIG_HOME=/space/.claude/home/.config",
		"-e", "LANG=C.UTF-8", "-e", "DISABLE_AUTOUPDATER=1",
		// démarrage ROOT (bootstrap) : capacités minimales, passage définitif à uid:gid par setpriv ; « --user » seulement sur chaque exec
		"--cap-drop=ALL", "--cap-add=CHOWN", "--cap-add=DAC_OVERRIDE", "--cap-add=FOWNER", "--cap-add=SETUID", "--cap-add=SETGID", // UNE option par capacité : docker et podman refusent une liste
		"--security-opt=no-new-privileges"}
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
	uid, gid := e.B.runAs()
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

// refreshUserBootstrap : le script de démarrage d'un StatefulSet est celui de la version du launcher qui l'a CRÉÉ (paquets, gh…). Un projet ARRÊTÉ dont l'objet porte un script plus
// ancien (annotation cl.boot absente ou différente) reçoit le script courant AVANT d'être démarré (patch du gabarit, sans redémarrage puisqu'il n'a aucune réplique) ; un projet en
// marche n'est jamais touché (un patch redémarrerait son pod et tuerait la session) : une note le dit. docker/podman : la commande d'un conteneur ne se change pas (RecreateContainer).
func (e Engine) refreshUserBootstrap(obj string, log io.Writer) {
	if !e.B.K8s() {
		return
	}
	uid, gid := e.B.runAs()
	script := UserBootstrapScript(int(uid), int(gid))
	want := bootHash(script)
	out, err := e.output(e.kcmd("get", "statefulset", obj, "-o", `jsonpath={.metadata.annotations.cl\.boot}|{.spec.replicas}`), 256)
	if err != nil {
		return
	}
	cur, rep, _ := strings.Cut(strings.TrimSpace(string(out)), "|")
	if cur == want {
		return
	}
	if rep != "0" {
		fmt.Fprintf(log, "  \033[33m⚠ projet démarré par une version plus ancienne du launcher : ses outils (gh…) seront mis à jour à la prochaine ouverture après sa fermeture\033[0m\n")
		return
	}
	patch, _ := json.Marshal(map[string]any{
		"metadata": map[string]any{"annotations": map[string]string{"cl.boot": want}},
		"spec": map[string]any{"template": map[string]any{
			"metadata": map[string]any{"annotations": map[string]string{"cl.boot": want}, "labels": map[string]string{userBootLabel: userBootVersion}},
			"spec":     map[string]any{"containers": []map[string]any{{"name": "main", "command": []string{"sh", "-c", script}}}},
		}},
	})
	if perr := e.kcmd("patch", "statefulset", obj, "-p", string(patch)).Run(); perr != nil {
		fmt.Fprintf(log, "  \033[33m⚠ mise à jour du script de démarrage impossible : les outils fournis par le démarrage peuvent manquer\033[0m\n")
	}
}

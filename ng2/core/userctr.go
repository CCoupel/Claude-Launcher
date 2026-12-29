package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Ouverture d'un projet d'UTILISATEUR (LOT-3.2 jalon 4) : même parcours que OpenCtr (conteneur prêt, claude, session tmux, propriétaire) mais SANS rien
// de l'administrateur : backend fixé, env.yaml lu par exec dans le volume du projet puis vérifié par l'approbation scellée (§6 bis), chemin
// /space/PROJETS/<catégorie>/<nom>, ni Place ni table de montages, ni env.yaml du launcher, ni configuration de l'admin.

// UserTmuxConf : configuration tmux écrite dans /tmp du conteneur du projet (LOT-2.2 : plus dans le volume ; le conteneur ne s'installe pas en root).
const UserTmuxConf = "/tmp/cl-tmux.conf"

const userTmuxConfText = `set -g default-shell /bin/bash
set -g default-terminal tmux-256color
set -g prefix C-b
set -g status off
set -g mouse on
set -g escape-time 10
set -g history-limit 50000
bind-key -n DoubleClick1Pane select-pane -t = \; resize-pane -Z -t =
bind-key R set -wF @cl_relayout "#{e|+:#{?@cl_relayout,#{@cl_relayout},0},1}" \; display-message "relayout demandé"
`

// ErrUserEnvNotApproved : l'environnement du projet (env.yaml) n'est pas approuvé (jamais, modifié depuis, forgé, clé changée) : rien n'est démarré
// tant que l'utilisateur n'a pas répondu.
type ErrUserEnvNotApproved struct {
	Files   []string // fichiers à approuver (noms)
	Changed bool     // une approbation existait mais ne couvre plus ces fichiers
}

func (e ErrUserEnvNotApproved) Error() string {
	if e.Changed {
		return "l'environnement du projet a changé depuis son approbation"
	}
	return "l'environnement du projet n'est pas approuvé"
}

// userEnvFiles : fichiers d'environnement d'un projet d'utilisateur (nom de base) ; le JSON fait foi, le YAML se lit tant qu'il n'est pas converti (#408).
var userEnvFiles = []string{"env", "env-template"}

// userEnvNames : noms possibles d'un fichier d'environnement, par priorité (JSON, YAML).
func userEnvNames(base string) []string { return []string{base + ".json", base + ".yaml"} }

// UserEnvPick : le fichier d'environnement de base « env » ou « env-template » dans files (JSON d'abord, YAML sinon) et son nom.
func UserEnvPick(files map[string][]byte, base string) (b []byte, name string, ok bool) {
	for _, n := range userEnvNames(base) {
		if v, found := files[n]; found {
			return v, n, true
		}
	}
	return nil, "", false
}

const maxUserEnvFile = 64 << 10

// readUserFile : contenu d'un fichier du projet (borné), lu PAR LE COMPAGNON (LOT-2.2) ; found faux si absent ; erreur : compagnon indisponible ou dossier du projet absent.
func (e Engine) readUserFile(abs string, max int) ([]byte, bool, error) {
	return e.readProjectFile(abs, max)
}

// userEnvDirName : dossier des fichiers d'environnement d'un projet (versionnés), comme pour l'admin et le contrat : <projet>/.claude-launcher/env.yaml.
const userEnvDirName = ".claude-launcher"

// UserEnvPathOf : chemin (dans le conteneur) d'un fichier d'environnement du projet : <projet>/.claude-launcher/<f>.
func UserEnvPathOf(cat, name, f string) string {
	return UserProjectDir(cat, name) + "/" + userEnvDirName + "/" + f
}

// UserEnvFiles : fichiers d'environnement présents dans le projet (nom → contenu), lus à <projet>/.claude-launcher/ ; repli en lecture sur la racine du projet (emplacement des
// versions antérieures à #328) quand le fichier n'existe pas à la place officielle.
func (e Engine) UserEnvFiles(cat, name string) (map[string][]byte, error) {
	dir := UserProjectDir(cat, name)
	files := map[string][]byte{}
	for _, base := range userEnvFiles {
		for _, f := range userEnvNames(base) {
			b, ok, rerr := e.readUserFile(UserEnvPathOf(cat, name, f), maxUserEnvFile)
			if rerr == nil && !ok && strings.HasSuffix(f, ".yaml") {
				b, ok, rerr = e.readUserFile(dir+"/"+f, maxUserEnvFile) // emplacement des versions antérieures à #328 (YAML seulement)
			}
			if rerr != nil {
				return nil, rerr
			}
			if ok {
				if len(b) > maxUserEnvFile {
					return nil, fmt.Errorf("%s : fichier trop gros (64 Kio au plus)", f)
				}
				files[f] = b
				break // le JSON fait foi : le YAML à côté est ignoré
			}
		}
	}
	return files, nil
}

func userTrustPath(cat, name string) string {
	return UserProjectDir(cat, name) + "/.claude-launcher/trust.json"
}

// CheckUserEnvApproved : l'approbation scellée du projet couvre les fichiers ACTUELS ; sinon ErrUserEnvNotApproved. Sans fichier d'environnement : rien à approuver.
func (e Engine) CheckUserEnvApproved(key []byte, cat, name string, files map[string][]byte) error {
	if len(files) == 0 {
		return nil
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	raw, have, rerr := e.readUserFile(userTrustPath(cat, name), 16<<10)
	if rerr != nil {
		return rerr // compagnon indisponible : jamais « non approuvé » à tort
	}
	if have && VerifyTrust(key, e.B.uid, e.B.Name, UserProjectDir(cat, name), files, raw) {
		return nil
	}
	return ErrUserEnvNotApproved{Files: names, Changed: have}
}

// ApproveUserEnv : l'utilisateur approuve les fichiers actuels : trust.json scellé (clé de l'utilisateur) écrit dans le volume du projet.
func (e Engine) ApproveUserEnv(key []byte, cat, name string, files map[string][]byte) error {
	tr, err := BuildTrust(key, e.B.uid, e.B.Name, UserProjectDir(cat, name), files)
	if err != nil {
		return err
	}
	obj := e.ObjectName(cat, name)
	if err := e.ownerOf(obj); err != nil {
		return err
	}
	return e.safeWrite(obj, userTrustPath(cat, name), tr, 16<<10)
}

// userEnvFromFiles : EnvSpec de l'utilisateur d'après ses fichiers (même fusion template + projet que l'admin, SANS le launcher).
func userEnvFromFiles(files map[string][]byte) (EnvSpec, error) {
	var p, t EnvSpec
	var err error
	pb, _, hasP := UserEnvPick(files, "env")
	tb, _, hasT := UserEnvPick(files, "env-template")
	if hasP {
		if p, err = parseEnvFileStrict(pb, envFile); err != nil {
			return p, err
		}
	}
	e := p
	if hasT {
		var keys map[string]any
		if yaml.Unmarshal(tb, &keys) == nil {
			if _, ok := keys["prefer"]; ok {
				return e, fmt.Errorf("%s : « prefer » réservé à %s", envTemplateFile, envFile)
			}
		}
		if t, err = parseEnvFileStrict(tb, envTemplateFile); err != nil {
			return t, err
		}
		e = t.withProject(p)
	}
	if _, err := MergePackages(PkgStrict, e.Packages); err != nil {
		return e, err
	}
	if err := e.CheckTimeouts(); err != nil {
		return e, err
	}
	return e, nil
}

// waitUserReady : le démarrage du conteneur (bootstrap root puis setpriv) est terminé quand le marqueur existe. Annulable par ctx (#319) : l'annulation interrompt la boucle ET les execs en
// cours, et rend context.Canceled en moins de 2 s ; le conteneur n'est PAS arrêté ici (l'appelant applique la règle d'abandon).
func (e Engine) waitUserReady(ctx context.Context, obj string, out io.Writer, wait time.Duration) error {
	_, err := e.waitUserReadyEnv(ctx, obj, out, wait, false)
	return err
}

// waitUserReadyEnv : waitUserReady, et — stopAtEnv — rend aussi (atEnv vrai, sans erreur) dès que le démarrage attend l'environnement du projet (phase « env », #328) : le launcher peut alors lire les fichiers du
// projet, les approuver, puis déposer l'environnement (deliverUserEnv). Sans stopAtEnv, une phase « env » qui dure n'est pas une erreur : l'attente suit son plafond.
func (e Engine) waitUserReadyEnv(ctx context.Context, obj string, out io.Writer, wait time.Duration, stopAtEnv bool) (atEnv bool, err error) {
	start := time.Now()
	deadline := start.Add(wait)
	lastPhase := ""
	var ownerSince time.Time // I2 : début de la phase « owner » (changement de propriétaire)
	pl := newPhaseLine(ctx, out)
	said := pl.st.said
	const probeEvery = 3 * time.Second      // P3
	defer userEnvDelivered.Delete(obj)      // quelle que soit la sortie (prêt, délai, refus, annulation) : les noms affichés ne sont plus utiles, jamais d'entrée qui fuit (#365, I1)
	defer func() { pl.close(err == nil) }() // la ligne ouverte est fermée (✓ ou ✗) avant tout autre texte de l'appelant
	boot, bootKnown := 0, false
	restarts0 := -1 // k8s : redémarrages du conteneur au début de l'attente (un redémarrage ensuite = sortie sur refus, lue dans le journal précédent, #348)
	if e.B.K8s() {
		restarts0 = e.podRestarts(ctx, obj)
	}
	// showPhase : la phase nouvelle entre dans la liste à coches (une seule fois : un conteneur qui redémarre en boucle ne répète pas) ; le plan suit l'environnement transmis
	showPhase := func(ph string) {
		if ph == lastPhase {
			return
		}
		lastPhase = ph
		if !bootKnown {
			boot, bootKnown = e.userBootNumOK(obj) // lecture échouée : version inconnue, réessayée à la phase suivante
		}
		g, have := userEnvDelivered.Load(obj)
		eg, _ := g.(envGroups)
		pl.sync(eg, have, boot)
		if said[ph] { // phase déjà dite (conteneur qui redémarre en boucle) : la liste ne recule pas
			return
		}
		if grp, msg := phaseInfoBoot(ph, boot, eg, have); msg != "" {
			said[ph] = true
			pl.begin(ph, grp, msg)
		}
	}
	// probe : l'état des paquets de la phase en cours, par UN exec sous l'uid toutes les 3 s (P3), pendant les phases de paquets seulement ; un exec en échec ne change rien
	var lastProbe time.Time
	probe := func(ph string, force bool) {
		if ph != "pkgs-common" && ph != "packages" {
			return
		}
		if !force && time.Since(lastProbe) < probeEvery {
			return
		}
		lastProbe = time.Now()
		if g, have := userEnvDelivered.Load(obj); have {
			eg, _ := g.(envGroups)
			pl.sync(eg, true, boot)
		}
		names := pl.v.probeNames(ph)
		if len(names) == 0 {
			return
		}
		if r, ok := e.probePackages(ctx, obj, names); ok {
			pl.v.applyProbe(ph, r)
			pl.draw()
		}
	}
	mk, known := "", false // dossier des marqueurs : lu une fois (le label du conteneur ne change pas), réessayé tant que l'objet est illisible
	for tries := 1; ; tries++ {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if !known {
			mk, known = e.userMarkDirCtx(ctx, obj)
		}
		if known {
			ready := e.newCmdCtx(ctx, userReadTimeout, e.ExecArgv(obj, false, false, "test", "-f", mk+"/ready"))
			if ready.Run() == nil && e.podUsable(obj) {
				// prêt, mais un outil requis (tmux git curl gh sudo) peut manquer : refus nommé, projet conservé arrêté (#304, #330)
				if b, err := readBounded(e.newCmdCtx(ctx, userReadTimeout, e.ExecArgv(obj, false, false, "cat", mk+"/tools-missing")), 256); err == nil && strings.HasPrefix(strings.TrimSpace(string(b)), "tools-missing:") {
					msg := e.toolsMissingRefusal(ctx, obj, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(b)), "tools-missing:")))
					recordFail(ctx, msg) // la cause est rangée AVANT l'arrêt (docker/podman : exec dans le volume)
					e.stopObj(obj)       // arrêté, pas supprimé : « Ouvrir » relance le bootstrap, qui réessaie l'installation
					return false, errors.New(msg)
				}
				userEnvDelivered.Delete(obj) // démarré : les noms affichés ne sont plus utiles
				pl.ready()                   // tout le plan est coché
				return false, nil
			}
		}
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if known && (tries%3 == 1 || stopAtEnv) { // phase du démarrage (écrite par le script sous l'uid) : dite quand elle change
			if b, err := readBounded(e.newCmdCtx(ctx, userReadTimeout, e.ExecArgv(obj, false, false, "cat", mk+"/phase")), 64); err == nil {
				if ph := strings.TrimSpace(string(b)); stopAtEnv && ph == "env" {
					showPhase("env")
					return true, nil
				} else if ph == "files" && stopAtEnv { // le conteneur démarre en mode « fichiers » (marqueur resté) : jamais « prêt » ; l'appelant le referme et le redémarre
					return false, errStillFilesMode
				} else {
					if ph == "owner" { // changement de propriétaire des fichiers (#438) : tant que la phase dure, le délai ne court pas (budget propre au script, 15 min)
						if ownerSince.IsZero() {
							ownerSince = time.Now()
						}
						if time.Since(ownerSince) > ownerWaitMax() { // I2 : borne côté launcher = budget du script + 2 min, puis échec nommé
							recordFail(ctx, ownerWaitMsg)
							e.stopObj(obj)
							return false, errors.New(ownerWaitMsg)
						}
						deadline = time.Now().Add(wait)
					}
					showPhase(ph)
					probe(ph, false)
				}
			}
		}
		pl.tick()         // la ligne de la phase en cours est réécrite sur place avec le temps écoulé
		if tries%3 == 0 { // le conteneur s'est peut-être arrêté sur un refus du bootstrap : sa raison, tout de suite, plutôt qu'au bout du délai
			if r := e.bootstrapRefusalSince(ctx, obj, restarts0); r != "" {
				if known { // la phase en échec (ex. une commande de setup) n'a peut-être pas encore été lue : sa ligne est ouverte avant d'être fermée par ✗ (QA 6.2 sc.58.1)
					if b, err := readBounded(e.newCmdCtx(ctx, userReadTimeout, e.ExecArgv(obj, false, false, "cat", mk+"/phase")), 64); err == nil {
						ph := strings.TrimSpace(string(b))
						showPhase(ph)
						if ph == "pkgs-common" || ph == "packages" { // dernière sonde : ce qui n'est pas installé est en échec (✗), les noms du refus dans la liste affichable seulement
							probe(ph, true)
							pl.v.setRefusal(r)
						}
					}
				}
				recordFail(ctx, r)
				e.stopObj(obj) // pas de redémarrage en boucle d'un conteneur qui refuse : arrêté, conservé
				return false, errors.New(r)
			}
		}
		if e.B.K8s() && tries%3 == 2 && !e.podPresent(ctx, obj) { // aucun pod : le namespace a peut-être refusé la création (PodSecurity, #436) — message nommé, projet remis à 0 réplique, sans boucle
			if r := e.psaRefusalSince(ctx, obj, start); r != "" {
				recordFail(ctx, r)
				e.stopObj(obj)
				return false, errors.New(r)
			}
		}
		if time.Now().After(deadline) {
			return false, errors.New("le conteneur n'est pas prêt (démarrage trop long) : voir ses journaux sur ton backend")
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// toolsMissingRefusal : refus nommé d'après le marqueur « tools-missing:<outils> » (« gh:norepo » : gh absent des dépôts de l'image, §5 bis étape 5).
func (e Engine) toolsMissingRefusal(ctx context.Context, obj, list string) string {
	var tools []string
	norepo := false
	for _, t := range strings.Fields(list) { // liste BLANCHE : le marqueur est écrit par le conteneur, rien d'autre que ces jetons n'est jamais affiché (ESC, \r, texte libre)
		switch t {
		case "gh:norepo":
			norepo = true
		case "tmux", "git", "curl", "gh", "sudo":
			tools = append(tools, t)
		}
	}
	if len(tools) == 0 && !norepo {
		tools = []string{"(non reconnu)"}
	}
	if !norepo {
		return "outils manquants dans le conteneur :" + ScrubMessage(" "+strings.Join(tools, " ")) + " — installation échouée (dépôts de la distribution injoignables ?) : le projet est conservé arrêté ; rouvre-le pour réessayer"
	}
	img := ""
	if b, err := e.imageOf(ctx, obj); err == nil && CheckUserImage(b) == nil {
		img = " `" + b + "`"
	}
	msg := "gh n'est pas disponible dans les dépôts de l'image" + img + " (ex. Alpine sans le dépôt community, anciennes distributions) : le projet ne peut pas s'ouvrir sans gh. " +
		"Choisis une image dont les dépôts proposent gh, ou qui le contient déjà (Mes paramètres › Images, puis l'image du projet) ; le projet est conservé arrêté"
	if len(tools) > 0 {
		msg += ". Outils manquants aussi :" + ScrubMessage(" "+strings.Join(tools, " "))
	}
	return msg
}

// imageOf : image du conteneur (docker/podman : inspect ; k8s : spec du pod), lue pour un message seulement.
func (e Engine) imageOf(ctx context.Context, obj string) (string, error) {
	var out []byte
	var err error
	if e.B.K8s() {
		out, err = readBounded(e.newCmdCtx(ctx, userReadTimeout, e.kubectl("get", "pod/"+UserPodName(obj), "-o", "jsonpath={.spec.containers[0].image}")), 256)
	} else {
		out, err = readBounded(e.newCmdCtx(ctx, userReadTimeout, e.cli("inspect", "-f", "{{.Config.Image}}", obj)), 256)
	}
	return strings.TrimSpace(string(out)), err
}

// podUsable : k8s — le pod est en marche et n'est pas en cours de suppression. Pendant le remplacement d'un pod (changement d'image, redémarrage), l'ancien pod garde son marqueur « ready » mais son
// conteneur a terminé (phase Succeeded/Failed, deletionTimestamp posé) : un exec y échoue (« completed pod »). Illisible ou autre backend : utilisable (on ne bloque jamais sur un doute).
func (e Engine) podUsable(obj string) bool {
	if !e.B.K8s() {
		return true
	}
	out, err := e.output(e.kcmdD(userReadTimeout, "get", "pod", UserPodName(obj), "-o", `jsonpath={.status.phase}{" "}{.metadata.deletionTimestamp}`), 256)
	if err != nil {
		return true
	}
	f := strings.Fields(string(out))
	if len(f) == 0 {
		return true
	}
	if f[0] == "Succeeded" || f[0] == "Failed" || len(f) > 1 {
		return false
	}
	return true
}

// errStillFilesMode : le démarrage attendu complet est resté en mode « fichiers » (#353).
var errStillFilesMode = errors.New("conteneur resté en mode « fichiers »")

// userReadyWait : délai d'attente du démarrage (variable : tests).
var userReadyWait = 360 * time.Second // 60 s stockage + 120 s outils + 90 s gh + marge (#304)

// OpenUserProject : conteneur prêt, environnement approuvé, claude installé, session tmux créée (démarrage tapé). L'approbation est vérifiée à CHAQUE
// ouverture (key : clé d'approbation de l'utilisateur) ; non approuvé → ErrUserEnvNotApproved, rien d'autre n'est fait que le démarrage du conteneur.
func (e Engine) OpenUserProject(key []byte, cat, name string, t CtrOpenIO) (CtrOpen, error) {
	out := t.Out
	if out == nil {
		out = io.Discard
	}
	if !e.B.owned() {
		return CtrOpen{}, errors.New("backend d'utilisateur attendu")
	}
	if e.B.IsPool() { // pool de l'utilisateur (#285) : machine du projet (conteneur trouvé), sinon la moins chargée hors drain — règles de la v6
		pe, unlock, perr := e.PlaceUser(cat, name, Asker{Out: out, In: t.In})
		if perr != nil {
			return CtrOpen{}, perr
		}
		defer unlock()
		e = pe
	}
	base := t.Ctx
	if base == nil {
		base = context.Background()
	}
	e.clearStaleFilesVar(e.ObjectName(cat, name))                                // k8s : une CL_START_MODE restée dans le gabarit d'un projet de v7.1.1 est retirée AVANT tout scale 1
	upgradeNotes := e.upgradeUserBoot(cat, name, Asker{Out: out, In: t.In}, out) // conteneur d'une définition antérieure (gh, sudo) : mise à niveau, avec question si une session existe
	obj, err := e.ensureUser(UserProjectDir(cat, name), EnvSpec{}, out)
	if err != nil {
		return CtrOpen{}, err
	}
	fmt.Fprintf(out, "\033[1m⬡ %s/%s — %s\033[0m\n", cat, name, e.B.Name)
	if e.UserFilesOnly(obj) { // reste d'un mode « fichiers » sans action (launcher redémarré avant le ramasse-miettes, marqueur resté après un démarrage manqué) : refermé, puis démarrage complet — aucune session ne peut y exister, aucune question
		if err := e.closeFilesMode(cat, name); err != nil {
			return CtrOpen{}, err
		}
		if err := e.startRaw(cat, name); err != nil {
			return CtrOpen{}, err
		}
	}
	wctx := withTermSize(withPhaseState(withFailRecorder(base, func(msg string) { e.writeFail(cat, name, msg) })), t.Size) // taille de l'onglet (à défaut 80 × 24)
	// démarrage : tant qu'il attend l'environnement du projet (phase « env », #328) ou qu'il est déjà prêt, les fichiers du projet sont lisibles (stockage et outils faits)
	atEnv, err := e.waitUserReadyEnv(wctx, obj, out, userReadyWait, true)
	if errors.Is(err, errStillFilesMode) { // marqueur « fichiers » resté sur un conteneur arrêté (démarrage manqué d'une action) : consommé par ce démarrage, le suivant est complet
		if err = e.closeFilesMode(cat, name); err == nil {
			if err = e.startRaw(cat, name); err == nil {
				atEnv, err = e.waitUserReadyEnv(wctx, obj, out, userReadyWait, true)
			}
		}
	}
	if err != nil {
		return CtrOpen{}, err
	}
	if !atEnv {
		e.ClearFail(cat, name) // déjà prêt : la cause du dernier échec est périmée
	}
	e.migrateUserEnv(cat, name, out) // env.yaml seulement à la racine (versions ≤ 7.1.1.6) → .claude-launcher/ (#338)
	e.ConvertUserEnv(key, cat, name) // puis conversion en JSON (#408), l'approbation suit
	files, err := e.UserEnvFiles(cat, name)
	if err != nil {
		return CtrOpen{}, err
	}
	if err := e.CheckUserEnvApproved(key, cat, name, files); err != nil {
		return CtrOpen{}, err
	}
	env, err := userEnvFromFiles(e.userHashFiles(cat, name, files)) // empreinte du bootstrap sur les octets d'origine (#408)
	if err != nil {
		return CtrOpen{}, err
	}
	allowed := []string{UserDefaultImage()}
	if sp, serr := NewIdentity(e.B.uid); serr == nil {
		allowed, _, _ = sp.ImageChoices()
	}
	if ps := CheckUserEnvAllowed(env, allowed); len(ps) > 0 {
		return CtrOpen{}, errors.New(ps[0].Field + " : " + ps[0].Msg)
	}
	if err := e.safeWrite(obj, UserTmuxConf, []byte(userTmuxConfText), 4<<10); err != nil {
		return CtrOpen{}, fmt.Errorf("configuration tmux impossible à écrire dans ton stockage : %w", err) // la vraie cause (conteneur absent, permission, disque…), nommée par safeWrite
	}
	if err := e.installUserClaude(obj, out); err != nil {
		return CtrOpen{}, err
	}
	image := env.Image
	browserNotes := e.InstallUserBrowserHook(obj)         // où lire les fichiers du projet : le hint est affiché à claude (#284)
	t.SessionEnv = MergeSessionEnv(t.SessionEnv, env.Env) // variables du projet (#285) : le projet l'emporte sur EXTRA_ENVS ; déjà validées (CheckUserEnvAllowed)
	if t.ClaudeToken != "" {                              // le jeton du coffre de l'utilisateur ; aucune autre source ne peut poser ce nom (réservé, UserEnvNameReserved)
		t.SessionEnv = append(append([]string(nil), t.SessionEnv...), "CLAUDE_CODE_OAUTH_TOKEN="+t.ClaudeToken)
	}
	existing := e.HasSession(obj)
	var common EnvSpec
	var commonNote string
	if sp, serr := NewIdentity(e.B.uid); serr == nil {
		common, commonNote = sp.UserEnvSpecNote() // l'env.yaml commun de SON espace, jamais celui de l'admin
	}
	merged := MergeUserEnv(common, env)
	if err := merged.CheckTimeouts(); err != nil {
		return CtrOpen{}, err
	}
	// environnement du projet (paquets en root, setup sous l'uid, délais) : transmis au démarrage, qui l'attend ; déjà prêt avec un autre environnement : redémarrage (question s'il y a une session)
	fp := UserEnvFingerprint(merged)
	var envNotes openEnvResult
	switch stale, _, ok := e.userBootOutdated(e.ObjectName(cat, name)); {
	case ok && stale && fp != userEnvEmptyFP && e.userBootNum(e.ObjectName(cat, name)) < 4:
		// D1 : définition < 4 (mise à niveau refusée) : son script ne connaît pas la phase env — ni 2e question [o/N], ni redémarrage ; l'environnement sera appliqué après la mise à niveau
		envNotes.notes = []string{e.upgradeNoticeFor(e.ObjectName(cat, name))}
	case ok && stale && fp != userEnvEmptyFP && !atEnv:
		// cl.boot=4 refusé, conteneur déjà prêt : jamais de 2e question ; si l'environnement a changé, il n'est pas appliqué (dit)
		if cur, have := e.userEnvMarker(wctx, obj); !have || cur != fp {
			envNotes.notes = []string{"environnement modifié non appliqué : ouvre le projet après la mise à niveau du conteneur"}
		}
	default:
		// cl.boot=4 qui ATTEND l'environnement (phase env) : dépôt seul, sans redémarrage ni question (applyOpenEnv, atEnv)
		envNotes = e.applyOpenEnv(wctx, obj, envGroups{Common: common, Project: env}, fp, atEnv, Asker{Out: out, In: t.In}, out)
	}
	if err := envNotes.err; err != nil {
		return CtrOpen{}, err
	}
	if envNotes.restarted {
		existing = false // le redémarrage a fermé la session
	}
	e.ClearFail(cat, name) // ouverture réussie : la cause du dernier échec est effacée
	hookNotes := e.userHooks(obj, UserProjectDir(cat, name), merged, !existing, out)
	hookNotes = append(hookNotes, envNotes.notes...)
	if commonNote != "" {
		hookNotes = append(hookNotes, commonNote)
	}
	tok, notes := e.userGithubNotes(obj, image, t.GithubToken, existing, out)
	if existing && len(t.SessionEnv) > 0 {
		if err := e.userSetSessionEnv(obj, out, t.SessionEnv); err != nil {
			notes = append(notes, "variables d'environnement non transmises à la session ouverte : "+ScrubMessage(err.Error()))
		}
	}
	if existing { // #450 : une case décochée (souris, teams) ne laisse pas sa variable dans la session déjà ouverte
		if gone := e.userDropStaleSessionEnv(obj, t.SessionEnv); len(gone) > 0 {
			notes = append(notes, strings.Join(gone, ", ")+" retirée de la session (réglage décoché) : les nouveaux panes et teammates en tiennent compte ; redémarre claude (/exit puis relance) pour le claude déjà lancé")
		}
	}
	if existing {
		if n := e.legacyArgvNotice(obj); n != "" { // créée avant le correctif : ses jetons sont dans l'argv du serveur tmux jusqu'à sa fermeture
			notes = append(notes, n)
		}
	}
	if existing && t.ClaudeToken == "" { // jeton supprimé depuis la création de la session : plus transmis aux nouveaux panes
		_ = e.Exec(obj, false, nil, io.Discard, TmuxIn("set-environment", "-r", "-t", "="+CtrSession, "CLAUDE_CODE_OAUTH_TOKEN")...)
	}
	for _, n := range notes {
		fmt.Fprintf(out, "\033[33m⚠ %s\033[0m\n", n)
	}
	if !existing {
		var start []byte
		for i := 0; i < 50 && len(start) == 0 && t.Start != nil; i++ {
			if start = t.Start(); len(start) == 0 {
				time.Sleep(100 * time.Millisecond)
			}
		}
		w, h := 200, 50
		if t.Size != nil {
			w, h = t.Size()
		}
		dir := UserProjectDir(cat, name)
		if err := e.runIn(obj, "mkdir", "-p", "--", dir); err != nil {
			return CtrOpen{}, err
		}
		if t.Resume != nil { // reprise de la dernière conversation (lue dans CE conteneur, déjà en marche) selon les règles de l'utilisateur
			r, rok, _ := e.UserLastSession(obj, dir)
			opts := t.Resume.ClaudeOptions
			if t.LaunchArgs != nil {
				opts += t.LaunchArgs()
			}
			start = []byte(UserStartCommandResume(cat, name, opts, *t.Resume, r, rok))
		}
		snotes, serr := e.userNewSessionWithEnv(obj, out, tok, t.SessionEnv, image, "new-session", "-d", "-s", CtrSession, "-x", fmt.Sprint(w), "-y", fmt.Sprint(h), "-c", dir)
		raced := false
		if serr != nil {
			// un 2e ouvreur (autre launcher) a créé la session entre notre contrôle et notre création (« duplicate session », #354) : on s'y rattache, sans rien retaper dedans
			if e.Exec(obj, false, nil, io.Discard, TmuxIn("has-session", "-t", "="+CtrSession)...) != nil {
				return CtrOpen{}, fmt.Errorf("tmux du projet : %w", serr)
			}
			raced = true
		}
		notes = append(notes, snotes...)
		if len(start) > 0 && !raced {
			_ = e.Exec(obj, false, nil, out, TmuxIn("send-keys", "-t", "="+CtrSession+":", string(start), "Enter")...)
		}
	}
	if t.ClaudeTokenFn != nil { // jeton changé pendant l'ouverture : la session le prend maintenant (sinon à la prochaine ouverture)
		if now := t.ClaudeTokenFn(); now != t.ClaudeToken {
			_ = e.SetSessionClaudeToken(obj, now)
		}
	}
	if t.Done != nil {
		t.Done()
	}
	notes = append(notes, upgradeNotes...)
	notes = append(notes, hookNotes...)
	notes = append(notes, browserNotes...)
	res := CtrOpen{E: e, Name: obj, Notices: notes}
	if o := e.Owner(obj); o.Alive() && o.Id != LauncherID() && t.Owner != nil {
		switch t.Owner(o) {
		case "l":
			res.ReadOnly = true
		case "p":
			e.TakeOver(obj)
		default:
			res.Canceled = true
		}
	} else {
		e.ClaimFree(obj)
	}
	return res, nil
}

// UserStartCommand : ce qui est tapé dans la session du projet — claude, installé dans le $HOME de l'utilisateur.
func UserStartCommand(cat, name string) string { return UserStartCommandWith(cat, name, "") }

// UserStartCommandWith : UserStartCommand avec les options de claude de l'utilisateur (CLAUDE_OPTIONS de SA conf, déjà validées : ni guillemet, ni antislash, ni
// substitution de commande).
func UserStartCommandWith(cat, name, claudeOptions string) string {
	dir := UserProjectDir(cat, name)
	if o := strings.TrimSpace(claudeOptions); o != "" {
		claudeOptions = o + " "
	} else {
		claudeOptions = ""
	}
	// CL_ATTENTION_DIR + hooks d'attente (« teamleader en attente ») passés à claude par --settings : rien n'est écrit dans les réglages de l'utilisateur
	return "cd " + Shq(dir) + " && export PATH=\"$HOME/.local/bin:$PATH\" && export CL_ATTENTION_DIR=" + Shq(dir+"/.claude-launcher/attention") +
		" && rm -f \"$CL_ATTENTION_DIR/${TMUX_PANE#%}.json\" && claude " + claudeOptions + "--settings " + Shq(UserAttentionHooksSettings())
}

// installUserClaude : claude dans $HOME par l'uid du traitement (jamais en root) ; déjà installé : rien.
func (e Engine) installUserClaude(obj string, out io.Writer) error {
	if os.Getenv("CL_CTR_SKIP_CLAUDE") == "1" {
		return nil
	}
	script := "export PATH=\"$HOME/.local/bin:$PATH\"\ncommand -v claude >/dev/null 2>&1 && exit 0\necho '  installation de claude'\ncurl -fsSL https://claude.ai/install.sh | bash\n"
	if err := e.ExecD(userLongTimeout, obj, false, strings.NewReader(script), out, "bash", "-e", "-s"); err != nil {
		return fmt.Errorf("installation de claude : %w", err)
	}
	return nil
}

// UserEnvSHA : empreinte des fichiers d'environnement affichés à l'utilisateur ; la réponse « accepter » doit la rappeler (fichier modifié pendant la question → retry).
func UserEnvSHA(files map[string][]byte) string {
	d := digestsOf(files)
	names := make([]string, 0, len(d))
	for n := range d {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, n := range names {
		b.WriteString(n + "=" + d[n] + "\n")
	}
	h := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(h[:])
}

// UserEnvTrustInfo : charge utile de la question d'approbation d'un projet d'utilisateur (même forme que celle de l'admin : l'interface la rend telle quelle).
func UserEnvTrustInfo(id string, files map[string][]byte, changed bool) EnvTrustInfo {
	info := EnvTrustInfo{Path: id, State: TrustPending, Changed: changed, SHA: UserEnvSHA(files), Source: "projet", Files: map[string]string{}}
	for n, b := range files {
		info.Files[n] = string(b)
	}
	nz := func(l []string) []string {
		if l == nil {
			return []string{}
		}
		return l
	}
	info.Spec = EnvTrustSpec{Packages: []string{}, PackagesWarnings: []string{}, Timeouts: map[string]int{}, Setup: []Step{}, OnStart: []Step{}, Watch: []string{}, Mounts: []EnvTrustMount{}, Local: []string{}, Env: []EnvTrustVar{}}
	info.Risk.Scripts = []string{}
	if e, err := userEnvFromFiles(files); err == nil {
		info.Spec.Image, info.Spec.Packages, info.Spec.Setup, info.Spec.OnStart = e.Image, nz(e.Packages), nzSteps(e.Setup), nzSteps(e.OnStart)
		info.Spec.Watch, info.Spec.Local = nz(e.Watch), nz(e.Local)
		info.Spec.PackagesWarnings, info.Spec.Timeouts = append([]string{}, e.PackageWarnings()...), e.Timeouts
		if info.Spec.Timeouts == nil {
			info.Spec.Timeouts = map[string]int{}
		}
		for _, m := range e.Mounts {
			info.Spec.Mounts = append(info.Spec.Mounts, EnvTrustMount{Path: m.Path, RO: m.RO == nil || *m.RO})
			info.Risk.HostMounts++
		}
		info.Risk.Exec = len(e.Setup) + len(e.OnStart)
		info.Risk.Packages = len(e.Packages)
		info.Risk.Watch, info.Risk.Local = len(e.Watch), len(e.Local)
		var pe, te EnvSpec
		if b, _, ok := UserEnvPick(files, "env"); ok {
			pe, _ = parseEnvFile(b, envFile)
		}
		if b, _, ok := UserEnvPick(files, "env-template"); ok {
			te, _ = parseEnvFile(b, envTemplateFile)
		}
		info.Spec.Env = EnvTrustVars(pe, te) // variables du projet : nom, valeur et origine à l'approbation
		info.Risk.Env = len(info.Spec.Env)
	}
	return info
}

// ownerWaitMsg : refus nommé quand la phase « owner » dépasse la borne du launcher (I2).
const ownerWaitMsg = "Le stockage : le changement de propriétaire des fichiers dépasse le délai prévu : rouvre le projet pour le reprendre (la reprise est automatique)"

// ownerWaitMax : budget du script (CL_CHOWN_TIMEOUT, 900 s par défaut) + 120 s : le launcher n'attend jamais indéfiniment la phase « owner ».
var ownerWaitMax = func() time.Duration {
	n := 900
	if v, err := strconv.Atoi(os.Getenv("CL_CHOWN_TIMEOUT")); err == nil && v > 0 {
		n = v
	}
	return time.Duration(n+120) * time.Second
}

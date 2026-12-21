package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Environnement du projet d'un utilisateur transmis au démarrage de son conteneur (#328, contrat §5 bis) : paquets (root), setup (uid), délais.
//
// Transport : l'environnement n'est connu qu'une fois les fichiers du projet lus DANS le conteneur et l'approbation vérifiée (§6 bis) ; il est donc déposé par le launcher par un exec sous l'uid (stdin) dans
// <dossier des marqueurs>/env, que le script du conteneur attend (phase « env ») puis lit sans l'exécuter — jamais dans un argv (ps), ni dans le spec k8s, ni dans les labels, ni dans un `docker inspect`. Même canal
// pour k8s et docker/podman.

// userEnvFPVersion : version du calcul de l'empreinte (un changement de forme invalide les empreintes posées).
const userEnvFPVersion = "cl.env.v1"

// maxUserEnvWatch : chemins watch au plus, et leur taille cumulée (CL_WATCH).
const maxUserWatch = 64

// UserEnvFingerprint : empreinte (16 hex) de ce qui change le DÉMARRAGE d'un conteneur d'utilisateur — paquets canoniques, setup, watch (chemins), délais effectifs — calculée sur la forme canonique
// FUSIONNÉE, jamais sur les octets des fichiers (convertir packages_by_manager ne la change pas). on_start n'en fait pas partie (rejoué à chaque session).
func UserEnvFingerprint(env EnvSpec) string {
	p, sc, s := env.TimeoutsEffective()
	h := sha256.New()
	for _, part := range []string{userEnvFPVersion, strings.Join(env.Packages, "\n"), StepsFingerprintText(env.Setup), strings.Join(env.Watch, "\n"), fmt.Sprintf("%d/%d/%d", p, sc, s)} {
		fmt.Fprintf(h, "%d:%s\x00", len(part), part)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// userEnvEmptyFP : empreinte d'un environnement sans paquet, setup ni watch, aux délais par défaut.
var userEnvEmptyFP = UserEnvFingerprint(EnvSpec{})

func encodeSetup(lines []string) (string, int) {
	setup := strings.Join(lines, "\n")
	if setup == "" {
		return "", 0
	}
	setup += "\n"
	return base64.StdEncoding.EncodeToString([]byte(setup)), len(setup)
}

// encodeSteps : (#437, §5.1) un jeton par étape non vide, « <base64 du libellé>:<base64 du texte> », séparés par une espace ; taille = celle des textes.
func encodeSteps(steps []Step) (string, int) {
	var toks []string
	n := 0
	for _, s := range VisibleSteps(steps) {
		lab := s.Label()
		if r := []rune(lab); len(r) > stepNameMax {
			lab = string(r[:stepNameMax])
		}
		toks = append(toks, base64.StdEncoding.EncodeToString([]byte(lab))+":"+base64.StdEncoding.EncodeToString([]byte(s.Text())))
		n += len(s.Text()) + 1
	}
	return strings.Join(toks, " "), n
}

// userEnvVarsGroups : variables CL_* de l'environnement, par groupe (#335) — CL_PKGS_COMMON / CL_PKGS (une liste chacune ; un paquet du commun n'est pas répété dans le projet), CL_SETUP_COMMON / CL_SETUP (base64,
// 32 Kio au plus pour les deux, avant encodage), CL_WATCH, CL_TIMEOUT_*, CL_ENV_FP (calculés sur l'environnement fusionné).
func userEnvVarsGroups(g envGroups) ([][2]string, error) { return userEnvVarsGroupsBoot(g, 7) }

// userEnvVarsGroupsBoot : boot = version du script de démarrage du conteneur ; < 7 : ancienne forme (texte regroupé en base64, ligne par ligne, §5.2) ; >= 7 : jetons par étape (§5.1).
func userEnvVarsGroupsBoot(g envGroups, boot int) ([][2]string, error) {
	env := g.merged()
	encC, nC := encodeSteps(g.Common.Setup)
	encP, nP := encodeSteps(g.Project.Setup)
	v2 := ""
	if StepsHasObj(g.Common.Setup) || StepsHasObj(g.Project.Setup) {
		v2 = "1"
	}
	if boot < 7 {
		v2 = ""
		encC, nC = encodeSetup(StepTexts(g.Common.Setup))
		encP, nP = encodeSetup(StepTexts(g.Project.Setup))
	}
	if nC+nP > maxSetupBytes {
		return nil, errors.New("setup trop volumineux (32 Kio au plus)")
	}
	if len(env.Watch) > maxUserWatch {
		return nil, fmt.Errorf("watch : %d chemins, %d au plus", len(env.Watch), maxUserWatch)
	}
	for _, w := range env.Watch {
		if strings.ContainsAny(w, "\x00\r\n:") {
			return nil, errors.New("watch : chemin invalide")
		}
	}
	for _, p := range env.Packages {
		if strings.ContainsAny(p, " \t\r\n'\"\\$`;&|<>*?") { // jamais atteint (ParsePackages strict) : défense en profondeur avant le script root
			return nil, errors.New("packages : entrée invalide")
		}
	}
	p, sc, s := env.TimeoutsEffective()
	return [][2]string{
		{"CL_PKGS_COMMON", strings.Join(g.Common.Packages, " ")}, {"CL_PKGS", strings.Join(g.projectPackages(), " ")},
		{"CL_SETUP_COMMON", encC}, {"CL_SETUP", encP}, {"CL_STEPS_V2", v2}, {"CL_WATCH", strings.Join(env.Watch, ":")},
		{"CL_TIMEOUT_PACKAGES", strconv.Itoa(p)}, {"CL_TIMEOUT_SETUP_COMMAND", strconv.Itoa(sc)}, {"CL_TIMEOUT_SETUP", strconv.Itoa(s)},
		{"CL_ENV_FP", UserEnvFingerprint(env)},
	}, nil
}

// userEnvFile : contenu du fichier d'environnement d'un seul groupe (le projet) — compatibilité ; voir userEnvFileGroups.
func userEnvFile(env EnvSpec) (string, error) { return userEnvFileGroups(envGroups{Project: env}) }

// userEnvFileGroups : contenu du fichier d'environnement (lignes NOM=valeur) lu — jamais exécuté — par le script du conteneur.
func userEnvFileGroups(g envGroups) (string, error) { return userEnvFileGroupsBoot(g, 7) }

func userEnvFileGroupsBoot(g envGroups, boot int) (string, error) {
	vars, err := userEnvVarsGroupsBoot(g, boot)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, v := range vars {
		fmt.Fprintf(&b, "%s=%s\n", v[0], v[1]) // aucune valeur ne contient de saut de ligne (liste validée, base64, chemins sans contrôle)
	}
	return b.String(), nil
}

// userEnvDeposit : script du dépôt, SOUS L'UID du traitement (jamais un exec root) : stdin → $1/env (remplacement atomique) ; $1 = dossier des marqueurs du conteneur, que le script de démarrage lit sans l'exécuter.
const userEnvDeposit = `umask 077; mkdir -p "$1" && cat > "$1/env.new" && mv -f "$1/env.new" "$1/env"`

// deliverUserEnv : dépose l'environnement dans le conteneur (exec sous l'uid, stdin) ; le contenu ne figure jamais dans un argv.
func (e Engine) deliverUserEnv(ctx context.Context, obj string, g envGroups) error {
	boot, ok := e.userBootNumOK(obj)
	if !ok {
		boot = 0 // version illisible : traitée comme un ancien conteneur (mineur 22, #361)
	}
	if boot < 6 {
		g = envGroups{Project: g.merged()} // script d'avant les groupes : il ignore CL_*_COMMON — tout est fusionné dans CL_PKGS / CL_SETUP (#335)
	}
	content, err := userEnvFileGroupsBoot(g, boot)
	if err != nil {
		return err
	}
	mk, known := e.userMarkDirCtx(ctx, obj)
	if !known {
		return errors.New("environnement du projet non transmis au conteneur : dossier des marqueurs illisible")
	}
	userEnvDelivered.Store(obj, g) // AVANT le dépôt : le script lit l'environnement dès qu'il est déposé, ses premières phases (paquets communs…) sont affichées avec leurs noms (R2, QA 6.2)
	c := e.newCmdCtx(ctx, userReadTimeout, e.ExecArgv(obj, false, false, "sh", "-c", userEnvDeposit, "sh", mk))
	c.Stdin = strings.NewReader(content)
	var out bytes.Buffer
	c.Stdout, c.Stderr = &out, &out
	if err := c.Run(); err != nil {
		userEnvDelivered.Delete(obj)
		return fmt.Errorf("environnement du projet non transmis au conteneur : %s", ScrubMessage(firstLine(out.String(), err)))
	}
	return nil
}

// userEnvMarker : empreinte de l'environnement avec lequel le conteneur est « prêt » (marqueur env-fp du dossier des marqueurs, écrit sous l'uid) ; ok faux : absent (conteneur d'avant #328 ou démarrage sans environnement).
func (e Engine) userEnvMarker(ctx context.Context, obj string) (fp string, ok bool) {
	mk, known := e.userMarkDirCtx(ctx, obj)
	if !known {
		return "", false
	}
	b, err := readBounded(e.newCmdCtx(ctx, userReadTimeout, e.ExecArgv(obj, false, false, "cat", mk+"/env-fp")), 64)
	if err != nil {
		return "", false
	}
	fp = strings.TrimSpace(string(b))
	return fp, fp != ""
}

// restartUserCtr : redémarre le conteneur (docker/podman : restart ; k8s : suppression du pod, recréé par le StatefulSet) pour rejouer le démarrage avec un environnement changé.
func (e Engine) restartUserCtr(obj string) error {
	if e.B.K8s() {
		return e.kcmd("delete", "pod", UserPodName(obj), "--wait=false").Run()
	}
	return e.cmd("restart", obj).Run()
}

// applyUserEnv : conteneur déjà « prêt » avec un autre environnement (ou sans marqueur alors que le projet en demande un) : redémarrage sans question s'il n'y a pas de session ; avec session, « [o/N] » (pas d'entrée = non).
// Rend changed vrai si le conteneur a été redémarré (le démarrage rejoue les phases avec l'environnement frais) ; notes : bandeau si le changement n'est pas appliqué.
func (e Engine) applyUserEnv(obj string, a Asker, out io.Writer) (changed bool, notes []string, err error) {
	notice := "environnement modifié non appliqué : Ferme puis Ouvre le projet"
	if !e.sessionCertainlyAbsent(obj) { // F2 : contrôle en échec (API, délai : code ≠ 1) = session POSSIBLE → question, défaut non
		if a.Out == nil || a.In == nil {
			return false, []string{notice}, nil
		}
		if r := a.ask("L'environnement du projet (paquets, setup, délais) a changé. Redémarrer le conteneur pour l'appliquer ? La session en cours sera fermée. [o/N] "); r != "o" && r != "y" {
			return false, []string{notice}, nil
		}
	} else {
		fmt.Fprintf(out, "  environnement modifié : conteneur redémarré\n")
	}
	if err := e.restartUserCtr(obj); err != nil {
		return false, []string{notice}, nil
	}
	return true, nil, nil
}

// userEnvPhaseWait : temps laissé à un conteneur pour atteindre la phase « env » (stockage, outils, gh, sudo) avant que le launcher ne lise les fichiers du projet.
var userEnvPhaseWait = 360 * time.Second

// openEnvResult : issue de applyOpenEnv — err : ouverture refusée ; notes : bandeaux ; restarted : le conteneur a été redémarré (la session précédente n'existe plus).
type openEnvResult struct {
	err       error
	notes     []string
	restarted bool
}

// applyOpenEnv : à l'ouverture, l'environnement fusionné merged (empreinte fp) est transmis au conteneur — qui l'attend (atEnv) — ou comparé à celui avec lequel il est « prêt » (marqueur env-fp) ; différent :
// redémarrage (applyUserEnv) puis transmission. Attend ensuite « prêt » (paquets, setup) dans le plafond calculé des délais effectifs.
func (e Engine) applyOpenEnv(ctx context.Context, obj string, groups envGroups, fp string, atEnv bool, a Asker, out io.Writer) (res openEnvResult) {
	if !atEnv {
		cur, ok := e.userEnvMarker(ctx, obj)
		if (ok && cur == fp) || (!ok && fp == userEnvEmptyFP) {
			return res
		}
		changed, notes, err := e.applyUserEnv(obj, a, out)
		res.notes = notes
		if err != nil {
			res.err = err
			return res
		}
		if !changed {
			return res
		}
		res.restarted = true
		at, werr := e.waitUserReadyEnv(ctx, obj, out, userReadyWait, true)
		if werr != nil {
			res.err = werr
			return res
		}
		if !at { // « prêt » sans attendre l'environnement : démarrage d'une définition antérieure — jamais un succès silencieux
			if fp != userEnvEmptyFP {
				res.notes = append(res.notes, userUpgradeNoticeV3)
			}
			return res
		}
	}
	merged := groups.merged()
	if err := e.deliverUserEnv(ctx, obj, groups); err != nil {
		res.err = err
		return res
	}
	if len(merged.Packages) > 0 || len(merged.Setup) > 0 {
		fmt.Fprintf(out, "\033[2m… environnement du projet transmis : %d paquet(s), %d commande(s) de setup\033[0m\r\n", len(merged.Packages), len(merged.Setup))
	}
	if err := e.waitUserReady(ctx, obj, out, time.Duration(merged.UserReadyCeiling())*time.Second); err != nil {
		res.err = err
	}
	return res
}

// sessionCertainlyAbsent : tmux a répondu « pas de session » (code 1 du has-session, jamais un échec du contrôle : 125/126/127 du moteur, délai, signal). k8s : « kubectl exec » rend aussi 1 sur
// un échec de l'API, donc la réponse « ABSENT » du conteneur est exigée en plus.
func (e Engine) sessionCertainlyAbsent(obj string) bool {
	err := e.Exec(obj, false, nil, io.Discard, TmuxIn("has-session", "-t", "="+CtrSession)...)
	if err == nil {
		return false
	}
	var xe *exec.ExitError
	if !errors.As(err, &xe) || xe.ExitCode() != 1 {
		return false
	}
	if e.B.K8s() {
		return e.SessionAbsentSure(obj)
	}
	return true
}

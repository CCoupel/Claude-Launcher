package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// Changement d'image d'un projet d'utilisateur depuis les Réglages (#419, LOT-2.2) : contrôles et écriture de env.json par l'appelant, recréation ici.
//   - k8s : patch de l'image du StatefulSet (+ annotation cl.image), puis « delete pod --wait=false » ; attente bornée ; ImagePullBackOff (ou délai dépassé) → re-patch vers l'ancienne image
//     (retour arrière) et ErrImageRolledBack ;
//   - docker/podman : recreateContainer (déroulé P27 : l'ancien est rétabli si la création, le démarrage ou l'inspection échoue) avec l'image demandée.
// Le volume n'est jamais touché. Le jeton (10 min, lié au projet ET à l'image demandée) est exigé quand une session est ouverte.

// ErrImageRolledBack : la nouvelle image n'a pas pu être utilisée ; le projet est revenu à l'ancienne (aucune perte de données).
var ErrImageRolledBack = errors.New("la nouvelle image n'a pas pu être utilisée : l'ancienne image est rétablie")

// ErrImageNotRestored : le retour arrière k8s a échoué (re-patch refusé ou image non rétablie) : le StatefulSet peut rester sur la nouvelle image — à vérifier.
var ErrImageNotRestored = errors.New("la nouvelle image n'a pas pu être utilisée ET l'ancienne image n'a pas pu être rétablie : l'image du projet est à vérifier")

// ErrImageNotStopped : image changée, mais le conteneur du projet arrêté n'a pas pu être re-arrêté (il tourne, sans session).
var ErrImageNotStopped = errors.New("image changée, mais le conteneur n'a pas pu être arrêté : arrête le projet")

var (
	imagePodWait = 180 * time.Second // attente bornée du pod k8s recréé (tirage d'image ou démarrage plus long : retour arrière, dit au message)
	imagePodTick = 2 * time.Second
)

// ImageChangeArgs : arguments liés au jeton — docker/podman : l'argv de « create » ; k8s : « set-image » et l'image.
func (e Engine) ImageChangeArgs(cat, name, newImage string) ([]string, error) {
	if err := CheckUserImage(newImage); err != nil {
		return nil, err
	}
	if e.B.K8s() {
		return []string{"set-image", newImage}, nil
	}
	return e.RecreateArgs(cat, name, newImage, e.imageChangeOptions(cat, name, io.Discard))
}

// imageChangeOptions : options conteneur du projet (cpus, mémoire…) ; illisibles : défauts du backend, dits dans log.
func (e Engine) imageChangeOptions(cat, name string, log io.Writer) ContainerOptions {
	co := e.userDefaultOptions()
	if v, verr := e.UserProjectValues(cat, name); verr != nil {
		fmt.Fprintf(log, "options du conteneur illisibles : valeurs par défaut du backend\n")
	} else if c, ps := ParseContainerOptionsFor(e.B.Type, ContainerRaw{Cpus: v["cpus"], Memory: v["memory"], PidsLimit: v["pids_limit"], ShmSize: v["shm_size"], Gpus: v["gpus"]}); len(ps) == 0 {
		co = c
	}
	return co
}

// ImageChangeToken : le jeton de confirmation du changement d'image (session ouverte).
func (e Engine) ImageChangeToken(cat, name, newImage string) (string, error) {
	args, err := e.ImageChangeArgs(cat, name, newImage)
	if err != nil {
		return "", err
	}
	return e.RecreateToken(e.ObjectName(cat, name), args), nil
}

// ApplyImageChange : applique la nouvelle image à l'objet du projet. needToken : une session est ouverte, le jeton est consommé d'abord (refus : ErrRecreateUnconfirmed, rien n'a changé).
// prepare : l'écriture de env.json par l'appelant, après le jeton et avant la recréation (son échec annule tout). wasRunning : l'objet tourne. Un échec rend l'ancien état de l'objet ;
// ErrImageRolledBack dit que la nouvelle image n'a pas pu être tirée. L'appelant restaure alors env.json et son sceau.
func (e Engine) ApplyImageChange(cat, name, oldImage, newImage, token string, needToken, wasRunning bool, prepare func() error, log io.Writer) error {
	obj := e.ObjectName(cat, name)
	args, err := e.ImageChangeArgs(cat, name, newImage)
	if err != nil {
		return err
	}
	if oerr := e.ownerOf(obj); oerr != nil {
		return oerr
	}
	if e.B.K8s() { // l'image ACTUELLE du StatefulSet fait foi pour le retour arrière : inconnue, rien n'est changé
		cur, cerr := e.output(e.kcmdD(userReadTimeout, "get", "statefulset", obj, "-o", `jsonpath={.spec.template.spec.containers[0].image}`), maxSmallOut)
		if im := strings.TrimSpace(string(cur)); cerr != nil || CheckUserImage(im) != nil {
			return errors.New("image actuelle du projet inconnue (lecture du StatefulSet impossible) : rien n'est modifié")
		} else {
			oldImage = im
		}
	}
	if needToken && !e.consumeRecreateToken(token, obj, args) {
		return ErrRecreateUnconfirmed
	}
	if prepare != nil {
		if perr := prepare(); perr != nil {
			return perr
		}
	}
	if e.B.K8s() {
		return e.k8sImageChange(obj, oldImage, newImage, wasRunning)
	}
	if rerr := e.recreateContainer(obj, args, e.RecreateToken(obj, args), wasRunning, time.Now(), nil); rerr != nil {
		var rb *recreateRolledBack
		if errors.As(rerr, &rb) {
			return fmt.Errorf("%w (%s)", ErrImageRolledBack, rerr.Error())
		}
		return rerr
	}
	if !wasRunning { // un projet arrêté le reste : la recréation démarre le nouveau conteneur, arrêté ici et vérifié
		serr := e.cmd("stop", obj).Run()
		if _, running, ok := e.UserBootState(obj); serr != nil && (!ok || running) || ok && running {
			return ErrImageNotStopped
		}
	}
	return nil
}

func (e Engine) k8sPatchImage(obj, image string) error {
	patch, _ := json.Marshal(map[string]any{
		"metadata": map[string]any{"annotations": map[string]string{"cl.image": image}},
		"spec": map[string]any{"template": map[string]any{
			"spec": map[string]any{"containers": []map[string]any{{"name": "main", "image": image}}}}},
	})
	return e.kcmd("patch", "statefulset", obj, "-p", string(patch)).Run()
}

func (e Engine) k8sImageChange(obj, oldImage, newImage string, wasRunning bool) error {
	if err := e.k8sPatchImage(obj, newImage); err != nil {
		return errors.New("patch de l'image impossible : rien n'est changé")
	}
	if !wasRunning {
		return nil
	}
	pod := UserPodName(obj)
	_ = e.kcmd("delete", "pod", pod, "--wait=false").Run()
	back := func(why string) error { // retour arrière : l'ancienne image (patch ET relecture vérifiés), un nouveau pod
		if perr := e.k8sPatchImage(obj, oldImage); perr != nil {
			return fmt.Errorf("%w (%s)", ErrImageNotRestored, why)
		}
		if cur, cerr := e.output(e.kcmdD(userReadTimeout, "get", "statefulset", obj, "-o", `jsonpath={.spec.template.spec.containers[0].image}`), maxSmallOut); cerr != nil || strings.TrimSpace(string(cur)) != oldImage {
			return fmt.Errorf("%w (%s)", ErrImageNotRestored, why)
		}
		_ = e.kcmd("delete", "pod", pod, "--wait=false").Run()
		return fmt.Errorf("%w (%s)", ErrImageRolledBack, why)
	}
	deadline := time.Now().Add(imagePodWait)
	for {
		out, err := e.output(e.kcmdD(userReadTimeout, "get", "pod", pod, "-o",
			`jsonpath={.spec.containers[0].image}|{.status.containerStatuses[0].state.waiting.reason}|{.status.containerStatuses[0].ready}`), maxSmallOut)
		if err == nil {
			f := strings.SplitN(strings.TrimSpace(string(out)), "|", 3)
			for len(f) < 3 {
				f = append(f, "")
			}
			switch {
			case f[1] == "ImagePullBackOff" || f[1] == "ErrImagePull" || f[1] == "InvalidImageName":
				return back(f[1])
			case f[0] == newImage && f[2] == "true":
				return nil
			}
		}
		if time.Now().After(deadline) {
			return back(fmt.Sprintf("délai de %d s dépassé : tirage de l'image ou démarrage trop long", int(imagePodWait/time.Second)))
		}
		time.Sleep(imagePodTick)
	}
}

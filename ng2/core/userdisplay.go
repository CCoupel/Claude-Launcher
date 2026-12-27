package core

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Réglages d'affichage d'un projet d'utilisateur (couleur, organisation, masquage des inactifs) : rangés dans l'état du projet SUR LE BACKEND
// (ProjectMeta : annotation cl.meta ou .claude-launcher/state.json), jamais dans le config.conf de l'administrateur.

var metaLocks sync.Map // objet → *sync.Mutex : lecture-modification-écriture de l'état d'un projet

func lockMeta(obj string) func() {
	m, _ := metaLocks.LoadOrStore(obj, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// readMetaNow : l'état rangé du projet (annotation lue à l'instant, ou state.json). (nil, nil) : ABSENT ou illisible (un état corrompu est réécrit) ;
// une erreur de LECTURE (délai, API ou conteneur injoignable) est rendue : l'appelant n'écrit alors RIEN (échec fermé, jamais d'état reconstruit vide).
func (e Engine) readMetaNow(cat, name string) (*ProjectMeta, error) {
	obj := e.ObjectName(cat, name)
	if e.B.K8s() {
		out, err := e.output(e.kcmdD(userReadTimeout, "get", "statefulset", obj, "-o", `jsonpath={.metadata.annotations.cl\.meta}`), maxUserMeta+1)
		if err != nil && !errors.Is(err, ErrOutputTooLarge) {
			return nil, errors.New("lecture de l'état impossible : réessaie dans un instant")
		}
		raw := strings.TrimSpace(string(out))
		if raw == "" {
			return nil, nil
		}
		m, perr := ParseProjectState([]byte(raw))
		if perr != nil {
			return nil, nil
		}
		return &m, nil
	}
	out, err := e.execOut(obj, userReadTimeout, maxUserMeta+64, nil, "sh", "-c",
		`if [ -f "$1" ] && [ ! -L "$1" ]; then echo present; head -c $2 -- "$1"; else echo absent; fi`, "sh", UserProjectDir(cat, name)+"/.claude-launcher/state.json", strconv.Itoa(maxUserMeta+1))
	if err != nil && !errors.Is(err, ErrOutputTooLarge) {
		return nil, errors.New("lecture de l'état impossible : le projet doit être en marche")
	}
	head, body, _ := bytes.Cut(out, []byte("\n"))
	switch string(head) {
	case "absent":
		return nil, nil
	case "present":
		m, perr := ParseProjectState(bytes.TrimSpace(body))
		if perr != nil {
			return nil, nil
		}
		return &m, nil
	}
	return nil, errors.New("lecture de l'état impossible")
}

// writeMeta : range l'état (annotation k8s, ou state.json dans le volume : conteneur démarré si besoin).
func (e Engine) writeMeta(cat, name string, m ProjectMeta) error {
	obj := e.ObjectName(cat, name)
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
	return e.safeWrite(obj, UserProjectDir(cat, name)+"/.claude-launcher/state.json", b, maxUserMeta)
}

// SetUserLaunch : change le modèle et l'effort de claude du projet (#451) — valeur de Models / Efforts, « inherit » ou « » : retirée (hérite du compte) ;
// nil : inchangé. Même verrou, même lecture fermée en échec que SetUserDisplay.
func (e Engine) SetUserLaunch(cat, name string, model, effort *string, now time.Time) error {
	obj := e.ObjectName(cat, name)
	defer lockMeta(obj)()
	cur, rerr := e.readMetaNow(cat, name)
	if rerr != nil {
		return rerr
	}
	m := ProjectMeta{Seen: now.UTC(), Team: []string{}}
	if cur != nil {
		m = *cur
	}
	norm := func(v string) string {
		if v == DefaultInherit {
			return ""
		}
		return v
	}
	if model != nil {
		m.Model = norm(*model)
	}
	if effort != nil {
		m.Effort = norm(*effort)
	}
	if !m.validDisplay() {
		return errors.New("modèle ou effort invalide")
	}
	return e.writeMeta(cat, name, m)
}

// SetUserDisplay : change les réglages d'affichage fournis (nil = inchangé ; « » = valeur par défaut) en gardant le reste de l'état. Valeurs bornées.
func (e Engine) SetUserDisplay(cat, name string, color, layout, hideIdle *string, now time.Time) error {
	obj := e.ObjectName(cat, name)
	defer lockMeta(obj)()
	cur, rerr := e.readMetaNow(cat, name)
	if rerr != nil {
		return rerr
	}
	m := ProjectMeta{Seen: now.UTC(), Team: []string{}}
	if cur != nil {
		m = *cur
	}
	if color != nil {
		m.Color = *color
	}
	if layout != nil {
		m.Layout = *layout
	}
	if hideIdle != nil {
		m.HideIdle = *hideIdle
		if m.HideIdle == HideIdleDefault {
			m.HideIdle = ""
		}
	}
	if !m.validDisplay() {
		return errors.New("réglage d'affichage invalide")
	}
	// docker / podman : l'état est écrit dans le volume par le conteneur, qui doit déjà tourner : un projet arrêté n'est JAMAIS démarré par un réglage
	// (comme l'admin, qui écrit sans démarrer) — la lecture ci-dessus échoue alors et rien n'est écrit.
	return e.writeMeta(cat, name, m)
}

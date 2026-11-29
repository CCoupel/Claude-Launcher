package core

import (
	"errors"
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

// readMetaNow : l'état rangé du projet (annotation lue à l'instant, ou state.json) ; nil si absent ou illisible.
func (e Engine) readMetaNow(cat, name string) *ProjectMeta {
	if e.B.K8s() {
		obj := e.ObjectName(cat, name)
		out, err := e.output(e.kcmdD(userReadTimeout, "get", "statefulset", obj, "-o", `jsonpath={.metadata.annotations.cl\.meta}`), maxUserMeta+1)
		if err != nil || strings.TrimSpace(string(out)) == "" {
			return nil
		}
		m, perr := ParseProjectState([]byte(strings.TrimSpace(string(out))))
		if perr != nil {
			return nil
		}
		return &m
	}
	m, err := e.ReadStoppedState(cat, name)
	if err != nil {
		return nil
	}
	return m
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

// SetUserDisplay : change les réglages d'affichage fournis (nil = inchangé ; « » = valeur par défaut) en gardant le reste de l'état. Valeurs bornées.
func (e Engine) SetUserDisplay(cat, name string, color, layout, hideIdle *string, now time.Time) error {
	obj := e.ObjectName(cat, name)
	defer lockMeta(obj)()
	cur := e.readMetaNow(cat, name)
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
	if !e.B.K8s() { // docker / podman : l'état est écrit dans le volume, par le conteneur
		if err := e.StartUserProject(cat, name); err != nil {
			return err
		}
	}
	return e.writeMeta(cat, name, m)
}

package core

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// #438 (P1) — notice « à redémarrer » : un projet EN MARCHE dont les valeurs appliquées diffèrent des valeurs effectives sur un champ de #438. Rien n'est stocké : calculée à la
// découverte, une lecture groupée par backend ; jamais sur un doute (lecture impossible : pas de notice) ; aucun arrêt ni redémarrage automatique (contrat §5).

// ResChange : un changement en attente (champ du contrat §2 ou « run_as »).
type ResChange struct {
	Field string `json:"field"`
	From  string `json:"from"`
	To    string `json:"to"`
}

// RestartNotice : causes (user, backend, project, owner) et changements.
type RestartNotice struct {
	Causes  []string    `json:"causes"`
	Changes []ResChange `json:"changes"`
}

var restartCauseOrder = []string{"user", "backend", "project", "owner"}

// restartNoticeOf : notice d'un projet en marche d'après ses valeurs appliquées (ap : le POD / conteneur en marche), la valeur propre j (jOK faux : illisible → seulement l'uid).
func (e Engine) restartNoticeOf(ap resApplied, j ResSet, jOK bool) *RestartNotice {
	causes := map[string]bool{}
	var changes []ResChange
	if jOK {
		want, _ := e.B.wantRes(j)
		fields, from, to := resDiff(ap.Set, want)
		src := e.B.ResSources(j)
		for _, f := range fields {
			if f == "container.gpus" && e.B.Type == "podman" {
				continue
			}
			c := src[f]
			switch c {
			case "platform", "backend":
				c = "backend"
			case "project":
			default:
				c = "user"
			}
			causes[c] = true
			changes = append(changes, ResChange{Field: ResUIKey(f), From: from[f], To: to[f]})
		}
	}
	au, ag, ok := parseUIDLabel(ap.UID)
	if !ok {
		au, ag = e.B.legacyRunAs()
	}
	if wu, wg := e.B.runAs(); au != wu || ag != wg {
		causes["owner"] = true
		changes = append(changes, ResChange{Field: "runAs", From: fmt.Sprintf("%d:%d", au, ag), To: fmt.Sprintf("%d:%d", wu, wg)})
	}
	if len(changes) == 0 {
		return nil
	}
	n := &RestartNotice{Changes: changes}
	for _, c := range restartCauseOrder {
		if causes[c] {
			n.Causes = append(n.Causes, c)
		}
	}
	return n
}

// jFromMeta : valeurs propres d'après l'état rangé m ; sans `res` : étiquette cl.res = hérite de tout, sinon classement P6 sur les valeurs appliquées de l'OBJET (stable tant qu'il n'a pas été appliqué).
func (e Engine) jFromMeta(m *ProjectMeta, objApplied resApplied) ResSet {
	if m != nil && m.Res != nil {
		j, _ := m.Res.Set()
		return j
	}
	if objApplied.Classed {
		return ResSet{}
	}
	return e.B.classifyRes(objApplied.Set)
}

var restartMetaCache sync.Map // backend|uid|objet → {meta, exp} : state.json d'un projet docker/podman en marche (lecture par le compagnon, au plus une par minute)

type restartMetaEntry struct {
	m   *ProjectMeta
	ok  bool
	exp time.Time
}

// AttachRestartNotices : pose la notice sur les projets EN MARCHE concernés (p.Restart). Lecture groupée : k8s, les StatefulSets de l'identité (réglages et annotation cl.meta) et leurs pods (valeurs en
// marche) ; docker/podman, un « inspect » de tous les conteneurs en marche. Illisible : aucune notice.
func (e Engine) AttachRestartNotices(ps []UserProject) {
	var idx []int
	var objs []string
	for i, p := range ps {
		if p.Running && !p.FilesMode && p.Object != "" {
			idx = append(idx, i)
			objs = append(objs, p.Object)
		}
	}
	if len(idx) == 0 {
		return
	}
	var objApplied map[string]resApplied
	var metas map[string]string
	var ok bool
	if e.B.K8s() { // toujours la lecture groupée (StatefulSets de l'identité) : une seule commande quel que soit le nombre de projets
		objApplied, metas, ok = e.readAppliedList(objs)
	} else {
		objApplied, metas, ok = e.readAppliedMany(objs)
	}
	if !ok {
		return
	}
	run := objApplied // valeurs EN MARCHE : docker/podman = le conteneur ; k8s = le pod (le gabarit change dès l'enregistrement, le pod au redémarrage)
	if e.B.K8s() {
		pods, pok := e.readPodsApplied()
		if !pok {
			return
		}
		run = map[string]resApplied{}
		for o, a := range objApplied {
			if pa, has := pods[o]; has {
				pa.Classed, pa.Running = a.Classed, true
				run[o] = pa
			}
		}
	}
	for _, i := range idx {
		p := &ps[i]
		oa, has := objApplied[p.Object]
		ra, hasRun := run[p.Object]
		if !has || !hasRun {
			continue
		}
		var m *ProjectMeta
		jOK := true
		if e.B.K8s() {
			if raw := metas[p.Object]; raw != "" {
				if mm, err := ParseProjectState([]byte(raw)); err == nil {
					m = &mm
				}
			}
		} else {
			m, jOK = e.cachedRunningMeta(p.Category, p.Project, p.Object)
		}
		var j ResSet
		if jOK {
			j = e.jFromMeta(m, oa)
		}
		p.Restart = e.restartNoticeOf(ra, j, jOK)
	}
}

func (e Engine) cachedRunningMeta(cat, name, obj string) (*ProjectMeta, bool) {
	k := e.uidCacheKey(obj)
	if v, ok := restartMetaCache.Load(k); ok {
		if c := v.(restartMetaEntry); time.Now().Before(c.exp) {
			return c.m, c.ok
		}
	}
	m, err := e.readProjectMeta(cat, name)
	restartMetaCache.Store(k, restartMetaEntry{m: m, ok: err == nil, exp: time.Now().Add(time.Minute)})
	return m, err == nil
}

// readPodsApplied : valeurs en marche des pods de l'identité (une lecture groupée), par nom de StatefulSet (nom du pod sans « -0 »).
func (e Engine) readPodsApplied() (map[string]resApplied, bool) {
	out, err := e.output(e.kcmdD(userReadTimeout, "get", "pods", "-l", "cl.launcher=ng2,cl.user="+e.B.uid, "-o", "json"), maxListOut)
	if err != nil {
		return nil, false
	}
	var l struct {
		Items []k8sResItem `json:"items"`
	}
	if json.Unmarshal(out, &l) != nil {
		return nil, false
	}
	res := map[string]resApplied{}
	for _, it := range l.Items {
		if a, ok := it.applied(e.B.uid, true); ok {
			res[strings.TrimSuffix(it.Metadata.Name, "-0")] = a
		}
	}
	return res, true
}

// RestartBlocks : projets de la même identité sur ce backend qui tournent avec un autre uid que (uid:gid) — cause « owner » : ils bloquent le démarrage des autres (contrat §7).
func (e Engine) RestartBlocks(ps []UserProject) []string {
	var out []string
	for _, p := range ps {
		if p.Restart != nil {
			for _, c := range p.Restart.Causes {
				if c == "owner" {
					out = append(out, p.Category+"/"+p.Project)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

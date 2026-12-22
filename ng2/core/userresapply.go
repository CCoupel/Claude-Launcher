package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// #438 — lecture des valeurs APPLIQUÉES sur l'objet, classement des projets existants (P6) et application au démarrage (contrat §6.2).

// Étiquettes posées à la création (#438) : cl.uid = « <uid>-<gid> » appliqué à l'objet ; cl.res = « 1 » : projet créé sous la v8.2.4 (il hérite de tout tant que son état ne dit pas autre chose).
const (
	userUIDLabel = "cl.uid"
	userResLabel = "cl.res"
)

// resApplied : ce que porte l'objet d'un projet.
type resApplied struct {
	Set     ResSet
	UID     string // « <uid>-<gid> » ; vide : objet d'avant la v8.2.4
	Classed bool   // étiquette cl.res
	Running bool
}

// k8sResItem / dockerResItem : les champs lus d'un StatefulSet (ou d'un pod) et d'un « inspect ».
type k8sResItem struct {
	Metadata struct {
		Name        string            `json:"name"`
		Labels      map[string]string `json:"labels"`
		Annotations map[string]string `json:"annotations"`
	} `json:"metadata"`
	Spec struct {
		Replicas *int `json:"replicas"`
		Template struct {
			Spec struct {
				Containers []k8sResCtr `json:"containers"`
			} `json:"spec"`
		} `json:"template"`
		Containers []k8sResCtr `json:"containers"` // pod
	} `json:"spec"`
}

type k8sResCtr struct {
	Name      string `json:"name"`
	Resources struct {
		Requests, Limits map[string]string
	} `json:"resources"`
}

func (it k8sResItem) applied(uid string, pod bool) (a resApplied, ok bool) {
	cs := it.Spec.Template.Spec.Containers
	if pod {
		cs = it.Spec.Containers
	}
	if len(cs) == 0 || it.Metadata.Labels["cl.user"] != uid {
		return a, false
	}
	c := cs[0]
	for _, x := range cs {
		if x.Name == "main" {
			c = x
		}
	}
	a.Set.Pod = PodSimple{CPURequest: c.Resources.Requests["cpu"], MemRequest: c.Resources.Requests["memory"], CPULimit: c.Resources.Limits["cpu"],
		MemLimit: c.Resources.Limits["memory"], Ephemeral: c.Resources.Limits["ephemeral-storage"]}
	a.UID, a.Classed = it.Metadata.Labels[userUIDLabel], it.Metadata.Labels[userResLabel] == "1"
	if !pod {
		a.Running = it.Spec.Replicas != nil && *it.Spec.Replicas != 0
	}
	return a, true
}

type dockerResItem struct {
	Name       string `json:"Name"`
	HostConfig struct {
		NanoCpus       int64
		Memory         int64
		PidsLimit      int64
		ShmSize        int64
		DeviceRequests []struct{ Count int }
	} `json:"HostConfig"`
	Config struct {
		Labels map[string]string `json:"Labels"`
	} `json:"Config"`
	State struct {
		Running bool `json:"Running"`
	} `json:"State"`
}

func (it dockerResItem) applied(uid string) (a resApplied, ok bool) {
	if it.Config.Labels["cl.user"] != uid {
		return a, false
	}
	hc := it.HostConfig
	if hc.NanoCpus > 0 {
		a.Set.Ctr.Cpus = strconv.FormatFloat(float64(hc.NanoCpus)/1e9, 'f', -1, 64)
	}
	a.Set.Ctr.Memory = bytesToSize(hc.Memory)
	if hc.PidsLimit > 0 {
		a.Set.Ctr.PidsLimit = strconv.FormatInt(hc.PidsLimit, 10)
	}
	a.Set.Ctr.ShmSize = bytesToSize(hc.ShmSize)
	for _, d := range hc.DeviceRequests {
		if d.Count < 0 {
			a.Set.Ctr.Gpus = "all"
		} else if d.Count > 0 && a.Set.Ctr.Gpus != "all" {
			a.Set.Ctr.Gpus = strconv.Itoa(d.Count)
		}
	}
	a.UID, a.Classed, a.Running = it.Config.Labels[userUIDLabel], it.Config.Labels[userResLabel] == "1", it.State.Running
	return a, true
}

// readApplied : valeurs appliquées, étiquettes et état de l'objet (une lecture). ok faux : illisible (jamais d'action sur un doute).
func (e Engine) readApplied(obj string) (a resApplied, ok bool) {
	m, _, ok := e.readAppliedMany([]string{obj})
	if !ok {
		return a, false
	}
	a, ok = m[obj]
	return a, ok
}

// listStatefulSetsApplied : les StatefulSets de l'identité, une lecture groupée.
func (e Engine) listStatefulSetsApplied() ([]k8sResItem, bool) {
	out, err := e.output(e.kcmdD(userReadTimeout, "get", "statefulsets", "-l", "cl.launcher=ng2,cl.user="+e.B.uid, "-o", "json"), maxListOut)
	var l struct {
		Items []k8sResItem `json:"items"`
	}
	if err != nil || json.Unmarshal(out, &l) != nil {
		return nil, false
	}
	return l.Items, true
}

// readAppliedList : k8s, valeurs appliquées des objets demandés d'après UNE lecture groupée.
func (e Engine) readAppliedList(objs []string) (map[string]resApplied, map[string]string, bool) {
	items, ok := e.listStatefulSetsApplied()
	if !ok {
		return nil, nil, false
	}
	res, metas := map[string]resApplied{}, map[string]string{}
	for _, it := range items {
		if a, good := it.applied(e.B.uid, false); good {
			res[it.Metadata.Name], metas[it.Metadata.Name] = a, it.Metadata.Annotations["cl.meta"]
		}
	}
	return res, metas, true
}

// readAppliedMany : une lecture groupée par backend (k8s : les StatefulSets de l'identité ; docker/podman : un seul inspect). metas : annotation cl.meta (k8s). ok faux : lecture impossible.
func (e Engine) readAppliedMany(objs []string) (res map[string]resApplied, metas map[string]string, ok bool) {
	res, metas = map[string]resApplied{}, map[string]string{}
	if len(objs) == 0 {
		return res, metas, true
	}
	if e.B.K8s() {
		var items []k8sResItem
		if len(objs) == 1 { // un seul objet : lecture ciblée (readApplied)
			out, err := e.output(e.kcmdD(userReadTimeout, "get", "statefulset", objs[0], "-o", "json"), maxListOut)
			var it k8sResItem
			if err != nil || json.Unmarshal(out, &it) != nil {
				return nil, nil, false
			}
			items = []k8sResItem{it}
		} else {
			items, ok = e.listStatefulSetsApplied()
			if !ok {
				return nil, nil, false
			}
		}
		for _, it := range items {
			if a, good := it.applied(e.B.uid, false); good {
				n := it.Metadata.Name
				if n == "" && len(objs) == 1 {
					n = objs[0]
				}
				res[n], metas[n] = a, it.Metadata.Annotations["cl.meta"]
			}
		}
		return res, metas, true
	}
	args := append([]string{"inspect"}, objs...)
	out, err := e.output(e.cmdD(userReadTimeout, args...), maxListOut)
	var items []dockerResItem
	if err != nil || json.Unmarshal(out, &items) != nil {
		return nil, nil, false
	}
	for _, it := range items {
		if a, good := it.applied(e.B.uid); good {
			res[strings.TrimPrefix(it.Name, "/")] = a
		}
	}
	return res, metas, true
}

// bytesToSize : octets → forme « <n>m » (ou « <n>b »), vide si non positif.
func bytesToSize(n int64) string {
	switch {
	case n <= 0:
		return ""
	case n%(1<<20) == 0:
		return strconv.FormatInt(n>>20, 10) + "m"
	}
	return strconv.FormatInt(n, 10) + "b"
}

// resEqual : deux valeurs d'un champ sont-elles égales après normalisation (octets, décimales, quantités : « 8g » = « 8192m », « 2000m » = « 2 ») ? Deux valeurs vides : égales.
func resEqual(field, a, b string) bool {
	if a == b {
		return true
	}
	if a == "" || b == "" {
		return false
	}
	switch field {
	case "container.memory", "container.shm_size":
		if sizeRE.MatchString(a) && sizeRE.MatchString(b) {
			return sizeBytes(a) == sizeBytes(b)
		}
	case "container.cpus":
		x, e1 := strconv.ParseFloat(a, 64)
		y, e2 := strconv.ParseFloat(b, 64)
		return e1 == nil && e2 == nil && x == y
	case "container.pids_limit", "container.gpus":
		return false
	default: // k8s : quantités
		x, ok1 := parseQty(a)
		y, ok2 := parseQty(b)
		return ok1 && ok2 && x == y
	}
	return false
}

// resDiff : champs dont les valeurs diffèrent (nom du contrat → ancien, nouveau).
func resDiff(applied, want ResSet) (fields []string, from, to map[string]string) {
	af, wf := applied.Fields(), want.Fields()
	from, to = map[string]string{}, map[string]string{}
	for _, f := range resFieldOrder {
		if !resEqual(f, af[f], wf[f]) {
			fields = append(fields, f)
			from[f], to[f] = af[f], wf[f]
		}
	}
	return fields, from, to
}

var resFieldOrder = []string{"pod.requests.cpu", "pod.requests.memory", "pod.limits.cpu", "pod.limits.memory", "pod.limits.ephemeral-storage",
	"container.cpus", "container.memory", "container.pids_limit", "container.shm_size", "container.gpus"}

// legacyRes : valeur qu'un projet créé AVANT la v8.2.4 recevait à sa création : B, sinon P (U ignoré).
func (b BackendConf) legacyRes() ResSet {
	p, back := b.resLevels()
	return back.Over(p)
}

// classifyRes : P6 — projet non classé : une valeur appliquée différente de celle qu'il aurait reçue à sa création (B, sinon P ; U ignoré) est PROPRE au projet ; égale : héritée.
func (b BackendConf) classifyRes(applied ResSet) ResSet {
	leg := b.legacyRes().Fields()
	var own ResSet
	for f, v := range applied.Fields() {
		if !resEqual(f, v, leg[f]) {
			own = own.with(f, v)
		}
	}
	if b.Type == "podman" { // gpus sans effet sur podman : jamais propre
		own.Ctr.Gpus = ""
	}
	return own
}

// with : s avec le champ f posé à v.
func (s ResSet) with(f, v string) ResSet {
	switch f {
	case "pod.requests.cpu":
		s.Pod.CPURequest = v
	case "pod.requests.memory":
		s.Pod.MemRequest = v
	case "pod.limits.cpu":
		s.Pod.CPULimit = v
	case "pod.limits.memory":
		s.Pod.MemLimit = v
	case "pod.limits.ephemeral-storage":
		s.Pod.Ephemeral = v
	case "container.cpus":
		s.Ctr.Cpus = v
	case "container.memory":
		s.Ctr.Memory = v
	case "container.pids_limit":
		s.Ctr.PidsLimit = v
	case "container.shm_size":
		s.Ctr.ShmSize = v
	case "container.gpus":
		s.Ctr.Gpus = v
	}
	return s
}

// wantRes : valeur effective du backend pour le projet (J, B, U, P), champ par champ, après validation (RS8) ; warn : lignes du journal.
func (b BackendConf) wantRes(j ResSet) (want ResSet, warn []string) {
	if b.K8s() {
		r, w := b.effectivePodResources(j)
		return ResSet{Pod: podSimpleOfResources(r)}, w
	}
	return ResSet{Ctr: ContainerRaw(b.effectiveContainerOptions(j))}, nil
}

// readProjectMeta : l'état rangé du projet, arrêté ou non. k8s : annotation ; docker/podman : state.json par le compagnon. (nil, nil) : absent. Erreur : illisible (jamais d'écriture ensuite).
func (e Engine) readProjectMeta(cat, name string) (*ProjectMeta, error) {
	if e.B.K8s() {
		return e.readMetaNow(cat, name)
	}
	raw, found, err := e.readProjectFile(UserProjectDir(cat, name)+"/.claude-launcher/state.json", maxUserMeta+1)
	if err != nil {
		return nil, err
	}
	if !found || len(raw) > maxUserMeta {
		return nil, nil
	}
	m, perr := ParseProjectState(raw)
	if perr != nil {
		return nil, nil // état corrompu : réécrit
	}
	return &m, nil
}

// writeProjectRes : range `res` dans l'état du projet (lecture-modification-écriture, sous le verrou de l'objet), en gardant le reste.
func (e Engine) writeProjectRes(cat, name string, res *ProjectRes) error {
	obj := e.ObjectName(cat, name)
	defer lockMeta(obj)()
	cur, err := e.readProjectMeta(cat, name)
	if err != nil {
		return err
	}
	m := ProjectMeta{Seen: time.Now().UTC(), Team: []string{}}
	if cur != nil {
		m = *cur
	}
	m.Res = res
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
	return e.writeProjectFile(UserProjectDir(cat, name)+"/.claude-launcher/state.json", b, maxUserMeta, "")
}

// projectJ : valeurs propres du projet (niveau J). `res` rangé : revalidé à l'usage. Absent : étiquette cl.res (projet de la v8.2.4) = hérite de tout ; sinon classement P6 sur les
// valeurs appliquées. persist : un classement est écrit AVANT toute application (sinon la déduction se ferait sur des valeurs déjà changées). ok faux : illisible, rien ne doit être changé.
func (e Engine) projectJ(cat, name string, ap resApplied, persist bool, log io.Writer) (j ResSet, ok bool) {
	m, err := e.readProjectMeta(cat, name)
	if err != nil {
		if log != nil {
			fmt.Fprintf(log, "  ressources : état du projet illisible (%s) : valeurs actuelles gardées\n", ScrubMessage(err.Error()))
		}
		return ResSet{}, false
	}
	if m != nil && m.Res != nil {
		j, warn := m.Res.Set()
		for _, w := range warn {
			if log != nil {
				fmt.Fprintf(log, "  ressources du projet ignorées : %s\n", w)
			}
		}
		return j, true
	}
	if ap.Classed {
		return ResSet{}, true
	}
	j = e.B.classifyRes(ap.Set)
	if persist {
		if err := e.writeProjectRes(cat, name, ProjectResOf(j)); err != nil {
			if log != nil {
				fmt.Fprintf(log, "  ressources : classement du projet non enregistré (%s) : valeurs actuelles gardées\n", ScrubMessage(err.Error()))
			}
			return ResSet{}, false
		}
		e.resAudit("project.resources", cat, name, map[string]string{"action": "classify", "to": strings.Join(sortedKeys(j.Fields()), ",")})
	}
	return j, true
}

func sortedKeys(m map[string]string) []string {
	var k []string
	for _, f := range resFieldOrder {
		if _, ok := m[f]; ok {
			k = append(k, f)
		}
	}
	return k
}

func (e Engine) resAudit(method, cat, name string, extra map[string]string) {
	extra["backend"] = e.B.Name
	secAudit(AuditEntry{User: e.B.uid, Method: method, Target: e.B.uid, Project: cat + "/" + name, OK: true, Extra: extra})
}

// effectiveCtrOptions : options docker/podman effectives d'un projet EXISTANT (J relu) — pour la recréation (contrat §6.2 : valeurs effectives, jamais celles de l'ancien conteneur).
func (e Engine) effectiveCtrOptions(cat, name, obj string) (ContainerOptions, bool) {
	ap, ok := e.readApplied(obj)
	if !ok {
		return ContainerOptions{}, false
	}
	j, ok := e.projectJ(cat, name, ap, true, nil)
	if !ok {
		return ContainerOptions{}, false
	}
	return e.B.effectiveContainerOptions(j), true
}

// applyUserResources : un projet ARRÊTÉ reçoit les ressources effectives avant son démarrage (contrat §6.2). k8s : patch de `resources` (champs posés explicitement, null pour retirer, précondition
// resourceVersion) ; docker/podman : cpus / memory / pids_limit par « update » (refusé : recréation), shm_size / gpus par recréation. Un projet en marche n'est jamais touché. Lecture impossible :
// rien n'est changé (ligne au journal), le démarrage continue.
func (e Engine) applyUserResources(cat, name, obj string, running bool, log io.Writer) error {
	if running {
		return nil
	}
	ap, ok := e.readApplied(obj)
	if !ok || ap.Running {
		return nil
	}
	j, ok := e.projectJ(cat, name, ap, true, log)
	if !ok {
		return nil
	}
	want, warn := e.B.wantRes(j)
	for _, w := range warn {
		fmt.Fprintf(log, "  ressources : %s (demande ramenée à la limite)\n", w)
	}
	fields, _, to := resDiff(ap.Set, want)
	if e.B.Type == "podman" {
		fields = dropField(fields, "container.gpus")
	}
	if len(fields) == 0 {
		return nil
	}
	fmt.Fprintf(log, "  ressources du conteneur : %s\n", strings.Join(fields, ", "))
	if e.B.K8s() {
		rv, stopped, rok := e.k8sStoppedRV(obj)
		if !rok {
			return e.secUnverifiable(cat, name, log)
		}
		if !stopped {
			return nil
		}
		if err := e.patchUserResources(obj, fields, to, rv); err != nil {
			return err
		}
		e.resAudit("container.resources", cat, name, map[string]string{"action": "patch", "to": strings.Join(fields, ",")})
		return nil
	}
	hot, recreate := []string{}, false
	for _, f := range fields {
		switch f {
		case "container.cpus", "container.memory", "container.pids_limit":
			hot = append(hot, f)
		default:
			recreate = true
		}
	}
	if !recreate && len(hot) > 0 {
		c := ContainerOptions{Cpus: to["container.cpus"], Memory: to["container.memory"], PidsLimit: to["container.pids_limit"]}
		if err := e.UpdateContainerHot(cat, name, c); err == nil {
			e.resAudit("container.resources", cat, name, map[string]string{"action": "update", "to": strings.Join(fields, ",")})
			return nil
		}
		fmt.Fprintf(log, "  « update » refusé : recréation du conteneur\n") // repli (déroulé P27)
	}
	if err := e.recreateUserCtr(cat, name, obj, false, log); err != nil {
		if errors.Is(err, errRecreateRunning) {
			return nil
		}
		return errors.New("ressources du conteneur non appliquées : " + ScrubMessage(err.Error()))
	}
	e.resAudit("container.resources", cat, name, map[string]string{"action": "recreate", "to": strings.Join(fields, ",")})
	return nil
}

func dropField(fs []string, f string) []string {
	out := fs[:0:0]
	for _, x := range fs {
		if x != f {
			out = append(out, x)
		}
	}
	return out
}

// patchUserResources (k8s) : patch strategic de `resources` du conteneur main — seulement les champs de l'écart, la valeur voulue ou null (retrait) ; précondition resourceVersion.
func (e Engine) patchUserResources(obj string, fields []string, to map[string]string, rv string) error {
	req, lim := map[string]any{}, map[string]any{}
	for _, f := range fields {
		var v any
		if t := to[f]; t != "" {
			v = t
		}
		switch f {
		case "pod.requests.cpu":
			req["cpu"] = v
		case "pod.requests.memory":
			req["memory"] = v
		case "pod.limits.cpu":
			lim["cpu"] = v
		case "pod.limits.memory":
			lim["memory"] = v
		case "pod.limits.ephemeral-storage":
			lim["ephemeral-storage"] = v
		}
	}
	res := map[string]any{}
	if len(req) > 0 {
		res["requests"] = req
	}
	if len(lim) > 0 {
		res["limits"] = lim
	}
	patch, _ := json.Marshal(map[string]any{
		"metadata": map[string]any{"resourceVersion": rv},
		"spec":     map[string]any{"template": map[string]any{"spec": map[string]any{"containers": []any{map[string]any{"name": "main", "resources": res}}}}},
	})
	if out, err := combinedOut(e.kcmd("patch", "statefulset", obj, "--type=strategic", "-p", string(patch))); err != nil {
		if strings.Contains(string(out), "the object has been modified") || strings.Contains(string(out), "Conflict") {
			return errors.New("ressources du conteneur non appliquées : le projet a changé pendant la mise à jour, réessaie")
		}
		if pe := e.explainApply(string(out)); pe != nil {
			return pe
		}
		return errors.New("ressources du conteneur non appliquées : le cluster a refusé la mise à jour du projet (" + ScrubMessage(firstLine(string(out), err)) + ")")
	}
	return nil
}

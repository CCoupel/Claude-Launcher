package core

import (
	"errors"
	"fmt"
	"gopkg.in/yaml.v3"
	"os"
	"strconv"
	"strings"
)

// #438 (v8.2.4) — ressources et utilisateur des conteneurs hérités de l'utilisateur (contracts/user-resources.md).
//
// Niveaux, du plus faible au plus fort : P (plateforme) < U (Mes paramètres : defaults.resources / defaults.run_as du backends.json de l'identité)
// < B (backend propre) < J (projet). Valeur effective = J, sinon B, sinon U, sinon P, CHAMP PAR CHAMP ; un champ vide n'est pas posé à ce niveau.

// ResSet : les dix champs de ressources hérités (chaîne vide : non posé à ce niveau). Pod = k8s, Ctr = docker/podman.
type ResSet struct {
	Pod PodSimple
	Ctr ContainerRaw
}

// Over : s l'emporte, champ par champ, sur base (un champ vide de s prend celui de base).
func (s ResSet) Over(base ResSet) ResSet {
	pick := func(a, b string) string {
		if a != "" {
			return a
		}
		return b
	}
	return ResSet{
		Pod: PodSimple{CPURequest: pick(s.Pod.CPURequest, base.Pod.CPURequest), CPULimit: pick(s.Pod.CPULimit, base.Pod.CPULimit),
			MemRequest: pick(s.Pod.MemRequest, base.Pod.MemRequest), MemLimit: pick(s.Pod.MemLimit, base.Pod.MemLimit), Ephemeral: pick(s.Pod.Ephemeral, base.Pod.Ephemeral)},
		Ctr: ContainerRaw{Cpus: pick(s.Ctr.Cpus, base.Ctr.Cpus), Memory: pick(s.Ctr.Memory, base.Ctr.Memory), PidsLimit: pick(s.Ctr.PidsLimit, base.Ctr.PidsLimit),
			ShmSize: pick(s.Ctr.ShmSize, base.Ctr.ShmSize), Gpus: pick(s.Ctr.Gpus, base.Ctr.Gpus)},
	}
}

// Empty : aucun champ posé.
func (s ResSet) Empty() bool { return s == ResSet{} }

// Fields : champ (nom du contrat §2, ex. « pod.limits.memory ») → valeur, seulement les champs posés.
func (s ResSet) Fields() map[string]string {
	m := map[string]string{}
	for _, kv := range [][2]string{
		{"pod.requests.cpu", s.Pod.CPURequest}, {"pod.limits.cpu", s.Pod.CPULimit}, {"pod.requests.memory", s.Pod.MemRequest},
		{"pod.limits.memory", s.Pod.MemLimit}, {"pod.limits.ephemeral-storage", s.Pod.Ephemeral},
		{"container.cpus", s.Ctr.Cpus}, {"container.memory", s.Ctr.Memory}, {"container.pids_limit", s.Ctr.PidsLimit},
		{"container.shm_size", s.Ctr.ShmSize}, {"container.gpus", s.Ctr.Gpus},
	} {
		if kv[1] != "" {
			m[kv[0]] = kv[1]
		}
	}
	return m
}

// UserRes : niveau U — ce que l'utilisateur a posé dans Mes paramètres (« defaults » de son backends.json).
type UserRes struct {
	Set   ResSet
	RunAs *RunAsConf
}

// resourcesRaw : « defaults.resources » → ResSet, strict : clés connues seulement (liste blanche fermée), valeurs texte ou nombre. Problèmes nommés par chemin.
func parseResSetMap(m map[string]any, base string) (ResSet, []OptionProblem) {
	var s ResSet
	var ps []OptionProblem
	bad := func(path, msg string) { ps = append(ps, prob(path, "", "invalid", msg)) }
	scalar := func(path string, v any) (string, bool) {
		switch x := v.(type) {
		case string:
			return strings.TrimSpace(x), true
		case int:
			return strconv.Itoa(x), true
		case int64:
			return strconv.FormatInt(x, 10), true
		case uint64:
			return strconv.FormatUint(x, 10), true
		case float64:
			return strconv.FormatFloat(x, 'f', -1, 64), true
		case nil:
			return "", true
		}
		bad(path, "valeur texte ou nombre attendue")
		return "", false
	}
	sub := func(v any, path string) map[string]any {
		if v == nil {
			return nil
		}
		x, ok := v.(map[string]any)
		if !ok {
			bad(path, "objet attendu")
		}
		return x
	}
	for k, v := range m {
		switch k {
		case "pod":
			pm := sub(v, base+".pod")
			for pk, pv := range pm {
				switch pk {
				case "requests", "limits":
					rm := sub(pv, base+".pod."+pk)
					for rk, rv := range rm {
						path := base + ".pod." + pk + "." + rk
						val, ok := scalar(path, rv)
						if !ok {
							continue
						}
						switch {
						case pk == "requests" && rk == "cpu":
							s.Pod.CPURequest = val
						case pk == "requests" && rk == "memory":
							s.Pod.MemRequest = val
						case pk == "limits" && rk == "cpu":
							s.Pod.CPULimit = val
						case pk == "limits" && rk == "memory":
							s.Pod.MemLimit = val
						case pk == "limits" && rk == "ephemeral-storage":
							s.Pod.Ephemeral = val
						default:
							bad(path, "champ inconnu")
						}
					}
				default:
					bad(base+".pod."+pk, "champ inconnu (requests ou limits)")
				}
			}
		case "container":
			cm := sub(v, base+".container")
			for ck, cv := range cm {
				path := base + ".container." + ck
				val, ok := scalar(path, cv)
				if !ok {
					continue
				}
				switch ck {
				case "cpus":
					s.Ctr.Cpus = val
				case "memory":
					s.Ctr.Memory = val
				case "pids_limit":
					s.Ctr.PidsLimit = val
				case "shm_size":
					s.Ctr.ShmSize = val
				case "gpus":
					s.Ctr.Gpus = val
				default:
					bad(path, "champ inconnu")
				}
			}
		default:
			bad(base+"."+k, "champ inconnu (pod ou container)")
		}
	}
	// validations de forme (mêmes règles que la page du projet) ; les noms de chemin sont ceux du contrat
	_, pps := ParsePodOptions(s.Pod, nil)
	_, cps := ParseContainerOptionsFor("docker", s.Ctr)
	for _, p := range append(pps, cps...) {
		ps = append(ps, prob(base+"."+p.Field, p.Path, p.Code, p.Msg))
	}
	return s, ps
}

// ParseUserDefaultsRes : « defaults.resources » et « defaults.run_as » d'un backends.json d'identité (d = le bloc defaults). Rend ce qui est valide ET les problèmes nommés par chemin
// (defaults.resources.pod.limits.cpu) ; jamais d'uid 0, jamais de clé inconnue.
func ParseUserDefaultsRes(d map[string]any) (UserRes, []OptionProblem) {
	var u UserRes
	var ps []OptionProblem
	if v, has := d["resources"]; has && v != nil {
		m, ok := v.(map[string]any)
		if !ok {
			ps = append(ps, prob("defaults.resources", "", "invalid", "objet attendu (pod, container)"))
		} else {
			var rp []OptionProblem
			u.Set, rp = parseResSetMap(m, "defaults.resources")
			ps = append(ps, rp...)
		}
	}
	if v, has := d["run_as"]; has && v != nil {
		m, ok := v.(map[string]any)
		if !ok {
			ps = append(ps, prob("defaults.run_as", "", "invalid", "objet attendu (uid, gid)"))
		} else {
			var uid, gid string
			for k, x := range m {
				s := fmt.Sprint(x)
				switch k {
				case "uid":
					uid = s
				case "gid":
					gid = s
				default:
					ps = append(ps, prob("defaults.run_as."+k, "", "invalid", "champ inconnu (uid, gid)"))
				}
			}
			r, rps := ParseRunAs(uid, gid)
			for _, p := range rps {
				ps = append(ps, prob("defaults."+strings.Replace(p.Field, "pod.run_as", "run_as", 1), p.Path, p.Code, p.Msg))
			}
			if len(rps) == 0 {
				u.RunAs = &RunAsConf{UID: int64(r.UID), GID: int64(r.GID)}
			}
		}
	}
	return u, ps
}

// podSimpleOfResources : « resources » d'un pod (map requests/limits du backend) → champs simples ; ce qui n'est pas une quantité texte ou nombre est ignoré.
func podSimpleOfResources(v any) PodSimple {
	var s PodSimple
	m, _ := v.(map[string]any)
	str := func(x any) string {
		switch t := x.(type) {
		case string:
			return strings.TrimSpace(t)
		case int:
			return strconv.Itoa(t)
		case int64:
			return strconv.FormatInt(t, 10)
		case float64:
			return strconv.FormatFloat(t, 'f', -1, 64)
		}
		return ""
	}
	req, _ := m["requests"].(map[string]any)
	lim, _ := m["limits"].(map[string]any)
	s.CPURequest, s.MemRequest = str(req["cpu"]), str(req["memory"])
	s.CPULimit, s.MemLimit, s.Ephemeral = str(lim["cpu"]), str(lim["memory"]), str(lim["ephemeral-storage"])
	return s
}

// backendRes : niveaux P et B du backend. k8s : P = « pod.resources » d'un backend de la PLATEFORME (sous U), B = « pod.resources » d'un backend PROPRE (sur U) ;
// docker/podman : P = DefaultContainerRaw, aucun niveau B (les options conteneur ne se règlent pas par backend).
func (b BackendConf) resLevels() (p, back ResSet) {
	if b.K8s() {
		pod := podSimpleOfResources(b.Pod["resources"])
		if b.user {
			return ResSet{}, ResSet{Pod: pod}
		}
		return ResSet{Pod: pod}, ResSet{}
	}
	return ResSet{Ctr: DefaultContainerRaw()}, ResSet{}
}

// EffectiveRes : valeur effective du backend pour un projet (j = valeurs propres du projet, vide : il hérite de tout) : J > B > U > P, champ par champ.
func (b BackendConf) EffectiveRes(j ResSet) ResSet {
	p, back := b.resLevels()
	var u ResSet
	if b.usr != nil {
		u = b.usr.Set
	}
	return j.Over(back.Over(u.Over(p)))
}

// ResSources : pour chaque champ posé de la valeur effective, le niveau d'où il vient (« platform », « user », « backend », « project »).
func (b BackendConf) ResSources(j ResSet) map[string]string {
	p, back := b.resLevels()
	var u ResSet
	if b.usr != nil {
		u = b.usr.Set
	}
	out := map[string]string{}
	for _, lv := range []struct {
		name string
		s    ResSet
	}{{"platform", p}, {"user", u}, {"backend", back}, {"project", j}} { // le plus fort écrase
		for f := range lv.s.Fields() {
			out[f] = lv.name
		}
	}
	return out
}

// effectivePodResources : « resources » du conteneur main d'un pod de projet pour les valeurs effectives. Sans U ni J : le « pod.resources » du backend, tel quel (RS1 : aucune différence,
// ressources étendues comprises). Sinon : une copie où les cinq champs du §2 sont posés à leur valeur effective (validée par ParsePodOptions, jamais recopiée telle quelle, RS8) ;
// un champ invalide est ignoré, une demande plus grande que la limite (niveaux différents) est ramenée à la limite (§3.2) ; le fait est rendu dans warn (journal du démarrage).
func (b BackendConf) effectivePodResources(j ResSet) (res map[string]any, warn []string) {
	raw, _ := b.Pod["resources"].(map[string]any)
	if (b.usr == nil || b.usr.Set.Pod == PodSimple{}) && j.Pod == (PodSimple{}) {
		return raw, nil
	}
	s := b.EffectiveRes(j).Pod
	_, ps := ParsePodOptions(s, nil)
	for _, p := range ps {
		warn = append(warn, p.Field+" : "+p.Msg)
		inv := p.Msg != "la limite est inférieure à la demande"
		switch p.Field {
		case "pod.requests.cpu":
			s.CPURequest = ""
		case "pod.requests.memory":
			s.MemRequest = ""
		case "pod.limits.cpu":
			if inv {
				s.CPULimit = ""
			} else {
				s.CPURequest = s.CPULimit
			}
		case "pod.limits.memory":
			if inv {
				s.MemLimit = ""
			} else {
				s.MemRequest = s.MemLimit
			}
		case "pod.limits.ephemeral-storage":
			s.Ephemeral = ""
		}
	}
	if len(ps) > 0 { // une demande ramenée peut en cacher une autre : second passage, les restes sont retirés
		if _, again := ParsePodOptions(s, nil); len(again) > 0 {
			return raw, warn
		}
	}
	out := map[string]any{}
	for _, k := range []string{"requests", "limits"} {
		m := map[string]any{}
		if r, ok := raw[k].(map[string]any); ok {
			for kk, v := range r {
				m[kk] = v
			}
		}
		out[k] = m
	}
	for k, v := range raw {
		if k != "requests" && k != "limits" {
			out[k] = v
		}
	}
	set := func(kind, key, v string) {
		if v != "" {
			out[kind].(map[string]any)[key] = v
		}
	}
	set("requests", "cpu", s.CPURequest)
	set("requests", "memory", s.MemRequest)
	set("limits", "cpu", s.CPULimit)
	set("limits", "memory", s.MemLimit)
	set("limits", "ephemeral-storage", s.Ephemeral)
	for _, k := range []string{"requests", "limits"} {
		if len(out[k].(map[string]any)) == 0 {
			delete(out, k)
		}
	}
	return out, warn
}

// effectiveContainerOptions : options docker/podman effectives (validées).
func (b BackendConf) effectiveContainerOptions(j ResSet) ContainerOptions {
	r := b.EffectiveRes(j).Ctr
	c, ps := ParseContainerOptionsFor(b.Type, r)
	if len(ps) > 0 { // champ invalide : retiré (revalidation à l'usage, RS8)
		for _, p := range ps {
			switch p.Field {
			case "container.cpus":
				r.Cpus = ""
			case "container.memory":
				r.Memory = ""
			case "container.pids_limit":
				r.PidsLimit = ""
			case "container.shm_size":
				r.ShmSize = ""
			case "container.gpus":
				r.Gpus = ""
			}
		}
		c, _ = ParseContainerOptionsFor(b.Type, r)
	}
	return c
}

// HubRunAsLocked : l'uid de cette identité est celui du chart et ne se règle pas dans Mes paramètres (P7, contrat §3.4) : l'identité du hub de la racine partagée.
func (s Identity) HubRunAsLocked() bool { return s.ID == LocalAdminID }

// LoadUserRes : niveau U de l'identité — « defaults.resources » et « defaults.run_as » de son backends.json, revalidés à chaque lecture (RS8) : un champ invalide est ignoré,
// jamais appliqué ; l'uid d'une identité verrouillée (P7) est ignoré. Fichier absent : aucun réglage (nil, nil). Fichier illisible ou invalide : erreur nommée (#445, P3) — jamais un repli silencieux.
func (s Identity) LoadUserRes() (*UserRes, error) {
	b, err := readBackendsConf(s.BackendsPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("backends.json illisible : %w", err)
	}
	return s.userResFrom(b)
}

// userResFrom : le niveau U d'un contenu déjà lu (lecture unique du fichier, #445).
func (s Identity) userResFrom(b []byte) (*UserRes, error) {
	var f struct {
		Defaults map[string]any `yaml:"defaults"`
	}
	if err := yaml.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("backends.json illisible : %w", err)
	}
	if f.Defaults == nil {
		return nil, nil
	}
	u, ps := ParseUserDefaultsRes(f.Defaults)
	u.Set = u.Set.sanitized(ps, "defaults.resources") // un champ invalide est ignoré SEUL
	if s.HubRunAsLocked() {
		u.RunAs = nil
	}
	if u.Set.Empty() && u.RunAs == nil {
		return nil, nil
	}
	return &u, nil
}

// without : s sans le champ fld (nom du contrat §2).
func (s ResSet) without(fld string) ResSet {
	switch fld {
	case "pod.requests.cpu":
		s.Pod.CPURequest = ""
	case "pod.requests.memory":
		s.Pod.MemRequest = ""
	case "pod.limits.cpu":
		s.Pod.CPULimit = ""
	case "pod.limits.memory":
		s.Pod.MemLimit = ""
	case "pod.limits.ephemeral-storage":
		s.Pod.Ephemeral = ""
	case "container.cpus":
		s.Ctr.Cpus = ""
	case "container.memory":
		s.Ctr.Memory = ""
	case "container.pids_limit":
		s.Ctr.PidsLimit = ""
	case "container.shm_size":
		s.Ctr.ShmSize = ""
	case "container.gpus":
		s.Ctr.Gpus = ""
	}
	return s
}

// applyUserRes : pose le niveau U de l'identité sur les backends (et leurs semblables du pool).
func (s Identity) applyUserRes(cs []BackendConf, u *UserRes) {
	for i := range cs {
		cs[i].usr = u
		for j := range cs[i].Mates {
			cs[i].Mates[j].usr = u
		}
	}
}

// sanitized : s sans les champs que les problèmes ps (préfixés par base) déclarent invalides ; une limite inférieure à la demande (incohérence de forme) n'est pas retirée ici : elle se règle à l'usage (§3.2).
func (s ResSet) sanitized(ps []OptionProblem, base string) ResSet {
	for _, p := range ps {
		if p.Msg == "la limite est inférieure à la demande" || !strings.HasPrefix(p.Field, base+".") {
			continue
		}
		s = s.without(strings.TrimPrefix(p.Field, base+"."))
	}
	return s
}

// ProjectRes : niveau J — valeurs propres du projet, rangées dans son état (champ « res » de ProjectMeta). {"v":1} = le projet hérite de tout ; absent = projet non classé (§8).
// Seulement les champs propres au projet ; aucun run_as (P2). Lu depuis un fichier inscriptible par la session : revalidé à chaque usage (RS8).
type ProjectRes struct {
	V         int            `json:"v"`
	Pod       map[string]any `json:"pod,omitempty"`
	Container map[string]any `json:"container,omitempty"`
}

// Set : valeurs propres validées (un champ invalide ou inconnu est ignoré) ; warn : une ligne par champ ignoré (journal du démarrage). Version inconnue : rien (hérite de tout).
func (p *ProjectRes) Set() (s ResSet, warn []string) {
	if p == nil || p.V != 1 {
		return ResSet{}, nil
	}
	m := map[string]any{}
	if len(p.Pod) > 0 {
		m["pod"] = p.Pod
	}
	if len(p.Container) > 0 {
		m["container"] = p.Container
	}
	s, ps := parseResSetMap(m, "res")
	s = s.sanitized(ps, "res")
	for _, pr := range ps {
		warn = append(warn, pr.Field+" : "+pr.Msg)
	}
	return s, warn
}

// ProjectResOf : ResSet → forme rangée (seulement les champs posés).
func ProjectResOf(s ResSet) *ProjectRes {
	r := &ProjectRes{V: 1}
	pod := map[string]any{}
	put := func(kind, key, v string) {
		if v == "" {
			return
		}
		m, _ := pod[kind].(map[string]any)
		if m == nil {
			m = map[string]any{}
			pod[kind] = m
		}
		m[key] = v
	}
	put("requests", "cpu", s.Pod.CPURequest)
	put("requests", "memory", s.Pod.MemRequest)
	put("limits", "cpu", s.Pod.CPULimit)
	put("limits", "memory", s.Pod.MemLimit)
	put("limits", "ephemeral-storage", s.Pod.Ephemeral)
	if len(pod) > 0 {
		r.Pod = pod
	}
	c := map[string]any{}
	for k, v := range map[string]string{"cpus": s.Ctr.Cpus, "memory": s.Ctr.Memory, "pids_limit": s.Ctr.PidsLimit, "shm_size": s.Ctr.ShmSize, "gpus": s.Ctr.Gpus} {
		if v != "" {
			c[k] = v
		}
	}
	if len(c) > 0 {
		r.Container = c
	}
	return r
}

// Noms d'interface (page du projet, « values » de projectSettings) ↔ champs du contrat §2.
var resUIKeys = [][2]string{
	{"pod.requests.cpu", "cpuRequest"}, {"pod.requests.memory", "memRequest"}, {"pod.limits.cpu", "cpuLimit"}, {"pod.limits.memory", "memLimit"},
	{"pod.limits.ephemeral-storage", "ephemeral"}, {"container.cpus", "cpus"}, {"container.memory", "memory"}, {"container.pids_limit", "pids_limit"},
	{"container.shm_size", "shm_size"}, {"container.gpus", "gpus"},
}

// ResUIKey : nom d'interface d'un champ du contrat (vide : inconnu).
func ResUIKey(field string) string {
	for _, kv := range resUIKeys {
		if kv[0] == field {
			return kv[1]
		}
	}
	return ""
}

// ApplyUI : s avec les champs de values (noms d'interface) posés ; une valeur vide RETIRE la valeur propre (le projet hérite) ; une clé absente est inchangée ; clé inconnue ignorée.
func (s ResSet) ApplyUI(values map[string]string) ResSet {
	for _, kv := range resUIKeys {
		if v, has := values[kv[1]]; has {
			s = s.with(kv[0], strings.TrimSpace(v))
		}
	}
	return s
}

// UIValues : champs posés, par nom d'interface.
func (s ResSet) UIValues() map[string]string {
	m := map[string]string{}
	for f, v := range s.Fields() {
		m[ResUIKey(f)] = v
	}
	return m
}

// RunAsSource : d'où vient l'uid effectif du backend : « backend » (run_as d'un backend propre), « user » (Mes paramètres), « platform » (backend de la plateforme ou chart).
func (b BackendConf) RunAsSource() string {
	ok := func(r *RunAsConf) bool { return r != nil && validID(r.UID) && validID(r.GID) }
	switch {
	case b.user && ok(b.RunAs):
		return "backend"
	case b.usr != nil && ok(b.usr.RunAs):
		return "user"
	}
	return "platform"
}

// ResInherited : pour chaque champ posé de la valeur effective SANS le niveau projet (ce que prendrait un champ vidé), la valeur et son niveau — noms d'interface.
func (b BackendConf) ResInherited() map[string]map[string]string {
	eff := b.EffectiveRes(ResSet{})
	src := b.ResSources(ResSet{})
	out := map[string]map[string]string{}
	for f, v := range eff.Fields() {
		out[ResUIKey(f)] = map[string]string{"value": v, "from": src[f]}
	}
	return out
}

// ProjectResView : valeurs propres (J), valeurs appliquées et étiquettes d'un projet, pour la page du projet. ok faux : illisible.
func (e Engine) ProjectResView(cat, name string) (own ResSet, ap resApplied, ok bool) {
	obj := e.ObjectName(cat, name)
	ap, ok = e.readApplied(obj)
	if !ok {
		return ResSet{}, ap, false
	}
	m, err := e.readProjectMeta(cat, name)
	if err != nil {
		return ResSet{}, ap, false
	}
	return e.jFromMeta(m, ap), ap, true
}

// SaveProjectRes : range les valeurs propres du projet (res) ; audit project.resources.
func (e Engine) SaveProjectRes(cat, name string, own ResSet) error {
	if err := e.writeProjectRes(cat, name, ProjectResOf(own)); err != nil {
		return err
	}
	e.resAudit("project.resources", cat, name, map[string]string{"action": "set", "to": strings.Join(sortedKeys(own.Fields()), ",")})
	return nil
}

// EffectiveSet : valeur effective du backend pour des valeurs propres (J), champ par champ.
func (b BackendConf) EffectiveSet(own ResSet) ResSet { return b.EffectiveRes(own) }

// OwnPodResources : « pod.resources » PROPRE du backend (niveau B) — vide pour un backend de la plateforme ou docker/podman.
func (b BackendConf) OwnPodResources() ResSet {
	if b.K8s() && b.user {
		return ResSet{Pod: podSimpleOfResources(b.Pod["resources"])}
	}
	return ResSet{}
}

// OwnRunAs : « run_as » PROPRE du backend (niveau B), nil si absent ou invalide ou si le backend vient de la plateforme.
func (b BackendConf) OwnRunAs() *RunAsConf {
	if b.user && b.RunAs != nil && validID(b.RunAs.UID) && validID(b.RunAs.GID) {
		return b.RunAs
	}
	return nil
}

// AuditUserResources : audit « user.resources » — avant → après de defaults.resources / defaults.run_as (formes canoniques courtes, jamais un secret).
func AuditUserResources(uid string, from, to string) {
	secAudit(AuditEntry{User: uid, Method: "user.resources", Target: uid, OK: true, Extra: map[string]string{"from": from, "to": to}})
}

// UserResCanonical : forme canonique courte du niveau U d'un contenu backends.json (comparaison avant/après, audit).
func UserResCanonical(content []byte) string {
	var f struct {
		Defaults map[string]any `yaml:"defaults"`
	}
	if yaml.Unmarshal(content, &f) != nil || f.Defaults == nil {
		return ""
	}
	u, _ := ParseUserDefaultsRes(f.Defaults)
	var parts []string
	fs := u.Set.Fields()
	for _, k := range resFieldOrder {
		if v, ok := fs[k]; ok {
			parts = append(parts, k+"="+v)
		}
	}
	if u.RunAs != nil {
		parts = append(parts, fmt.Sprintf("run_as=%d:%d", u.RunAs.UID, u.RunAs.GID))
	}
	s := strings.Join(parts, " ")
	if len(s) > 400 {
		s = s[:400]
	}
	return s
}

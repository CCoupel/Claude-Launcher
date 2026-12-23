package desktop

import (
	"fmt"
	"sort"

	"claude-launcher-ng2/core"
)

// #438 — userResourcesInfo (contracts/user-resources.md §9) : ce que la boîte « Ressources et utilisateur des conteneurs » de Mes paramètres › Défauts affiche. Lecture seule, espace de l'identité.
// Les champs de ressources portent les noms du contrat §2 (pod.requests.cpu, container.memory…), sauf dans projectSettings (noms de la page du projet).

func resSetJSON(s core.ResSet) map[string]any {
	r := core.ProjectResOf(s)
	out := map[string]any{}
	if len(r.Pod) > 0 {
		out["pod"] = r.Pod
	}
	if len(r.Container) > 0 {
		out["container"] = r.Container
	}
	return out
}

func (u *userSpace) userResourcesInfo() (any, error) {
	bs, ur, ownErr, err := u.loadBackendsRes() // une seule lecture : backends et niveau U
	out := map[string]any{}
	defs := map[string]any{}
	switch { // #445 : fichier refusé ou illisible — la boîte l'affiche (error), sans planter ; refus en bloc : aucun backend propre
	case err != nil:
		out["error"] = err.Error()
	case ownErr != nil:
		out["error"] = ownErr.Error()
	}
	if ur != nil {
		if len(resSetJSON(ur.Set)) > 0 {
			defs["resources"] = resSetJSON(ur.Set)
		}
		if ur.RunAs != nil {
			defs["run_as"] = map[string]any{"uid": ur.RunAs.UID, "gid": ur.RunAs.GID}
		}
	}
	out["defaults"] = defs
	pu, pg := core.UserRunAs()
	out["platform"] = map[string]any{"pod": resSetJSON(core.ResSet{Pod: core.DefaultPodSimple()})["pod"], "container": resSetJSON(core.ResSet{Ctr: core.DefaultContainerRaw()})["container"], "run_as": map[string]any{"uid": pu, "gid": pg}}
	if u.sp.HubRunAsLocked() {
		out["runAsLocked"] = "hub" // P7 : l'uid de l'identité du hub est celui du chart
	}
	disc, _ := u.discover(false)
	rows := []map[string]any{}
	for _, b := range bs {
		if b.Type == "host" {
			continue
		}
		kind := "container"
		if b.K8s() {
			kind = "k8s"
		}
		eff := b.EffectiveRes(core.ResSet{})
		src := b.ResSources(core.ResSet{})
		uid, gid := b.RunAsValues()
		row := map[string]any{"name": b.Name, "kind": kind, "platform": u.sp.PlatformBackend(b.Name),
			"effective": map[string]any{"values": eff.Fields(), "from": src},
			"runAs":     map[string]any{"uid": uid, "gid": gid, "from": b.RunAsSource()}}
		override := map[string]any{}
		if r := b.OwnPodResources(); !r.Empty() {
			override["resources"] = resSetJSON(r)
		}
		if ra := b.OwnRunAs(); ra != nil {
			override["run_as"] = map[string]any{"uid": ra.UID, "gid": ra.GID}
		}
		row["override"] = override
		running, overriding := []map[string]any{}, []map[string]any{}
		n := 0
		if d := disc[b.Name]; d != nil {
			n = len(d.projects)
			for _, p := range d.projects {
				id := core.UserProjectID(p.Backend, p.Category, p.Project)
				if p.Running {
					ru := fmt.Sprintf("%d:%d", uid, gid)
					if p.Restart != nil {
						for _, c := range p.Restart.Changes {
							if c.Field == "runAs" {
								ru = c.From
							}
						}
					}
					running = append(running, map[string]any{"project": id, "uid": ru, "restart": p.Restart != nil})
				}
				if p.Meta != nil && p.Meta.Res != nil {
					if own, _ := p.Meta.Res.Set(); !own.Empty() {
						fs := []string{}
						for f := range own.Fields() {
							fs = append(fs, f)
						}
						sort.Strings(fs)
						overriding = append(overriding, map[string]any{"project": id, "fields": fs})
					}
				}
			}
		}
		row["projects"], row["running"], row["overriding"] = n, running, overriding
		rows = append(rows, row)
	}
	out["backends"] = rows
	return out, nil
}

// restartList : projets en marche concernés par une notice « à redémarrer » (réponse de configApply, contrat §9), d'après une découverte fraîche.
func (u *userSpace) restartList() []map[string]string {
	disc, _ := u.discover(true)
	out := []map[string]string{}
	for b, d := range disc {
		if d == nil {
			continue
		}
		for _, p := range d.projects {
			if p.Running && p.Restart != nil {
				out = append(out, map[string]string{"project": core.UserProjectID(p.Backend, p.Category, p.Project), "backend": b})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["project"] < out[j]["project"] })
	return out
}

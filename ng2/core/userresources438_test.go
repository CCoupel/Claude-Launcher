package core

import (
	"strings"
	"testing"
)

// #438 — niveaux U/B/P : résolution champ par champ, validation des « defaults » de l'identité, uid.

func TestRes438ParseUserDefaults(t *testing.T) {
	u, ps := ParseUserDefaultsRes(map[string]any{
		"resources": map[string]any{
			"pod":       map[string]any{"requests": map[string]any{"cpu": "500m"}, "limits": map[string]any{"cpu": 4, "memory": "8Gi"}},
			"container": map[string]any{"memory": "8g"},
		},
		"run_as": map[string]any{"uid": 1000, "gid": 1000},
	})
	if len(ps) != 0 {
		t.Fatalf("problèmes : %+v", ps)
	}
	if u.Set.Pod.CPURequest != "500m" || u.Set.Pod.CPULimit != "4" || u.Set.Pod.MemLimit != "8Gi" || u.Set.Ctr.Memory != "8g" || u.RunAs == nil || u.RunAs.UID != 1000 {
		t.Errorf("valeurs : %+v %+v", u.Set, u.RunAs)
	}
	for name, d := range map[string]map[string]any{
		"clé inconnue":     {"resources": map[string]any{"pod": map[string]any{"limits": map[string]any{"gpu": "1"}}}},
		"groupe inconnu":   {"resources": map[string]any{"host": map[string]any{}}},
		"quantité":         {"resources": map[string]any{"pod": map[string]any{"limits": map[string]any{"cpu": "beaucoup"}}}},
		"limite < demande": {"resources": map[string]any{"pod": map[string]any{"requests": map[string]any{"cpu": "4"}, "limits": map[string]any{"cpu": "2"}}}},
		"mémoire docker":   {"resources": map[string]any{"container": map[string]any{"memory": "huge"}}},
		"uid 0":            {"run_as": map[string]any{"uid": 0, "gid": 1000}},
		"clé run_as":       {"run_as": map[string]any{"uid": 1000, "gid": 1000, "x": 1}},
	} {
		if _, ps := ParseUserDefaultsRes(d); len(ps) == 0 {
			t.Errorf("%s : refus attendu", name)
		}
	}
	if _, ps := ParseUserDefaultsRes(map[string]any{"resources": map[string]any{"pod": map[string]any{"limits": map[string]any{"cpu": "x"}}}}); len(ps) == 0 || !strings.HasPrefix(ps[0].Field, "defaults.resources.pod.limits.cpu") {
		t.Errorf("refus non nommé par chemin : %+v", ps)
	}
}

func TestRes438ResolutionChampParChamp(t *testing.T) {
	// k8s propre : B (pod.resources du backend) sur U ; J sur B.
	b := BackendConf{Type: "k8s", user: true, Pod: map[string]any{"resources": map[string]any{"limits": map[string]any{"memory": "2Gi"}}},
		usr: &UserRes{Set: ResSet{Pod: PodSimple{CPULimit: "4", MemLimit: "8Gi"}}}}
	e := b.EffectiveRes(ResSet{})
	if e.Pod.MemLimit != "2Gi" || e.Pod.CPULimit != "4" {
		t.Errorf("B > U champ par champ : %+v", e.Pod)
	}
	if e := b.EffectiveRes(ResSet{Pod: PodSimple{MemLimit: "1Gi"}}); e.Pod.MemLimit != "1Gi" {
		t.Errorf("J > B : %+v", e.Pod)
	}
	src := b.ResSources(ResSet{Pod: PodSimple{CPULimit: "3"}})
	if src["pod.limits.memory"] != "backend" || src["pod.limits.cpu"] != "project" {
		t.Errorf("sources : %v", src)
	}
	// backend de la plateforme : son pod.resources est un défaut P, SOUS U.
	pf := BackendConf{Type: "k8s", Pod: map[string]any{"resources": map[string]any{"limits": map[string]any{"memory": "2Gi", "cpu": "1"}}},
		usr: &UserRes{Set: ResSet{Pod: PodSimple{MemLimit: "8Gi"}}}}
	if e := pf.EffectiveRes(ResSet{}); e.Pod.MemLimit != "8Gi" || e.Pod.CPULimit != "1" {
		t.Errorf("U > P : %+v", e.Pod)
	}
	// docker : P = DefaultContainerRaw, U dessus.
	d := BackendConf{Type: "docker", usr: &UserRes{Set: ResSet{Ctr: ContainerRaw{Memory: "8g"}}}}
	if c := d.effectiveContainerOptions(ResSet{}); c.Memory != "8g" || c.Cpus != "2" || c.PidsLimit != "4096" || c.ShmSize != "256m" {
		t.Errorf("docker : %+v", c)
	}
	// sans réglage : exactement les valeurs d'avant (RS1)
	if c := (BackendConf{Type: "docker"}).effectiveContainerOptions(ResSet{}); c.Args() == nil || strings.Join(c.Args(), " ") != "--cpus=2 --memory=4g --pids-limit=4096 --shm-size=256m" {
		t.Errorf("RS1 docker : %v", c.Args())
	}
	raw := map[string]any{"limits": map[string]any{"cpu": "1"}, "nvidia": "x"}
	if r, _ := (BackendConf{Type: "k8s", user: true, Pod: map[string]any{"resources": raw}}).effectivePodResources(ResSet{}); r["nvidia"] != "x" || len(r) != 2 {
		t.Errorf("RS1 k8s : la valeur du backend doit être rendue telle quelle : %v", r)
	}
}

func TestRes438DemandeRamenee(t *testing.T) {
	b := BackendConf{Type: "k8s", user: true, usr: &UserRes{Set: ResSet{Pod: PodSimple{CPURequest: "4"}}}}
	r, warn := b.effectivePodResources(ResSet{Pod: PodSimple{CPULimit: "2"}})
	if len(warn) == 0 {
		t.Error("une ligne de journal est attendue")
	}
	if lim, _ := r["limits"].(map[string]any); lim["cpu"] != "2" {
		t.Errorf("limite : %v", r)
	}
	if req, _ := r["requests"].(map[string]any); req["cpu"] != "2" {
		t.Errorf("demande ramenée à la limite attendue : %v", r)
	}
}

func TestRes438Uid(t *testing.T) {
	t.Setenv(UsersRunAsUIDVar, "2000")
	t.Setenv(UsersRunAsGIDVar, "2000")
	chk := func(name string, b BackendConf, uid int64) {
		t.Helper()
		if u, _ := b.runAs(); u != uid {
			t.Errorf("%s : uid %d, attendu %d", name, u, uid)
		}
	}
	chk("chart", BackendConf{user: true}, 2000)
	chk("U propre", BackendConf{user: true, usr: &UserRes{RunAs: &RunAsConf{UID: 1000, GID: 1000}}}, 1000)
	chk("B sur U", BackendConf{user: true, RunAs: &RunAsConf{UID: 3000, GID: 3000}, usr: &UserRes{RunAs: &RunAsConf{UID: 1000, GID: 1000}}}, 3000)
	chk("plateforme sous U (P4)", BackendConf{RunAs: &RunAsConf{UID: 3000, GID: 3000}, usr: &UserRes{RunAs: &RunAsConf{UID: 1000, GID: 1000}}}, 1000)
	chk("plateforme sans U", BackendConf{RunAs: &RunAsConf{UID: 3000, GID: 3000}}, 3000)
	chk("uid 0 ignoré", BackendConf{user: true, usr: &UserRes{RunAs: &RunAsConf{UID: 0, GID: 0}}}, 2000)
}

func TestRes438ValidationEtHub(t *testing.T) {
	doc := []byte(`{"defaults":{"resources":{"pod":{"limits":{"cpu":"4"}}},"run_as":{"uid":1000,"gid":1000}}}`)
	if ps := (Identity{ID: "github-9"}).userResProblems(doc); len(ps) != 0 {
		t.Errorf("utilisateur : %+v", ps)
	}
	ps := (Identity{ID: LocalAdminID}).userResProblems(doc)
	if len(ps) != 1 || ps[0].Cat != "hub" || !strings.Contains(ps[0].Message, "defaults.run_as") {
		t.Errorf("hub : refus nommé attendu : %+v", ps)
	}
	bad := []byte(`{"defaults":{"resources":{"pod":{"limits":{"cpu":"x"}}}}}`)
	if ps := (Identity{ID: "github-9"}).userResProblems(bad); len(ps) == 0 || !strings.Contains(ps[0].Message, "defaults.resources.pod.limits.cpu") {
		t.Errorf("refus nommé par chemin : %+v", ps)
	}
	if !userImageBlockOK(map[string]any{"defaults": map[string]any{"resources": map[string]any{}, "run_as": map[string]any{}}}) {
		t.Error("defaults.resources et run_as doivent être admis pour un utilisateur")
	}
	if userImageBlockOK(map[string]any{"defaults": map[string]any{"browser_paths": []any{}}}) {
		t.Error("les autres rubriques restent réservées à l'administrateur")
	}
}

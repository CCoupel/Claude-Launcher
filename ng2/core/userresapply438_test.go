package core

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #438 — application des ressources effectives au démarrage (contrat §6.2) et classement P6, moteur simulé.

type resFake struct{ dir string }

func (f resFake) calls() string {
	b, _ := os.ReadFile(filepath.Join(f.dir, "calls.log"))
	return string(b)
}
func (f resFake) patches() []string {
	var out []string
	for _, l := range strings.Split(f.calls(), "\n") {
		if strings.Contains(l, " patch statefulset") {
			out = append(out, l)
		}
	}
	return out
}

// resFakeKubectl : faux kubectl ; sts.json = « get statefulset -o json », meta = annotation cl.meta ; un « patch » portant cl.meta réécrit meta.
func resFakeKubectl(t *testing.T, obj, resources, labels, replicas, meta string) resFake {
	t.Helper()
	unixOnly(t)
	dir := t.TempDir()
	sts := `{"metadata":{"labels":{"cl.user":"` + e2UID + `"` + labels + `}},"spec":{"replicas":` + replicas + `,"template":{"spec":{"containers":[{"name":"main","resources":` + resources + `}]}}}}`
	_ = os.WriteFile(filepath.Join(dir, "sts.json"), []byte(sts), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "meta"), []byte(meta), 0o644)
	script := `#!/bin/sh
D="` + dir + `"
echo "ARGV: $*" >> "$D/calls.log"
case "$*" in
  *"jsonpath={.spec.replicas}|{.metadata.resourceVersion}"*) printf '` + replicas + `|7' ;;
  *"annotations.cl\.meta"*) cat "$D/meta" ;;
  *"labels.cl\.user"*) printf '` + e2UID + `' ;;
  *"get statefulset"*" -o json") cat "$D/sts.json" ;;
  *" patch statefulset"*)
    for a; do P="$a"; done
    case "$P" in *cl.meta*) printf '%s' "$P" | sed -n 's/.*"cl\.meta":"\(.*\)"}}}$/\1/p' | sed 's/\\"/"/g' > "$D/meta" ;; esac ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return resFake{dir}
}

func resWithU(e Engine, u *UserRes) Engine { e.B.usr = u; return e }

func TestRes438K8sApplicationAuDemarrage(t *testing.T) {
	e := Engine{csK8s(t, nil)}
	obj := e.ObjectName("toto", "test")
	cases := []struct {
		name      string
		u         *UserRes
		res       string
		labels    string
		meta      string
		running   bool
		wantPatch bool
		contains  string
	}{
		{"sans réglage, projet de la 8.2.4 : rien (RS1)", nil, `{}`, `,"cl.res":"1"`, "", false, false, ""},
		{"U mémoire 8Gi, projet hérité : patch", &UserRes{Set: ResSet{Pod: PodSimple{MemLimit: "8Gi"}}}, `{"limits":{"memory":"4Gi"}}`, `,"cl.res":"1"`, "", false, true, `"memory":"8Gi"`},
		{"U posé, projet en marche : rien (P2)", &UserRes{Set: ResSet{Pod: PodSimple{MemLimit: "8Gi"}}}, `{"limits":{"memory":"4Gi"}}`, `,"cl.res":"1"`, "", true, false, ""},
		{"valeur propre du projet l'emporte", &UserRes{Set: ResSet{Pod: PodSimple{MemLimit: "8Gi"}}}, `{"limits":{"memory":"2Gi"}}`, ``, `{"res":{"v":1,"pod":{"limits":{"memory":"2Gi"}}}}`, false, false, ""},
		{"valeur égale normalisée (2000m = 2) : rien", &UserRes{Set: ResSet{Pod: PodSimple{CPULimit: "2"}}}, `{"limits":{"cpu":"2000m"}}`, `,"cl.res":"1"`, "", false, false, ""},
		{"U retiré : champ retiré par null", nil, `{"limits":{"memory":"8Gi"}}`, `,"cl.res":"1"`, "", false, true, `"memory":null`},
	}
	for _, c := range cases {
		f := resFakeKubectl(t, obj, c.res, c.labels, map[bool]string{true: "1", false: "0"}[c.running], c.meta)
		var out bytes.Buffer
		if err := resWithU(e, c.u).applyUserResources("toto", "test", obj, c.running, &out); err != nil {
			t.Errorf("%s : %v", c.name, err)
			continue
		}
		ps := f.patches()
		if (len(ps) > 0) != c.wantPatch {
			t.Errorf("%s : patchs %v, attendu %v\n%s", c.name, ps, c.wantPatch, f.calls())
			continue
		}
		if c.wantPatch && (!strings.Contains(ps[0], c.contains) || !strings.Contains(ps[0], `"resourceVersion":"7"`)) {
			t.Errorf("%s : patch %s (attendu %s + resourceVersion)", c.name, ps[0], c.contains)
		}
	}
}

// P6 : projet non classé (ni res ni cl.res) : valeur différente de P/B = propre (écrite dans cl.meta avant tout patch), valeur égale = héritée.
func TestRes438K8sClassement(t *testing.T) {
	e := Engine{csK8s(t, nil)}
	obj := e.ObjectName("toto", "test")
	e.B.Pod = map[string]any{"resources": map[string]any{"limits": map[string]any{"cpu": "2"}}}
	e.B.user = false // backend de la plateforme : son pod.resources est P, sous U
	f := resFakeKubectl(t, obj, `{"limits":{"cpu":"2","memory":"8Gi"}}`, ``, "0", "")
	e = resWithU(e, &UserRes{Set: ResSet{Pod: PodSimple{CPULimit: "4", MemLimit: "16Gi"}}})
	var out bytes.Buffer
	if err := e.applyUserResources("toto", "test", obj, false, &out); err != nil {
		t.Fatal(err)
	}
	meta, _ := os.ReadFile(filepath.Join(f.dir, "meta"))
	if !strings.Contains(string(meta), `"res"`) || !strings.Contains(string(meta), "8Gi") || strings.Contains(string(meta), `"cpu"`) {
		t.Errorf("classement : mémoire 8Gi propre, cpu hérité attendus, cl.meta = %s", meta)
	}
	// cpu hérité : U (4) prend le dessus ; mémoire propre (8Gi) : inchangée
	ps := f.patches()
	last := ps[len(ps)-1]
	if !strings.Contains(last, `"cpu":"4"`) || strings.Contains(last, `"memory"`) {
		t.Errorf("patch attendu : cpu 4 seulement : %s\n%s", last, f.calls())
	}
	if strings.Index(f.calls(), "cl.meta") > strings.LastIndex(f.calls(), `"resourceVersion"`) {
		t.Error("le classement doit être écrit AVANT l'application")
	}
}

func TestRes438ClassementEgaleEtDifferente(t *testing.T) {
	b := BackendConf{Type: "docker"}
	own := b.classifyRes(ResSet{Ctr: ContainerRaw{Cpus: "2", Memory: "8192m", PidsLimit: "4096", ShmSize: "256m", Gpus: "all"}})
	if own.Ctr.Memory != "8192m" || own.Ctr.Gpus != "all" || own.Ctr.Cpus != "" || own.Ctr.PidsLimit != "" || own.Ctr.ShmSize != "" {
		t.Errorf("classement docker : %+v", own)
	}
	if own := (BackendConf{Type: "docker"}).classifyRes(ResSet{Ctr: ContainerRaw{Memory: "4096m"}}); !own.Empty() {
		t.Errorf("4096m = 4g = valeur de création : héritée : %+v", own)
	}
	if own := (BackendConf{Type: "podman"}).classifyRes(ResSet{Ctr: ContainerRaw{Gpus: "all"}}); !own.Empty() {
		t.Errorf("gpus sans effet sur podman : %+v", own)
	}
}

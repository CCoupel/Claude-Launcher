package core

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// QA 7.1.1.22 (GATE LOT-5 point 2) : un pod qui SE TERMINE (replicas 0, readyReplicas encore 1 pendant l'arrêt) n'est pas « en marche ».
func TestDiscoverK8sTerminatingPodIsNotRunning344(t *testing.T) {
	unixOnly(t)
	probe := k8sEngine281(t)
	uid, bname := probe.B.uid, probe.B.Name
	item := func(name string, replicas int) string {
		return `{"metadata":{"name":"` + UserObjName(uid, "cat", name) + `","labels":{"cl.launcher":"ng2","cl.user":"` + uid + `","cl.project":"` + name + `","cl.category":"cat","cl.backend":"` + bname + `"},"annotations":{}},` +
			`"spec":{"replicas":` + strconv.Itoa(replicas) + `,"template":{"spec":{"containers":[{"name":"main","env":[]}]}}},"status":{"readyReplicas":1}}`
	}
	jf := filepath.Join(t.TempDir(), "sts.json")
	if err := os.WriteFile(jf, []byte(`{"items":[`+item("ouvert", 1)+`,`+item("ferme", 0)+`]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	e, _ := kubeFake340(t, `case "$*" in *"get statefulsets -l"*) cat "`+jf+`" ;; esac`)
	ps, err := e.DiscoverUserProjects()
	if err != nil || len(ps) != 2 {
		t.Fatalf("découverte : %v %v", ps, err)
	}
	for _, p := range ps {
		if want := p.Project == "ouvert"; p.Running != want || p.FilesMode {
			t.Errorf("%s : Running=%v FilesMode=%v (attendu Running=%v)", p.Project, p.Running, p.FilesMode, want)
		}
	}
}

// QA 7.1.1.22 (point 3) : la garde « projet ouvert » de la suppression lit l'état EN DIRECT ; un cache « en marche » périmé ne bloque pas un projet à 0 réplique.
func TestOpenNowReadsLiveState344(t *testing.T) {
	closed, _ := kubeFake340(t, `case "$*" in *"get statefulset"*CL_START_MODE*) printf '' ;; *"get statefulset"*) printf 'x|0|99' ;; esac`)
	if closed.OpenNow("cl-x-cat-p", true) {
		t.Error("0 réplique : le cache périmé « en marche » ne doit pas faire un projet ouvert")
	}
	open, _ := kubeFake340(t, `case "$*" in *"get statefulset"*CL_START_MODE*) printf '' ;; *"get statefulset"*) printf 'x|1|99' ;; esac`)
	if !open.OpenNow("cl-x-cat-p", false) {
		t.Error("1 réplique hors mode fichiers : le projet est ouvert, même si le cache dit arrêté")
	}
	// LOT-2.3 : plus de lecture de CL_START_MODE ici (mode fichiers retiré) ; le reste d'un ancien mode est refermé par la migration unique au démarrage.
	unreadable, _ := kubeFake340(t, `exit 1`)
	if !unreadable.OpenNow("cl-x-cat-p", true) || unreadable.OpenNow("cl-x-cat-p", false) {
		t.Error("état illisible : repli sur la valeur du cache")
	}
}

func TestLiveState344(t *testing.T) {
	for want, body := range map[string]string{
		"stopped": `case "$*" in *"get statefulset"*CL_START_MODE*) printf '' ;; *"get statefulset"*) printf 'x|0|99' ;; esac`,
		"running": `case "$*" in *"get statefulset"*CL_START_MODE*) printf '' ;; *"get statefulset"*) printf 'x|1|99' ;; esac`,
	} {
		e, _ := kubeFake340(t, body)
		if got, ok := e.LiveState("cl-x-cat-p"); !ok || got != want {
			t.Errorf("%s : %q %v", want, got, ok)
		}
	}
	e, _ := kubeFake340(t, `exit 1`)
	if _, ok := e.LiveState("cl-x-cat-p"); ok {
		t.Error("illisible : ok attendu faux")
	}
}

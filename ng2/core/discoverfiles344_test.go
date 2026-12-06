package core

import (
	"os"
	"path/filepath"
	"testing"
)

// Point 2 du GATE LOT-5 : un StatefulSet en mode « fichiers » (CL_START_MODE=files) n'est PAS « running » ; un projet ouvert l'est.
func TestDiscoverK8sFilesModeIsNotRunning344(t *testing.T) {
	unixOnly(t)
	dir := t.TempDir()
	item := func(name, env string) string {
		return `{"metadata":{"name":"` + UserObjName("github-1", "cat", name) + `","labels":{"cl.launcher":"ng2","cl.user":"github-1","cl.project":"` + name + `","cl.category":"cat","cl.backend":"k"},"annotations":{}},` +
			`"spec":{"replicas":1,"template":{"spec":{"containers":[{"name":"main","env":[` + env + `]}]}}},"status":{"readyReplicas":1}}`
	}
	js := `{"items":[` + item("ouvert", ``) + `,` + item("fichiers", `{"name":"CL_START_MODE","value":"files"}`) + `]}`
	if err := os.WriteFile(filepath.Join(dir, "sts.json"), []byte(js), 0o644); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\ncat \"" + filepath.Join(dir, "sts.json") + "\"\n"
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	e := Engine{BackendConf{Name: "k", Type: "k8s", Namespace: "ns", uid: "github-1"}}
	ps, err := e.discoverK8s()
	if err != nil || len(ps) != 2 {
		t.Fatalf("découverte : %v %v", ps, err)
	}
	for _, p := range ps {
		switch p.Project {
		case "ouvert":
			if !p.Running || p.FilesMode {
				t.Errorf("projet ouvert : %+v", p)
			}
		case "fichiers":
			if p.Running || !p.FilesMode {
				t.Errorf("mode fichiers présenté comme running : %+v", p)
			}
		}
	}
}

// Revue : le ramasse-miettes referme un pod k8s resté en mode « fichiers » (Running=false, FilesMode=true depuis la découverte) ; jamais un projet ouvert.
func TestCollectFilesModeK8sClosesFilesModePod353(t *testing.T) {
	unixOnly(t)
	probe := k8sEngine281(t)
	uid, bname := probe.B.uid, probe.B.Name
	item := func(name, env string) string {
		return `{"metadata":{"name":"` + UserObjName(uid, "cat", name) + `","labels":{"cl.launcher":"ng2","cl.user":"` + uid + `","cl.project":"` + name + `","cl.category":"cat","cl.backend":"` + bname + `"},"annotations":{}},` +
			`"spec":{"replicas":1,"template":{"spec":{"containers":[{"name":"main","env":[` + env + `]}]}}},"status":{"readyReplicas":1}}`
	}
	js := `{"items":[` + item("ouvert", ``) + `,` + item("orphelin", `{"name":"CL_START_MODE","value":"files"}`) + `]}`
	jf := filepath.Join(t.TempDir(), "sts.json")
	if err := os.WriteFile(jf, []byte(js), 0o644); err != nil {
		t.Fatal(err)
	}
	orphan := UserObjName(uid, "cat", "orphelin")
	e, log := kubeFake340(t, `case "$*" in
  *"get statefulsets -l"*) cat "`+jf+`" ;;
  *"get statefulset `+orphan+`"*CL_START_MODE*) printf files ;;
esac`)
	od := filesCloseRetryDelay
	filesCloseRetryDelay = 0
	defer func() { filesCloseRetryDelay = od }()
	closed := e.CollectFilesMode()
	b, _ := os.ReadFile(log)
	if len(closed) != 1 || closed[0] != orphan {
		t.Fatalf("refermé : %v (seul le pod en mode fichiers attendu) ; appels :\n%s", closed, b)
	}
}

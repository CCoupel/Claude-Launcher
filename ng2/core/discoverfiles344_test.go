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

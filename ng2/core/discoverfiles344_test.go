package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

// Revue : pas de recréation sous une action « fichiers » en cours (conteneur actif renommé, action perdue) ; le jeton n'est pas consommé.
func TestRecreateRefusedDuringFilesAction353(t *testing.T) {
	r := rcTools(t, true)
	e := Engine{rcBackend(t)}
	name := "cl-proj"
	args := []string{"create", "--name", name, "--shm-size", "1g", "debian:12"}
	filesActions.Store(name, &filesAction{op: FilesWrite, started: time.Now(), cancel: func() {}})
	tok := e.RecreateToken(name, args)
	err := e.RecreateContainer(name, args, tok, true, rcNow)
	filesActions.Delete(name)
	if err != ErrRecreateFilesAction {
		t.Fatalf("recréation sous action : %v", err)
	}
	for _, c := range r.calls() {
		if strings.HasPrefix(c, "stop") || strings.HasPrefix(c, "rename") || strings.HasPrefix(c, "create") || strings.HasPrefix(c, "rm") {
			t.Errorf("commande lancée malgré le refus : %s", c)
		}
	}
	if err := e.RecreateContainer(name, args, tok, true, rcNow); err == ErrRecreateFilesAction || err == ErrRecreateUnconfirmed {
		t.Errorf("après l'action, le même jeton doit rester valable : %v", err)
	}
}

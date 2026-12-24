package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

)

// GATE LOT-2 (#158) : l'étape GitHub du rafraîchissement.

func githubProject(t *testing.T, ghScript string) (a *App, r *recorder, path string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("faux gh en shell : hors Windows")
	}
	ps := sandbox(t, "", "alpha")
	path = ps[0]
	cfg, _ := os.ReadFile(filepath.Join(path, ".git", "config"))
	_ = os.WriteFile(filepath.Join(path, ".git", "config"), append(cfg, []byte("[remote \"origin\"]\n\turl = https://github.com/x/y.git\n")...), 0o644)
	bin := t.TempDir()
	_ = os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\n"+ghScript+"\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	r = &recorder{}
	return newApp(t, r.emit), r, path
}

func githubStep(t *testing.T, r *recorder, a *App, path string) (state, msg string) {
	t.Helper()
	if res, err := a.Dispatch("refreshProject", rawPath(path)); err != nil || res.(map[string]any)["ok"] != true {
		t.Fatalf("refreshProject : %v %v", res, err)
	}
	ev := waitRefreshDone(t, r, path, 40*time.Second)
	return stepStates(t, ev)["github"], ev["msg"].(string)
}

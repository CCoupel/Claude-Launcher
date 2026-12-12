package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"claude-launcher-ng2/core"
)

// #148 (LOT-3.2) — projectSettings / projectApply selon contracts/desktop-dispatch.md,
// par Dispatch, sur des projets factices en dossiers temporaires (jamais de
// vrai projet ni de vrai claude). Un projet « ouvert » est un projTerm sans tmux.

const projEnvSample = `# environnement de alpha — ne pas retirer gh
image: docker.io/library/debian:12   # socle
packages:
  - ripgrep     # recherche
setup:
  - make deps
mounts:
  - {path: /data, ro: true}
`

type projFix struct {
	t    *testing.T
	a    *App
	proj string
}

func (f projFix) call(m string, args map[string]any) map[string]any {
	f.t.Helper()
	b, _ := json.Marshal(args)
	res, err := f.a.Dispatch(m, b)
	if err != nil {
		f.t.Fatalf("%s : %v", m, err)
	}
	out, _ := json.Marshal(res)
	var v map[string]any
	_ = json.Unmarshal(out, &v)
	return v
}

func (f projFix) write(p, s string) {
	f.t.Helper()
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func newProjFix(t *testing.T) projFix {
	t.Helper()
	ps := sandbox(t, "", "alpha")
	var r recorder
	a := newApp(t, r.emit)
	f := projFix{t, a, ps[0]}
	f.write(core.BackendsPath(), "backends:\n  srv1:\n    type: docker\n    host: tcp://10.0.0.1:2375\n    shared: [/share]\n")
	f.write(core.EnvPath(f.proj), projEnvSample)
	f.write(filepath.Join(f.proj, ".claude-launcher", "env-template.yaml"), "packages: [jq]\nsetup: [tpl-setup]\n")
	f.write(core.LauncherEnvPath(), "packages: [gh]\n")
	return f
}

func (f projFix) open() {
	f.t.Helper()
	f.a.mu.Lock()
	f.a.terms[f.proj] = newProjTerm(f.a, core.Node{Path: f.proj, Key: "alpha", Name: "alpha"}, core.LaunchNormal)
	f.a.openTabs.Store(f.proj, true) // l'état « ouvert » des Réglages est lu sans a.mu
	f.a.mu.Unlock()
}

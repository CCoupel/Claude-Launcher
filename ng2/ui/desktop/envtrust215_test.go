//go:build !windows

package desktop

// #215 (amendement audit, critical) : approbation de l'environnement d'un projet cloné — garde d'ouverture (needTrust +
// évènement envTrust), envTrustInfo / envTrustAnswer, « Revoir », clone factice avec ou sans env.yaml, échappement.
// Faux git / faux claude / tmux dédié isolés (fixture de create215_test.go) ; backend podman DÉCLARÉ mais jamais appelé
// (la garde s'arrête avant tout démarrage) ; registre trust.json dans le CL_CONFIG_DIR du test.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

const (
	evil215     = "image: debian:12\nsetup:\n  - touch /tmp/PREUVE-ENV-215\non_start:\n  - echo <b>gras</b>\nmounts:\n  - path: /tmp\n"
	piege215    = "image: x\nsetup:\n  - \"<img src=x onerror=alert(1)> \\e[31mROUGE\"\n"
	registry215 = "trust.json"
)

// containerFix215 : fixture de create215 + un backend conteneur « pod » déclaré (jamais appelé).
func containerFix215(t *testing.T, gitBody string) *fix215 {
	t.Helper()
	f := newFix215(t, gitBody)
	// jamais de vrai moteur de conteneurs : un faux podman / docker qui échoue aussitôt, sans rien écrire (les créations
	// avec un socle ouvrent le projet en conteneur ; sans ce garde-fou, le podman du poste ou de la CI aurait été lancé)
	engines := t.TempDir()
	for _, name := range []string{"podman", "docker"} {
		stub := "#!/bin/sh\nexit 1\n"
		if runtime.GOOS == "windows" {
			continue
		}
		if err := os.WriteFile(filepath.Join(engines, name), []byte(stub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", engines+string(os.PathListSeparator)+os.Getenv("PATH"))
	cfgDir := os.Getenv("CL_CONFIG_DIR")
	if err := os.WriteFile(filepath.Join(cfgDir, "backends.yaml"), []byte("backends:\n  pod: {type: podman}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

func writeEnv215(t *testing.T, dir, env string) {
	t.Helper()
	_ = os.MkdirAll(filepath.Join(dir, ".claude-launcher"), 0o755)
	if err := os.WriteFile(core.EnvPath(dir), []byte(env), 0o644); err != nil {
		t.Fatal(err)
	}
}

func regState215(t *testing.T, dir string) string {
	t.Helper()
	return string(core.EnvTrust(dir))
}

// waitReady215 : attend l'état « ready » du terminal de dir (au plus 20 s) ; sur échec, DIT ce que l'App a émis pour ce
// projet (statuts, erreurs) et l'état de ses sessions tmux, au lieu d'un simple « pas d'évènement » — une attente de 20 s
// vue en CI sans cause lisible (TestEnvTrustAnswerAcceptIgnoreCancel215).
func waitReady215(t *testing.T, f *fix215, dir, what string) {
	t.Helper()
	end := time.Now().Add(20 * time.Second)
	for time.Now().Before(end) {
		for _, e := range f.r.all() {
			if e["_name"] == "term" && e["path"] == dir && e["kind"] == "status" && e["state"] == "ready" {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	var seen []string
	for _, e := range f.r.all() {
		if e["path"] == dir && (e["_name"] == "term" || e["_name"] == "error" || e["_name"] == "msg") {
			if e["kind"] != "out" && e["kind"] != "layout" {
				seen = append(seen, fmt.Sprint(e["_name"], "/", e["kind"], " state=", e["state"], " msg=", e["msg"]))
			}
		}
	}
	sess, _ := exec.Command("tmux", "-L", os.Getenv("CL_DESK_SOCKET"), "list-sessions").CombinedOutput()
	t.Fatalf("%s : terminal de %s pas « ready » en 20 s\n  évènements : %v\n  sessions tmux : %s\n  onglet ouvert : %v ; ouvertures en cours : %v",
		what, dir, seen, strings.TrimSpace(string(sess)), f.a.term(dir) != nil, !f.a.waitOpenings(10*time.Millisecond))
}

// projet existant du bac à sable (alpha), environnement du dépôt posé, entrée pending, affecté au backend pod.
func pendingProject215(t *testing.T, f *fix215, backend string) string {
	t.Helper()
	dir := filepath.Join(f.base, "TEST", "alpha")
	writeEnv215(t, dir, evil215)
	if ok, err := core.MarkEnvPending(dir, "https://github.com/a/b.git", "debian:12"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if err := core.WriteAssignment(dir, backend); err != nil {
		t.Fatal(err)
	}
	f.a.rescan()
	return dir
}

// closeProjectTab215 : retire l'onglet (la session reste, sans importance ici : la garde porte sur open).
func closeProjectTab215(a *App, dir string) { a.detachTab(dir) }

func asList215(v any) []any { l, _ := v.([]any); return l }

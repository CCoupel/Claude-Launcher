package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"claude-launcher-ng2/core"
)

// #158 (LOT-2), revue de code — deux MAJEURS :
//  (1) un projet qui revit entre la question et la confirmation de fermeture forcée ne doit rien perdre :
//      refus, aucune session tuée, aucune marque de sortie, conteneur non arrêté ;
//  (2) une lecture de backend non aboutie (Errs, Down, Diag, liste non revenue) ne prouve pas que le
//      conteneur a disparu : fermeture forcée non proposée, onglet non détaché par refreshProject.

// ── (1) revival entre la question et la confirmation ──────────────────────

func markerExists(path string) bool {
	_, err := os.Stat(core.CleanExitMarker(path))
	return err == nil
}

func confirmForce(t *testing.T, a *App, path string) map[string]any {
	t.Helper()
	res, err := a.Dispatch("forceCloseConfirm", rawPath(path))
	if err != nil {
		t.Fatal(err)
	}
	m, _ := res.(map[string]any)
	return m
}

// ── (2) lecture de backend non aboutie ────────────────────────────────────

// containerTab : onglet « conteneur » factice (non hôte), sans moteur ni tmux : l'état d'un projet
// en conteneur dont l'interface affiche l'onglet.
func containerTab(t *testing.T, a *App, path string) *projTerm {
	t.Helper()
	pt := &projTerm{a: a, path: path, name: filepath.Base(path), state: "ready", stop: make(chan struct{})}
	a.mu.Lock()
	a.terms[path] = pt
	a.order = append(a.order, path)
	a.mu.Unlock()
	return pt
}

// containerProject : projet en conteneur (env.yaml, backend « lab » docker) ; PATH : un `docker` factice
// qui échoue aussitôt (moteur injoignable) — jamais de vrai moteur.
func containerProject(t *testing.T) (path string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("faux docker en shell : hors Windows")
	}
	ps := sandbox(t, "", "alpha")
	path = ps[0]
	bin := t.TempDir()
	_ = os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\necho 'Cannot connect to the Docker daemon' >&2\nexit 1\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	_ = os.WriteFile(core.BackendsPath(), []byte("backends:\n  lab: { type: docker, host: 'tcp://127.0.0.1:9', shared: [/share] }\n"), 0o644)
	envFile := core.EnvPath(path)
	_ = os.MkdirAll(filepath.Dir(envFile), 0o755)
	_ = os.WriteFile(envFile, []byte("image: docker.io/library/debian:12\n"), 0o644)
	if err := core.WriteAssignment(path, "lab"); err != nil {
		t.Fatal(err)
	}
	return path
}

func canForceOf(t *testing.T, a *App, path string) bool {
	t.Helper()
	b, _ := json.Marshal(a.Snapshot())
	var s struct {
		Rows []struct {
			Path     string `json:"path"`
			CanForce bool   `json:"canForce"`
		} `json:"rows"`
	}
	_ = json.Unmarshal(b, &s)
	for _, r := range s.Rows {
		if r.Path == path {
			return r.CanForce
		}
	}
	t.Fatalf("ligne %s absente de l'instantané", path)
	return false
}

func anyStrings(l []any) []string {
	out := make([]string, 0, len(l))
	for _, v := range l {
		out = append(out, fmt.Sprint(v))
	}
	return out
}

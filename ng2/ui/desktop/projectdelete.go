package desktop

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"claude-launcher-ng2/core"
)

// ── Suppression d'un projet de l'admin (#344) : MÊME code que l'espace utilisateur (core.DeleteInfo / core.Delete) ──
// Seuls changent les adaptateurs : le dossier est lu en local, l'objet d'exécution (s'il existe) est retiré sur son backend.

func (a *App) deleteTarget(path, who string) (core.DeleteTarget, bool) {
	if !a.knownProject(path) {
		return core.DeleteTarget{}, false
	}
	conf := a.conf()
	backend := core.ProjectBackend(path).Name
	protect := []string{core.Ng2ConfigDir()}
	if exe, err := os.Executable(); err == nil {
		protect = append(protect, exe)
	}
	_, _, name, _ := core.SplitProjectPath(conf.Roots, path)
	depth := 0 // I3 (#365) : le dossier est EXACTEMENT à la profondeur d'un projet connu (jamais une catégorie entière)
	if _, cat, n, ok := core.SplitProjectPath(conf.Roots, path); ok && n != "" {
		depth = 1
		if cat != "" {
			depth += len(strings.Split(cat, "/"))
		}
	}
	hasObject := backend != "" && backend != "host"
	keep, remove := core.DeleteLists(hasObject)
	return core.DeleteTarget{
		ID: "admin:" + who + "|" + path, Name: name, Dir: filepath.Clean(path), Roots: conf.Roots, Depth: depth, Protect: protect, State: "host", Keep: keep, Remove: remove,
		Session: func() bool { return a.projectOpen(path) || core.RunningCtr(path) != "" },
		With: func(ctx context.Context, _ bool, fn func(context.Context, core.DeleteFS) error) error {
			return fn(ctx, core.LocalDeleteFS{})
		},
		Lock: func() (func(), error) { return core.LockProject(path) },
		RemoveObject: func() func(context.Context) error {
			if !hasObject {
				return nil
			}
			return func(context.Context) error { return core.RemoveProjectObjects(path, backend) }
		}(),
		PurgeEntries: func() error { return core.PurgeLocalProjectEntries(conf.Roots, path) },
	}, true
}

func (a *App) projectDeleteInfo(path, who string) (any, error) {
	t, ok := a.deleteTarget(path, who)
	if !ok {
		return map[string]any{"ok": false, "msg": "projet introuvable"}, nil
	}
	info, err := core.DeleteInfo(context.Background(), t)
	if err != nil {
		return map[string]any{"ok": false, "msg": err.Error()}, nil
	}
	return map[string]any{"ok": true, "state": info.State, "session": info.Session, "storage": info.Storage, "git": info.Git,
		"keep": info.Keep, "remove": info.Remove, "token": info.Token, "note": info.Note}, nil
}

func (a *App) projectDelete(path, who string, req core.DeleteRequest) (any, error) {
	t, ok := a.deleteTarget(path, who)
	if !ok {
		return core.DeleteResult{Steps: []core.DeleteStep{}, Msg: "projet introuvable"}, nil
	}
	res := core.Delete(context.Background(), t, req)
	if res.OK {
		a.rescan()
		a.mu.Lock()
		if a.sel == path {
			a.sel = ""
		}
		a.mu.Unlock()
	}
	a.changed()
	return res, nil
}

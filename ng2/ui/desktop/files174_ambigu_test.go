package desktop

import "claude-launcher-ng2/core"

// filesURL284 : /files/_admin/<catégorie>/<projet> d'un projet de l'admin (#284).
func filesURL284(p string) string {
	cat, name := core.FilesNames(p)
	return core.FilesURLPrefix(core.FilesAdminID, cat, name)
}

// rootOf284 : racine résolue par ResolveFiles pour un projet de l'admin ("" : refusé).
func rootOf284(a *App, p string) (string, bool) {
	t := core.ResolveFiles(filesURL284(p)+"/", core.FilesAdminID, a.filesEntries())
	return t.Entry.Root, t.Status == 0
}

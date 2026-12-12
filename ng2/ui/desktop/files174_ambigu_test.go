package desktop

import "claude-launcher-ng2/core"

// filesURL284 : /files/_admin/<catégorie>/<projet> d'un projet de l'admin (#284).
func filesURL284(p string) string {
	cat, name := core.FilesNames(p)
	return core.FilesURLPrefix(core.FilesAdminID, cat, name)
}

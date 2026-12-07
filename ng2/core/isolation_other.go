//go:build !windows

package core

import "path/filepath"

// canonPath : chemin canonique (liens résolus) pour la comparaison de la garde d'isolation.
func canonPath(p string) string {
	p = filepath.Clean(p)
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return p
}

// canonExisting : canonPath d'un dossier qui existe ; ok faux s'il n'a pas pu être résolu (supprimé entre-temps).
func canonExisting(p string) (string, bool) {
	r, err := filepath.EvalSymlinks(filepath.Clean(p))
	if err != nil {
		return "", false
	}
	return filepath.Clean(r), true
}

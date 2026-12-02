//go:build windows

package core

import (
	"path/filepath"
	"strings"
	"syscall"
)

// canonPath : chemin canonique pour comparer deux chemins du même dossier — noms courts 8.3 (C:\Users\RUNNER~1) développés
// (GetLongPathName), liens résolus, casse ignorée (NTFS). Un chemin qui n'existe pas est rendu nettoyé, tel quel.
func canonPath(p string) string {
	p = filepath.Clean(p)
	if u, err := syscall.UTF16PtrFromString(p); err == nil {
		buf := make([]uint16, 32768)
		if n, err := syscall.GetLongPathName(u, &buf[0], uint32(len(buf))); err == nil && n > 0 && int(n) < len(buf) {
			p = syscall.UTF16ToString(buf[:n])
		}
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return strings.ToLower(filepath.Clean(p))
}

// canonExisting : canonPath d'un dossier QUI EXISTE ; ok faux si le chemin n'a pas pu être résolu (supprimé entre-temps : GetLongPathName échoue et le nom court 8.3 resterait
// tel quel, incomparable au dossier temporaire développé — fausse violation d'isolation pendant l'effacement du bac à sable par un écrivain tardif).
func canonExisting(p string) (string, bool) {
	p = filepath.Clean(p)
	u, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return "", false
	}
	buf := make([]uint16, 32768)
	n, err := syscall.GetLongPathName(u, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 || int(n) >= len(buf) {
		return "", false
	}
	r, err := filepath.EvalSymlinks(syscall.UTF16ToString(buf[:n]))
	if err != nil {
		return "", false
	}
	return strings.ToLower(filepath.Clean(r)), true
}
